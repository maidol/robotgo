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
- When the next actions are known and only the end result needs checking, call batch with screenshot as the last action, for example a click then a screenshot, a scroll then a screenshot, or a wait then a screenshot.
- Call screenshot on its own only when the next action depends on what the screen shows now.`

// NewServer creates an MCP server backed by an executor.
func NewServer(ctx context.Context, executor Executor) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "robotgo-mcp", Version: "0.1.0"}, &mcp.ServerOptions{Instructions: serverInstructions})
	for _, spec := range toolSpecs {
		toolSpec := spec
		server.AddTool(&mcp.Tool{Name: toolSpec.name, Description: toolSpec.description, InputSchema: toolSpec.schema}, func(callCtx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return handleTool(callCtx, ctx, executor, toolSpec, request.Params.Arguments)
		})
	}
	server.AddTool(&mcp.Tool{
		Name:        "batch",
		Description: "Execute a sequence of computer-use actions in order. Use when a sequence is determined and intermediate screenshots are not required.",
		InputSchema: batchSchema(),
	}, func(callCtx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return handleBatch(callCtx, ctx, executor, request.Params.Arguments)
	})
	return server
}
