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
	"bytes"
	"context"
	"io"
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
	if cfg, err := parse("--ego=false"); err != nil || cfg.egoAuto || cfg.ego != nil {
		t.Fatalf("disabled Ego: %v", err)
	}
	for _, args := range [][]string{{"--ego"}, {"--ego", "--transport=http", "--addr=0.0.0.0:7788"},
		{"--ego", "--ego-config=other.json"}, {"--ego", "--transport=http", "--dry-run"}} {
		if _, err := parse(args...); err == nil {
			t.Errorf("allowed incompatible Ego startup: %v", args)
		}
	}
	cfg, err := parse("--ego", "--transport=http", "--addr=127.0.0.1:0")
	if runtime.GOOS == "windows" {
		if err != nil || !cfg.egoAuto || cfg.ego != nil {
			t.Fatalf("Windows opt-in requires no binding file: %v", err)
		}
	} else if err == nil {
		t.Fatal("enabled automatic Ego on a non-Windows build")
	}
}

func TestEgoStartupRequiresWindowsHTTPAndValidBinding(t *testing.T) {
	deps := Dependencies{
		Getenv: func(name string) string {
			if name == "ROBOTGO_MCP_TOKEN" {
				return httpTestToken
			}
			return ""
		},
		NewRoot: func() (context.Context, context.CancelFunc) {
			t.Fatal("invalid Ego startup reached runtime setup")
			return nil, nil
		},
	}
	base := []string{"--stop-file", "stop", "--audit-log", "audit"}
	for _, transport := range [][]string{nil, {"--transport", "http"}} {
		args := append(append([]string{}, base...), transport...)
		for _, suffix := range [][]string{nil, {"--ego-config="}} {
			if _, err := parseConfig(append(args, suffix...), completeDependencies(deps)); err != nil {
				t.Fatalf("disabled Ego affected startup: %v", err)
			}
		}
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"stdio", nil, "Ego requires Windows loopback HTTP"},
		{"non-loopback", []string{"--transport=http", "--addr=0.0.0.0:7788"}, "Ego requires Windows loopback HTTP"},
		{"missing config", []string{"--transport=http"}, map[bool]string{true: "Ego configuration is invalid or not private", false: "Ego requires Windows loopback HTTP"}[runtime.GOOS == "windows"]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stderr bytes.Buffer
			args := append(append([]string{}, base...), tc.args...)
			args = append(args, "--ego-config=synthetic-missing-binding.json")
			if code := run(args, strings.NewReader(""), io.Discard, &stderr, deps); code != 2 || strings.TrimSpace(stderr.String()) != "robotgo-mcp: "+tc.want {
				t.Fatalf("exit=%d, stderr=%q; want %q", code, stderr.String(), tc.want)
			}
		})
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

const validEgoBinding = `{"space_id":5,"label":"p1","target_id":"target-1","url":"https://example.test/form","cli":"C:\\Ego\\ego-browser.exe","controls":[{"name":"input","id":"q","operations":["read","fill"]},{"name":"apply","id":"apply","operations":["click"]}]}`

func TestEgoBindingStrictJSON(t *testing.T) {
	binding, err := parseEgoBinding([]byte(validEgoBinding))
	if err != nil || binding.SpaceID != 5 || binding.URL != "https://example.test/form" || len(binding.Controls) != 2 {
		t.Fatalf("valid binding rejected: %v", err)
	}
	for _, tc := range []struct{ name, from, to string }{
		{"duplicate", `"space_id":5`, `"space_id":5,"space_id":6`},
		{"unknown", `"space_id":5`, `"space_id":5,"script":"unexpected"`},
		{"wrong case", `"label"`, `"Label"`},
		{"zero space", `"space_id":5`, `"space_id":0`},
		{"unsafe integer", `"space_id":5`, `"space_id":9007199254740992`},
		{"blank target", `"target-1"`, `" "`},
		{"wrong scheme", `https://example.test/form`, `file:///form`},
		{"unsafe http", `https://example.test/form`, `http://example.test/form`},
		{"noncanonical path", `https://example.test/form`, `https://example.test/a/../form`},
		{"userinfo", `https://example.test/form`, `https://user@example.test/form`},
		{"fragment", `https://example.test/form`, `https://example.test/form#section`},
		{"missing executable", `"cli":`, `"other":`},
		{"duplicate logical name", `"name":"apply"`, `"name":"input"`},
		{"duplicate id", `"id":"apply"`, `"id":"q"`},
		{"unknown control field", `"id":"q"`, `"id":"q","selector":"*"`},
		{"duplicate control field", `"id":"q"`, `"id":"q","id":"r"`},
		{"unknown operation", `"read","fill"`, `"read","submit"`},
		{"duplicate operation", `"read","fill"`, `"read","read"`},
		{"no operation", `["read","fill"]`, `[]`},
		{"trailing json", `}]}`, `}]}{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseEgoBinding([]byte(strings.Replace(validEgoBinding, tc.from, tc.to, 1))); err == nil {
				t.Fatal("invalid binding accepted")
			}
		})
	}
	if _, err := parseEgoBinding([]byte(validEgoBinding + strings.Repeat(" ", 16384))); err == nil {
		t.Fatal("oversized binding accepted")
	}
}
