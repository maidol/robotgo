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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RegisterEgoSpace registers browser tools only on the opted-in HTTP server.
func RegisterEgoSpace(root context.Context, server *mcp.Server, space *ego.DedicatedSpace) {
	for _, spec := range []struct {
		op, description string
		fields          []string
	}{
		{"tabs", "List tabs in the active Ego Space, or create an isolated temporary Space if the saved Space is confirmed missing.", nil},
		{"new_tab", "Create a blank managed tab in the current Ego Space. Returns its actual tab label; use ego_navigate separately. Do not replay an unconfirmed creation.", nil},
		{"open", "Open an HTTP(S) page in the dedicated Space's default new tab (tab=p1). Use ego_navigate if p1 already contains a web page.", []string{"tab", "url"}},
		{"navigate", "Navigate the specified managed tab in the dedicated Ego Space to an HTTP(S) page.", []string{"tab", "url"}},
		{"read", "Read bounded visible text and discover controls in one Ego tab. Each control is [id, tag, label, type]; type is set for inputs and buttons. A button without an ID is listed as button=<label>; pass that as element to click it. unread_frames appears when the page embeds visible frames; their content was not read. frame_urls lists the addresses of those on the same site; open one with ego_navigate to read it. Links are only counted: to get addresses, set find to part of a link's text, for example find=\"Annual report\", and only the matching links are returned as [text, address], without the page text and controls; open one with ego_navigate, then read the new page with find empty. Leave find empty unless you need a link address. To run several fill, click or read actions in one call, use ego_batch.", []string{"tab"}},
		{"screenshot", "Return a viewport screenshot of one Ego tab. Its positions are inside the page: never use them for desktop clicks.", []string{"tab"}},
		{"scroll", "Scroll one Ego tab up or down.", []string{"tab", "direction"}},
		{"click", "Click a visible button of type=button by its live DOM ID, or by button=<label> as ego_read lists it when it has no ID. Obtain confirmation before any action that sends or submits data. To run several fill, click or read actions in one call, use ego_batch.", []string{"tab", "element"}},
		{"fill", "Fill a visible textarea or text/search input by its live DOM ID without submitting it. Other input types, such as email, are refused. Text with line breaks needs a textarea. To run several fill, click or read actions in one call, use ego_batch.", []string{"tab", "element", "text"}},
		{"batch", "Run 1–12 fill, click or read actions in order on one document in the specified managed tab. actions_json is a JSON array of objects with action, element (fill/click), and text (fill). element is the first column of ego_read, copied exactly, never a CSS selector, for example [{\"action\":\"fill\",\"element\":\"startDate\",\"text\":\"2026-01-05\"},{\"action\":\"click\",\"element\":\"button=Search\"}]. Stops on the first failure; no replay. Obtain confirmation before any action that sends or submits data. Use one batch for a known sequence of fill, click and read actions instead of calling ego_fill, ego_click and ego_read one by one. Element ids must be current; if the page may have changed since you got them, get them again first. End with read to check the results, except on a signed-in page, where read must not be used. Put a click that navigates to another page or reloads this one, such as a search button, last, because that ends the batch; then call ego_read for the results. Do not put a click that sends or submits data in the same batch as the fills it depends on; confirm, then send it in its own batch. Use ego_navigate, not a batch, to change pages.", []string{"tab", "actions_json"}},
	} {
		props := make(map[string]any, len(spec.fields))
		for _, field := range spec.fields {
			props[field] = stringSchema()
		}
		if spec.op == "read" {
			props["find"] = stringSchema() // optional
		}
		schema := objectSchema(props, spec.fields...)
		server.AddTool(&mcp.Tool{Name: "ego_" + spec.op, Description: spec.description, InputSchema: schema}, func(ctx context.Context, call *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var raw map[string]json.RawMessage
			b := call.Params.Arguments
			if len(b) == 0 && len(spec.fields) == 0 {
				b = []byte(`{}`)
			}
			var req ego.SpaceRequest
			if len(b) > 8192 || json.Unmarshal(b, &raw) != nil || raw == nil || validateArguments(schema, raw) != nil || json.Unmarshal(b, &req) != nil {
				return toolError(errors.New("invalid Ego Space tool arguments")), nil
			}
			req.Op = spec.op
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			stop := context.AfterFunc(root, cancel)
			defer stop()
			if root.Err() != nil {
				cancel()
			}
			r := space.Call(ctx, req)
			body := spaceBody(spec.op, r)
			text, err := json.Marshal(body)
			if err != nil {
				return nil, err
			}
			content := []mcp.Content{&mcp.TextContent{Text: string(text)}}
			if len(r.Image) != 0 {
				content = append(content, &mcp.ImageContent{Data: r.Image, MIMEType: "image/jpeg"})
			}
			return &mcp.CallToolResult{IsError: r.Status != "ok", StructuredContent: body, Content: content}, nil
		})
	}
}

// spaceBody builds the JSON object returned for one Ego Space call.
func spaceBody(op string, r ego.SpaceResult) map[string]any {
	var data strings.Builder
	for i := 0; i < 32; i++ {
		part, ok := r.Values[fmt.Sprintf("part_%02d", i)]
		if !ok {
			break
		}
		data.WriteString(part)
	}
	body := map[string]any{"status": r.Status}
	if r.SpaceMode != "" {
		body["space_mode"] = r.SpaceMode
	}
	if r.Reason != "" {
		body["reason"] = r.Reason
	}
	if r.Detail != "" {
		body["detail"] = r.Detail
	}
	if hint := ego.Hint(r.Status, r.Reason); hint != "" {
		body["hint"] = hint
	}
	if r.Values != nil {
		if op == "new_tab" {
			body["tab"] = r.Values["tab"]
		} else if op == "batch" {
			body["batch"] = json.RawMessage(data.String())
		} else {
			body["data"] = data.String()
		}
	}
	if r.Values["truncated"] == "true" {
		body["truncated"] = true
	}
	return body
}
