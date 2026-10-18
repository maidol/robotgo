package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/go-vgo/robotgo/cuse/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type protectedTestDriver struct {
	startupTestDriver
	foregroundTitle string
	keyTaps         int
}

func (d *protectedTestDriver) Capture(x, y, w, h int) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(1919, 1079, color.RGBA{G: 255, A: 255})
	return img, nil
}

func (d *protectedTestDriver) ForegroundTitle() string {
	return d.foregroundTitle
}

func (d *protectedTestDriver) KeyTap(key string, mods ...string) error {
	d.keyTaps++
	return nil
}

func TestParseConfigProtectedWindowsFlag(t *testing.T) {
	deps := Dependencies{
		Getenv: func(string) string { return "" },
	}

	// 1. Default: flag not specified -> DefaultProtectedWindows
	cfg, err := parseConfig([]string{"--stop-file", "s", "--audit-log", "a"}, deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.protectedWindows) != len(cuse.DefaultProtectedWindows) {
		t.Fatalf("default protectedWindows len = %d, want %d", len(cfg.protectedWindows), len(cuse.DefaultProtectedWindows))
	}
	if cfg.protectedDisable {
		t.Fatal("expected protectedDisable=false by default")
	}

	// 2. Custom list: --protected-windows "Visual Studio Code, MyApp , "
	cfg, err = parseConfig([]string{"--stop-file", "s", "--audit-log", "a", "--protected-windows", "Visual Studio Code, MyApp , "}, deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.protectedWindows) != 2 || cfg.protectedWindows[0] != "Visual Studio Code" || cfg.protectedWindows[1] != "MyApp" {
		t.Fatalf("custom protectedWindows = %#v", cfg.protectedWindows)
	}
	if cfg.protectedDisable {
		t.Fatal("expected protectedDisable=false for custom list")
	}

	// 3. Disabled: --protected-windows=
	cfg, err = parseConfig([]string{"--stop-file", "s", "--audit-log", "a", "--protected-windows="}, deps)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.protectedWindows) != 0 {
		t.Fatalf("disabled protectedWindows = %#v, want empty", cfg.protectedWindows)
	}
	if !cfg.protectedDisable {
		t.Fatal("expected protectedDisable=true when flag is empty")
	}
}

func TestRunProtectedWindowsEndToEnd(t *testing.T) {
	driver := &protectedTestDriver{
		foregroundTitle: "Foo Bar",
	}

	deps := startupTestDeps(func(cuse.Driver) error { return nil })
	deps.NewDriver = func() (cuse.Driver, error) { return driver, nil }

	var capturedExecutor mcpserver.Executor
	deps.NewServer = func(ctx context.Context, e mcpserver.Executor) *mcp.Server {
		capturedExecutor = e
		return mcpserver.NewServer(ctx, e)
	}

	deps.RunServer = func(ctx context.Context, s *mcp.Server, _ io.Reader, _ io.Writer) error {
		res := capturedExecutor.Execute(context.Background(), []cuse.Action{{Name: "key", Key: "enter"}})[0]
		if res.Err == nil || !strings.Contains(res.Err.Error(), "Foo") {
			t.Fatalf("expected key refused for Foo Bar, got: %+v", res)
		}
		if driver.keyTaps != 0 {
			t.Fatalf("driver received key taps: %d", driver.keyTaps)
		}

		// 2. Switch to "Other Window" -> allowed
		driver.foregroundTitle = "Other Window"
		res = capturedExecutor.Execute(context.Background(), []cuse.Action{{Name: "key", Key: "enter"}})[0]
		if res.Err != nil {
			t.Fatalf("expected key allowed for Other Window, got: %v", res.Err)
		}
		if driver.keyTaps != 1 {
			t.Fatalf("driver did not receive key tap: %d", driver.keyTaps)
		}
		return nil
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--stop-file", t.TempDir() + "/STOP",
		"--audit-log", t.TempDir() + "/actions.jsonl",
		"--protected-windows=Foo",
	}, bytes.NewReader(nil), &stdout, &stderr, deps)

	if code != 0 {
		t.Fatalf("run failed: code=%d stderr=%q", code, stderr.String())
	}

	// Reset driver state
	driver.foregroundTitle = "Foo Bar"
	driver.keyTaps = 0

	// 3. Test disabled warning on stderr
	var stderrWarn bytes.Buffer
	deps.RunServer = func(ctx context.Context, s *mcp.Server, _ io.Reader, _ io.Writer) error {
		// When disabled, Foo Bar is allowed!
		res := capturedExecutor.Execute(context.Background(), []cuse.Action{{Name: "key", Key: "enter"}})[0]
		if res.Err != nil {
			t.Fatalf("expected key allowed when disabled, got: %v", res.Err)
		}
		if driver.keyTaps != 1 {
			t.Fatalf("driver expected 1 key tap when disabled, got: %d", driver.keyTaps)
		}
		return nil
	}
	code = run([]string{
		"--stop-file", t.TempDir() + "/STOP",
		"--audit-log", t.TempDir() + "/actions.jsonl",
		"--protected-windows=",
	}, bytes.NewReader(nil), &stdout, &stderrWarn, deps)
	if code != 0 {
		t.Fatalf("run with --protected-windows= failed: %d", code)
	}
	if !strings.Contains(stderrWarn.String(), "protected window guard disabled") {
		t.Fatalf("stderr did not contain warning: %q", stderrWarn.String())
	}
}
