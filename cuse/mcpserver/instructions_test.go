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
	"strconv"
	"strings"
	"testing"

	"github.com/go-vgo/robotgo/cuse"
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
		"- Keys go to whichever window has focus. After the user replies, focus is usually in their chat window even if a screenshot still shows your app in front, so click the target window before the first key. Do the same before typing in another window.",
		"- Filling a form and submitting it take two batches: first fill every field and take a screenshot to check, then submit and take a screenshot. Click a confirmation dialog in the same batch as submit only after you have already seen that dialog in this task. Do not put filling and submitting in one batch, because the check before submitting cannot be skipped.",
		"- Call screenshot on its own only when the next action depends on what the screen shows now and nothing before it can be batched. If a control's position is unknown, for example a dropdown whose options appear after it opens, take one screenshot to find it, then batch.",
		"- Click only positions read from your latest desktop screenshot. If you used browser tools since then, another window may now be in front, so take a new screenshot first.",
		"- On Windows, open an app by searching for it, not by guessing its taskbar or desktop icon. In one batch: press win, wait 3, type a short part of the app name, wait 2, screenshot. If the screenshot does not show your text in the search box, press esc and repeat the batch; do not click recent or suggested items. Check that the top result is the right app, then press enter in the next batch.",
		"- To open a page in the user's browser, press ctrl+t (cmd+t on macOS), wait 1 second, and type the address in the new tab. Do not type it into the tab already in front: that replaces a page the user may still need.",
		"- To save a file under a given name in a Save As dialog, click the file name box, press ctrl+a, type the full name, wait 2 seconds and take a screenshot. Some apps replace the name with their own suggestion: save only when the box shows your name, otherwise type it again. After saving, take a screenshot and check that the title bar shows that name. A \"saved\" message does not prove the name is right; if it differs, save again under the right name.",
		"- Before you report numbers from a spreadsheet, zoom into the result cells and copy the values from that image. Do not recompute a value that is already in a cell. If you need a figure that is not in a cell, do not work it out in your head: compute it with a shell command or a formula in a spare cell. If a reported number differs from the cell, correct it before asking for confirmation.",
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
	const want = `Execute a known sequence of computer-use actions in order: at most 20 actions and at most 30 seconds of wait in total. Put wait inside the batch instead of calling it alone. End with screenshot or zoom when the result must be seen. A batch stops at its first failed action, so read its result before the next batch. Do not put a submit or send action in the same batch as the fields it depends on. For key actions, join chords with + (e.g. ctrl+s); modifiers are ctrl, shift, alt, win. Key names are case-insensitive: a-z, 0-9, f1-f24, enter, tab, esc, backspace, delete, space, up, down, left, right, home, end, pageup, pagedown. Spreadsheets: goto_cell selects a cell by its A1 address using keyboard only; paste_block pastes its text through the clipboard regardless of length. paste_block OK means the text was verified on the clipboard and the paste keys were sent; the tool cannot see the application's cells, so check the screenshot after pasting. Click the target spreadsheet cell first so the keyboard focus is on the grid. To enter a table, goto_cell the top-left cell, then paste_block all rows as one block with Tab between columns and newline between rows; to fix one cell, goto_cell it, then paste_block the value or formula. Do not rely on where the cursor was left by an earlier batch. goto_cell sends keys to the foreground window, so make sure the spreadsheet is in front. goto_cell is not guaranteed correct when the sheet has frozen panes or hidden rows/columns. With Scroll Lock on, arrow keys scroll the sheet instead of moving the selection. Addresses are limited to columns A-AZ and rows 1-200. paste_block fails without typing if the clipboard holds non-text data or another program changes it after it is written. Example: {"actions_json":"[{\"action\":\"goto_cell\",\"cell\":\"A1\"},{\"action\":\"paste_block\",\"text\":\"a\\tb\\n1\\t2\"},{\"action\":\"screenshot\"}]"}`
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

func TestKeyDescriptionListsKeyNames(t *testing.T) {
	mcpServer := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer mcpServer.cleanup()

	listed, err := mcpServer.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	const want = "Press a key or key combination. Join chords with + (e.g. ctrl+s); modifiers are ctrl, shift, alt, win. Key names are case-insensitive: a-z, 0-9, f1-f24, enter, tab, esc, backspace, delete, space, up, down, left, right, home, end, pageup, pagedown."
	for _, tool := range listed.Tools {
		if tool.Name == "key" {
			if tool.Description != want {
				t.Fatalf("key description:\n got %q\nwant %q", tool.Description, want)
			}
			return
		}
	}
	t.Fatal("key tool not listed")
}

