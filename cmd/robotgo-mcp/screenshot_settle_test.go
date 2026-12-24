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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/go-vgo/robotgo/cuse/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestScreenshotSettleFlag(t *testing.T) {
	deps := startupTestDeps(func(cuse.Driver) error { return nil })
	var got time.Duration
	deps.NewExecutor = func(d cuse.Driver, g cuse.Gate, cfg cuse.ScaleConfig, _ []string, _ int, _, screenshotSettle, _ time.Duration) (commandExecutor, error) {
		got = screenshotSettle
		return cuse.NewExecutor(d, g, cfg)
	}
	deps.RunServer = func(context.Context, *mcp.Server, io.Reader, io.Writer) error { return nil }
	for _, tc := range []struct {
		args   []string
		code   int
		want   time.Duration
		stderr string
	}{
		{nil, 0, 500 * time.Millisecond, ""},
		{[]string{"--screenshot-settle", "0"}, 0, 0, ""},
		{[]string{"--screenshot-settle", "800ms"}, 0, 800 * time.Millisecond, ""},
		{[]string{"--screenshot-settle", "-1ms"}, 2, -1, "robotgo-mcp: --screenshot-settle must not be negative\n"},
	} {
		got = -1
		var stdout, stderr strings.Builder
		dir := t.TempDir()
		code := run(append([]string{"--stop-file", dir + "/STOP", "--audit-log", dir + "/actions.jsonl"}, tc.args...), strings.NewReader(""), &stdout, &stderr, deps)
		if code != tc.code || got != tc.want || tc.stderr != "" && stderr.String() != tc.stderr {
			t.Errorf("%v: code=%d settle=%v stderr=%q", tc.args, code, got, stderr.String())
		}
	}
}

// The production executor must get the flag's value, not the type settle's.
func TestScreenshotSettleReachesExecutor(t *testing.T) {
	deps := startupTestDeps(func(cuse.Driver) error { return nil })
	var executor mcpserver.Executor
	deps.NewServer = func(ctx context.Context, e mcpserver.Executor) *mcp.Server {
		executor = e
		return mcpserver.NewServer(ctx, e)
	}
	var elapsed time.Duration
	deps.RunServer = func(ctx context.Context, _ *mcp.Server, _ io.Reader, _ io.Writer) error {
		start := time.Now()
		executor.Execute(ctx, []cuse.Action{
			{Name: "left_click", Coordinate: &cuse.Point{X: 10, Y: 10}},
			{Name: "screenshot"},
		})
		elapsed = time.Since(start)
		return nil
	}
	var stderr strings.Builder
	dir := t.TempDir()
	code := run([]string{"--stop-file", dir + "/STOP", "--audit-log", dir + "/actions.jsonl", "--type-settle", "0", "--screenshot-settle", "60ms"}, strings.NewReader(""), io.Discard, &stderr, deps)
	if code != 0 || elapsed < 60*time.Millisecond || elapsed >= cuse.DefaultScreenshotSettle {
		t.Fatalf("code=%d elapsed=%v stderr=%q, want about 60ms", code, elapsed, stderr.String())
	}
}

func TestScreenshotSettleDocumented(t *testing.T) {
	for _, path := range []string{"../../README.md", "../../lang/README.zh.md"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "\n  robotgo-mcp --screenshot-settle 800ms\n") {
			t.Errorf("%s lacks the --screenshot-settle example", path)
		}
	}
}
