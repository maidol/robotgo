// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package ego

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const bridgeChildFlag = "ego-test-child"
const bridgeChildToken = "synthetic-test-value-not-a-credential"

func bridgeChild(t *testing.T, mode string) (string, []string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe, []string{"-test.run=^TestEgoBridgeChildProcess$", "--", bridgeChildFlag, mode}
}

func TestEgoRunnerDoesNotPassMCPToken(t *testing.T) {
	// Mixed case intentionally exercises Windows' case-insensitive environment.
	t.Setenv("RobotGo_MCP_Token", bridgeChildToken)
	exe, args := bridgeChild(t, "environment")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	r, err := runBridgeProcess(ctx, exe, args, t.TempDir())
	if err != nil || r.Status != "ok" {
		t.Fatalf("child rejected its arguments or environment: status=%q err=%v", r.Status, err)
	}
}

func TestEgoRunnerTimeoutOrUncertainExit(t *testing.T) {
	for _, mode := range []string{"timeout", "nonzero", "oversize"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			exe, args := bridgeChild(t, mode)
			budget := 10 * time.Second
			if mode == "timeout" {
				budget = 3 * time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), budget)
			defer cancel()
			r, err := runBridgeProcess(ctx, exe, args, dir)
			if err == nil || r.Status != "" {
				t.Fatalf("failed child produced a confirmed status: %q (err=%v)", r.Status, err)
			}
			if mode == "timeout" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("timeout returned %v, want deadline exceeded", err)
			}
			if mode != "timeout" && ctx.Err() != nil {
				t.Fatal("child failure was masked by timeout")
			}
			if strings.Contains(err.Error(), testRawCLILog) || strings.Contains(err.Error(), testBridgeRecord) {
				t.Fatal("runner error exposed raw CLI output")
			}
			calls, readErr := os.ReadFile(filepath.Join(dir, "attempts"))
			if readErr != nil || string(calls) != "1\n" {
				t.Fatalf("expected exactly one child launch: attempts=%q err=%v", calls, readErr)
			}
			if mode == "timeout" {
				// The child holds this handle without sharing until it exits.
				h, openErr := exclusiveBridgeTestFile(filepath.Join(dir, "alive"), windows.OPEN_EXISTING)
				if openErr != nil {
					t.Fatalf("runner returned without proof the test child had started and released its handle: %v", openErr)
				}
				windows.CloseHandle(h)
			}
		})
	}
}

// A script's stage marks reach the run's sink, and the end of the run is named
// from the error the runner returns. Real clocks: only shape is asserted.
func TestEgoRunnerReportsStages(t *testing.T) {
	for _, tc := range []struct {
		mode, end string
		marks     int
		stuck     string
	}{
		{"stages", stageDone, 2, ""},
		{"nonzero", stageExitError, 0, "no_marks"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			exe, args := bridgeChild(t, tc.mode)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			sink := &stageSink{}
			sink.begin(time.Now())
			runBridgeProcess(withStageSink(ctx, sink), exe, args, t.TempDir())
			tr, ok := sink.trace(1)
			if !ok || tr.End != tc.end || tr.Marks != tc.marks || tr.Stuck != tc.stuck {
				t.Fatalf("ok=%v trace=%+v, want end=%s marks=%d stuck=%q", ok, tr, tc.end, tc.marks, tc.stuck)
			}
			for _, s := range tr.Segments {
				if s.Ms < 0 {
					t.Fatalf("negative segment %+v", s)
				}
			}
		})
	}
}

func exclusiveBridgeTestFile(path string, disposition uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, disposition, windows.FILE_ATTRIBUTE_NORMAL, 0)
}

// This test doubles as the child executable. No installed CLI or browser is used.
func TestEgoBridgeChildProcess(t *testing.T) {
	args := os.Args[1:]
	if len(args) != 4 || args[1] != "--" || args[2] != bridgeChildFlag {
		return
	}
	if args[3] == "environment" {
		for _, entry := range os.Environ() {
			key, _, _ := strings.Cut(entry, "=")
			if strings.EqualFold(key, "ROBOTGO_MCP_TOKEN") {
				os.Exit(90)
			}
		}
		for _, arg := range os.Args {
			if strings.Contains(arg, bridgeChildToken) || strings.Contains(strings.ToLower(arg), "robotgo_mcp_token") {
				os.Exit(91)
			}
		}
		fmt.Fprintln(os.Stderr, testBridgeRecord)
		os.Exit(0)
	}
	f, err := os.OpenFile("attempts", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		os.Exit(92)
	}
	_, writeErr := f.WriteString("1\n")
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		os.Exit(93)
	}
	switch args[3] {
	case "stages":
		now := time.Now().UnixMilli()
		lines := fmt.Sprintf("claim %d\nreport %d\n", now, now+1)
		if err := os.WriteFile(stageFile, []byte(lines), 0600); err != nil {
			os.Exit(96)
		}
		fmt.Fprintln(os.Stderr, testBridgeRecord)
		os.Exit(0)
	case "timeout":
		_, err := exclusiveBridgeTestFile("alive", windows.CREATE_NEW)
		if err != nil {
			os.Exit(94)
		}
		// A valid-looking record before the deadline is not completion.
		fmt.Fprintln(os.Stderr, testBridgeRecord)
		time.Sleep(20 * time.Second)
		os.Exit(0)
	case "nonzero":
		fmt.Fprintln(os.Stdout, testBridgeRecord)
		fmt.Fprintln(os.Stderr, testRawCLILog)
		os.Exit(7)
	case "oversize":
		fmt.Fprintln(os.Stdout, testBridgeRecord)
		fmt.Fprintln(os.Stderr, testRawCLILog+strings.Repeat("x", 32<<10))
		os.Exit(0)
	default:
		os.Exit(95)
	}
}
