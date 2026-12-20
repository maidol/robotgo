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
	"context"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var wantToolNames = []string{
	"screenshot", "zoom", "left_click", "right_click", "middle_click", "double_click", "triple_click",
	"left_click_drag", "mouse_move", "left_mouse_down", "left_mouse_up", "cursor_position", "scroll",
	"type", "key", "hold_key", "wait", "batch",
}

type testDriver struct {
	inputCalls int
	moveErr    error
	captureImg image.Image
	keyTaps    int
	toggleLog  []string
	clipboard  string
}

func (d *testDriver) ScreenSize() (int, int)                      { return 1920, 1080 }
func (d *testDriver) ScaleF() float64                             { return 1 }
func (d *testDriver) Capture(_, _, w, h int) (image.Image, error) { return d.captureImg, nil }
func (d *testDriver) Move(int, int) error                         { d.inputCalls++; return d.moveErr }
func (d *testDriver) Location() (int, int)                        { return 100, 100 }
func (d *testDriver) Click(string, bool) error                    { d.inputCalls++; return nil }
func (d *testDriver) Toggle(button string, down bool) error {
	d.inputCalls++
	state := "up"
	if down {
		state = "down"
	}
	d.toggleLog = append(d.toggleLog, button+":"+state)
	return nil
}
func (d *testDriver) KeyToggle(string, bool) error { d.inputCalls++; return nil }
func (d *testDriver) KeyTap(string, ...string) error {
	d.inputCalls++
	d.keyTaps++
	return nil
}
func (d *testDriver) Type(string) error              { d.inputCalls++; return nil }
func (d *testDriver) ReadClipboard() (string, error) { return d.clipboard, nil }
func (d *testDriver) WriteClipboard(text string) error {
	d.inputCalls++
	d.clipboard = text
	return nil
}
func (d *testDriver) PasteKeys() error         { d.inputCalls++; return nil }
func (d *testDriver) Scroll(int, string) error { d.inputCalls++; return nil }
func (d *testDriver) ForegroundTitle() string  { return "" }

type testGate struct {
	stopped   bool
	recordErr error
	records   int
	fields    []map[string]any
}

func (g *testGate) Stopped() bool { return g.stopped }
func (g *testGate) Record(_ string, fields map[string]any) error {
	g.records++
	g.fields = append(g.fields, fields)
	return g.recordErr
}

type testMCP struct {
	client  *mcp.ClientSession
	server  *mcp.ServerSession
	cancel  context.CancelFunc
	cleanup func()
}

func newTestMCP(t *testing.T, executor *cuse.Executor) *testMCP {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	server := NewServer(ctx, executor)
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		cancel()
		t.Fatalf("test MCP server connect: %v", err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		cancel()
		_ = serverSession.Close()
		t.Fatalf("test MCP client connect: %v", err)
	}
	return &testMCP{
		client: client,
		server: serverSession,
		cancel: cancel,
		cleanup: func() {
			cancel()
			_ = client.Close()
			_ = serverSession.Close()
		},
	}
}

func newTestExecutor(t *testing.T, driver *testDriver, gate *testGate) *cuse.Executor {
	t.Helper()
	if driver.captureImg == nil {
		img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		img.Set(1919, 1079, color.RGBA{G: 255, A: 255})
		driver.captureImg = img
	}
	executor, err := cuse.NewExecutor(driver, gate, cuse.ScaleConfig{MaxLongEdge: 1920, MaxPixels: 1920 * 1080})
	if err != nil {
		t.Fatalf("create test executor: %v", err)
	}
	return executor
}

func TestToolsListExactNamesAndStrictSchemas(t *testing.T) {
	driver := &testDriver{}
	gate := &testGate{}
	mcpServer := newTestMCP(t, newTestExecutor(t, driver, gate))
	defer mcpServer.cleanup()

	listed, err := mcpServer.client.ListTools(t.Context(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("M3-T1: ListTools failed: %v", err)
	}
	if len(listed.Tools) != len(wantToolNames) {
		t.Fatalf("M3-T1: got %d tools, want %d", len(listed.Tools), len(wantToolNames))
	}
	got := make(map[string]*mcp.Tool, len(listed.Tools))
	for _, tool := range listed.Tools {
		got[tool.Name] = tool
	}
	for _, name := range wantToolNames {
		tool, ok := got[name]
		if !ok {
			t.Errorf("M3-T1: missing tool %q", name)
			continue
		}
		if !strictObjectSchema(tool.InputSchema) {
			t.Errorf("M3-T1: tool %q input schema is not a strict object schema: %#v", name, tool.InputSchema)
		}
	}
	for name := range got {
		if !slices.Contains(wantToolNames, name) {
			t.Errorf("M3-T1: unexpected tool %q", name)
		}
	}
}

func strictObjectSchema(schema any) bool {
	root, ok := schema.(map[string]any)
	if !ok || root["type"] != "object" || root["additionalProperties"] != false {
		return false
	}
	properties, ok := root["properties"].(map[string]any)
	if !ok {
		return false
	}
	for _, value := range properties {
		property, ok := value.(map[string]any)
		if ok && property["type"] == "object" && property["additionalProperties"] != false {
			return false
		}
	}
	return true
}
