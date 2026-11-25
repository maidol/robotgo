// Package guard is the trust boundary for serving robotgo over the network.
//
// Whoever can reach the server can drive the whole desktop of the user it runs
// as, so everything that decides "may this request run" lives here and nowhere
// else: loopback-only binding, Host and Origin checks, a bearer token, a stop
// file, and an audit log that must succeed before an action runs.
//
// The only way to serve is Guard.Serve; callers cannot hand it a handler that
// skips Wrap, and it refuses a listener that is not on a loopback address.
package guard

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// MinTokenLen is the shortest accepted token, in bytes.
const MinTokenLen = 32

// Config is everything a Guard needs. None of it has a default: a missing
// piece is an error, not a quieter setting.
type Config struct {
	Token       string    // bearer token; read it from the environment, never from a file in the repo
	ScriptToken string    // optional distinct bearer for the native script handler
	StopFile    string    // while this path exists, every request is refused
	Audit       io.Writer // one JSON object per line
}

type scriptRoleKey struct{}

// ScriptRequest reports whether Wrap authenticated the script credential.
func ScriptRequest(ctx context.Context) bool {
	return ctx.Value(scriptRoleKey{}) == true
}

// Guard checks requests and writes the audit log.
type Guard struct {
	token, scriptToken []byte
	stop               string
	mu                 sync.Mutex // serializes audit writes
	audit              io.Writer
}

// New validates cfg.
func New(cfg Config) (*Guard, error) {
	if len(cfg.Token) < MinTokenLen {
		return nil, fmt.Errorf("guard: token must be at least %d bytes", MinTokenLen)
	}
	if cfg.StopFile == "" {
		return nil, errors.New("guard: StopFile is required")
	}
	if cfg.Audit == nil {
		return nil, errors.New("guard: Audit is required")
	}
	if cfg.ScriptToken != "" && (len(cfg.ScriptToken) < MinTokenLen || subtle.ConstantTimeCompare([]byte(cfg.ScriptToken), []byte(cfg.Token)) == 1) {
		return nil, errors.New("guard: script bearer must be distinct and at least 32 bytes")
	}
	return &Guard{token: []byte(cfg.Token), scriptToken: []byte(cfg.ScriptToken), stop: cfg.StopFile, audit: cfg.Audit}, nil
}

// Stopped reports whether the stop file exists. Call it before every action
// that runs inside a long-lived stream, where Wrap only sees the first request.
func (g *Guard) Stopped() bool {
	_, err := os.Stat(g.stop)
	return err == nil
}

type entry struct {
	Time     string         `json:"ts"`
	Kind     string         `json:"kind"`
	Remote   string         `json:"remote,omitempty"`
	Method   string         `json:"method,omitempty"`
	Path     string         `json:"path,omitempty"`
	Decision string         `json:"decision,omitempty"`
	Reason   string         `json:"reason,omitempty"`
	Fields   map[string]any `json:"fields,omitempty"`
}

func (g *Guard) write(e entry) error {
	e.Time = time.Now().UTC().Format(time.RFC3339Nano)
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	_, err = g.audit.Write(append(b, '\n'))
	return err
}

// Record writes one audit line for an action. The caller must not run the
// action when it returns an error. Never put the token or screenshots in fields.
func (g *Guard) Record(kind string, fields map[string]any) error {
	return g.write(entry{Kind: kind, Fields: fields})
}

func loopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func hostOf(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return strings.Trim(hostport, "[]")
}

// Wrap returns next behind every gate, in this order: Host, Origin, token,
// stop file, audit. Each denial is audited; a failing audit write on an
// allowed request turns it into a denial.
func (g *Guard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deny := func(code int, reason string) {
			_ = g.write(entry{Kind: "request", Remote: r.RemoteAddr, Method: r.Method, Path: r.URL.Path,
				Decision: "deny", Reason: reason})
			http.Error(w, http.StatusText(code), code)
		}
		switch {
		case !loopbackHost(hostOf(r.Host)):
			deny(http.StatusForbidden, "host")
			return
		case r.Header.Get("Origin") != "":
			deny(http.StatusForbidden, "origin")
			return
		}
		const prefix = "Bearer "
		auth := r.Header.Get("Authorization")
		bearer, ok := strings.CutPrefix(auth, prefix)
		desktop := subtle.ConstantTimeCompare([]byte(bearer), g.token) == 1
		script := len(g.scriptToken) != 0 && subtle.ConstantTimeCompare([]byte(bearer), g.scriptToken) == 1
		if !ok || (!desktop && !script) {
			deny(http.StatusUnauthorized, "auth")
			return
		}
		if g.Stopped() {
			deny(http.StatusServiceUnavailable, "stopped")
			return
		}
		if err := g.write(entry{Kind: "request", Remote: r.RemoteAddr, Method: r.Method, Path: r.URL.Path,
			Decision: "allow"}); err != nil {
			http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
			return
		}
		if script {
			r = r.WithContext(context.WithValue(r.Context(), scriptRoleKey{}, true))
		}
		next.ServeHTTP(w, r)
	})
}

// ListenLoopback listens on addr only if it names a loopback IP or localhost.
// An empty host (":7777") means every interface and is refused.
func ListenLoopback(addr string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("guard: %w", err)
	}
	if host == "localhost" {
		host = "127.0.0.1"
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("guard: %q is not a loopback address", addr)
	}
	return net.Listen("tcp", net.JoinHostPort(host, port))
}

// Serve serves next, wrapped, on ln until ctx is done. It refuses a listener
// that is not on a loopback address, so a caller cannot widen the exposure.
func (g *Guard) Serve(ctx context.Context, ln net.Listener, next http.Handler) error {
	if a, ok := ln.Addr().(*net.TCPAddr); !ok || !a.IP.IsLoopback() {
		return fmt.Errorf("guard: refusing to serve on %v: not a loopback address", ln.Addr())
	}
	srv := &http.Server{Handler: g.Wrap(next), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if srv.Shutdown(sctx) != nil {
			srv.Close()
		}
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
