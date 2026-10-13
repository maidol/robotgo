package guard

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A fake value with the right shape; never a real credential.
const testToken = "0123456789abcdef0123456789abcdef"

type env struct {
	g     *Guard
	audit *bytes.Buffer
	stop  string
	calls int
	h     http.Handler
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{audit: &bytes.Buffer{}, stop: filepath.Join(t.TempDir(), "STOP")}
	g, err := New(Config{Token: testToken, StopFile: e.stop, Audit: e.audit})
	if err != nil {
		t.Fatal(err)
	}
	e.g = g
	e.h = g.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.calls++
		w.WriteHeader(http.StatusOK)
	}))
	return e
}

// do sends a request that passes every gate unless the test breaks one on purpose.
func (e *env) do(mut func(r *http.Request)) int {
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
	r.Host = "127.0.0.1:7777"
	r.Header.Set("Authorization", "Bearer "+testToken)
	if mut != nil {
		mut(r)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w.Code
}

func TestNewRefusesWeakConfig(t *testing.T) {
	ok := Config{Token: testToken, StopFile: "/tmp/x", Audit: io.Discard}
	cases := map[string]func(c *Config){
		"empty token": func(c *Config) { c.Token = "" },
		"short token": func(c *Config) { c.Token = "short" },
		"no stop":     func(c *Config) { c.StopFile = "" },
		"no audit":    func(c *Config) { c.Audit = nil },
	}
	for name, mut := range cases {
		c := ok
		mut(&c)
		if _, err := New(c); err == nil {
			t.Errorf("%s: New accepted it", name)
		}
	}
	if _, err := New(ok); err != nil {
		t.Fatalf("valid config refused: %v", err)
	}
}

func TestAllowsGoodRequest(t *testing.T) {
	e := newEnv(t)
	if code := e.do(nil); code != http.StatusOK || e.calls != 1 {
		t.Fatalf("code=%d calls=%d, want 200 and 1", code, e.calls)
	}
	if !strings.Contains(e.audit.String(), `"decision":"allow"`) {
		t.Errorf("no allow line in audit: %q", e.audit.String())
	}
}

func TestRejectsMissingAndWrongToken(t *testing.T) {
	e := newEnv(t)
	for name, mut := range map[string]func(r *http.Request){
		"missing":    func(r *http.Request) { r.Header.Del("Authorization") },
		"wrong":      func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("x", 32)) },
		"wrong form": func(r *http.Request) { r.Header.Set("Authorization", testToken) },
		"prefix":     func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+testToken[:31]) },
	} {
		if code := e.do(mut); code != http.StatusUnauthorized {
			t.Errorf("%s: code=%d, want 401", name, code)
		}
	}
	if e.calls != 0 {
		t.Errorf("handler ran %d times for unauthenticated requests", e.calls)
	}
	if !strings.Contains(e.audit.String(), `"reason":"auth"`) {
		t.Errorf("denial not audited with reason auth: %q", e.audit.String())
	}
}

func TestRejectsForeignHost(t *testing.T) {
	e := newEnv(t)
	for _, host := range []string{"evil.example", "evil.example:7777", "192.0.2.1:7777", ""} {
		h := host
		if code := e.do(func(r *http.Request) { r.Host = h }); code != http.StatusForbidden {
			t.Errorf("host %q: code=%d, want 403", host, code)
		}
	}
	for _, host := range []string{"localhost:7777", "127.0.0.1:7777", "[::1]:7777", "localhost"} {
		h := host
		if code := e.do(func(r *http.Request) { r.Host = h }); code != http.StatusOK {
			t.Errorf("host %q: code=%d, want 200", host, code)
		}
	}
}

func TestRejectsAnyOrigin(t *testing.T) {
	e := newEnv(t)
	if code := e.do(func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:7777") }); code != http.StatusForbidden {
		t.Fatalf("code=%d, want 403 (a browser page must not drive the desktop)", code)
	}
	if e.calls != 0 {
		t.Fatal("handler ran")
	}
}

func TestStopFileHaltsAndResumes(t *testing.T) {
	e := newEnv(t)
	if e.g.Stopped() {
		t.Fatal("Stopped before the file exists")
	}
	if err := os.WriteFile(e.stop, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !e.g.Stopped() {
		t.Fatal("Stopped() false with the file present")
	}
	if code := e.do(nil); code != http.StatusServiceUnavailable || e.calls != 0 {
		t.Fatalf("code=%d calls=%d, want 503 and 0", code, e.calls)
	}
	if err := os.Remove(e.stop); err != nil {
		t.Fatal(err)
	}
	if code := e.do(nil); code != http.StatusOK {
		t.Fatalf("after removing the file: code=%d, want 200", code)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestAuditFailureDenies(t *testing.T) {
	e := newEnv(t)
	g, err := New(Config{Token: testToken, StopFile: e.stop, Audit: failWriter{}})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	h := g.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	r.Host = "127.0.0.1:7777"
	r.Header.Set("Authorization", "Bearer "+testToken)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable || called {
		t.Fatalf("code=%d called=%v: an action that cannot be logged must not run", w.Code, called)
	}
}

func TestAuditNeverContainsTheToken(t *testing.T) {
	e := newEnv(t)
	e.do(nil)
	e.do(func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("y", 32)) })
	e.g.Record("action", map[string]any{"name": "left_click"})
	out := e.audit.String()
	if out == "" {
		t.Fatal("audit is empty")
	}
	for _, secret := range []string{testToken, strings.Repeat("y", 32)} {
		if strings.Contains(out, secret) {
			t.Fatalf("audit leaked a token: %q", out)
		}
	}
	if !strings.Contains(out, `"kind":"action"`) || !strings.Contains(out, "left_click") {
		t.Errorf("Record line missing: %q", out)
	}
}

func TestListenLoopbackRefusesNonLoopback(t *testing.T) {
	for _, addr := range []string{":0", "0.0.0.0:0", "[::]:0", "192.0.2.1:0", "example.com:0", "127.0.0.1", ""} {
		if ln, err := ListenLoopback(addr); err == nil {
			ln.Close()
			t.Errorf("ListenLoopback(%q) succeeded", addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:0", "localhost:0"} {
		ln, err := ListenLoopback(addr)
		if err != nil {
			t.Errorf("ListenLoopback(%q): %v", addr, err)
			continue
		}
		if !ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
			t.Errorf("%q bound to %v", addr, ln.Addr())
		}
		ln.Close()
	}
}

func TestServeRefusesWildcardListener(t *testing.T) {
	e := newEnv(t)
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skipf("cannot listen on 0.0.0.0: %v", err)
	}
	defer ln.Close()
	done := make(chan error, 1)
	go func() { done <- e.g.Serve(context.Background(), ln, http.NotFoundHandler()) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Serve returned nil for a wildcard listener")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve accepted a wildcard listener and is serving")
	}
}

func TestServeOverRealSocket(t *testing.T) {
	e := newEnv(t)
	ln, err := ListenLoopback("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- e.g.Serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	}()
	url := "http://" + ln.Addr().String() + "/mcp"
	get := func(token string) int {
		req, _ := http.NewRequest(http.MethodPost, url, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := get(""); code != http.StatusUnauthorized {
		t.Errorf("no token: %d", code)
	}
	if code := get(testToken); code != http.StatusNoContent {
		t.Errorf("good token: %d", code)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve after cancel: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after cancel")
	}
}
