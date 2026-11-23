// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0
// This file may not be copied, modified, or distributed
// except according to those terms.

package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RegisterEgo adds the opt-in tools before serving on the guarded HTTP transport.
func RegisterEgo(root context.Context, server *mcp.Server, controller *ego.Controller) {
	registerEgoTools(server, func(ctx context.Context, req egoRequest) (*mcp.CallToolResult, error) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(root, cancel)
		defer stop()
		if root.Err() != nil {
			cancel()
		}
		var result ego.Result
		if req.Operation == "ego_read" {
			result = controller.Read(ctx)
		} else {
			result = controller.Write(ctx, ego.Request{Operation: strings.TrimPrefix(req.Operation, "ego_"),
				Control: req.Control, Observation: req.Observation, Text: req.Text})
		}
		body := map[string]any{"status": result.Status}
		if result.Reason != "" {
			body["reason"] = result.Reason
		}
		if result.Observation != "" {
			body["observation"] = result.Observation
			body["values"] = result.Values
		}
		text, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		return &mcp.CallToolResult{IsError: result.Status != "ok", StructuredContent: body,
			Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil
	})
}

type egoRequest struct {
	Operation   string
	Control     string `json:"control"`
	Observation string `json:"observation"`
	Text        string `json:"text"`
}

// registerEgoTools is separate from NewServer so the desktop-only contract is unchanged.
func registerEgoTools(server *mcp.Server, run func(context.Context, egoRequest) (*mcp.CallToolResult, error)) {
	if run == nil {
		return
	}
	for _, spec := range []struct {
		name, description string
		fields            []string
	}{
		{"ego_read", "Read approved fields from the locally authorized Ego page.", nil},
		{"ego_click", "Click an approved control on the locally authorized Ego page.", []string{"control", "observation"}},
		{"ego_fill", "Fill an approved field without submitting the Ego page.", []string{"control", "observation", "text"}},
	} {
		properties := make(map[string]any, len(spec.fields))
		for _, field := range spec.fields {
			properties[field] = stringSchema()
		}
		schema := objectSchema(properties, spec.fields...)
		server.AddTool(&mcp.Tool{Name: spec.name, Description: spec.description, InputSchema: schema}, func(ctx context.Context, call *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var req egoRequest
			var args map[string]json.RawMessage
			raw := call.Params.Arguments
			if len(raw) == 0 && spec.name == "ego_read" {
				raw = json.RawMessage(`{}`)
			}
			if len(raw) > 4096 || json.Unmarshal(raw, &args) != nil || args == nil || validateArguments(schema, args) != nil || json.Unmarshal(raw, &req) != nil || len(req.Text) > 256 {
				return toolError(errors.New("invalid Ego tool arguments")), nil
			}
			req.Operation = spec.name
			return run(ctx, req)
		})
	}
}
