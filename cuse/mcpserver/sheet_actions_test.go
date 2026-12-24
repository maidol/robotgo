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
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestTranslateSheetActions(t *testing.T) {
	action, err := translateAction("goto_cell", json.RawMessage(`{"cell":"h2"}`))
	if err != nil || action.Name != "goto_cell" || action.Cell != "H2" {
		t.Fatalf("goto_cell h2 = %+v err=%v", action, err)
	}
	action, err = translateAction("goto_cell", json.RawMessage(`{"cell":"$H$2"}`))
	if err != nil || action.Cell != "H2" {
		t.Fatalf("goto_cell $H$2 = %+v err=%v", action, err)
	}
	action, err = translateAction("paste_block", json.RawMessage(`{"text":"a\tb\n1\t2"}`))
	if err != nil || action.Name != "paste_block" || action.Text != "a\tb\n1\t2" {
		t.Fatalf("paste_block = %+v err=%v", action, err)
	}
}

func TestBatchSheetActionsSuccess(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	result := callTool(t, m, "batch", map[string]any{
		"actions_json": `[{"action":"goto_cell","cell":"h2"},{"action":"paste_block","text":"a\tb\n1\t2"},{"action":"screenshot"}]`,
	})
	if result.IsError {
		t.Fatalf("batch failed: %+v", result)
	}
	if len(result.Content) != 4 {
		t.Fatalf("content items = %d, want 4 (3 text + 1 image): %+v", len(result.Content), result.Content)
	}
	want := []string{
		"action 1 (goto_cell): OK",
		"action 2 (paste_block): OK",
		"action 3 (screenshot): OK",
	}
	for i, w := range want {
		if got := result.Content[i].(*mcp.TextContent).Text; got != w {
			t.Errorf("item %d = %q, want %q", i+1, got, w)
		}
	}
	if _, ok := result.Content[3].(*mcp.ImageContent); !ok {
		t.Fatalf("last content = %T, want image", result.Content[3])
	}
}

