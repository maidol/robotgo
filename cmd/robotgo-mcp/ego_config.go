// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/go-vgo/robotgo/cuse/guard"
)

type egoSpaceRunner interface {
	Dedicated(ego.Guard) (*ego.DedicatedSpace, error)
}

type egoActionGuard struct {
	guard    *guard.Guard
	stopPath string
}

func (g egoActionGuard) Stopped() (bool, error) {
	for path := g.stopPath; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err == nil {
			if path == g.stopPath {
				return true, nil
			}
			if !info.IsDir() {
				return false, errors.New("ego: STOP parent is not a directory")
			}
			return false, nil
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(path) == path {
			return false, err
		}
	}
}

func (g egoActionGuard) Record(phase, operation, control string, elapsed time.Duration) error {
	return g.guard.Record("ego_action", map[string]any{
		"phase": phase, "operation": operation, "control": control, "duration_ms": elapsed.Milliseconds(),
	})
}

// RecordStages audits how long each stage of one bridge run took. The stage
// names and numbers come from ego's fixed vocabulary, never from the page.
func (g egoActionGuard) RecordStages(operation string, t ego.StageTrace) error {
	fields := map[string]any{
		"phase": "stages", "operation": operation, "control": "", "duration_ms": t.Total.Milliseconds(),
		"run": t.Run, "end": t.End, "marks": t.Marks, "stuck": t.Stuck, "stages": t.Stages(),
	}
	if t.LateMarks > 0 { // absent means 0, so rows without late marks are unchanged
		fields["late_marks"] = t.LateMarks
	}
	return g.guard.Record("ego_action", fields)
}

func checkEgoTransport(cfg config) error {
	host, port, err := net.SplitHostPort(cfg.addr)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if runtime.GOOS != "windows" || cfg.transport != "http" || err != nil ||
		(host != "localhost" && !net.ParseIP(host).IsLoopback()) || portErr != nil || strconv.FormatUint(n, 10) != port {
		return errors.New("robotgo-mcp: Ego requires Windows loopback HTTP")
	}
	if cfg.dryRun {
		return errors.New("robotgo-mcp: Ego cannot be enabled with --dry-run")
	}
	return nil
}
