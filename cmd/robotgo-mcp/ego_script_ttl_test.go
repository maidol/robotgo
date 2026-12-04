// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestEgoScriptResultTTL(t *testing.T) {
	deps := completeDependencies(Dependencies{Getenv: func(name string) string {
		switch name {
		case "ROBOTGO_MCP_TOKEN":
			return strings.Repeat("d", 32)
		case "ROBOTGO_EGO_SCRIPT_TOKEN":
			return strings.Repeat("s", 32)
		}
		return ""
	}})
	const requires = "robotgo-mcp: --ego-script-result-ttl requires --ego-script"
	const bounds = "robotgo-mcp: --ego-script-result-ttl must be between 1m and 24h"
	script := []string{"--transport", "http", "--ego", "--ego-script", "--ego-script-result-ttl"}

	t.Run("default", func(t *testing.T) {
		cfg, err := parseConfig(nil, deps)
		if err != nil || cfg.egoScriptResultTTL != 30*time.Minute {
			t.Fatalf("ttl=%v error=%v", cfg.egoScriptResultTTL, err)
		}
	})
	t.Run("requires_script", func(t *testing.T) {
		_, err := parseConfig([]string{"--ego-script-result-ttl", "30m"}, deps)
		if err == nil || err.Error() != requires {
			t.Fatalf("error = %v", err)
		}
	})
	for name, value := range map[string]string{"below": "59s", "above": "24h1s"} {
		t.Run(name, func(t *testing.T) {
			_, err := parseConfig(append(script[:len(script):len(script)], value), deps)
			if err == nil || err.Error() != bounds {
				t.Fatalf("error = %v", err)
			}
		})
	}
	t.Run("bounds_accepted", func(t *testing.T) {
		for _, value := range []string{"1m", "24h"} {
			// Off Windows the platform check still fails; only the TTL lines matter.
			cfg, err := parseConfig(append(script[:len(script):len(script)], value), deps)
			if err != nil && (err.Error() == bounds || err.Error() == requires || strings.Contains(err.Error(), "flag")) {
				t.Fatalf("%s: %v", value, err)
			}
			if want, _ := time.ParseDuration(value); err == nil && cfg.egoScriptResultTTL != want {
				t.Fatalf("%s: ttl = %v", value, cfg.egoScriptResultTTL)
			}
		}
	})
	t.Run("description", func(t *testing.T) {
		handler := newEgoScriptHandler(scriptHTTPFixture{})
		srv := httptest.NewServer(handler)
		defer srv.Close()
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		s, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		tools, err := s.ListTools(t.Context(), new(mcp.ListToolsParams))
		if err != nil {
			t.Fatal(err)
		}
		const want = "Read task state and available results. Output and artifacts are held in memory for a limited time (default 30 minutes, set by --ego-script-result-ttl) and are lost on restart, so read them soon after the task finishes."
		for _, tool := range tools.Tools {
			if tool.Name == "ego_script_status" {
				if tool.Description != want {
					t.Fatalf("description = %q", tool.Description)
				}
				return
			}
		}
		t.Fatal("ego_script_status not listed")
	})
}