func TestBatchSheetActionValidationRejectsWholeBatch(t *testing.T) {
	for _, tc := range []struct {
		name, item, want string
	}{
		{"goto_cell missing cell", `{"action":"goto_cell"}`, `mcpserver: missing required argument "cell"`},
		{"goto_cell numeric cell", `{"action":"goto_cell","cell":5}`, `mcpserver: invalid argument "cell": must be a string`},
		{"goto_cell 0A", `{"action":"goto_cell","cell":"0A"}`, `cuse: invalid cell address "0A": want A1 form like H2 (columns A-AZ, rows 1-200)`},
		{"goto_cell BA1", `{"action":"goto_cell","cell":"BA1"}`, `cuse: invalid cell address "BA1": want A1 form like H2 (columns A-AZ, rows 1-200)`},
		{"goto_cell A201", `{"action":"goto_cell","cell":"A201"}`, `cuse: invalid cell address "A201": want A1 form like H2 (columns A-AZ, rows 1-200)`},
		{"paste_block missing text", `{"action":"paste_block"}`, `mcpserver: missing required argument "text"`},
		{"paste_block empty text", `{"action":"paste_block","text":""}`, `cuse: paste_block text is empty`},
		{"paste_block oversize", `{"action":"paste_block","text":"` + strings.Repeat("a", 65537) + `"}`, `cuse: paste_block text is too long (max 65536 bytes)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			driver := &testDriver{}
			m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
			defer m.cleanup()
			result := callTool(t, m, "batch", map[string]any{
				"actions_json": `[{"action":"left_click","coordinate":[500,180]},` + tc.item + `]`,
			})
			if !result.IsError {
				t.Fatalf("expected error, got %+v", result)
			}
			want := "batch item 2: " + tc.want
			if got := result.Content[0].(*mcp.TextContent).Text; got != want || len(result.Content) != 1 {
				t.Fatalf("result = %q (len %d), want %q", got, len(result.Content), want)
			}
			if driver.inputCalls != 0 {
				t.Fatalf("driver called %d times on rejected batch", driver.inputCalls)
			}
		})
	}
}

func TestBatchSheetActionsCountTowardLimit(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	items := make([]map[string]any, 20)
	for i := range items {
		if i%2 == 0 {
			items[i] = map[string]any{"action": "goto_cell", "cell": "A1"}
		} else {
			items[i] = map[string]any{"action": "paste_block", "text": "x"}
		}
	}
	res20 := callTool(t, m, "batch", map[string]any{"actions": items})
	if res20.IsError {
		t.Fatalf("20 mixed items rejected: %+v", res20)
	}

	items21 := append(items, map[string]any{"action": "goto_cell", "cell": "A1"})
	driverBefore := driver.inputCalls
	res21 := callTool(t, m, "batch", map[string]any{"actions": items21})
	if !res21.IsError || len(res21.Content) != 1 {
		t.Fatalf("21 mixed items result = %+v", res21)
	}
	if got := res21.Content[0].(*mcp.TextContent).Text; got != "mcpserver: batch exceeds 20 actions" {
		t.Fatalf("21 mixed items text = %q", got)
	}
	if driver.inputCalls != driverBefore {
		t.Fatalf("driver called on 21-item rejection")
	}
}

func TestBatchLegacyPlaceholderCellIsStripped(t *testing.T) {
	driver := &testDriver{}
	m := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer m.cleanup()

	result := callTool(t, m, "batch", map[string]any{"actions": []map[string]any{
		{"action": "cursor_position", "cell": ""},
	}})
	if result.IsError {
		t.Fatalf("legacy empty cell placeholder rejected: %+v", result)
	}

	rejected := callTool(t, m, "batch", map[string]any{"actions": []map[string]any{
		{"action": "left_click", "coordinate": []int{500, 180}},
		{"action": "cursor_position", "cell": "A1"},
	}})
	if !rejected.IsError {
		t.Fatalf("non-empty cell on old action accepted: %+v", rejected)
	}
	if got := rejected.Content[0].(*mcp.TextContent).Text; !strings.Contains(got, `unexpected argument "cell"`) {
		t.Fatalf("non-empty cell error = %q", got)
	}
	if driver.inputCalls != 0 {
		t.Fatalf("driver called %d times on rejected non-empty cell", driver.inputCalls)
	}
}

func TestToolsListHidesBatchOnlySheetActions(t *testing.T) {
	m := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer m.cleanup()

	listed, err := m.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 18 {
		t.Fatalf("tools/list has %d tools, want 18", len(listed.Tools))
	}
	for _, tool := range listed.Tools {
		if tool.Name == "goto_cell" || tool.Name == "paste_block" {
			t.Fatalf("batch-only tool %q listed in tools/list", tool.Name)
		}
	}
}

func TestBatchSchemaActionsJSONDescription(t *testing.T) {
	m := newTestMCP(t, newTestExecutor(t, &testDriver{}, &testGate{}))
	defer m.cleanup()

	listed, err := m.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	var batch *mcp.Tool
	for _, tool := range listed.Tools {
		if tool.Name == "batch" {
			batch = tool
		}
	}
	if batch == nil {
		t.Fatal("batch tool not listed")
	}
	schema := batch.InputSchema.(map[string]any)
	properties := schema["properties"].(map[string]any)
	param := properties["actions_json"].(map[string]any)
	const wantParam = `A JSON array of 1–20 action objects; the string starts with [ and ends with ]. For each item use "action" for the tool name (or goto_cell / paste_block) and include only its arguments. Clicks take "coordinate":[x,y], not x and y. key takes "text", not key; Enter is {"action":"key","text":"enter"}. wait takes seconds, not milliseconds. Scroll is {"action":"scroll","coordinate":[500,300],"scroll_direction":"down","scroll_amount":5}. Drag is {"action":"left_click_drag","start_coordinate":[100,200],"coordinate":[300,200]}, where coordinate is the end point. Example: [{"action":"left_click","coordinate":[500,300]},{"action":"key","text":"ctrl+a"},{"action":"type","text":"abc"},{"action":"key","text":"enter"},{"action":"wait","duration":1.5},{"action":"screenshot"}]. Screenshot or zoom must be last.`
	if got := param["description"]; got != wantParam {
		t.Fatalf("actions_json description = %q, want %q", fmt.Sprint(got), wantParam)
	}
	const wantDesc = `Execute a known sequence of computer-use actions in order: at most 20 actions and at most 30 seconds of wait in total. Put wait inside the batch instead of calling it alone. End with screenshot or zoom when the result must be seen. A batch stops at its first failed action, so read its result before the next batch. Do not put a submit or send action in the same batch as the fields it depends on. For key actions, join chords with + (e.g. ctrl+s); modifiers are ctrl, shift, alt, win. Key names are case-insensitive: a-z, 0-9, f1-f24, enter, tab, esc, backspace, delete, space, up, down, left, right, home, end, pageup, pagedown. Spreadsheets: goto_cell selects a cell by its A1 address using keyboard only; paste_block pastes its text through the clipboard regardless of length. paste_block OK means the text was verified on the clipboard and the paste keys were sent; the tool cannot see the application's cells, so check the screenshot after pasting. Click the target spreadsheet cell first so the keyboard focus is on the grid. To enter a table, goto_cell the top-left cell, then paste_block all rows as one block with Tab between columns and newline between rows; to fix one cell, goto_cell it, then paste_block the value or formula. Do not rely on where the cursor was left by an earlier batch. goto_cell sends keys to the foreground window, so make sure the spreadsheet is in front. goto_cell is not guaranteed correct when the sheet has frozen panes or hidden rows/columns. With Scroll Lock on, arrow keys scroll the sheet instead of moving the selection. Addresses are limited to columns A-AZ and rows 1-200. paste_block fails without typing if the clipboard holds non-text data or another program changes it after it is written. Example: {"actions_json":"[{\"action\":\"goto_cell\",\"cell\":\"A1\"},{\"action\":\"paste_block\",\"text\":\"a\\tb\\n1\\t2\"},{\"action\":\"screenshot\"}]"}`
	if batch.Description != wantDesc {
		t.Fatalf("batch description:\n got %q\nwant %q", batch.Description, wantDesc)
	}
}

func TestPasteBlockDescriptionWholeString(t *testing.T) {
	spec, ok := toolSpecByName("paste_block")
	if !ok {
		t.Fatal("paste_block tool spec not found")
	}
	const want = `Paste text through the clipboard regardless of length (batch only). OK means the text was verified on the clipboard and the paste keys were sent; the tool cannot see the application's cells, so OK does not mean the paste took effect. Click the target spreadsheet cell first so the keyboard focus is on the grid, and check the screenshot after pasting.`
	if spec.description != want {
		t.Fatalf("paste_block description:\n got %q\nwant %q", spec.description, want)
	}
}
