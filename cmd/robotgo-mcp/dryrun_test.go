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
	"context"
	"io"
	"testing"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/go-vgo/robotgo/cuse/guard"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type countingGate struct{ records int }

func (*countingGate) Stopped() bool { return false }
func (g *countingGate) Record(string, map[string]any) error {
	g.records++
	return nil
}

func TestDryRunSuppressesEveryInputButKeepsReadAndAudit(t *testing.T) {
	temp := t.TempDir()
	driver := &lifecycleDriver{}
	gate := &countingGate{}
	deps := startupTestDeps(nil)
	deps.NewDriver = func() (cuse.Driver, error) { return driver, nil }
	deps.NewGuard = func(guard.Config) (cuse.Gate, error) { return gate, nil }
	deps.RunServer = func(ctx context.Context, server *mcp.Server, _ io.Reader, _ io.Writer) error {
		client, session := connectMemoryClient(t, ctx, server)
		defer func() {
			_ = client.Close()
			_ = session.Close()
		}()
		calls := []struct {
			name string
			args map[string]any
		}{
			{"screenshot", map[string]any{}},
			{"cursor_position", map[string]any{}},
			{"left_click", map[string]any{}},
			{"left_click_drag", map[string]any{"start_coordinate": []int{10, 10}, "coordinate": []int{20, 20}}},
			{"mouse_move", map[string]any{"coordinate": []int{30, 30}}},
			{"left_mouse_down", map[string]any{}},
			{"left_mouse_up", map[string]any{}},
			{"scroll", map[string]any{"scroll_direction": "down", "scroll_amount": 1}},
			{"type", map[string]any{"text": "dry run"}},
			{"key", map[string]any{"text": "a"}},
		}
		for _, call := range calls {
			result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: call.name, Arguments: call.args})
			if err != nil || result.IsError {
				t.Errorf("M3-D1: %s failed: result=%+v err=%v", call.name, result, err)
			}
		}
		return nil
	}
	code := run([]string{"--dry-run", "--stop-file", temp + "/STOP", "--audit-log", temp + "/actions.jsonl"}, nil, io.Discard, io.Discard, deps)
	driver.mu.Lock()
	defer driver.mu.Unlock()
	if code != 0 || driver.inputCalls != 0 || driver.screenReads == 0 || driver.scaleReads == 0 || driver.captures == 0 || driver.locationReads == 0 || gate.records == 0 {
		t.Fatalf("M3-D1: code=%d inputs=%d screen=%d scale=%d capture=%d location=%d audit=%d", code, driver.inputCalls, driver.screenReads, driver.scaleReads, driver.captures, driver.locationReads, gate.records)
	}
}
