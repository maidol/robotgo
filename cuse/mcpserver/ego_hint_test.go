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
	"os"
	"strings"
	"testing"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDedicatedEgoDenialHint(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	RegisterEgoSpace(t.Context(), server, &ego.DedicatedSpace{})
	client := connectEgoServer(t, server)
	got, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_tabs"})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"hint":"Another Ego call holds the Space, or its state directory cannot be opened.","reason":"busy_or_unavailable","status":"denied"}`
	if text := got.Content[0].(*mcp.TextContent).Text; !got.IsError || text != want {
		t.Fatal(got.IsError, text)
	}
}

func TestDedicatedEgoArgumentsHint(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	RegisterEgoSpace(t.Context(), server, &ego.DedicatedSpace{})
	client := connectEgoServer(t, server)
	const want = `{"hint":"The arguments are invalid. Nothing was sent, and this is not a permission refusal: correct them and call again. ego_batch takes 1 to 12 actions, only these three: fill (element, text), click (element) and read (no other fields). element is a control name copied exactly from the first column of ego_read, never a CSS selector; a button without an ID is named button=\u003clabel\u003e.","reason":"arguments","status":"denied"}`
	for _, actions := range []string{
		`[{"action":"press","element":"q","key":"ENTER"}]`, // unknown field
		`[{"action":"press","element":"q"}]`,               // unknown action
	} {
		got, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "ego_batch", Arguments: map[string]any{
			"tab": "p1", "actions_json": actions,
		}})
		if err != nil {
			t.Fatal(err)
		}
		if text := got.Content[0].(*mcp.TextContent).Text; !got.IsError || text != want {
			t.Errorf("actions=%s: isError=%v %s", actions, got.IsError, text)
		}
	}
	for _, path := range []string{"../../README.md", "../../lang/README.zh.md"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "`"+want+"`") {
			t.Errorf("%s lacks the arguments example", path)
		}
	}
}
