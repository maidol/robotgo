// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/go-vgo/robotgo/cuse/guard"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// egoRunSentinel stands in for the script bearer; no output may contain it.
const egoRunSentinel = "SENTINEL-bearer-0123456789abcdef0123"

// egoRunFake is the server side of ego-run tests: Start records what it got,
// Status walks through states, the last one repeating.
type egoRunFake struct {
	mu       sync.Mutex
	keys     []string
	sources  []string
	timeouts []int
	states   []string
	final    map[string]any
	statuses int
	cancels  int
	onStatus func()
	startErr error
}

func (f *egoRunFake) Start(owner, key, source string, seconds int) (map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys, f.sources, f.timeouts = append(f.keys, key), append(f.sources, source), append(f.timeouts, seconds)
	if f.startErr != nil {
		return nil, f.startErr
	}
	return map[string]any{"job_id": "job-" + key, "state": "starting", "slot_held": true}, nil
}

func (f *egoRunFake) Status(owner, id string) (map[string]any, error) {
	f.mu.Lock()
	i := min(f.statuses, len(f.states)-1)
	f.statuses++
	hook := f.onStatus
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	body := map[string]any{"job_id": id, "state": f.states[i]}
	if !egoRunTerminal(body) {
		return body, nil
	}
	for k, v := range f.final {
		body[k] = v
	}
	return body, nil
}

func (f *egoRunFake) Cancel(owner, id string) (map[string]any, error) {
	f.mu.Lock()
	f.cancels++
	f.mu.Unlock()
	return map[string]any{"job_id": id, "state": "stopping"}, nil
}

func (f *egoRunFake) Artifact(owner, id string, artifact, offset int) (map[string]any, error) {
	return nil, errors.New("not used")
}

// egoRunServer serves the real script handler behind the real guard, so the
// bearer is checked exactly as on Windows.
func egoRunServer(t *testing.T, f *egoRunFake) string {
	t.Helper()
	g, err := guard.New(guard.Config{Token: strings.Repeat("d", 32), ScriptToken: egoRunSentinel, StopFile: filepath.Join(t.TempDir(), "STOP"), Audit: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	desktop := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return mcp.NewServer(&mcp.Implementation{Name: "desktop-fixture", Version: "1"}, nil)
	}, nil)
	mux := http.NewServeMux()
	mux.Handle("/mcp", egoScriptRoute(desktop, newEgoScriptHandler(f)))
	srv := httptest.NewServer(g.Wrap(mux))
	t.Cleanup(srv.Close)
	return srv.URL + "/mcp"
}

type egoRunResult struct {
	code           int
	stdout, stderr string
}

func egoRunExec(t *testing.T, ctx context.Context, url string, files map[string]string, token string, httpc *http.Client, args ...string) egoRunResult {
	t.Helper()
	var out, errOut bytes.Buffer
	env := egoRunEnv{
		Getenv: func(name string) string {
			if name == "ROBOTGO_EGO_SCRIPT_TOKEN" {
				return token
			}
			return ""
		},
		ReadFile: func(name string) ([]byte, error) {
			if s, ok := files[name]; ok {
				return []byte(s), nil
			}
			return nil, os.ErrNotExist
		},
		HTTP: httpc,
		Poll: time.Millisecond,
	}
	code := runEgoRun(ctx, append([]string{"--url", url}, args...), strings.NewReader(""), &out, &errOut, env)
	r := egoRunResult{code, out.String(), errOut.String()}
	if strings.Contains(r.stdout+r.stderr, egoRunSentinel) {
		t.Fatalf("the bearer reached the output:\n%s\n%s", r.stdout, r.stderr)
	}
	return r
}

const egoRunProbeSource = "// === M3X8 PARAMS BEGIN ===\nconst PARAMS = {\"action\":\"probe\",\"spaceId\":6};\n// === M3X8 PARAMS END ===\nconsole.error('M3X8_RESULT {}');\n"
const egoRunSendSource = "// === M3X8 PARAMS BEGIN ===\nconst PARAMS = {\"action\":\"send\",\"spaceId\":6,\"subject\":\"主题\"};\n// === M3X8 PARAMS END ===\nconsole.error('M3X8_RESULT {}');\n"

func TestEgoRunSucceeded(t *testing.T) {
	f := &egoRunFake{states: []string{"running", "succeeded"}, final: map[string]any{
		"exit_code": 0, "result_available": true, "stdout": "", "stderr": "M3X8_RESULT {\"ok\":true}\n",
		"artifacts": []map[string]any{{"artifact_id": 0, "name": "a.txt", "size": 3, "sha256": "abc"}},
	}}
	url := egoRunServer(t, f)
	r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": egoRunProbeSource}, egoRunSentinel, nil, "--request-id", "k1", "--timeout-seconds", "30", "s.mjs")
	if r.code != egoRunSucceeded {
		t.Fatalf("code=%d stderr=%s", r.code, r.stderr)
	}
	want := "state=succeeded exit_code=0 request_id=k1 job_id=job-k1\n" +
		"artifact 0 a.txt 3 bytes sha256=abc\n" +
		"--- stdout ---\n" +
		"--- stderr ---\n" +
		"M3X8_RESULT {\"ok\":true}\n"
	if r.stdout != want {
		t.Fatalf("stdout:\n%q\nwant:\n%q", r.stdout, want)
	}
	if r.stderr != "robotgo-mcp ego-run: request_id=k1\n" {
		t.Fatalf("stderr: %q", r.stderr)
	}
	if len(f.sources) != 1 || f.sources[0] != egoRunProbeSource || f.keys[0] != "k1" || f.timeouts[0] != 30 {
		t.Fatalf("start got keys=%v timeouts=%v, source equal=%v", f.keys, f.timeouts, len(f.sources) == 1 && f.sources[0] == egoRunProbeSource)
	}
}

