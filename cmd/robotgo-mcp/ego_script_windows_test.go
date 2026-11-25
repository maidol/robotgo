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
	"os"
	"path/filepath"
	"testing"
)

func TestEgoScriptWorkspaceStartupDiagnostics(t *testing.T) {
	state := t.TempDir()
	volume := filepath.VolumeName(state)
	for _, tc := range []struct{ path, want string }{
		{"", "ROBOTGO_EGO_SCRIPT_WORKSPACE is not set"},
		{"relative", "ROBOTGO_EGO_SCRIPT_WORKSPACE must be an absolute path on a local fixed drive"},
		{volume + `\`, "ROBOTGO_EGO_SCRIPT_WORKSPACE must be a subdirectory, not the drive root"},
		{state, "ROBOTGO_EGO_SCRIPT_WORKSPACE must be on a different volume from the Ego state directory"},
	} {
		f, err := openEgoScriptWorkspace(tc.path, state)
		if f != nil {
			f.Close()
		}
		if err == nil || err.Error() != "robotgo-mcp: "+tc.want {
			t.Errorf("expected %q, got %v", tc.want, err)
		}
	}
}

func TestEgoScriptJournalExplicitInitNeverOverwrites(t *testing.T) {
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "native-jobs.jsonl")
	f, err := openEgoScriptJournal(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("existing task record\n"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if f, err := openEgoScriptJournal(path, true); err == nil {
		f.Close()
		t.Fatal("initializer accepted an existing journal")
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "existing task record\n" {
		t.Fatal("initializer modified the existing journal", err)
	}
}

func TestEgoScriptJournalRequiresProvisioningAndSingleWriter(t *testing.T) {
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "native-jobs.jsonl")
	if f, err := openEgoScriptJournal(path, false); err == nil {
		f.Close()
		t.Fatal("created missing journal")
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	first, err := openEgoScriptJournal(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if second, err := openEgoScriptJournal(path, false); err == nil {
		second.Close()
		t.Fatal("permitted second journal writer")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := openEgoScriptJournal(path, false)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
}
