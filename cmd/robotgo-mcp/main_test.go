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
	"errors"
	"image"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse"
	"github.com/go-vgo/robotgo/cuse/guard"
	"github.com/go-vgo/robotgo/cuse/mcpserver"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRecoveryApplyRequiresExplicitAttestation(t *testing.T) {
	for _, args := range [][]string{
		{"apply", "--job-id", "job", "--effect-review", "read-only", "--reason", "reviewed"},
		{"apply", "--job-id", "job", "--effect-review", "unknown", "--reason", "reviewed", "--confirm-ego-exited"},
	} {
		var stderr bytes.Buffer
		if code := runEgoScriptRecovery(args, io.Discard, &stderr, Dependencies{}); code != 2 || !strings.HasPrefix(stderr.String(), "usage:") {
			t.Fatalf("incomplete apply = %d, %q", code, stderr.String())
		}
	}
}

type dryRunTestDriver struct {
	startupTestDriver
	clipboard      string
	readErr        error
	writeCalls     int
	pasteKeysCalls int
}

func (d *dryRunTestDriver) ReadClipboard() (string, error) {
	return d.clipboard, d.readErr
}

func (d *dryRunTestDriver) WriteClipboard(string) error {
	d.writeCalls++
	return nil
}

func (d *dryRunTestDriver) PasteKeys() error {
	d.pasteKeysCalls++
	return nil
}

type dryRunTestGate struct{}

func (dryRunTestGate) Stopped() bool                       { return false }
func (dryRunTestGate) Record(string, map[string]any) error { return nil }

func TestDryRunPasteBlockSimulatesClipboard(t *testing.T) {
	real := &dryRunTestDriver{clipboard: "old"}
	driver := &dryRunDriver{Driver: real}
	e, err := cuse.NewExecutor(driver, dryRunTestGate{}, cuse.ScaleConfig{MaxLongEdge: 1920, MaxPixels: 1920 * 1080})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	res := e.Execute(context.Background(), []cuse.Action{{Name: "paste_block", Text: "a\tb\n1\t2"}})
	if len(res) != 1 || res[0].Err != nil || res[0].Text != "OK" {
		t.Fatalf("dry-run paste_block = %+v, want OK", res)
	}
	if real.writeCalls != 0 || real.pasteKeysCalls != 0 {
		t.Fatalf("dry-run touched embedded driver: writeCalls=%d pasteKeysCalls=%d", real.writeCalls, real.pasteKeysCalls)
	}
}

func TestDryRunPasteBlockKeepsInitialNonTextCheck(t *testing.T) {
	real := &dryRunTestDriver{readErr: cuse.ErrClipboardNotText}
	driver := &dryRunDriver{Driver: real}
	e, err := cuse.NewExecutor(driver, dryRunTestGate{}, cuse.ScaleConfig{MaxLongEdge: 1920, MaxPixels: 1920 * 1080})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	res := e.Execute(context.Background(), []cuse.Action{{Name: "paste_block", Text: "x"}})
	const want = "cuse: paste_block: clipboard holds non-text data (for example an image); clear the clipboard or copy plain text first, then retry"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != want {
		t.Fatalf("dry-run paste_block result = %+v, want %q", res, want)
	}
	if real.writeCalls != 0 || real.pasteKeysCalls != 0 {
		t.Fatalf("dry-run touched embedded driver: writeCalls=%d pasteKeysCalls=%d", real.writeCalls, real.pasteKeysCalls)
	}
}

type startupTestDriver struct{}

func (*startupTestDriver) ScreenSize() (int, int)                      { return 1920, 1080 }
func (*startupTestDriver) ScaleF() float64                             { return 1 }
func (*startupTestDriver) Capture(_, _, _, _ int) (image.Image, error) { return nil, nil }
func (*startupTestDriver) Move(int, int) error                         { return nil }
func (*startupTestDriver) Location() (int, int)                        { return 100, 100 }
func (*startupTestDriver) Click(string, bool) error                    { return nil }
func (*startupTestDriver) Toggle(string, bool) error                   { return nil }
func (*startupTestDriver) KeyToggle(string, bool) error                { return nil }
func (*startupTestDriver) KeyTap(string, ...string) error              { return nil }
func (*startupTestDriver) Type(string) error                           { return nil }
func (*startupTestDriver) ReadClipboard() (string, error)              { return "", nil }
func (*startupTestDriver) WriteClipboard(string) error                 { return nil }
func (*startupTestDriver) PasteKeys() error                            { return nil }
func (*startupTestDriver) Scroll(int, string) error                    { return nil }
func (*startupTestDriver) ForegroundTitle() string                     { return "" }

type readObserved struct {
	reads int
}

