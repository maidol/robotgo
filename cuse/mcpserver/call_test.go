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
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func callTool(t *testing.T, session *testMCP, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.client.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("M3-CALL: %s call failed: %v", name, err)
	}
	return result
}

func TestUnknownFieldRejectedBeforeDriverInput(t *testing.T) {
	driver := &testDriver{}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer mcpServer.cleanup()

	result := callTool(t, mcpServer, "left_click", map[string]any{"unexpected": true})
	if !result.IsError || driver.inputCalls != 0 {
		t.Fatalf("M3-T2: result=%+v input calls=%d", result, driver.inputCalls)
	}
}

func TestCoordinateWrongLengthRejected(t *testing.T) {
	for _, coordinate := range [][]int{{1}, {1, 2, 3}} {
		t.Run(fmt.Sprint(coordinate), func(t *testing.T) {
			driver := &testDriver{}
			mcpServer := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
			defer mcpServer.cleanup()
			result := callTool(t, mcpServer, "left_click", map[string]any{"coordinate": coordinate})
			if !result.IsError || driver.inputCalls != 0 {
				t.Fatalf("M3-T2B: coordinate=%v result=%+v input calls=%d", coordinate, result, driver.inputCalls)
			}
		})
	}
}

func TestMoveErrorIsToolError(t *testing.T) {
	wantErr := errors.New("move sentinel")
	driver := &testDriver{moveErr: wantErr}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer mcpServer.cleanup()

	result := callTool(t, mcpServer, "mouse_move", map[string]any{"coordinate": []int{10, 20}})
	if !result.IsError || len(result.Content) != 1 {
		t.Fatalf("M3-T3: result=%+v", result)
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(text.Text, wantErr.Error()) {
		t.Fatalf("M3-T3: error content=%#v", result.Content[0])
	}
}

func TestScreenshotReturnsOnlyPNGImage(t *testing.T) {
	driver := &testDriver{}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, &testGate{}))
	defer mcpServer.cleanup()

	result := callTool(t, mcpServer, "screenshot", map[string]any{})
	if result.IsError || len(result.Content) != 1 {
		t.Fatalf("M3-T4: result=%+v", result)
	}
	content, ok := result.Content[0].(*mcp.ImageContent)
	if !ok || content.MIMEType != "image/png" {
		t.Fatalf("M3-T4: content=%#v", result.Content[0])
	}
	data, err := base64.StdEncoding.DecodeString(string(content.Data))
	if err != nil {
		data = content.Data
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("M3-T4: invalid PNG image: %v", err)
	}
	if decoded.Bounds().Dx() != 1920 || decoded.Bounds().Dy() != 1080 {
		t.Fatalf("M3-T4: image size=%dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
}

func TestWait301RejectedBeforeExecution(t *testing.T) {
	driver := &testDriver{}
	gate := &testGate{}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, gate))
	defer mcpServer.cleanup()

	result := callTool(t, mcpServer, "wait", map[string]any{"duration": 301})
	if !result.IsError || !containsText(result, "duration") || driver.inputCalls != 0 {
		t.Fatalf("M3-T5-LIMIT: result=%+v input calls=%d", result, driver.inputCalls)
	}
	if gate.records != 1 {
		t.Fatalf("M3-T5-LIMIT: audit records=%d, want executor pre-validation record", gate.records)
	}
}

func TestKeyRepeatLimit(t *testing.T) {
	driver := &testDriver{}
	gate := &testGate{}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, gate))
	defer mcpServer.cleanup()

	tooMany := callTool(t, mcpServer, "key", map[string]any{"text": "a", "repeat": 101})
	if !tooMany.IsError || !containsText(tooMany, "repeat") || gate.records != 0 {
		t.Fatalf("M3-T6: result=%+v records=%d", tooMany, gate.records)
	}
	accepted := callTool(t, mcpServer, "key", map[string]any{"text": "a", "repeat": 100})
	if accepted.IsError || driver.keyTaps != 100 {
		t.Fatalf("M3-T6: accepted result=%+v key taps=%d", accepted, driver.keyTaps)
	}
}

func TestAuditFailureBlocksInput(t *testing.T) {
	driver := &testDriver{}
	gate := &testGate{recordErr: errors.New("audit unavailable")}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, gate))
	defer mcpServer.cleanup()

	result := callTool(t, mcpServer, "mouse_move", map[string]any{"coordinate": []int{10, 20}})
	if !result.IsError || !containsText(result, "audit unavailable") || driver.inputCalls != 0 {
		t.Fatalf("M3-T9: result=%+v input calls=%d", result, driver.inputCalls)
	}
}

func TestTypeAuditOmitsTextPayload(t *testing.T) {
	const payload = "unique-private-marker"
	driver := &testDriver{}
	gate := &testGate{}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, gate))
	defer mcpServer.cleanup()

	result := callTool(t, mcpServer, "type", map[string]any{"text": payload})
	if result.IsError {
		t.Fatalf("M3-AUDIT-TYPE: tool returned error: %+v", result)
	}
	for _, fields := range gate.fields {
		for _, value := range fields {
			if strings.Contains(valueText(value), payload) {
				t.Fatalf("M3-AUDIT-TYPE: type text leaked in audit fields: %#v", fields)
			}
		}
	}
}

func containsText(result *mcp.CallToolResult, want string) bool {
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok && strings.Contains(text.Text, want) {
			return true
		}
	}
	return false
}

func valueText(value any) string {
	return fmt.Sprint(value)
}
