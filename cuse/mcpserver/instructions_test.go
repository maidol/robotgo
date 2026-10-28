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

package mcpserver

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The client shows server instructions to the model even while the tools are
// deferred, so the advice that saves round trips must arrive this way.
func TestServerInstructionsSteerToFewerRoundTrips(t *testing.T) {
	mcpServer := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer mcpServer.cleanup()

	want := []string{
		"Each tool call costs a full model turn. To save turns:",
		"- left_click, right_click, middle_click, double_click, triple_click and scroll take a coordinate and move the cursor there first. Do not call mouse_move before them.",
		"- When the next actions are known and only the end result needs checking, call batch with screenshot as the last action, for example a click then a screenshot, a scroll then a screenshot, or a wait then a screenshot.",
		"- Call screenshot on its own only when the next action depends on what the screen shows now.",
	}
	got := strings.Split(mcpServer.client.InitializeResult().Instructions, "\n")
	if len(got) != len(want) {
		t.Fatalf("instructions have %d lines, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("instructions line %d:\n got %q\nwant %q", i+1, got[i], want[i])
		}
	}
}

func TestMouseMoveDescriptionPointsToCoordinates(t *testing.T) {
	mcpServer := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer mcpServer.cleanup()

	listed, err := mcpServer.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	const want = "Move the mouse cursor without clicking. Clicks and scroll take a coordinate themselves; do not call this before them."
	for _, tool := range listed.Tools {
		if tool.Name == "mouse_move" {
			if tool.Description != want {
				t.Fatalf("mouse_move description:\n got %q\nwant %q", tool.Description, want)
			}
			return
		}
	}
	t.Fatal("mouse_move tool not listed")
}
