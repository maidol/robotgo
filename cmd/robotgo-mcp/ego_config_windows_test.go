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
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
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
	path, cli := filepath.Join(dir, "binding.json"), filepath.Join(dir, "ego-browser.exe")
	quotedCLI, _ := json.Marshal(cli)
	binding := strings.Replace(validEgoBinding, `"C:\\Ego\\ego-browser.exe"`, string(quotedCLI), 1)
	if err := os.WriteFile(path, []byte(binding), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config{transport: "http", addr: "127.0.0.1:7788"}
	if _, err := checkEgoStartup(path, cfg); !errors.Is(err, errEgoBinding) {
		t.Fatalf("unprotected config: %v", err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		user.User.Sid, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := checkEgoStartup(path, cfg); !errors.Is(err, errEgoCLI) {
		t.Fatalf("private config with missing CLI: %v", err)
	}
	if err := os.WriteFile(cli, []byte("not a native executable"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := checkEgoStartup(path, cfg); !errors.Is(err, errEgoCLI) {
		t.Fatalf("private config with fake CLI: %v", err)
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
	if _, err := checkEgoStartup(path, cfg); err != nil {
		t.Fatalf("native PE fixture must pass preflight: %v", err)
	}
	cfg.dryRun = true
	if _, err := checkEgoStartup(path, cfg); err == nil || err.Error() != "robotgo-mcp: Ego cannot be enabled with --dry-run" {
		t.Fatalf("Ego must not bypass dry-run: %v", err)
	}
	setup := newHTTPTestSetup(t, httpTestToken)
	setup.deps.UserConfigDir = func() (string, error) { return dir, nil }
	running := &runningHTTPTest{setup: setup, done: make(chan int, 1)}
	t.Cleanup(func() { running.stop(t, "Ego HTTP") })
	args := append(setup.args("127.0.0.1:0"), "--ego-config", path)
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
	want := map[string]bool{"ego_read": true, "ego_click": true, "ego_fill": true, "batch": true}
	for _, tool := range tools.Tools {
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing HTTP tools: %v", want)
	}
}