func TestKeyNameDescriptionsMatchParseChord(t *testing.T) {
	mcpServer := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer mcpServer.cleanup()

	listed, err := mcpServer.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	descriptions := map[string]string{}
	for _, tool := range listed.Tools {
		if tool.Name == "batch" || tool.Name == "key" {
			descriptions[tool.Name] = tool.Description
		}
	}
	for _, name := range []string{"batch", "key"} {
		desc, ok := descriptions[name]
		if !ok {
			t.Fatalf("%s tool not listed", name)
		}
		verifyKeyNameDescription(t, name, desc)
	}
}

func verifyKeyNameDescription(t *testing.T, toolName, desc string) {
	t.Helper()

	example, ok := extractBetween(desc, "chords with + (e.g. ", ")")
	if !ok || example == "" {
		t.Fatalf("%s description missing example chord: %q", toolName, desc)
	}
	if _, mods, err := cuse.ParseChord(example); err != nil || len(mods) == 0 {
		t.Errorf("%s example chord %q: mods=%v err=%v", toolName, example, mods, err)
	}
	if _, _, err := cuse.ParseChord(strings.ToUpper(example)); err != nil {
		t.Errorf("%s uppercase example chord %q: %v", toolName, strings.ToUpper(example), err)
	}

	modList, ok := extractBetween(desc, "; modifiers are ", ".")
	if !ok || modList == "" {
		t.Fatalf("%s description missing modifiers list: %q", toolName, desc)
	}
	rawMods := splitCSV(modList)
	if len(rawMods) < 4 {
		t.Fatalf("%s description listed %d modifiers (%v), want at least 4", toolName, len(rawMods), rawMods)
	}
	sawWin := false
	for _, mod := range rawMods {
		if _, mods, err := cuse.ParseChord(mod + "+a"); err != nil || len(mods) != 1 {
			t.Errorf("%s modifier %q rejected in chord %q: mods=%v err=%v", toolName, mod, mod+"+a", mods, err)
		}
		if _, _, err := cuse.ParseChord(strings.ToUpper(mod) + "+A"); err != nil {
			t.Errorf("%s uppercase modifier %q rejected: %v", toolName, mod, err)
		}
		if _, _, err := cuse.ParseChord(mod); err != nil {
			t.Errorf("%s modifier %q rejected as standalone key: %v", toolName, mod, err)
		}
		if mod == "win" {
			sawWin = true
			for _, tc := range []struct {
				chord   string
				wantKey string
			}{
				{"win+d", "d"},
				{"win+r", "r"},
			} {
				gotKey, gotMods, err := cuse.ParseChord(tc.chord)
				if err != nil || gotKey != tc.wantKey || len(gotMods) != 1 || gotMods[0] != "cmd" {
					t.Errorf("%s ParseChord(%q) = (%q, %v, %v), want (%q, [cmd], nil)", toolName, tc.chord, gotKey, gotMods, err, tc.wantKey)
				}
			}
		}
	}
	if !sawWin {
		t.Errorf("%s description did not list win modifier", toolName)
	}

	keyList, ok := extractBetween(desc, "Key names are case-insensitive: ", ".")
	if !ok || keyList == "" {
		t.Fatalf("%s description missing key names list: %q", toolName, desc)
	}
	checkedKeys := 0
	for _, item := range splitCSV(keyList) {
		for _, keyName := range expandKeyToken(item) {
			checkedKeys++
			if _, mods, err := cuse.ParseChord(keyName); err != nil || len(mods) != 0 {
				t.Errorf("%s key %q rejected by ParseChord: mods=%v err=%v", toolName, keyName, mods, err)
			}
			if _, mods, err := cuse.ParseChord(strings.ToUpper(keyName)); err != nil || len(mods) != 0 {
				t.Errorf("%s uppercase key %q rejected by ParseChord: mods=%v err=%v", toolName, strings.ToUpper(keyName), mods, err)
			}
		}
	}
	if checkedKeys <= 60 {
		t.Fatalf("%s description expanded to only %d keys, want > 60", toolName, checkedKeys)
	}
}

func extractBetween(text, start, end string) (string, bool) {
	_, rest, ok := strings.Cut(text, start)
	if !ok {
		return "", false
	}
	val, _, ok := strings.Cut(rest, end)
	if !ok {
		return "", false
	}
	return val, true
}

func splitCSV(list string) []string {
	parts := strings.Split(list, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func expandKeyToken(token string) []string {
	switch token {
	case "a-z":
		keys := make([]string, 0, 26)
		for ch := 'a'; ch <= 'z'; ch++ {
			keys = append(keys, string(ch))
		}
		return keys
	case "0-9":
		keys := make([]string, 0, 10)
		for ch := '0'; ch <= '9'; ch++ {
			keys = append(keys, string(ch))
		}
		return keys
	case "f1-f24":
		keys := make([]string, 0, 24)
		for n := 1; n <= 24; n++ {
			keys = append(keys, "f"+strconv.Itoa(n))
		}
		return keys
	default:
		return []string{token}
	}
}
