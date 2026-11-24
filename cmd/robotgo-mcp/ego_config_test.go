// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEgoAutoStartupIsExplicitAndKeepsGuards(t *testing.T) {
	deps := completeDependencies(Dependencies{Getenv: func(name string) string {
		if name == "ROBOTGO_MCP_TOKEN" {
			return httpTestToken
		}
		return ""
	}})
	base := []string{"--stop-file", "stop", "--audit-log", "audit"}
	parse := func(args ...string) (config, error) {
		return parseConfig(append(append([]string{}, base...), args...), deps)
	}
	if cfg, err := parse("--ego=false"); err != nil || cfg.egoAuto {
		t.Fatalf("disabled Ego: %v", err)
	}
	for _, args := range [][]string{{"--ego"}, {"--ego", "--transport=http", "--addr=0.0.0.0:7788"},
		{"--ego", "--transport=http", "--dry-run"}} {
		if _, err := parse(args...); err == nil {
			t.Errorf("allowed incompatible Ego startup: %v", args)
		}
	}
	cfg, err := parse("--ego", "--transport=http", "--addr=127.0.0.1:0")
	if runtime.GOOS == "windows" {
		if err != nil || !cfg.egoAuto {
			t.Fatalf("Windows opt-in requires no binding file: %v", err)
		}
	} else if err == nil {
		t.Fatal("enabled automatic Ego on a non-Windows build")
	}
}

func TestRemovedEgoConfigFlagIsRejected(t *testing.T) {
	for _, arg := range []string{"--ego-config=", "--ego-config=example.json"} {
		if _, err := parseConfig([]string{arg}, completeDependencies(Dependencies{})); err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -ego-config") {
			t.Fatalf("expected removed flag to be rejected, got %v", err)
		}
	}
}

func TestEgoActionStopFailsClosed(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "parent")
	g := egoActionGuard{stopPath: filepath.Join(parent, "STOP")}
	if stopped, err := g.Stopped(); err != nil || stopped {
		t.Fatalf("missing STOP: stopped=%v err=%v", stopped, err)
	}
	if err := os.WriteFile(parent, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Stopped(); err == nil {
		t.Fatal("non-directory STOP parent was treated as a missing marker")
	}
	g.stopPath = parent
	if stopped, err := g.Stopped(); err != nil || !stopped {
		t.Fatalf("present STOP: stopped=%v err=%v", stopped, err)
	}
}
