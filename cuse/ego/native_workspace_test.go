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
	"testing"
)

type cleanerProbe struct {
	calls []string
	logs  []string
}

func (p *cleanerProbe) cleaner(removeErr, markerErr error) runCleaner {
	return runCleaner{
		remove:      func(dir string) error { p.calls = append(p.calls, "remove"); return removeErr },
		writeMarker: func(dir string) error { p.calls = append(p.calls, "marker"); return markerErr },
		logf:        func(dir, reason string) { p.logs = append(p.logs, CleanupFailedLine(dir, reason)) },
	}
}

func TestCleanupFailedLine(t *testing.T) {
	got := CleanupFailedLine("ego-0123", "The process cannot access the file because it is being used by another process.")
	want := `robotgo-mcp: ego_script_cleanup_failed dir="ego-0123" reason=The process cannot access the file because it is being used by another process.`
	if got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
}

func TestRunCleanerFinish(t *testing.T) {
	inUse := &fs.PathError{Op: "unlinkat", Path: `U:\robotgo-native\ego-abc\user.mjs`, Err: errors.New("being used by another process")}
	for _, tc := range []struct {
		name      string
		status    string
		removeErr error
		markerErr error
		calls     []string
		logs      []string
	}{
		{"succeeded", "succeeded", nil, nil, []string{"marker", "remove"}, nil},
		{"failed", "failed", nil, nil, []string{"marker", "remove"}, nil},
		{"not started", "not_started", nil, nil, []string{"marker", "remove"}, nil},
		{"outcome unknown is left alone", "outcome_unknown", nil, nil, nil, nil},
		{"removal fails", "succeeded", inUse, nil, []string{"marker", "remove"},
			[]string{`robotgo-mcp: ego_script_cleanup_failed dir="ego-abc" reason=being used by another process`}},
		{"marker fails, removal still attempted", "succeeded", nil, errors.New("disk full"), []string{"marker", "remove"}, nil},
		{"error without a path", "failed", errors.New(`boom C:\Users\someone`), nil, []string{"marker", "remove"},
			[]string{`robotgo-mcp: ego_script_cleanup_failed dir="ego-abc" reason=unknown`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var p cleanerProbe
			p.cleaner(tc.removeErr, tc.markerErr).finish(filepath.Join("work", "ego-abc"), tc.status)
			if !slices.Equal(p.calls, tc.calls) || !slices.Equal(p.logs, tc.logs) {
				t.Fatalf("calls=%v logs=%q, want calls=%v logs=%q", p.calls, p.logs, tc.calls, tc.logs)
			}
		})
	}
}

// A script that returned, but whose run was interrupted or whose workspace
// stopped being ready, ends outcome_unknown: it must get no marker.
func TestReturnedButInterruptedRunKeepsNoMarker(t *testing.T) {
	for _, tc := range []struct {
		status      string
		interrupted bool
		want        string
	}{
		{"succeeded", true, "outcome_unknown"},
		{"failed", true, "outcome_unknown"},
		{"succeeded", false, "succeeded"},
		{"not_started", true, "not_started"},
	} {
		if got := settleNativeStatus(tc.status, tc.interrupted); got != tc.want {
			t.Fatalf("settle(%q,%v) = %q, want %q", tc.status, tc.interrupted, got, tc.want)
		}
	}
	dir := filepath.Join(t.TempDir(), "ego-abc")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "result"), []byte("returned\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := newRunCleaner(nil)
	c.finish(dir, settleNativeStatus("succeeded", true))
	if _, err := os.Lstat(filepath.Join(dir, cleanupMarker)); !os.IsNotExist(err) {
		t.Fatalf("outcome_unknown run got a marker (err=%v)", err)
	}
	if _, err := os.Lstat(dir); err != nil {
		t.Fatalf("outcome_unknown run lost its directory: %v", err)
	}
}

func TestRunCleanerWritesMarkerBeforeFailedRemoval(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ego-abc")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var logs []string
	c := newRunCleaner(func(d, r string) { logs = append(logs, d+"|"+r) })
	c.remove = func(string) error { return &fs.PathError{Op: "rmdir", Path: dir, Err: errors.New("in use")} }
	c.finish(dir, "succeeded")
	if info, err := os.Lstat(filepath.Join(dir, cleanupMarker)); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("marker missing after a failed removal: %v", err)
	}
	if !slices.Equal(logs, []string{"ego-abc|in use"}) {
		t.Fatalf("logs = %q", logs)
	}
}
