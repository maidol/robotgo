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
	const want = "31f112820570c55dad864c107f080d2a92fa2399adc6e2cf55abda899d5cd716"
	if got := fmt.Sprintf("%x", sha256.Sum256(contract)); got != want {
		t.Errorf("desktop tool descriptions, schemas or instructions changed: got %s, want %s", got, want)
	}
}

func TestEgoBatchFamilyDescriptionsSteerToBatch(t *testing.T) {
	server := NewServer(t.Context(), newTestExecutor(t, &testDriver{}, &testGate{}))
	RegisterEgoSpace(t.Context(), server, &ego.DedicatedSpace{})
	client := connectEgoServer(t, server)
	listed, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	const single = " To run several fill, click or read actions in one call, use ego_batch."
	want := map[string]string{
		"ego_batch":      "Run 1–12 fill, click or read actions in order on one document in the specified managed tab. actions_json is a JSON array of objects with action, element (fill/click), and text (fill). element is the first column of ego_read, copied exactly, never a CSS selector, for example [{\"action\":\"fill\",\"element\":\"startDate\",\"text\":\"2026-01-05\"},{\"action\":\"click\",\"element\":\"button=Search\"}]. Stops on the first failure; no replay. Obtain confirmation before any action that sends or submits data. Use one batch for a known sequence of fill, click and read actions instead of calling ego_fill, ego_click and ego_read one by one. Element ids must be current; if the page may have changed since you got them, get them again first. End with read to check the results, except on a signed-in page, where read must not be used. Put a click that navigates to another page or reloads this one, such as a search button, last, because that ends the batch; then call ego_read for the results. Do not put a click that sends or submits data in the same batch as the fills it depends on; confirm, then send it in its own batch. Use ego_navigate, not a batch, to change pages.",
		"ego_screenshot": "Return a viewport screenshot of one Ego tab. Its positions are inside the page: never use them for desktop clicks.",
		"ego_read":       "Read bounded visible text and discover controls in one Ego tab. Each control is [id, tag, label, type]; type is set for inputs and buttons. A button without an ID is listed as button=<label>; pass that as element to click it. unread_frames appears when the page embeds visible frames; their content was not read. frame_urls lists the addresses of those on the same site; open one with ego_navigate to read it. Links are only counted: to get addresses, set find to part of a link's text, for example find=\"Annual report\", and only the matching links are returned as [text, address], without the page text and controls; open one with ego_navigate, then read the new page with find empty. Leave find empty unless you need a link address." + single,
		"ego_click":      "Click a visible button of type=button by its live DOM ID, or by button=<label> as ego_read lists it when it has no ID. Obtain confirmation before any action that sends or submits data." + single,
		"ego_fill":       "Fill a visible textarea or text/search input by its live DOM ID without submitting it. Other input types, such as email, are refused. Text with line breaks needs a textarea." + single,
	}
	seen := map[string]bool{}
	for _, tool := range listed.Tools {
		w, ok := want[tool.Name]
		if !ok {
			continue
		}
		seen[tool.Name] = true
		if tool.Description != w {
			t.Errorf("%s description = %q, want %q", tool.Name, tool.Description, w)
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("%s not listed", name)
		}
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

func TestDedicatedEgoReadFind(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	// A zero-value DedicatedSpace refuses valid input with its own reason.
	RegisterEgoSpace(t.Context(), server, &ego.DedicatedSpace{})
	client := connectEgoServer(t, server)
	for _, tc := range []struct {
		tool, reason string
		args         map[string]any
	}{
		{"ego_read", "busy_or_unavailable", map[string]any{"tab": "p1"}},
		{"ego_read", "busy_or_unavailable", map[string]any{"tab": "p1", "find": "rates"}},
		{"ego_read", "arguments", map[string]any{"tab": "p1", "find": " "}},
		{"ego_screenshot", "", map[string]any{"tab": "p1", "find": "rates"}},
	} {
		result, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Fatal(err)
		}
		body, _ := result.StructuredContent.(map[string]any)
		if reason, _ := body["reason"].(string); !result.IsError || reason != tc.reason {
			t.Errorf("%s %v: result=%+v, want reason=%q", tc.tool, tc.args, result, tc.reason)
		}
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
