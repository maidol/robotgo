// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const httpTestToken = "0123456789abcdef0123456789abcdef"

func TestParseConfigAcceptsHTTPTransport(t *testing.T) {
	deps := completeDependencies(Dependencies{
		Getenv: func(name string) string {
			if name == "ROBOTGO_MCP_TOKEN" {
				return httpTestToken
			}
			return ""
		},
	})
	if _, err := parseConfig([]string{"--transport", "http", "--stop-file", "stop", "--audit-log", "audit"}, deps); err != nil {
		t.Fatalf("M4-H9: parse HTTP transport: %v", err)
	}
}

func TestParseConfigRejectsUnsupportedTransport(t *testing.T) {
	_, err := parseConfig([]string{"--transport", "bogus", "--stop-file", "stop", "--audit-log", "audit"}, completeDependencies(Dependencies{
		Getenv: func(string) string { return "" },
	}))
	if err == nil || !strings.Contains(err.Error(), "unsupported transport") {
		t.Fatalf("M4-H9: error = %v, want unsupported transport", err)
	}
}

func TestRunRequiresHTTPEnvironmentToken(t *testing.T) {
	for _, test := range []struct {
		name  string
		token string
	}{
		{name: "empty"},
		{name: "short", token: "0123456789abcdef0123456789abcde"},
	} {
		t.Run(test.name, func(t *testing.T) {
			setup := newHTTPTestSetup(t, test.token)
			driverCalls := 0
			setup.deps.NewDriver = func() (cuse.Driver, error) {
				driverCalls++
				return setup.driver, nil
			}
			code, listenerOpened, _, stderr := runUntilExitOrListener(t, setup, setup.args("127.0.0.1:0"))
			if code == 0 || driverCalls != 0 || listenerOpened || setup.observer.count() != 0 || !strings.Contains(stderr, "ROBOTGO_MCP_TOKEN") || (test.token != "" && strings.Contains(stderr, test.token)) {
				t.Fatalf("M4-H4: code=%d driver calls=%d listener opened=%t stderr=%q", code, driverCalls, listenerOpened, stderr)
			}
		})
	}
}

func TestParseConfigAddressPrecedence(t *testing.T) {
	for _, test := range []struct {
		name     string
		envAddr  string
		args     []string
		wantAddr string
	}{
		{name: "default", wantAddr: "127.0.0.1:7788"},
		{name: "environment", envAddr: "127.0.0.1:1234", wantAddr: "127.0.0.1:1234"},
		{name: "command line", envAddr: "127.0.0.1:1234", args: []string{"--addr", "127.0.0.1:0"}, wantAddr: "127.0.0.1:0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			deps := completeDependencies(Dependencies{
				Getenv: func(name string) string {
					switch name {
					case "ROBOTGO_MCP_ADDR":
						return test.envAddr
					case "ROBOTGO_MCP_TOKEN":
						return httpTestToken
					default:
						return ""
					}
				},
			})
			args := append([]string{"--transport", "http", "--stop-file", "stop", "--audit-log", "audit"}, test.args...)
			cfg, err := parseConfig(args, deps)
			if err != nil || cfg.addr != test.wantAddr {
				t.Fatalf("M4-H3: addr=%q err=%v, want %q", cfg.addr, err, test.wantAddr)
			}
		})
	}
}

func TestRunRejectsTokenCommandLineFlag(t *testing.T) {
	setup := newHTTPTestSetup(t, httpTestToken)
	args := append(setup.args("127.0.0.1:0"), "--token", "x")
	code, _, _ := runTest(t, args, setup.deps)
	if code != 2 || setup.observer.count() != 0 {
		t.Fatalf("M4-H4: exit code=%d listener opens=%d, want exit 2 and no listener", code, setup.observer.count())
	}
}

