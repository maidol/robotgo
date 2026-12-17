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
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-vgo/robotgo/cuse/guard"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestEgoScriptJournalInitRequiresScriptMode(t *testing.T) {
	_, err := parseConfig([]string{"--init-ego-script-journal"}, Dependencies{Getenv: func(string) string { return "" }})
	if err == nil || err.Error() != "robotgo-mcp: --init-ego-script-journal requires --ego-script" {
		t.Fatalf("init without script mode: %v", err)
	}
}

func TestEgoScriptTokenStartupDiagnostics(t *testing.T) {
	desktop := strings.Repeat("d", 32)
	for _, tc := range []struct{ name, script, want string }{
		{"unset", "", "ROBOTGO_EGO_SCRIPT_TOKEN is not set"},
		{"short", strings.Repeat("s", 31), "ROBOTGO_EGO_SCRIPT_TOKEN must be at least 32 bytes"},
		{"same", desktop, "ROBOTGO_EGO_SCRIPT_TOKEN must not match ROBOTGO_MCP_TOKEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps := Dependencies{Getenv: func(name string) string {
				switch name {
				case "ROBOTGO_MCP_TOKEN":
					return desktop
				case "ROBOTGO_EGO_SCRIPT_TOKEN":
					return tc.script
				}
				return ""
			}}
			_, err := parseConfig([]string{"--transport", "http", "--ego", "--ego-script"}, deps)
			if err == nil || err.Error() != "robotgo-mcp: "+tc.want {
				t.Fatal("startup did not report the specific token error without disclosing the credential")
			}
		})
	}
}

type scriptTestTransport struct{ token string }

func (rt scriptTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+rt.token)
	return http.DefaultTransport.RoundTrip(req)
}

type scriptHTTPFixture struct{}

func (scriptHTTPFixture) Start(owner, key, source string, seconds int) (map[string]any, error) {
	if owner != "local-script-operator" || key != "fixture" || source != "export {};" || seconds != 7 {
		return nil, errors.New("incorrect script start arguments")
	}
	return map[string]any{"job_id": "fixture-id", "state": "starting"}, nil
}
func (scriptHTTPFixture) Status(owner, id string) (map[string]any, error) {
	if owner != "local-script-operator" || id != "fixture-id" {
		return nil, errors.New("not found")
	}
	return map[string]any{"state": "succeeded"}, nil
}
func (scriptHTTPFixture) Cancel(owner, id string) (map[string]any, error) {
	return scriptHTTPFixture{}.Status(owner, id)
}
func (scriptHTTPFixture) Artifact(owner, id string, artifact, offset int) (map[string]any, error) {
	if owner != "local-script-operator" || id != "fixture-id" || artifact != 0 || offset != 0 {
		return nil, errors.New("not found")
	}
	return map[string]any{"data_base64": "Zml4dHVyZQ==", "eof": true}, nil
}

