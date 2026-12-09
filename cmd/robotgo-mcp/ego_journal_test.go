// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

//go:build !windows

package main

import (
	"bytes"
	"errors"
	"testing"
)

func TestEgoScriptJournalCommand(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"no action", nil, 2, "usage: robotgo-mcp ego-script-journal rotate\n"},
		{"unknown action", []string{"reset"}, 2, "usage: robotgo-mcp ego-script-journal rotate\n"},
		{"extra argument", []string{"rotate", "--force"}, 2, "usage: robotgo-mcp ego-script-journal rotate\n"},
		{"not windows", []string{"rotate"}, 1, "robotgo-mcp: ego-script-journal rotate: requires Windows\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runEgoScriptJournal(tc.args, &stdout, &stderr, Dependencies{})
			if code != tc.code || stdout.Len() != 0 || stderr.String() != tc.stderr {
				t.Fatalf("code=%d stdout=%q stderr=%q, want %d and %q", code, stdout.String(), stderr.String(), tc.code, tc.stderr)
			}
		})
	}
}

func TestEgoScriptJournalCommandOutput(t *testing.T) {
	for _, tc := range []struct {
		name, summary  string
		err            error
		code           int
		stdout, stderr string
	}{
		{"rotated", "archived native-jobs.20261209T120000Z.jsonl, retired 3 request keys", nil, 0,
			"robotgo-mcp: native-jobs.jsonl archived native-jobs.20261209T120000Z.jsonl, retired 3 request keys\n", ""},
		{"resumed", "resumed: retired 3 request keys", nil, 0, "robotgo-mcp: native-jobs.jsonl resumed: retired 3 request keys\n", ""},
		{"in use", "", errors.New("robotgo-mcp: native-jobs.jsonl is in use; stop the other instance or writer before starting"), 1, "",
			"robotgo-mcp: ego-script-journal rotate: native-jobs.jsonl is in use; stop the other instance or writer before starting\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := egoScriptJournalRotate
			t.Cleanup(func() { egoScriptJournalRotate = old })
			egoScriptJournalRotate = func(Dependencies) (string, error) { return tc.summary, tc.err }
			var stdout, stderr bytes.Buffer
			code := runEgoScriptJournal([]string{"rotate"}, &stdout, &stderr, Dependencies{})
			if code != tc.code || stdout.String() != tc.stdout || stderr.String() != tc.stderr {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
}
