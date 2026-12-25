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

// Package mcpserver adapts cuse actions to MCP tools.
package mcpserver

import (
	"context"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Executor executes one translated computer-use action.
type Executor interface {
	Execute(context.Context, []cuse.Action) []cuse.Result
}

// serverInstructions reach the model even while the tools themselves are
// deferred, so they carry the advice that saves whole model turns.
const serverInstructions = `Each tool call costs a full model turn. To save turns:
- left_click, right_click, middle_click, double_click, triple_click and scroll take a coordinate and move the cursor there first. Do not call mouse_move before them.
- When a sequence of actions is known and only the result needs checking, call batch with screenshot as the last action, for example a click then a screenshot, a scroll then a screenshot, or a wait then a screenshot.
- Do not call wait on its own. Put it in a batch after the action it waits for, and end that batch with screenshot.
- Keys go to whichever window has focus. After the user replies, focus is usually in their chat window even if a screenshot still shows your app in front, so click the target window before the first key. Do the same before typing in another window.
- Filling a form and submitting it take two batches: first fill every field and take a screenshot to check, then submit and take a screenshot. Click a confirmation dialog in the same batch as submit only after you have already seen that dialog in this task. Do not put filling and submitting in one batch, because the check before submitting cannot be skipped.
- Call screenshot on its own only when the next action depends on what the screen shows now and nothing before it can be batched. If a control's position is unknown, for example a dropdown whose options appear after it opens, take one screenshot to find it, then batch.
- Click only positions read from your latest desktop screenshot. If you used browser tools since then, another window may now be in front, so take a new screenshot first.
- On Windows, open an app by searching for it, not by guessing its taskbar or desktop icon. In one batch: press win, wait 3, type a short part of the app name, wait 2, screenshot. If the screenshot does not show your text in the search box, press esc and repeat the batch; do not click recent or suggested items. Check that the top result is the right app, then press enter in the next batch.
- To open a page in the user's browser, press ctrl+t (cmd+t on macOS), wait 1 second, and type the address in the new tab. Do not type it into the tab already in front: that replaces a page the user may still need.
- To save a file under a given name in a Save As dialog, click the file name box, press ctrl+a, type the full name, wait 2 seconds and take a screenshot. Some apps replace the name with their own suggestion: save only when the box shows your name, otherwise type it again. After saving, take a screenshot and check that the title bar shows that name. A "saved" message does not prove the name is right; if it differs, save again under the right name.
- Before you report numbers from a spreadsheet, zoom into the result cells and copy the values from that image. Do not recompute a value that is already in a cell. If you need a figure that is not in a cell, do not work it out in your head: compute it with a shell command or a formula in a spare cell. If a reported number differs from the cell, correct it before asking for confirmation.`

// NewServer creates an MCP server backed by an executor.
func NewServer(ctx context.Context, executor Executor) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "robotgo-mcp", Version: "0.1.0"}, &mcp.ServerOptions{Instructions: serverInstructions})
	for _, spec := range toolSpecs {
		if spec.batchOnly {
			continue
		}
		toolSpec := spec
		server.AddTool(&mcp.Tool{Name: toolSpec.name, Description: toolSpec.description, InputSchema: toolSpec.schema}, func(callCtx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return handleTool(callCtx, ctx, executor, toolSpec, request.Params.Arguments)
		})
	}
	server.AddTool(&mcp.Tool{
		Name:        "batch",
		Description: "Execute a known sequence of computer-use actions in order: at most 20 actions and at most 30 seconds of wait in total. Put wait inside the batch instead of calling it alone. End with screenshot or zoom when the result must be seen. A batch stops at its first failed action, so read its result before the next batch. Do not put a submit or send action in the same batch as the fields it depends on." + " For key actions, join chords " + keyChordRule + " " + keyNamesRule + spreadsheetBatchRule,
		InputSchema: batchSchema(),
	}, func(callCtx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleBatch(callCtx, ctx, executor, request.Params.Arguments)
	})
	return server
}