func TestEgoScriptHTTPMCPCalls(t *testing.T) {
	desktopToken, scriptToken := strings.Repeat("d", 32), strings.Repeat("s", 32)
	g, err := guard.New(guard.Config{Token: desktopToken, ScriptToken: scriptToken, StopFile: filepath.Join(t.TempDir(), "STOP"), Audit: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	desktop := mcp.NewServer(&mcp.Implementation{Name: "desktop-fixture", Version: "1"}, nil)
	desktopHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return desktop }, nil)
	mux := http.NewServeMux()
	mux.Handle("/mcp", egoScriptRoute(desktopHandler, newEgoScriptHandler(scriptHTTPFixture{})))
	srv := httptest.NewServer(g.Wrap(mux))
	defer srv.Close()
	connect := func(token string) *mcp.ClientSession {
		t.Helper()
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		s, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: scriptTestTransport{token}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	script := connect(scriptToken)
	defer script.Close()
	plain := connect(desktopToken)
	defer plain.Close()
	for s, want := range map[*mcp.ClientSession]int{script: 4, plain: 0} {
		tools, err := s.ListTools(t.Context(), new(mcp.ListToolsParams))
		if err != nil || len(tools.Tools) != want {
			t.Fatalf("tool list=%v error=%v, want %d tools", tools, err, want)
		}
	}
	if r, err := plain.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_script_status", Arguments: map[string]any{"job_id": "fixture-id"}}); err == nil && (r == nil || !r.IsError) {
		t.Fatal("desktop credential called script tool")
	}
	for _, tc := range []struct {
		name     string
		args     map[string]any
		expected string
	}{
		{"start", map[string]any{"request_id": "fixture", "source": "export {};", "timeout_seconds": 7}, `"job_id":"fixture-id"`},
		{"status", map[string]any{"job_id": "fixture-id"}, `"state":"succeeded"`},
		{"cancel", map[string]any{"job_id": "fixture-id"}, `"state":"succeeded"`},
		{"artifact", map[string]any{"job_id": "fixture-id", "artifact_id": 0, "offset": 0}, `"data_base64":"Zml4dHVyZQ=="`},
	} {
		r, err := script.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_script_" + tc.name, Arguments: tc.args})
		if err != nil || r.IsError || len(r.Content) != 1 {
			t.Fatalf("%s: %v %v", tc.name, r, err)
		}
		text, ok := r.Content[0].(*mcp.TextContent)
		if !ok || !strings.Contains(text.Text, tc.expected) {
			t.Fatalf("%s: result=%v", tc.name, r.Content[0])
		}
	}
}

func TestEgoScriptHTTPSeparatesCredentialsAndSessions(t *testing.T) {
	desktop, script := strings.Repeat("d", 32), strings.Repeat("s", 32)
	stop := filepath.Join(t.TempDir(), "STOP")
	g, err := guard.New(guard.Config{Token: desktop, ScriptToken: script, StopFile: stop, Audit: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	// Distinct handlers model separate MCP session namespaces. Try sending the
	// same session ID with both credentials: routing must depend on the bearer.
	handler := func(role string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Mcp-Session-Id") != "same-session" {
				t.Error("session header lost")
			}
			_, _ = io.WriteString(w, role)
		})
	}
	srv := httptest.NewServer(g.Wrap(egoScriptRoute(handler("desktop"), handler("script"))))
	defer srv.Close()
	check := func(token string, code int, body string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/mcp", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Mcp-Session-Id", "same-session")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != code || string(b) != body {
			t.Fatalf("status=%d body=%q error=%v", res.StatusCode, b, err)
		}
	}
	check(desktop, 200, "desktop")
	check(script, 200, "script")
	check(strings.Repeat("x", 32), 401, "Unauthorized\n")
	if err := os.WriteFile(stop, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(desktop, 503, "Service Unavailable\n")
	check(script, 503, "Service Unavailable\n")
}

func TestEgoScriptStartDescriptionSteersToOneTask(t *testing.T) {
	srv := httptest.NewServer(newEgoScriptHandler(scriptHTTPFixture{}))
	defer srv.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tools, err := s.ListTools(t.Context(), new(mcp.ListToolsParams))
	if err != nil {
		t.Fatal(err)
	}
	const want = "Start one trusted native Ego ESM task, or recover it by request_id. Use one task for a known multi-step sequence that finishes quickly, such as filling several fields and then checking them, instead of many separate ego_* calls. If the next steps depend on what the page shows, run a probe task first. When checking the state of a signed-in page, print only booleans, counts, lengths or element ids, never page text or addresses. Obtain confirmation before sending or submitting data. Do not put a send or submit step in the same task as the steps that fill its fields; start it as its own task after confirmation. Signal failure with throw. process.exit before the script has finished loading records failed; after it has returned, a non-zero exit records outcome_unknown and holds the slot until offline recovery, and a zero exit records succeeded."
	for _, tool := range tools.Tools {
		if tool.Name == "ego_script_start" {
			if tool.Description != want {
				t.Fatalf("description = %q", tool.Description)
			}
			return
		}
	}
	t.Fatal("ego_script_start not listed")
}
