// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package ego

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNativeScriptReceipt(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required to exercise the wrapper")
	}
	for _, tc := range []struct{ name, source, want string }{
		{"return", `import { writeFileSync } from 'node:fs'; import { join } from 'node:path'; await Promise.resolve(); writeFileSync(join(globalThis.ROBOTGO_ARTIFACT_DIR, 'example.txt'), 'fixture');`, "succeeded"},
		{"throw", `await Promise.reject(new Error('expected fixture failure'));`, "failed"},
		{"top-level exit", `process.exit(0);`, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := stageNativeScript(dir, tc.source); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), node, filepath.Join(dir, "run.mjs"))
			_ = cmd.Run()
			if cmd.ProcessState == nil {
				t.Fatal("Node did not start")
			}
			if got, _ := nativeScriptOutcome(dir, cmd.ProcessState.ExitCode(), false); got != tc.want {
				t.Fatalf("got %s, want %s (exit %d)", got, tc.want, cmd.ProcessState.ExitCode())
			}
			if tc.want == "succeeded" {
				b, err := os.ReadFile(filepath.Join(dir, "artifacts", "example.txt"))
				if err != nil || string(b) != "fixture" {
					t.Fatal("user script did not write to the artifact directory", err)
				}
			}
		})
	}
}

func TestNativeScriptLauncher(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required to exercise the launcher")
	}
	dir := t.TempDir()
	if err := stageNativeScript(dir, `console.log('x'.repeat(70000)); console.error('fixture diagnostic');`); err != nil {
		t.Fatal(err)
	}
	out := launchNativeScript(t.Context(), node, []string{filepath.Join(dir, "run.mjs")}, dir)
	if out.Status != "succeeded" || len(out.Stdout) != nativeOutputLimit || !out.StdoutTruncated || out.Stderr != "fixture diagnostic\n" || out.StderrTruncated {
		t.Fatalf("status=%s stdout bytes=%d truncated=%v stderr=%q", out.Status, len(out.Stdout), out.StdoutTruncated, out.Stderr)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if out := launchNativeScript(ctx, node, []string{filepath.Join(dir, "run.mjs")}, dir); out.Status != "not_started" {
		t.Fatalf("cancelled before launch: %s", out.Status)
	}
}

func TestNativeScriptOutcomeDisagreement(t *testing.T) {
	for _, tc := range []struct {
		name, receipt string
		exitCode      int
		interrupted   bool
	}{
		{"missing", "", 0, false},
		{"malformed", "returned\nextra", 0, false},
		{"CLI reported failure", "returned\n", 1, false},
		{"CLI hid failure", "threw\n", 0, false},
		{"deadline before collection", "returned\n", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.receipt != "" {
				if err := os.WriteFile(filepath.Join(dir, "result"), []byte(tc.receipt), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if got, _ := nativeScriptOutcome(dir, tc.exitCode, tc.interrupted); got != "outcome_unknown" {
				t.Fatalf("got %s, want outcome_unknown", got)
			}
		})
	}
}

func TestNativeScriptExitedReceiptDisagreement(t *testing.T) {
	for _, tc := range []struct {
		name        string
		exitCode    int
		interrupted bool
	}{{"exit code 0", 0, false}, {"other exit code", 3, false}, {"interrupted", 1, true}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "result"), []byte("exited\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if got, exited := nativeScriptOutcome(dir, tc.exitCode, tc.interrupted); got != "outcome_unknown" || exited {
				t.Fatal(got, exited)
			}
		})
	}
}