func TestEgoRunPollsToTerminal(t *testing.T) {
	f := &egoRunFake{states: []string{"running", "running", "succeeded"}, final: map[string]any{"exit_code": 0, "result_available": true}}
	url := egoRunServer(t, f)
	r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, nil, "--request-id", "k2", "s.mjs")
	if r.code != egoRunSucceeded || f.statuses != 3 {
		t.Fatalf("code=%d statuses=%d, want 0 and 3; stdout=%q", r.code, f.statuses, r.stdout)
	}
}

func TestEgoRunExitCodes(t *testing.T) {
	for state, want := range map[string]int{"succeeded": egoRunSucceeded, "failed": egoRunFailed, "not_started": egoRunFailed, "outcome_unknown": egoRunUnknown} {
		t.Run(state, func(t *testing.T) {
			f := &egoRunFake{states: []string{state}, final: map[string]any{"exit_code": 1, "result_available": true}}
			url := egoRunServer(t, f)
			r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, nil, "--request-id", "k3", "s.mjs")
			if r.code != want {
				t.Fatalf("code=%d, want %d", r.code, want)
			}
			if first := strings.SplitN(r.stdout, "\n", 2)[0]; first != "state="+state+" exit_code=1 request_id=k3 job_id=job-k3" {
				t.Fatalf("first line %q", first)
			}
		})
	}
}

func TestEgoRunSameRequestIDIsReused(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}, final: map[string]any{"exit_code": 0, "result_available": true}}
	url := egoRunServer(t, f)
	for range 2 {
		egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, nil, "--request-id", "same", "s.mjs")
	}
	if len(f.keys) != 2 || f.keys[0] != "same" || f.keys[1] != "same" {
		t.Fatalf("keys=%v, want the given key both times", f.keys)
	}
	r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, nil, "s.mjs")
	gen := f.keys[2]
	if !strings.HasPrefix(gen, "ego-run-") || len(gen) != len("ego-run-")+12 || r.stderr != "robotgo-mcp ego-run: request_id="+gen+"\n" {
		t.Fatalf("generated key %q, stderr %q", gen, r.stderr)
	}
}

func TestEgoRunStartRefusedHints(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"busy", errors.New("native script slot unavailable"),
			"robotgo-mcp ego-run: request_id=k4\nrobotgo-mcp ego-run: start: native script slot unavailable\nrobotgo-mcp ego-run: to read this task, rerun with --request-id k4; do not use a new id\n"},
		{"retired", ego.ErrNativeRetired,
			"robotgo-mcp ego-run: request_id=k4\nrobotgo-mcp ego-run: start: " + ego.ErrNativeRetired.Error() + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &egoRunFake{states: []string{"succeeded"}, startErr: tc.err}
			url := egoRunServer(t, f)
			r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, nil, "--request-id", "k4", "s.mjs")
			if r.code != egoRunUnknown || r.stdout != "" || r.stderr != tc.want {
				t.Fatalf("code=%d stdout=%q stderr=%q, want code 3 and stderr %q", r.code, r.stdout, r.stderr, tc.want)
			}
		})
	}
}

// A named refusal means no task was recorded: the hint must not say "read this task".
func TestEgoRunRefusalHints(t *testing.T) {
	const head = "robotgo-mcp ego-run: request_id=k5\nrobotgo-mcp ego-run: start: "
	const nothingRan = "robotgo-mcp ego-run: nothing ran; fix the cause above, then rerun with --request-id k5\n"
	for _, tc := range []struct{ name, text, want string }{
		{"low space", "native script refused: workspace free space too low (free 3.0 MiB, required 8 MiB)",
			head + "native script refused: workspace free space too low (free 3.0 MiB, required 8 MiB)\n" + nothingRan},
		{"space unreadable", "native script refused: cannot read workspace free space",
			head + "native script refused: cannot read workspace free space\n" + nothingRan},
		{"stop file", "native script refused: stop file present",
			head + "native script refused: stop file present\n" + nothingRan},
		{"stop unreadable", "native script refused: stop file state unreadable",
			head + "native script refused: stop file state unreadable\n" + nothingRan},
		{"job log full", "native script refused: job log full (256 entries); stop the service, then run: robotgo-mcp.exe ego-script-journal rotate",
			head + "native script refused: job log full (256 entries); stop the service, then run: robotgo-mcp.exe ego-script-journal rotate\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &egoRunFake{states: []string{"succeeded"}, startErr: errors.New(tc.text)}
			url := egoRunServer(t, f)
			r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, nil, "--request-id", "k5", "s.mjs")
			if r.code != egoRunUnknown || r.stdout != "" || r.stderr != tc.want {
				t.Fatalf("code=%d stdout=%q stderr=%q, want code 3 and stderr %q", r.code, r.stdout, r.stderr, tc.want)
			}
		})
	}
}

