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
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Name format taken from the leftover directory found on the Windows host.
const (
	scanMarked   = "ego-d235fb695868b1133347239fa73a4ca4"
	scanReturned = "ego-0123456789abcdef0123456789abcdef"
	scanUnknown  = "ego-fedcba9876543210fedcba9876543210"
)

func scanFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func scanFixture(t *testing.T) string {
	root := t.TempDir()
	// Finished run whose removal failed earlier: has the marker.
	scanFile(t, filepath.Join(root, scanMarked, "user.mjs"), "x")
	scanFile(t, filepath.Join(root, scanMarked, cleanupMarker), "")
	// Returned, then turned outcome_unknown: a receipt but no marker.
	scanFile(t, filepath.Join(root, scanReturned, "result"), "returned\n")
	scanFile(t, filepath.Join(root, scanReturned, "user.mjs"), strings.Repeat("a", 100))
	// Interrupted run, shaped like the one found on the host.
	scanFile(t, filepath.Join(root, scanUnknown, "user.mjs"), strings.Repeat("b", 88))
	scanFile(t, filepath.Join(root, scanUnknown, "run.mjs"), strings.Repeat("c", 663))
	if err := os.Mkdir(filepath.Join(root, scanUnknown, "artifacts"), 0700); err != nil {
		t.Fatal(err)
	}
	// Not ours, even with a marker inside.
	for _, name := range []string{"ego-0123456789abcdef0123456789abcde", "ego-0123456789ABCDEF0123456789ABCDEF", "notes", "ego-0123456789abcdef0123456789abcdef0"} {
		scanFile(t, filepath.Join(root, name, cleanupMarker), "")
	}
	scanFile(t, filepath.Join(root, "native-jobs.jsonl"), "{}\n")
	// A plain file with a run directory's name.
	scanFile(t, filepath.Join(root, "ego-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"), "")
	return root
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func TestScanWorkspaceRemovesOnlyMarkedRunDirs(t *testing.T) {
	root := scanFixture(t)
	var logs []string
	s := scanWorkspace(root, newRunCleaner(func(d, r string) { logs = append(logs, d+"|"+r) }))
	if s != (workspaceScan{Removed: 1, Kept: 2, KeptBytes: 100 + 9 + 88 + 663}) || len(logs) != 0 {
		t.Fatalf("scan = %+v logs=%q", s, logs)
	}
	if got, want := s.Line(), "robotgo-mcp: ego_script_workspace_scan removed=1 kept_unfinished=2 kept_unfinished_bytes=860 failed=0"; got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
	if exists(filepath.Join(root, scanMarked)) {
		t.Fatal("marked directory was kept")
	}
	for _, keep := range []string{
		scanReturned, scanUnknown, "native-jobs.jsonl", "notes", "ego-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		"ego-0123456789abcdef0123456789abcde", "ego-0123456789ABCDEF0123456789ABCDEF", "ego-0123456789abcdef0123456789abcdef0",
	} {
		if !exists(filepath.Join(root, keep)) {
			t.Errorf("%s was removed", keep)
		}
	}
	if !exists(filepath.Join(root, scanReturned, "result")) {
		t.Error("receipt of a kept directory was touched")
	}
}

func TestScanWorkspaceFailedRemoval(t *testing.T) {
	root := scanFixture(t)
	c := newRunCleaner(nil)
	var logs []string
	c.logf = func(d, r string) { logs = append(logs, CleanupFailedLine(d, r)) }
	c.remove = func(string) error {
		return &fs.PathError{Op: "rmdir", Path: filepath.Join(root, scanMarked), Err: errors.New("in use")}
	}
	s := scanWorkspace(root, c)
	if s.Failed != 1 || s.Removed != 0 || s.Kept != 2 {
		t.Fatalf("scan = %+v", s)
	}
	if want := []string{`robotgo-mcp: ego_script_cleanup_failed dir="` + scanMarked + `" reason=in use`}; !slices.Equal(logs, want) {
		t.Fatalf("logs = %q, want %q", logs, want)
	}
}

func TestScanWorkspaceSkipsLinkedRunDir(t *testing.T) {
	root := t.TempDir()
	target := t.TempDir()
	scanFile(t, filepath.Join(target, cleanupMarker), "")
	if err := os.Symlink(target, filepath.Join(root, scanMarked)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if s := scanWorkspace(root, newRunCleaner(nil)); s != (workspaceScan{}) {
		t.Fatalf("scan = %+v, want nothing counted", s)
	}
	if !exists(filepath.Join(target, cleanupMarker)) {
		t.Fatal("scan followed a link")
	}
}

func TestScanWorkspaceMissingRoot(t *testing.T) {
	if s := scanWorkspace(filepath.Join(t.TempDir(), "absent"), newRunCleaner(nil)); s != (workspaceScan{}) {
		t.Fatalf("scan = %+v", s)
	}
}