func (r *readObserved) Read(p []byte) (int, error) {
	r.reads++
	return 0, io.EOF
}

func startupTestDeps(check func(cuse.Driver) error) Dependencies {
	return Dependencies{
		Getenv:        func(string) string { return "" },
		HomeDir:       func() (string, error) { return tTempDir, nil },
		UserConfigDir: func() (string, error) { return tTempDir, nil },
		NewRoot:       func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) },
		NewDriver:     func() (cuse.Driver, error) { return &startupTestDriver{}, nil },
		SelfCheck:     check,
	}
}

var tTempDir string

func TestRunStartupFailureWritesOnlyStderr(t *testing.T) {
	tTempDir = t.TempDir()
	wantErr := errors.New("cuse: permission denied")
	deps := startupTestDeps(func(cuse.Driver) error { return wantErr })
	var stdout, stderr bytes.Buffer
	code := run([]string{"--stop-file", t.TempDir() + "/STOP", "--audit-log", t.TempDir() + "/actions.jsonl"}, bytes.NewReader(nil), &stdout, &stderr, deps)
	if code == 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), wantErr.Error()) {
		t.Fatalf("M3-S1: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunSelfCheckFailureDoesNotReadStdinOrCreateExecutor(t *testing.T) {
	tTempDir = t.TempDir()
	reader := &readObserved{}
	executorCalls := 0
	deps := startupTestDeps(func(cuse.Driver) error { return errors.New("self-check failed") })
	deps.NewExecutor = func(cuse.Driver, cuse.Gate, cuse.ScaleConfig, []string, int, time.Duration, time.Duration, time.Duration) (commandExecutor, error) {
		executorCalls++
		return nil, errors.New("unexpected executor construction")
	}
	deps.RunServer = func(context.Context, *mcp.Server, io.Reader, io.Writer) error {
		t.Fatal("M3-S2: stdio server started after self-check failure")
		return nil
	}
	var stderr bytes.Buffer
	code := run([]string{"--stop-file", t.TempDir() + "/STOP", "--audit-log", t.TempDir() + "/actions.jsonl"}, reader, &bytes.Buffer{}, &stderr, deps)
	if code == 0 || reader.reads != 0 || executorCalls != 0 || !strings.Contains(stderr.String(), "self-check failed") {
		t.Fatalf("M3-S2: code=%d reads=%d executor constructions=%d stderr=%q", code, reader.reads, executorCalls, stderr.String())
	}
}

func TestParseConfigExplicitPathsDoNotRequireDefaultDirectory(t *testing.T) {
	deps := Dependencies{
		Getenv:  func(string) string { return "" },
		HomeDir: func() (string, error) { return "", errors.New("home directory unavailable") },
	}
	_, err := parseConfig([]string{"--stop-file", "stop", "--audit-log", "audit"}, completeDependencies(deps))
	if err != nil {
		t.Fatalf("explicit paths should not require a default directory: %v", err)
	}
}

func TestRunRejectsMaxLongEdgeBeforeDriverCreation(t *testing.T) {
	driverCalls := 0
	deps := startupTestDeps(nil)
	deps.NewDriver = func() (cuse.Driver, error) {
		driverCalls++
		return &startupTestDriver{}, nil
	}
	var stderr bytes.Buffer
	code := run([]string{"--max-long-edge", "2577"}, bytes.NewReader(nil), &bytes.Buffer{}, &stderr, deps)
	if code == 0 || driverCalls != 0 || !strings.Contains(stderr.String(), "max-long-edge") {
		t.Fatalf("M3-S3: code=%d driver calls=%d stderr=%q", code, driverCalls, stderr.String())
	}
}

func TestDryRunDoesNotSkipSelfCheck(t *testing.T) {
	tTempDir = t.TempDir()
	wantErr := errors.New("self-check failed in dry run")
	deps := startupTestDeps(func(cuse.Driver) error { return wantErr })
	serverCalls := 0
	deps.RunServer = func(context.Context, *mcp.Server, io.Reader, io.Writer) error {
		serverCalls++
		return nil
	}
	var stderr bytes.Buffer
	code := run([]string{"--dry-run", "--stop-file", t.TempDir() + "/STOP", "--audit-log", t.TempDir() + "/actions.jsonl"}, bytes.NewReader(nil), &bytes.Buffer{}, &stderr, deps)
	if code == 0 || serverCalls != 0 || !strings.Contains(stderr.String(), wantErr.Error()) {
		t.Fatalf("M3-D2: code=%d server calls=%d stderr=%q", code, serverCalls, stderr.String())
	}
}

var _ cuse.Driver = (*startupTestDriver)(nil)
var _ cuse.Gate = (*guard.Guard)(nil)
var _ mcpserver.Executor = (*cuse.Executor)(nil)
var _ = time.Second
