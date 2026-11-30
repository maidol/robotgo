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
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEgoWindowsStatePersistsAndRejectsInheritedACL(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "private")
	state, err := openEgoState(path)
	if err != nil {
		t.Fatal(err)
	}
	const marker = "synthetic-pending"
	if err := os.WriteFile(filepath.Join(state.Name(), marker), nil, 0600); err != nil {
		state.Close()
		t.Fatal(err)
	}
	if err := state.Close(); err != nil {
		t.Fatal(err)
	}
	state, err = openEgoState(path)
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if _, err := os.Stat(filepath.Join(state.Name(), marker)); err != nil {
		t.Fatal("reopening lost persisted state", err)
	}
	unprotected := filepath.Join(base, "inherited")
	if err := os.Mkdir(unprotected, 0700); err != nil {
		t.Fatal(err)
	}
	if f, err := openEgoState(unprotected); !errors.Is(err, errEgoState) {
		if f != nil {
			f.Close()
		}
		t.Fatalf("accepted inherited ACL: %v", err)
	}
}

func TestEgoWindowsStartupPreflight(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "ego-browser.exe")
	cfg := config{stopFile: filepath.Join(dir, "STOP")}
	deps := Dependencies{
		UserConfigDir: func() (string, error) { return dir, nil },
		Getenv:        func(string) string { return cli },
	}
	if _, _, err := prepareEgo(&cfg, deps); !errors.Is(err, errEgoCLI) {
		t.Fatalf("missing CLI: %v", err)
	}
	if err := os.WriteFile(cli, []byte("not a native executable"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareEgo(&cfg, deps); !errors.Is(err, errEgoCLI) {
		t.Fatalf("fake CLI: %v", err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	native, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cli, native, 0600); err != nil {
		t.Fatal(err)
	}
	setup := newHTTPTestSetup(t, httpTestToken)
	setup.deps.UserConfigDir = deps.UserConfigDir
	getenv := setup.deps.Getenv
	setup.deps.Getenv = func(name string) string {
		if name == "ROBOTGO_EGO_CLI" {
			return cli
		}
		return getenv(name)
	}
	running := &runningHTTPTest{setup: setup, done: make(chan int, 1)}
	t.Cleanup(func() { running.stop(t, "Ego HTTP") })
	args := append(setup.args("127.0.0.1:0"), "--ego")
	go func() {
		running.done <- run(args, strings.NewReader(""), &running.stdout, &running.stderr, setup.deps)
	}()
	select {
	case running.listener = <-setup.observer.observed:
		running.endpoint = "http://" + running.listener.Addr().String()
	case running.code = <-running.done:
		running.finished = true
		t.Fatalf("failed before listening: code=%d stderr=%q", running.code, running.stderr.String())
	case <-time.After(5 * time.Second):
		t.Fatal("Ego listener did not start")
	}
	client, ctx, cancel := connectHTTPTestClient(t, running)
	defer cancel()
	defer client.Close()
	tools, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"ego_tabs": true, "ego_new_tab": true, "ego_open": true, "ego_navigate": true, "ego_read": true, "ego_click": true, "ego_fill": true, "ego_scroll": true, "ego_screenshot": true, "batch": true}
	for _, tool := range tools.Tools {
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing HTTP tools: %v", want)
	}
}
