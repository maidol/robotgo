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

func TestEgoHostInventoryNeverTreatsEmptyAsExitProof(t *testing.T) {
	for _, tc := range []struct {
		inventory egoHostInventory
		want      string
	}{
		{egoHostInventory{}, "no_candidates_observed"},
		{egoHostInventory{hosts: 1}, "candidates_present"},
		{egoHostInventory{launchers: 1}, "candidates_present"},
		{egoHostInventory{unverified: 1}, "inconclusive"},
		{egoHostInventory{scanFailed: true}, "inconclusive"},
	} {
		if got := tc.inventory.observation(); got != tc.want {
			t.Errorf("%+v: observation = %q, want %q", tc.inventory, got, tc.want)
		}
	}
}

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

func TestEgoScriptWorkspaceCapacity(t *testing.T) {
	for _, tc := range []struct {
		name string
		size uint64
		want string
	}{
		{"below_min", 63 << 20, "robotgo-mcp: ROBOTGO_EGO_SCRIPT_WORKSPACE volume capacity must be 64 MiB–10 GiB; measured 63.00 MiB"},
		{"just_below_min", egoScriptWorkspaceMinBytes - 1, "robotgo-mcp: ROBOTGO_EGO_SCRIPT_WORKSPACE volume capacity must be 64 MiB–10 GiB; measured 64.00 MiB"},
		{"exact_min", egoScriptWorkspaceMinBytes, ""},
		{"one_gib_vhd", 1006 << 20, ""},
		{"exact_max", egoScriptWorkspaceMaxBytes, ""},
		{"just_above_max", egoScriptWorkspaceMaxBytes + 1, "robotgo-mcp: ROBOTGO_EGO_SCRIPT_WORKSPACE volume capacity must be 64 MiB–10 GiB; measured 10240.00 MiB"},
		{"above_max", 11 << 30, "robotgo-mcp: ROBOTGO_EGO_SCRIPT_WORKSPACE volume capacity must be 64 MiB–10 GiB; measured 11264.00 MiB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateEgoScriptWorkspaceCapacity(tc.size)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("size=%d: unexpected error %v", tc.size, err)
				}
				return
			}
			if err == nil || err.Error() != tc.want {
				t.Fatalf("size=%d: got %v, want %q", tc.size, err, tc.want)
			}
		})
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

func TestEgoScriptRecoveryInspectIsReadOnlyAndOffline(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "robotgo-mcp-ego-space")
	deps := Dependencies{UserConfigDir: func() (string, error) { return base, nil }}
	if _, _, err := inspectEgoScriptRecovery("job", deps); err == nil {
		t.Fatal("accepted missing state directory")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("inspection created a state directory or stat failed", err)
	}
	state, err := openEgoState(path)
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	path = filepath.Join(path, "native-jobs.jsonl")
	journal, err := openEgoScriptJournal(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	const record = `{"ID":"job","Owner":"owner","RequestID":"request","Status":"starting"}` + "\n"
	if _, err := journal.WriteString(record); err != nil {
		t.Fatal(err)
	}
	if _, _, err := inspectEgoScriptRecovery("job", deps); err == nil {
		t.Fatal("inspection admitted while writer held the journal")
	}
	if err := journal.Close(); err != nil {
		t.Fatal(err)
	}
	status, fenced, err := inspectEgoScriptRecovery("job", deps)
	if err != nil || status != "outcome_unknown" || !fenced {
		t.Fatalf("inspection = %q, %v, %v", status, fenced, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != record {
		t.Fatal("inspection modified the journal or read failed", err)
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
