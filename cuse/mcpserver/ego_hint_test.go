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
