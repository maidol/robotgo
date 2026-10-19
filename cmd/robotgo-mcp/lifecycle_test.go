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

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/go-vgo/robotgo/cuse/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type lifecycleDriver struct {
	mu            sync.Mutex
	inputCalls    int
	toggles       []string
	screenReads   int
	scaleReads    int
	captures      int
	locationReads int
}

func (d *lifecycleDriver) ScreenSize() (int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.screenReads++
	return 1920, 1080
}
func (d *lifecycleDriver) ScaleF() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.scaleReads++
	return 1
}
func (d *lifecycleDriver) Capture(_, _, _, _ int) (image.Image, error) {
	d.mu.Lock()
	d.captures++
	d.mu.Unlock()
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(1919, 1079, color.RGBA{G: 255, A: 255})
	return img, nil
}
func (d *lifecycleDriver) Move(int, int) error { d.recordInput(); return nil }
func (d *lifecycleDriver) Location() (int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.locationReads++
	return 100, 100
}
func (d *lifecycleDriver) Click(string, bool) error { d.recordInput(); return nil }
func (d *lifecycleDriver) Toggle(button string, down bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.inputCalls++
	state := "up"
	if down {
		state = "down"
	}
	d.toggles = append(d.toggles, button+":"+state)
	return nil
}
func (d *lifecycleDriver) KeyToggle(string, bool) error   { d.recordInput(); return nil }
func (d *lifecycleDriver) KeyTap(string, ...string) error { d.recordInput(); return nil }
func (d *lifecycleDriver) Type(string) error              { d.recordInput(); return nil }
func (d *lifecycleDriver) ReadClipboard() (string, error) { return "", nil }
func (d *lifecycleDriver) WriteClipboard(string) error    { d.recordInput(); return nil }
func (d *lifecycleDriver) PasteKeys() error               { d.recordInput(); return nil }
func (d *lifecycleDriver) Scroll(int, string) error       { d.recordInput(); return nil }
func (d *lifecycleDriver) ForegroundTitle() string        { return "" }
func (d *lifecycleDriver) recordInput() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.inputCalls++
}

type lifecycleGate struct{ waitRecorded chan struct{} }

func (*lifecycleGate) Stopped() bool { return false }
func (g *lifecycleGate) Record(_ string, fields map[string]any) error {
	if fields["name"] == "wait" {
		select {
		case g.waitRecorded <- struct{}{}:
		default:
		}
	}
	return nil
}

func connectMemoryClient(t *testing.T, ctx context.Context, server *mcp.Server) (*mcp.ClientSession, *mcp.ServerSession) {
	t.Helper()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("connect in-memory server: %v", err)
	}
	clientSession, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		_ = serverSession.Close()
		t.Fatalf("connect in-memory client: %v", err)
	}
	return clientSession, serverSession
}

func TestShutdownCancelsWaitThenClosesAndReleasesMouse(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	driver := &lifecycleDriver{}
	gate := &lifecycleGate{waitRecorded: make(chan struct{}, 1)}
	executor, err := cuse.NewExecutor(driver, gate, cuse.ScaleConfig{MaxLongEdge: 1920, MaxPixels: 1920 * 1080})
	if err != nil {
		t.Fatal(err)
	}
	client, server := connectMemoryClient(t, root, mcpserver.NewServer(root, executor))
	defer func() {
		cancel()
		_ = client.Close()
		_ = server.Close()
	}()

	down, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "left_mouse_down", Arguments: map[string]any{}})
	if err != nil || down.IsError {
		t.Fatalf("M3-T7: left_mouse_down failed: result=%+v err=%v", down, err)
	}
	waitResult := make(chan *mcp.CallToolResult, 1)
	waitErr := make(chan error, 1)
	go func() {
		result, callErr := client.CallTool(context.Background(), &mcp.CallToolParams{Name: "wait", Arguments: map[string]any{"duration": 300}})
		waitResult <- result
		waitErr <- callErr
	}()
	select {
	case <-gate.waitRecorded:
	case <-time.After(time.Second):
		t.Fatal("M3-T7: wait action was not recorded")
	}

	shutdownDone := make(chan error, 1)
	go func() {
		shutdownDone <- shutdown(cancel, func() error {
			if root.Err() == nil {
				t.Error("M3-T7: root context was not canceled before Close")
			}
			return executor.Close()
		})
	}()
	select {
	case result := <-waitResult:
		if err := <-waitErr; err != nil {
			t.Fatalf("M3-T7: wait call failed: %v", err)
		}
		if result == nil || !result.IsError {
			t.Fatalf("M3-T7: canceled wait result=%+v", result)
		}
	case <-time.After(time.Second):
		t.Fatal("M3-T7: wait did not return within one second after cancellation")
	}
	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Fatalf("M3-T7: shutdown failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("M3-T7: shutdown did not return within three seconds")
	}
	driver.mu.Lock()
	defer driver.mu.Unlock()
	if len(driver.toggles) != 2 || driver.toggles[0] != "left:down" || driver.toggles[1] != "left:up" {
		t.Fatalf("M3-T7: toggle sequence=%v", driver.toggles)
	}
}

func TestStopFileBlocksToolAction(t *testing.T) {
	temp := t.TempDir()
	stopPath := temp + "/STOP"
	if err := os.WriteFile(stopPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	driver := &lifecycleDriver{}
	deps := startupTestDeps(nil)
	deps.NewDriver = func() (cuse.Driver, error) { return driver, nil }
	deps.RunServer = func(ctx context.Context, server *mcp.Server, _ io.Reader, _ io.Writer) error {
		client, session := connectMemoryClient(t, ctx, server)
		defer func() {
			_ = client.Close()
			_ = session.Close()
		}()
		result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "mouse_move", Arguments: map[string]any{"coordinate": []int{10, 20}}})
		if err != nil {
			return err
		}
		if !result.IsError {
			t.Errorf("M3-T8: existing stop file did not block action: %+v", result)
		}
		return nil
	}
	code := run([]string{"--stop-file", stopPath, "--audit-log", temp + "/actions.jsonl"}, bytes.NewReader(nil), &bytes.Buffer{}, &bytes.Buffer{}, deps)
	driver.mu.Lock()
	defer driver.mu.Unlock()
	if code != 0 || driver.inputCalls != 0 {
		t.Fatalf("M3-T8: code=%d input calls=%d", code, driver.inputCalls)
	}
}