func TestDefaultTransportRemainsStdio(t *testing.T) {
	setup := newHTTPTestSetup(t, httpTestToken)
	tokenEnvCalls, serverCalls := 0, 0
	getenv := setup.deps.Getenv
	setup.deps.Getenv = func(name string) string {
		if name == "ROBOTGO_MCP_TOKEN" {
			tokenEnvCalls++
		}
		return getenv(name)
	}
	setup.deps.RunServer = func(_ context.Context, _ *mcp.Server, _ io.Reader, _ io.Writer) error {
		serverCalls++
		return nil
	}
	args := []string{"--addr", "127.0.0.1:0", "--stop-file", setup.stopPath, "--audit-log", setup.auditPath}
	code, listenerOpened, _, stderr := runUntilExitOrListener(t, setup, args)
	invalidCode, _, _ := runTest(t, []string{
		"--transport", "bogus",
		"--stop-file", setup.stopPath,
		"--audit-log", filepath.Join(t.TempDir(), "invalid-audit.jsonl"),
	}, setup.deps)
	if code != 0 || listenerOpened || setup.observer.count() != 0 || invalidCode != 2 || serverCalls != 1 || tokenEnvCalls != 0 {
		t.Fatalf("M4-H9: code=%d listener opened=%t invalid transport code=%d server calls=%d token env calls=%d stderr=%q", code, listenerOpened, invalidCode, serverCalls, tokenEnvCalls, stderr)
	}
}

func runTest(t *testing.T, args []string, deps Dependencies) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, bytes.NewReader(nil), &stdout, &stderr, deps)
	return code, stdout.String(), stderr.String()
}

func runUntilExitOrListener(t *testing.T, setup httpTestSetup, args []string) (int, bool, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(args, bytes.NewReader(nil), &stdout, &stderr, setup.deps)
	}()
	select {
	case code := <-done:
		return code, false, stdout.String(), stderr.String()
	case <-setup.observer.observed:
		setup.cancel()
		setup.observer.closeOpened()
		select {
		case code := <-done:
			return code, true, stdout.String(), stderr.String()
		case <-time.After(5 * time.Second):
			t.Fatal("M4: run did not stop after listener opened")
			return -1, true, stdout.String(), stderr.String()
		}
	case <-time.After(3 * time.Second):
		setup.cancel()
		select {
		case code := <-done:
			return code, false, stdout.String(), stderr.String()
		case <-time.After(5 * time.Second):
			t.Fatal("M4: run did not stop after test timeout")
			return -1, false, stdout.String(), stderr.String()
		}
	}
}

type httpListenerObserver struct {
	mu       sync.Mutex
	opened   []net.Listener
	observed chan net.Listener
}

func newHTTPListenerObserver() *httpListenerObserver {
	return &httpListenerObserver{observed: make(chan net.Listener, 1)}
}

func (o *httpListenerObserver) listen(addr string) (net.Listener, error) {
	ln, err := defaultListenLoopback(addr)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	o.opened = append(o.opened, ln)
	o.mu.Unlock()
	o.observed <- ln
	return ln, nil
}

func (o *httpListenerObserver) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.opened)
}

func (o *httpListenerObserver) closeOpened() {
	o.mu.Lock()
	listeners := slices.Clone(o.opened)
	o.mu.Unlock()
	for _, ln := range listeners {
		_ = ln.Close()
	}
}

type httpTestSetup struct {
	deps      Dependencies
	observer  *httpListenerObserver
	driver    *lifecycleDriver
	cancel    context.CancelFunc
	auditPath string
	stopPath  string
	token     string
}

func newHTTPTestSetup(t *testing.T, token string) httpTestSetup {
	t.Helper()
	root, cancel := context.WithCancel(t.Context())
	stateDir := t.TempDir()
	setup := httpTestSetup{
		observer:  newHTTPListenerObserver(),
		driver:    &lifecycleDriver{},
		cancel:    cancel,
		auditPath: filepath.Join(stateDir, "audit.jsonl"),
		stopPath:  filepath.Join(stateDir, "STOP"),
		token:     token,
	}
	setup.deps = Dependencies{
		Getenv: func(name string) string {
			if name == "ROBOTGO_MCP_TOKEN" {
				return token
			}
			return ""
		},
		NewRoot: func() (context.Context, context.CancelFunc) { return root, cancel },
		NewDriver: func() (cuse.Driver, error) {
			return setup.driver, nil
		},
		SelfCheck:      func(cuse.Driver) error { return nil },
		ListenLoopback: setup.observer.listen,
		RunServer: func(context.Context, *mcp.Server, io.Reader, io.Writer) error {
			return errors.New("HTTP transport path not selected")
		},
	}
	return setup
}

