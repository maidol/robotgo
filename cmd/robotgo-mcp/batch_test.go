package main

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/go-vgo/robotgo/cuse/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type batchPasteTestDriver struct {
	protectedTestDriver
	typeCalls      int
	pasteKeysCalls int
	clipboard      string
}

func (d *batchPasteTestDriver) Type(text string) error {
	d.typeCalls++
	return nil
}

func (d *batchPasteTestDriver) ReadClipboard() (string, error) {
	return d.clipboard, nil
}

func (d *batchPasteTestDriver) WriteClipboard(text string) error {
	d.clipboard = text
	return nil
}

func (d *batchPasteTestDriver) PasteKeys() error {
	d.pasteKeysCalls++
	return nil
}

func TestRunPasteThresholdEndToEnd(t *testing.T) {
	// 验证生产 NewExecutor 正常接线 WithPasteThreshold
	// 启动参数指定 --paste-threshold 5
	driver := &batchPasteTestDriver{}
	deps := startupTestDeps(func(cuse.Driver) error { return nil })
	deps.NewDriver = func() (cuse.Driver, error) { return driver, nil }

	var capturedExecutor mcpserver.Executor
	deps.NewServer = func(ctx context.Context, e mcpserver.Executor) *mcp.Server {
		capturedExecutor = e
		return mcpserver.NewServer(ctx, e)
	}

	deps.RunServer = func(ctx context.Context, s *mcp.Server, _ io.Reader, _ io.Writer) error {
		// 1. type 6 runes (> 5) -> 走 PasteKeys，不走 Type
		res := capturedExecutor.Execute(context.Background(), []cuse.Action{{Name: "type", Text: "123456"}})[0]
		if res.Err != nil {
			t.Fatalf("execute failed: %v", res.Err)
		}
		if driver.pasteKeysCalls != 1 || driver.typeCalls != 0 {
			t.Fatalf("expected pasteKeys=1, typeCalls=0, got pasteKeys=%d, typeCalls=%d", driver.pasteKeysCalls, driver.typeCalls)
		}

		// 2. type 5 runes (<= 5) -> 走 Type，不走 PasteKeys
		driver.pasteKeysCalls = 0
		driver.typeCalls = 0
		res = capturedExecutor.Execute(context.Background(), []cuse.Action{{Name: "type", Text: "12345"}})[0]
		if res.Err != nil {
			t.Fatalf("execute failed: %v", res.Err)
		}
		if driver.pasteKeysCalls != 0 || driver.typeCalls != 1 {
			t.Fatalf("expected pasteKeys=0, typeCalls=1, got pasteKeys=%d, typeCalls=%d", driver.pasteKeysCalls, driver.typeCalls)
		}
		return nil
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--stop-file", t.TempDir() + "/STOP",
		"--audit-log", t.TempDir() + "/actions.jsonl",
		"--paste-threshold", "5",
	}, bytes.NewReader(nil), &stdout, &stderr, deps)

	if code != 0 {
		t.Fatalf("run failed: code=%d stderr=%q", code, stderr.String())
	}
}

func TestDryRunSuppressesPaste(t *testing.T) {
	// 判据 12：dry-run 下超过阈值的 type 走粘贴路径，WriteClipboard 和 PasteKeys 都必须被屏蔽。
	temp := t.TempDir()
	driver := &lifecycleDriver{}
	deps := startupTestDeps(nil)
	deps.NewDriver = func() (cuse.Driver, error) { return driver, nil }
	deps.RunServer = func(ctx context.Context, server *mcp.Server, _ io.Reader, _ io.Writer) error {
		client, session := connectMemoryClient(t, ctx, server)
		defer func() {
			_ = client.Close()
			_ = session.Close()
		}()
		result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "type", Arguments: map[string]any{"text": "this text is longer than twenty runes"}})
		if err != nil || result.IsError {
			t.Errorf("dry-run paste: result=%+v err=%v", result, err)
		}
		return nil
	}
	code := run([]string{"--dry-run", "--stop-file", temp + "/STOP", "--audit-log", temp + "/actions.jsonl"}, nil, io.Discard, io.Discard, deps)
	driver.mu.Lock()
	defer driver.mu.Unlock()
	if code != 0 || driver.inputCalls != 0 {
		t.Fatalf("dry-run paste: code=%d inputs=%d", code, driver.inputCalls)
	}
}

func TestParseConfigTypeSettle(t *testing.T) {
	deps := completeDependencies(Dependencies{
		Getenv: func(string) string { return "" },
	})
	base := []string{"--stop-file", "stop", "--audit-log", "audit"}

	cfg, err := parseConfig(base, deps)
	if err != nil {
		t.Fatalf("default parseConfig failed: %v", err)
	}
	if cfg.typeSettle != cuse.DefaultTypeSettle {
		t.Fatalf("default typeSettle = %v, want %v", cfg.typeSettle, cuse.DefaultTypeSettle)
	}

	cfg, err = parseConfig(append(append([]string(nil), base...), "--type-settle", "0"), deps)
	if err != nil || cfg.typeSettle != 0 {
		t.Fatalf("--type-settle 0: cfg=%v err=%v", cfg.typeSettle, err)
	}

	cfg, err = parseConfig(append(append([]string(nil), base...), "--type-settle", "150ms"), deps)
	if err != nil || cfg.typeSettle != 150*time.Millisecond {
		t.Fatalf("--type-settle 150ms: cfg=%v err=%v", cfg.typeSettle, err)
	}

	if _, err := parseConfig(append(append([]string(nil), base...), "--type-settle", "-1ms"), deps); err == nil || err.Error() != "robotgo-mcp: --type-settle must not be negative" {
		t.Fatalf("negative --type-settle err = %v, want %q", err, "robotgo-mcp: --type-settle must not be negative")
	}
}

func TestRunTypeSettleEndToEnd(t *testing.T) {
	driver := &batchPasteTestDriver{}
	deps := startupTestDeps(func(cuse.Driver) error { return nil })
	deps.NewDriver = func() (cuse.Driver, error) { return driver, nil }

	var capturedExecutor mcpserver.Executor
	deps.NewServer = func(ctx context.Context, e mcpserver.Executor) *mcp.Server {
		capturedExecutor = e
		return mcpserver.NewServer(ctx, e)
	}
	deps.RunServer = func(ctx context.Context, _ *mcp.Server, _ io.Reader, _ io.Writer) error {
		start := time.Now()
		res := capturedExecutor.Execute(ctx, []cuse.Action{
			{Name: "left_click", Coordinate: &cuse.Point{X: 10, Y: 10}},
			{Name: "type", Text: "hi"},
		})
		elapsed := time.Since(start)
		for i, r := range res {
			if r.Err != nil {
				t.Fatalf("action %d failed: %v", i, r.Err)
			}
		}
		if elapsed < 30*time.Millisecond {
			t.Fatalf("expected --type-settle 40ms to wait before type, elapsed=%v", elapsed)
		}
		return nil
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--stop-file", t.TempDir() + "/STOP",
		"--audit-log", t.TempDir() + "/actions.jsonl",
		"--type-settle", "40ms",
	}, bytes.NewReader(nil), &stdout, &stderr, deps)
	if code != 0 {
		t.Fatalf("run failed: code=%d stderr=%q", code, stderr.String())
	}
}
