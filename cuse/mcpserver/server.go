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

// NewServer creates an MCP server backed by an executor.
func NewServer(ctx context.Context, executor Executor) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "robotgo-mcp", Version: "0.1.0"}, nil)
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