func (s httpTestSetup) args(addr string) []string {
	return []string{
		"--transport", "http",
		"--addr", addr,
		"--stop-file", s.stopPath,
		"--audit-log", s.auditPath,
	}
}

type runningHTTPTest struct {
	setup    httpTestSetup
	listener net.Listener
	endpoint string
	stdout   bytes.Buffer
	stderr   bytes.Buffer
	done     chan int
	finished bool
	code     int
}

func startHTTPTest(t *testing.T, token, marker string, handler func(*mcp.Server) http.Handler) *runningHTTPTest {
	t.Helper()
	setup := newHTTPTestSetup(t, token)
	if handler != nil {
		setup.deps.NewHTTPHandler = handler
	}
	running := &runningHTTPTest{setup: setup, done: make(chan int, 1)}
	t.Cleanup(func() { running.stop(t, marker) })
	go func() {
		running.done <- run(setup.args("127.0.0.1:0"), bytes.NewReader(nil), &running.stdout, &running.stderr, setup.deps)
	}()
	select {
	case running.listener = <-setup.observer.observed:
		running.endpoint = "http://" + running.listener.Addr().String()
	case code := <-running.done:
		running.finished = true
		running.code = code
		t.Fatalf("%s server exited before listening: code=%d stderr=%q", marker, code, running.stderr.String())
	case <-time.After(3 * time.Second):
		t.Fatalf("%s listener did not open", marker)
	}
	return running
}

func (r *runningHTTPTest) stop(t *testing.T, marker string) int {
	t.Helper()
	if r.finished {
		return r.code
	}
	r.setup.cancel()
	select {
	case r.code = <-r.done:
		r.finished = true
		return r.code
	case <-time.After(4 * time.Second):
		r.setup.observer.closeOpened()
		select {
		case r.code = <-r.done:
			r.finished = true
			return r.code
		case <-time.After(time.Second):
			r.finished = true
			t.Errorf("%s run did not stop within 5 seconds", marker)
			return -1
		}
	}
}

func TestHTTPInitializeListAndCall(t *testing.T) {
	running := startHTTPTest(t, httpTestToken, "M4-H1:", nil)
	session, ctx, cancel := connectHTTPTestClient(t, running)
	tools, err := session.ListTools(ctx, new(mcp.ListToolsParams))
	if err != nil {
		t.Fatalf("M4-H1: list tools: %v", err)
	}
	got := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		got = append(got, tool.Name)
	}
	want := []string{"screenshot", "zoom", "left_click", "right_click", "middle_click", "double_click", "triple_click", "left_click_drag", "mouse_move", "left_mouse_down", "left_mouse_up", "cursor_position", "scroll", "type", "key", "hold_key", "wait", "batch"}
	slices.Sort(got)
	slices.Sort(want)
	if len(got) != len(want) || !slices.Equal(got, want) {
		t.Fatalf("M4-H1: tool names=%v, want %v", got, want)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cursor_position"})
	if err != nil || result.IsError || len(result.Content) != 1 {
		t.Fatalf("M4-H1: cursor_position result=%+v err=%v", result, err)
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || text.Text == "" {
		t.Fatalf("M4-H1: cursor_position content=%T, want non-empty text", result.Content[0])
	}
	if err := session.Close(); err != nil {
		t.Fatalf("M4-H1: close session: %v", err)
	}
	cancel()
	if code := running.stop(t, "M4-H1:"); code != 0 {
		t.Fatalf("M4-H1: run exit=%d stderr=%q", code, running.stderr.String())
	}
}

func TestHTTPGuardRejectsRequestsBeforeHandler(t *testing.T) {
	var handled atomic.Int32
	running := startHTTPTest(t, httpTestToken, "M4-H2:", func(*mcp.Server) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			handled.Add(1)
			w.WriteHeader(http.StatusNoContent)
		})
	})
	stopFile := running.setup.stopPath
	tests := []struct {
		name   string
		token  string
		origin string
		host   string
		stop   bool
		status int
	}{
		{name: "missing token", status: http.StatusUnauthorized},
		{name: "wrong token", token: httpTestToken[:len(httpTestToken)-1] + "x", status: http.StatusUnauthorized},
		{name: "evil origin", token: httpTestToken, origin: "http://evil.example", status: http.StatusForbidden},
		{name: "evil host", token: httpTestToken, host: "evil.example", status: http.StatusForbidden},
		{name: "emergency stop", token: httpTestToken, stop: true, status: http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		if test.stop {
			if err := os.WriteFile(stopFile, nil, 0o600); err != nil {
				t.Fatalf("M4-H2: create stop file: %v", err)
			}
		}
		status := requestHTTPStatus(t, running.endpoint+"/mcp", test.token, test.origin, test.host)
		if status != test.status {
			t.Fatalf("M4-H2: %s status=%d, want %d", test.name, status, test.status)
		}
		if test.stop {
			if err := os.Remove(stopFile); err != nil {
				t.Fatalf("M4-H2: remove stop file: %v", err)
			}
		}
	}
	if got := handled.Load(); got != 0 {
		t.Fatalf("M4-H2: rejected requests reached handler %d times", got)
	}
	if status := requestHTTPStatus(t, running.endpoint+"/mcp", httpTestToken, "", ""); status != http.StatusNoContent {
		t.Fatalf("M4-H2: valid request status=%d, want %d", status, http.StatusNoContent)
	}
	if got := handled.Load(); got != 1 {
		t.Fatalf("M4-H2: handler calls=%d, want 1", got)
	}
}

