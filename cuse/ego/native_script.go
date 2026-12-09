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
	"bytes"
	"context"
	_ "embed"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const nativeOutputLimit = 64 << 10

type nativeExecution struct {
	Status, Stdout, Stderr           string
	StdoutTruncated, StderrTruncated bool
	ExitCode                         *int
	// NotStartedReason is set only with Status not_started: a fixed word,
	// never a path or an error text.
	NotStartedReason    string
	artifacts           []nativeArtifact
	artifactsIncomplete bool
}

type nativeCapture struct {
	buf       bytes.Buffer
	truncated bool
}

func (c *nativeCapture) Write(p []byte) (int, error) {
	n := len(p)
	if room := nativeOutputLimit - c.buf.Len(); n > room {
		c.truncated = true
		p = p[:room]
	}
	_, _ = c.buf.Write(p)
	return n, nil // Keep draining the pipe after the capture budget is used.
}

const nativeExitedLine = "RobotGo: the script called process.exit while loading."

// launchFailure names why a process could not be started: a fixed word,
// never a path or an error text (either can hold the Windows user name).
func launchFailure(err error) string {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
		return "cli_missing"
	}
	return "cli_start_failed"
}

// launchError is a bridge process that could not be started. It still
// matches errBridgeExit, so the stage log and callers see what they saw before.
type launchError struct{ reason string }

func (e launchError) Error() string { return "ego: bridge process did not start: " + e.reason }
func (e launchError) Unwrap() error { return errBridgeExit }

func launchNativeScript(ctx context.Context, exe string, args []string, dir string) nativeExecution {
	if !filepath.IsAbs(exe) || !filepath.IsAbs(dir) {
		return nativeExecution{Status: "not_started", NotStartedReason: "invalid_path"}
	}
	if ctx.Err() != nil {
		return nativeExecution{Status: "not_started", NotStartedReason: "canceled"}
	}
	var stdout, stderr nativeCapture
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.Env = []string{"TEMP=" + dir, "TMP=" + dir}
	for _, key := range []string{"SystemRoot", "SystemDrive", "WINDIR", "USERPROFILE", "LOCALAPPDATA", "APPDATA"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.WaitDelay = time.Second
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return nativeExecution{Status: "not_started", NotStartedReason: launchFailure(err)}
	}
	waitErr := cmd.Wait()
	out := nativeExecution{Status: "outcome_unknown", Stdout: stdout.buf.String(), Stderr: stderr.buf.String(),
		StdoutTruncated: stdout.truncated, StderrTruncated: stderr.truncated}
	if cmd.ProcessState != nil {
		code := cmd.ProcessState.ExitCode()
		if code >= 0 {
			out.ExitCode = &code
		}
		var exitErr *exec.ExitError
		if waitErr == nil || errors.As(waitErr, &exitErr) {
			var exited bool
			out.Status, exited = nativeScriptOutcome(dir, code, ctx.Err() != nil)
			if exited {
				// Added here, not by the script, so it does not depend on the
				// runtime flushing output while it exits.
				if out.Stderr != "" && !strings.HasSuffix(out.Stderr, "\n") {
					out.Stderr += "\n"
				}
				out.Stderr += nativeExitedLine + "\n"
			}
		}
	}
	return out
}

//go:embed native_script.mjs
var nativeScriptWrapper []byte

// stageNativeScript expects a fresh, private job directory. Native scripts
// run as the local operator; neither the directory nor the receipt is a sandbox.
func stageNativeScript(dir, source string) error {
	if err := os.Mkdir(filepath.Join(dir, "artifacts"), 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := writeSpaceFile(root, "user.mjs", []byte(source)); err != nil {
		return err
	}
	return writeSpaceFile(root, "run.mjs", nativeScriptWrapper)
}

// Neither a wrapper receipt nor CLI exit is proof that detached work has ended.
// exited reports a failure caused by the script calling process.exit.
func nativeScriptOutcome(dir string, exitCode int, interrupted bool) (status string, exited bool) {
	const unknown = "outcome_unknown"
	if interrupted || exitCode < 0 {
		return unknown, false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return unknown, false
	}
	defer root.Close()
	info, err := root.Lstat("result")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 9 {
		return unknown, false
	}
	f, err := root.Open("result")
	if err != nil {
		return unknown, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 10))
	if err != nil {
		return unknown, false
	}
	switch {
	case exitCode == 0 && string(b) == "returned\n":
		return "succeeded", false
	case exitCode > 0 && string(b) == "threw\n":
		return "failed", false
	case exitCode == 1 && string(b) == "exited\n":
		return "failed", true
	default:
		return unknown, false
	}
}