func TestEgoRunRejectsOversize(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}}
	url := egoRunServer(t, f)
	big := strings.Repeat("x", egoRunMaxSource+1)
	r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": big}, egoRunSentinel, nil, "s.mjs")
	if r.code != egoRunNotSent || len(f.keys) != 0 || r.stderr != "robotgo-mcp ego-run: source is over the 65536-byte limit; nothing was sent\n" {
		t.Fatalf("code=%d starts=%d stderr=%q", r.code, len(f.keys), r.stderr)
	}
}

func TestEgoRunSendNeedsConfirmed(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}, final: map[string]any{"exit_code": 0, "result_available": true}}
	url := egoRunServer(t, f)
	files := map[string]string{"send.mjs": egoRunSendSource, "probe.mjs": egoRunProbeSource}
	r := egoRunExec(t, t.Context(), url, files, egoRunSentinel, nil, "send.mjs")
	if r.code != egoRunNotSent || len(f.keys) != 0 || r.stderr != "robotgo-mcp ego-run: this source sends mail; ask the user first, then add --confirmed; nothing was sent\n" {
		t.Fatalf("unconfirmed send: code=%d starts=%d stderr=%q", r.code, len(f.keys), r.stderr)
	}
	if r := egoRunExec(t, t.Context(), url, files, egoRunSentinel, nil, "probe.mjs"); r.code != egoRunSucceeded {
		t.Fatalf("probe without --confirmed: code=%d stderr=%q", r.code, r.stderr)
	}
	if r := egoRunExec(t, t.Context(), url, files, egoRunSentinel, nil, "--confirmed", "send.mjs"); r.code != egoRunSucceeded || len(f.keys) != 2 {
		t.Fatalf("confirmed send: code=%d starts=%d", r.code, len(f.keys))
	}
}

func TestEgoRunMissingToken(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}}
	url := egoRunServer(t, f)
	r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, "", nil, "s.mjs")
	if r.code != egoRunNotSent || len(f.keys) != 0 || r.stderr != "robotgo-mcp ego-run: ROBOTGO_EGO_SCRIPT_TOKEN is not set; nothing was sent\n" {
		t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
	}
}

func TestEgoRunWrongTokenIsNotSent(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}}
	url := egoRunServer(t, f)
	r := egoRunExec(t, t.Context(), url, map[string]string{"s.mjs": "export {};\n"}, strings.Repeat("w", 32), nil, "s.mjs")
	if r.code != egoRunNotSent || len(f.keys) != 0 || !strings.HasSuffix(r.stderr, "; check the tunnel and the script bearer; nothing was sent\n") {
		t.Fatalf("code=%d starts=%d stderr=%q", r.code, len(f.keys), r.stderr)
	}
}

// egoRunEchoTransport fails like a library that quotes the request headers in
// its error; ego-run must still not print the bearer.
type egoRunEchoTransport struct{}

func (egoRunEchoTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, errors.New("dial refused for " + r.Header.Get("Authorization"))
}

func TestEgoRunTokenNotEchoed(t *testing.T) {
	r := egoRunExec(t, t.Context(), "http://127.0.0.1:9/mcp", map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, &http.Client{Transport: egoRunEchoTransport{}}, "s.mjs")
	if r.code != egoRunNotSent || !strings.Contains(r.stderr, "Bearer <hidden>") {
		t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
	}
}

func TestEgoRunInterruptDoesNotCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f := &egoRunFake{states: []string{"running"}, onStatus: cancel}
	url := egoRunServer(t, f)
	r := egoRunExec(t, ctx, url, map[string]string{"s.mjs": "export {};\n"}, egoRunSentinel, nil, "--request-id", "k4", "s.mjs")
	want := "robotgo-mcp ego-run: request_id=k4\nrobotgo-mcp ego-run: stopped waiting; the task was not cancelled; rerun with --request-id k4 to read it (job_id=job-k4)\n"
	if r.code != egoRunUnknown || f.cancels != 0 || r.stderr != want || r.stdout != "" {
		t.Fatalf("code=%d cancels=%d stderr=%q stdout=%q", r.code, f.cancels, r.stderr, r.stdout)
	}
}

func TestEgoRunUsage(t *testing.T) {
	r := egoRunExec(t, t.Context(), "http://127.0.0.1:9/mcp", nil, egoRunSentinel, nil)
	if r.code != egoRunNotSent || r.stderr != egoRunUsage+"\n" {
		t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
	}
}