func TestHTTPRejectsNonLoopbackBeforeHandler(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", ":0"} {
		t.Run(addr, func(t *testing.T) {
			setup := newHTTPTestSetup(t, httpTestToken)
			var factoryCalls atomic.Int32
			setup.deps.NewHTTPHandler = func(*mcp.Server) http.Handler {
				factoryCalls.Add(1)
				return http.NotFoundHandler()
			}
			code, listenerOpened, stdout, stderr := runUntilExitOrListener(t, setup, setup.args(addr))
			if code == 0 || !strings.Contains(stderr, "loopback") || listenerOpened || setup.observer.count() != 0 || factoryCalls.Load() != 0 || stdout != "" {
				t.Fatalf("M4-H3: addr=%q code=%d listener opened=%t handlers=%d stdout=%q stderr=%q", addr, code, listenerOpened, factoryCalls.Load(), stdout, stderr)
			}
		})
	}
}

func TestHTTPDoesNotLeakToken(t *testing.T) {
	running := startHTTPTest(t, httpTestToken, "M4-H5:", nil)
	callCursorPosition(t, running, "M4-H5:")
	if code := running.stop(t, "M4-H5:"); code != 0 {
		t.Fatalf("M4-H5: run exit=%d", code)
	}
	audit, err := os.ReadFile(running.setup.auditPath)
	if err != nil {
		t.Fatalf("M4-H5: read audit log: %v", err)
	}
	if strings.Contains(string(audit), running.setup.token) || strings.Contains(running.stderr.String(), running.setup.token) || strings.Contains(running.stdout.String(), running.setup.token) {
		t.Fatal("M4-H5: token appeared in audit, stderr, or stdout")
	}
}

