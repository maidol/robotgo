// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-vgo/robotgo/cuse/guard"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type egoScriptTasks interface {
	Start(owner, key, source string, seconds int) (map[string]any, error)
	Status(owner, id string) (map[string]any, error)
	Cancel(owner, id string) (map[string]any, error)
	Artifact(owner, id string, artifact, offset int) (map[string]any, error)
}

func newEgoScriptHandler(tasks egoScriptTasks) http.Handler {
	const owner = "local-script-operator" // One trusted principal, stable across token rotation.
	type startArgs struct {
		RequestID string `json:"request_id"`
		Source    string `json:"source"`
		Timeout   int    `json:"timeout_seconds,omitempty"`
	}
	type jobArgs struct {
		ID string `json:"job_id"`
	}
	type artifactArgs struct {
		ID       string `json:"job_id"`
		Artifact int    `json:"artifact_id"`
		Offset   int    `json:"offset"`
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "robotgo-ego-script", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "ego_script_start", Description: "Start one trusted native Ego ESM task, or recover it by request_id. Use one task for a known multi-step sequence that finishes quickly, such as filling several fields and then checking them, instead of many separate ego_* calls. If the next steps depend on what the page shows, run a probe task first. When checking the state of a signed-in page, print only booleans, counts, lengths or element ids, never page text or addresses. Obtain confirmation before sending or submitting data. Do not put a send or submit step in the same task as the steps that fill its fields; start it as its own task after confirmation. Signal failure with throw. process.exit before the script has finished loading records failed; after it has returned, a non-zero exit records outcome_unknown and holds the slot until offline recovery, and a zero exit records succeeded."},
		func(_ context.Context, _ *mcp.CallToolRequest, a startArgs) (*mcp.CallToolResult, any, error) {
			return scriptToolResult(tasks.Start(owner, a.RequestID, a.Source, a.Timeout))
		})
	mcp.AddTool(server, &mcp.Tool{Name: "ego_script_status", Description: "Read task state and available results. Output and artifacts are held in memory for a limited time (default 30 minutes, set by --ego-script-result-ttl) and are lost on restart, so read them soon after the task finishes."},
		func(_ context.Context, _ *mcp.CallToolRequest, a jobArgs) (*mcp.CallToolResult, any, error) {
			return scriptToolResult(tasks.Status(owner, a.ID))
		})
	mcp.AddTool(server, &mcp.Tool{Name: "ego_script_cancel", Description: "Request an end to waiting for the task. Does not confirm the script stopped."},
		func(_ context.Context, _ *mcp.CallToolRequest, a jobArgs) (*mcp.CallToolResult, any, error) {
			return scriptToolResult(tasks.Cancel(owner, a.ID))
		})
	mcp.AddTool(server, &mcp.Tool{Name: "ego_script_artifact", Description: "Read a byte chunk from a completed task's artifact snapshot."},
		func(_ context.Context, _ *mcp.CallToolRequest, a artifactArgs) (*mcp.CallToolResult, any, error) {
			return scriptToolResult(tasks.Artifact(owner, a.ID, a.Artifact, a.Offset))
		})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
}

func scriptToolResult(body map[string]any, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return nil, nil, err
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{StructuredContent: body, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, nil
}

// Keep MCP session namespaces separate, even when the same URL is used.
func egoScriptRoute(desktop, script http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if guard.ScriptRequest(r.Context()) {
			if script == nil {
				http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
			script.ServeHTTP(w, r)
			return
		}
		desktop.ServeHTTP(w, r)
	})
}
