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
	"net/url"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The runtime Ego provides ends the process with process.exit(1) on an uncaught
// error or rejection; these handlers stand in for it.
const runtimeStandIn = "process.on('uncaughtException', () => process.exit(1)); process.on('unhandledRejection', () => process.exit(1)); "

const wantExitedLine = "RobotGo: the script called process.exit while loading."

func runWrappedScript(t *testing.T, node, source string) nativeExecution {
	t.Helper()
	dir := t.TempDir()
	if err := stageNativeScript(dir, source); err != nil {
		t.Fatal(err)
	}
	module := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "run.mjs"))}
	// Same shape as the Windows launch: -e "await import(<run.mjs>);".
	return launchNativeScript(t.Context(), node, []string{"-e", runtimeStandIn + "await import(" + strconv.Quote(module.String()) + ");"}, dir)
}

func TestNativeScriptExit(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required to exercise the wrapper")
	}
	for _, tc := range []struct {
		name, source, want string
		line               bool
	}{
		{"return", ``, "succeeded", false},
		{"throw", `throw new Error('x')`, "failed", false},
		{"exit 0", `process.exit(0)`, "failed", true},
		{"exit without argument", `process.exit()`, "failed", true},
		{"exit 3", `process.exit(3)`, "failed", true},
		{"exit non-number", `process.exit('x')`, "failed", true},
		{"exit after await", `await new Promise(r => setTimeout(r, 20)); process.exit(3)`, "failed", true},
		{"saved reference", `const e = process.exit; e(0)`, "failed", true},
		{"inside try/catch", `try { process.exit(0) } catch {}`, "failed", true},
		{"called twice", `process.exit(0); process.exit(3)`, "failed", true},
		{"override without forwarding", `process.exit = () => {}; process.exit(3)`, "succeeded", false},
		{"override forwarding", `const e = process.exit; process.exit = c => e(c); process.exit(0)`, "failed", true},
		{"defineProperty forwarding", `const e = process.exit; Object.defineProperty(process, 'exit', {value: c => e(c)}); process.exit(0)`, "failed", true},
		{"exit listener resets code", `process.on('exit', () => { process.exitCode = 0 }); process.exit(2)`, "outcome_unknown", false},
		{"late exit 0", `setTimeout(() => process.exit(0), 20)`, "succeeded", false},
		{"late reallyExit 0", `setTimeout(() => process.reallyExit(0), 20)`, "succeeded", false},
		{"late exit 3", `setTimeout(() => process.exit(3), 20)`, "outcome_unknown", false},
		{"late reallyExit 3", `setTimeout(() => process.reallyExit(3), 20)`, "outcome_unknown", false},
		{"top reallyExit 0", `process.reallyExit(0)`, "outcome_unknown", false},
		{"top reallyExit 3", `process.reallyExit(3)`, "outcome_unknown", false},
		{"killed", `process.kill(process.pid, 'SIGKILL'); await new Promise(r => setTimeout(r, 2000))`, "outcome_unknown", false},
		{"timer throws while loading", `setTimeout(() => { throw new Error('t') }, 20); await new Promise(r => setTimeout(r, 500))`, "outcome_unknown", false},
		{"rejection while loading", `setTimeout(() => Promise.reject(new Error('t')), 20); await new Promise(r => setTimeout(r, 500))`, "outcome_unknown", false},
		{"timer exits while loading", `setTimeout(() => process.exit(0), 20); await new Promise(r => setTimeout(r, 500))`, "failed", true},
		{"exit passed to a timer", `setTimeout(process.exit, 20, 0); await new Promise(r => setTimeout(r, 500))`, "outcome_unknown", false},
		{"stack limit zero", `Error.stackTraceLimit = 0; process.exit(0)`, "failed", true},
		{"forged stack formatter", `Error.prepareStackTrace = () => import.meta.url + ':1:1'; setTimeout(() => { throw new Error('t') }, 20); await new Promise(r => setTimeout(r, 500))`, "outcome_unknown", false},
		{"hidden stack formatter", `Error.prepareStackTrace = () => 'hidden'; process.exit(0)`, "failed", true},
		{"Error replaced", `globalThis.Error = class { stack = '' }; process.exit(0)`, "failed", true},
		{"own exit listener after throw", `process.on('exit', () => process.exit(1)); throw new Error('x')`, "failed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := runWrappedScript(t, node, tc.source)
			lines := strings.Split(strings.TrimSuffix(out.Stderr, "\n"), "\n")
			count := 0
			for _, l := range lines {
				if l == wantExitedLine {
					count++
				}
			}
			wantCount := 0
			if tc.line {
				wantCount = 1
			}
			if out.Status != tc.want || count != wantCount || tc.line && lines[len(lines)-1] != wantExitedLine {
				t.Fatalf("status=%s want %s, fixed lines=%d want %d, stderr=%q", out.Status, tc.want, count, wantCount, out.Stderr)
			}
		})
	}
}

func TestNativeScriptExitLineAfterPartialOutput(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required to exercise the wrapper")
	}
	out := runWrappedScript(t, node, `process.stderr.write('partial'); process.exit(0)`)
	if out.Stderr != "partial\n"+wantExitedLine+"\n" || out.StderrTruncated {
		t.Fatalf("stderr=%q truncated=%v", out.Stderr, out.StderrTruncated)
	}
	out = runWrappedScript(t, node, `process.stderr.write('x'.repeat(70000), () => process.exit(0)); await new Promise(r => setTimeout(r, 5000))`)
	if out.Status != "failed" || !out.StderrTruncated || out.Stderr != strings.Repeat("x", nativeOutputLimit)+"\n"+wantExitedLine+"\n" {
		t.Fatalf("status=%s truncated=%v stderr bytes=%d", out.Status, out.StderrTruncated, len(out.Stderr))
	}
}
