// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestEgoToolsDisabledKeepsDesktopContract(t *testing.T) {
	session := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	t.Cleanup(session.cleanup)
	listed, err := session.client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(listed.Tools, func(a, b *mcp.Tool) int { return strings.Compare(a.Name, b.Name) })
	contract, err := json.Marshal(struct {
		Instructions string
		Tools        []*mcp.Tool
	}{session.client.InitializeResult().Instructions, listed.Tools})
	if err != nil {
		t.Fatal(err)
	}
	// Desktop-only MCP response with batch advertising actions_json.
	const want = "6e2e7b87d92dfed50d67f8309a02013d3f52e1b78c8c837d00a8b5d6cb3a9b64"
	if got := fmt.Sprintf("%x", sha256.Sum256(contract)); got != want {
		t.Errorf("desktop tool descriptions, schemas or instructions changed: got %s, want %s", got, want)
	}
}

func TestDedicatedNewTabTool(t *testing.T) {
	server := NewServer(t.Context(), newTestExecutor(t, &testDriver{}, &testGate{}))
	RegisterEgoSpace(t.Context(), server, &ego.DedicatedSpace{})
	client := connectEgoServer(t, server)
	r, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_new_tab", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := r.StructuredContent.(map[string]any)
	if !r.IsError || body["reason"] != "busy_or_unavailable" {
		t.Fatalf("valid new_tab did not reach controller: %+v", r)
	}
	r, err = client.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_new_tab", Arguments: map[string]any{"tab": "p7"}})
	if err == nil && (!r.IsError || r.StructuredContent != nil) {
		t.Fatalf("unexpected label was not rejected by schema: %+v", r)
	}
}

func TestDedicatedEgoBatch(t *testing.T) {
	server := NewServer(t.Context(), newTestExecutor(t, &testDriver{}, &testGate{}))
	// Zero-value DedicatedSpace cannot dispatch. Its distinct error verifies
	// that valid input reached Call and malformed input was rejected earlier.
	RegisterEgoSpace(t.Context(), server, &ego.DedicatedSpace{})
	client := connectEgoServer(t, server)
	for _, tc := range []struct{ actions, reason string }{
		{`[{"action":"fill","element":"query","text":""},{"action":"read"}]`, "busy_or_unavailable"},
		{`[{"action":"fill","element":"query","text":"x"},{"action":"read","element":"query"}]`, "arguments"},
		{`[{"action":"fill","element":"query","text":null}]`, "arguments"},
		{`[{"action":"click","action":"read"}]`, "arguments"},
	} {
		result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_batch", Arguments: map[string]any{
			"tab": "p1", "actions_json": tc.actions,
		}})
		if err != nil {
			t.Fatal(err)
		}
		body, _ := result.StructuredContent.(map[string]any)
		if !result.IsError || body["reason"] != tc.reason {
			t.Fatalf("actions=%s: result=%+v, want reason=%s", tc.actions, result, tc.reason)
		}
	}
}

func connectEgoTest(t *testing.T, run func(context.Context, egoRequest) (*mcp.CallToolResult, error)) *mcp.ClientSession {
	t.Helper()
	server := NewServer(t.Context(), newTestExecutor(t, &testDriver{}, &testGate{}))
	registerEgoTools(server, run)
	return connectEgoServer(t, server)
}

func connectEgoServer(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(t.Context(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "ego-test", Version: "1"}, nil).Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestEgoToolsEnabledExactSchemas(t *testing.T) {
	client := connectEgoTest(t, func(context.Context, egoRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{}, nil
	})
	listed, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string][]string{"ego_read": {}, "ego_click": {"control", "observation"}, "ego_fill": {"control", "observation", "text"}}
	for _, tool := range listed.Tools {
		if !strings.HasPrefix(tool.Name, "ego_") {
			continue
		}
		names, ok := fields[tool.Name]
		if !ok {
			t.Fatalf("unexpected Ego tool %q", tool.Name)
		}
		properties := map[string]any{}
		for _, name := range names {
			properties[name] = stringSchema()
		}
		want, _ := json.Marshal(objectSchema(properties, names...))
		got, err := json.Marshal(tool.InputSchema)
		if err != nil || string(got) != string(want) {
			t.Errorf("%s schema = %s, want %s (err=%v)", tool.Name, got, want, err)
		}
		delete(fields, tool.Name)
	}
	if len(fields) != 0 {
		t.Errorf("missing Ego tools: %v", fields)
	}
}

func TestEgoToolRejectsUnknownInput(t *testing.T) {
	calls := 0
	client := connectEgoTest(t, func(_ context.Context, _ egoRequest) (*mcp.CallToolResult, error) {
		calls++
		return &mcp.CallToolResult{}, nil
	})
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"ego_read", map[string]any{"url": "https://example.test"}},
		{"ego_click", map[string]any{"control": "apply", "observation": "test", "selector": "#apply"}},
		{"ego_click", map[string]any{"control": "apply"}},
		{"ego_fill", map[string]any{"control": "input", "observation": "test", "text": 42}},
		{"ego_fill", map[string]any{"control": "input", "observation": "test", "text": strings.Repeat("x", 257)}},
	} {
		result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err == nil && !result.IsError {
			t.Errorf("invalid %s request accepted", tc.name)
		}
	}
	if calls != 0 {
		t.Fatalf("invalid requests reached handler %d times", calls)
	}
	result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_fill", Arguments: map[string]any{
		"control": "input", "observation": "test", "text": "rg-42",
	}})
	if err != nil || result.IsError || calls != 1 {
		t.Fatalf("valid request: result=%v err=%v calls=%d", result, err, calls)
	}
}
