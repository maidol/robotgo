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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// runBridgeProcess is the subprocess boundary. Its caller must supply a
// locally approved absolute executable, fixed arguments, and a private workdir.
// The CLI lifetime does not prove that browser work it dispatched has ended.
func runBridgeProcess(ctx context.Context, exe string, args []string, dir string) (record bridgeRecord, err error) {
	// Timing never changes the result: it only observes how the run ended.
	if sink := stageSinkFrom(ctx); sink != nil {
		defer func() { sink.finish(time.Now(), stageEnd(err), readStageLog(dir)) }()
	}
	if !filepath.IsAbs(exe) || !filepath.IsAbs(dir) {
		return bridgeRecord{}, errBridgeExit
	}
	// Hard ceiling for the subprocess; the caller's context carries the real
	// limit (call, setup or navigation) and ends the process earlier.
	ctx, deadline := context.WithTimeout(ctx, navigationTimeout)
	defer deadline()
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(childCtx, exe, args...)
	cmd.Dir = dir
	// Same kill as the default; the moment is kept so the script's own error
	// path, which writes stage marks after the kill, is not read as progress.
	cmd.Cancel = func() error {
		stageSinkFrom(ctx).killed(time.Now())
		return cmd.Process.Kill()
	}
	cmd.Env = []string{"TEMP=" + dir, "TMP=" + dir}
	for _, key := range []string{"SystemRoot", "SystemDrive", "WINDIR", "USERPROFILE", "LOCALAPPDATA", "APPDATA"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	// Bound the wait on output pipes even if another process inherited them.
	cmd.WaitDelay = time.Second
	capture := bridgeCapture{cancel: cancel}
	cmd.Stdout, cmd.Stderr = capture.writer(&capture.stdout), capture.writer(&capture.stderr)
	// Run is Start then Wait; the split only marks when the process existed.
	err = cmd.Start()
	if err != nil && ctx.Err() == nil {
		return bridgeRecord{}, launchError{reason: launchFailure(err)}
	}
	if err == nil {
		stageSinkFrom(ctx).spawned(time.Now())
		err = cmd.Wait()
	}
	if capture.overflow {
		return bridgeRecord{}, errBridgeOutput
	}
	if ctx.Err() != nil {
		return bridgeRecord{}, ctx.Err()
	}
	if err != nil {
		return bridgeRecord{}, errBridgeExit
	}
	return parseBridgeResult(cmd.ProcessState.ExitCode(), capture.stdout.Bytes(), capture.stderr.Bytes())
}

// Stdout and stderr are copied concurrently by exec. Reserve from one budget
// before buffering and cancel the child on the first byte over that budget.
type bridgeCapture struct {
	mu             sync.Mutex
	stdout, stderr bytes.Buffer
	overflow       bool
	cancel         context.CancelFunc
}

func (c *bridgeCapture) writer(dst *bytes.Buffer) io.Writer {
	return bridgeStream{capture: c, dst: dst}
}

type bridgeStream struct {
	capture *bridgeCapture
	dst     *bytes.Buffer
}

func (s bridgeStream) Write(p []byte) (int, error) {
	c := s.capture
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.overflow || len(p) > maxBridgeOutput-c.stdout.Len()-c.stderr.Len() {
		c.overflow = true
		c.cancel()
		return 0, errBridgeOutput
	}
	return s.dst.Write(p)
}
