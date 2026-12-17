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
		"- When a sequence of actions is known and only the result needs checking, call batch with screenshot as the last action, for example a click then a screenshot, a scroll then a screenshot, or a wait then a screenshot.",
		"- Do not call wait on its own. Put it in a batch after the action it waits for, and end that batch with screenshot.",
		"- Filling a form and submitting it take two batches: first fill every field and take a screenshot to check, then submit and take a screenshot. Click a confirmation dialog in the same batch as submit only after you have already seen that dialog in this task. Do not put filling and submitting in one batch, because the check before submitting cannot be skipped.",
		"- Call screenshot on its own only when the next action depends on what the screen shows now and nothing before it can be batched. If a control's position is unknown, for example a dropdown whose options appear after it opens, take one screenshot to find it, then batch.",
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

func TestBatchDescriptionSteersToOneBatch(t *testing.T) {
	mcpServer := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer mcpServer.cleanup()

	listed, err := mcpServer.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	const want = "Execute a known sequence of computer-use actions in order: at most 20 actions and at most 30 seconds of wait in total. Put wait inside the batch instead of calling it alone. End with screenshot or zoom when the result must be seen. A batch stops at its first failed action, so read its result before the next batch. Do not put a submit or send action in the same batch as the fields it depends on."
	for _, tool := range listed.Tools {
		if tool.Name == "batch" {
			if tool.Description != want {
				t.Fatalf("batch description:\n got %q\nwant %q", tool.Description, want)
			}
			return
		}
	}
	t.Fatal("batch tool not listed")
}

func TestWaitDescriptionSteersIntoBatch(t *testing.T) {
	mcpServer := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer mcpServer.cleanup()

	listed, err := mcpServer.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	const want = "Wait for a duration in seconds. Do not call it alone: put it in a batch after the action it waits for, and end that batch with screenshot."
	for _, tool := range listed.Tools {
		if tool.Name == "wait" {
			if tool.Description != want {
				t.Fatalf("wait description:\n got %q\nwant %q", tool.Description, want)
			}
			return
		}
	}
	t.Fatal("wait tool not listed")
}