func TestHTTPUsesOneGuardForRequestsAndActions(t *testing.T) {
	running := startHTTPTest(t, httpTestToken, "M4-H6:", nil)
	callCursorPosition(t, running, "M4-H6:")
	if code := running.stop(t, "M4-H6:"); code != 0 {
		t.Fatalf("M4-H6: run exit=%d", code)
	}
	data, err := os.ReadFile(running.setup.auditPath)
	if err != nil {
		t.Fatalf("M4-H6: read audit log: %v", err)
	}
	var requestAllowed, cursorAction bool
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var entry struct {
			Kind     string         `json:"kind"`
			Decision string         `json:"decision"`
			Fields   map[string]any `json:"fields"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("M4-H6: decode audit line: %v", err)
		}
		requestAllowed = requestAllowed || (entry.Kind == "request" && entry.Decision == "allow")
		cursorAction = cursorAction || (entry.Kind == "action" && entry.Fields["name"] == "cursor_position")
	}
	if !requestAllowed || !cursorAction {
		t.Fatalf("M4-H6: request allowed=%t cursor action=%t", requestAllowed, cursorAction)
	}
}

func TestHTTPWritesOnlyAddressToStderr(t *testing.T) {
	running := startHTTPTest(t, httpTestToken, "M4-H7:", nil)
	callCursorPosition(t, running, "M4-H7:")
	if code := running.stop(t, "M4-H7:"); code != 0 {
		t.Fatalf("M4-H7: run exit=%d", code)
	}
	stderr := strings.TrimSuffix(running.stderr.String(), "\n")
	if running.stdout.Len() != 0 || stderr != running.listener.Addr().String() {
		t.Fatalf("M4-H7: stdout=%q stderr=%q address=%q", running.stdout.String(), stderr, running.listener.Addr())
	}
}

func TestHTTPShutdownCancelsAndClosesExecutor(t *testing.T) {
	running := startHTTPTest(t, httpTestToken, "M4-H8:", nil)
	session, ctx, cancel := connectHTTPTestClient(t, running)
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "left_mouse_down"})
	if err != nil || result.IsError {
		t.Fatalf("M4-H8: left_mouse_down result=%+v err=%v", result, err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("M4-H8: close session: %v", err)
	}
	cancel()
	if code := running.stop(t, "M4-H8:"); code != 0 {
		t.Fatalf("M4-H8: run exit=%d stderr=%q", code, running.stderr.String())
	}
	running.setup.driver.mu.Lock()
	toggles := slices.Clone(running.setup.driver.toggles)
	running.setup.driver.mu.Unlock()
	if !slices.Contains(toggles, "left:up") {
		t.Fatalf("M4-H8: toggles=%v, want left:up", toggles)
	}
	conn, err := net.DialTimeout("tcp", running.listener.Addr().String(), time.Second)
	if err == nil {
		_ = conn.Close()
		t.Fatal("M4-H8: listener accepted a connection after shutdown")
	}
}

func TestHTTPOnlyRoutesMCPPath(t *testing.T) {
	var handled atomic.Int32
	running := startHTTPTest(t, httpTestToken, "M4-H10:", func(*mcp.Server) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			handled.Add(1)
			w.WriteHeader(http.StatusNoContent)
		})
	})
	status := requestHTTPStatus(t, running.endpoint+"/other", httpTestToken, "", "")
	if status != http.StatusNotFound || handled.Load() != 0 {
		t.Fatalf("M4-H10: status=%d handler calls=%d", status, handled.Load())
	}
}

func connectHTTPTestClient(t *testing.T, running *runningHTTPTest) (*mcp.ClientSession, context.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	client := mcp.NewClient(&mcp.Implementation{Name: "m4-test-client", Version: "1"}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   running.endpoint + "/mcp",
		HTTPClient: &http.Client{Transport: bearerRoundTripper{token: running.setup.token, base: http.DefaultTransport}},
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		cancel()
		t.Fatalf("M4: connect streamable client: %v", err)
	}
	return session, ctx, cancel
}

func callCursorPosition(t *testing.T, running *runningHTTPTest, marker string) {
	t.Helper()
	session, ctx, cancel := connectHTTPTestClient(t, running)
	defer cancel()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cursor_position"})
	if err != nil || result.IsError || len(result.Content) != 1 {
		t.Fatalf("%s cursor_position result=%+v err=%v", marker, result, err)
	}
	if _, ok := result.Content[0].(*mcp.TextContent); !ok {
		t.Fatalf("%s cursor_position content=%T, want text", marker, result.Content[0])
	}
	if err := session.Close(); err != nil {
		t.Fatalf("%s close session: %v", marker, err)
	}
}

type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (t bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	request := req.Clone(req.Context())
	request.Header = req.Header.Clone()
	request.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(request)
}

func requestHTTPStatus(t *testing.T, target, token, origin, host string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, target, nil)
	if err != nil {
		t.Fatalf("M4: make HTTP request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if host != "" {
		req.Host = host
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("M4: send HTTP request: %v", err)
	}
	defer response.Body.Close()
	return response.StatusCode
}
