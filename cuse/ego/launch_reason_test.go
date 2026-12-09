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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// A launch failure is named by a fixed word, never by the error text.
func TestLaunchFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"file missing", &fs.PathError{Op: "fork/exec", Path: `C:\x\ego-browser.exe`, Err: fs.ErrNotExist}, "cli_missing"},
		{"lookup missing", &exec.Error{Name: "ego-browser.exe", Err: exec.ErrNotFound}, "cli_missing"},
		{"access denied", &fs.PathError{Op: "fork/exec", Path: `C:\x\ego-browser.exe`, Err: fs.ErrPermission}, "cli_start_failed"},
		{"anything else", errors.New("boom"), "cli_start_failed"},
	} {
		if got := launchFailure(tc.err); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Each way a native script can fail to start carries its own reason.
func TestNativeScriptNotStartedReason(t *testing.T) {
	dir := t.TempDir()
	noExec := filepath.Join(dir, "plain-file")
	if err := os.WriteFile(noExec, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		name string
		ctx  context.Context
		exe  string
		want string
	}{
		{"missing program", t.Context(), filepath.Join(dir, "no-such-dir", "ego-browser.exe"), "cli_missing"},
		{"not executable", t.Context(), noExec, "cli_start_failed"},
		{"relative path", t.Context(), "ego-browser.exe", "invalid_path"},
		{"cancelled before launch", cancelled, noExec, "canceled"},
	} {
		got := launchNativeScript(tc.ctx, tc.exe, nil, dir)
		if want := (nativeExecution{Status: "not_started", NotStartedReason: tc.want}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, want)
		}
	}
}

// ego_script_status shows the reason only for a not_started task.
func TestJobViewNotStartedReason(t *testing.T) {
	finished := time.Now().UTC()
	expires := finished.Add(time.Hour)
	view := func(state string) map[string]any {
		return jobView(nativeJob{
			nativeJobRecord: nativeJobRecord{ID: "job", Status: state},
			result:          nativeExecution{Status: state, NotStartedReason: "cli_missing"},
			finished:        finished, expires: expires,
		})
	}
	base := func(state string) map[string]any {
		return map[string]any{
			"job_id": "job", "state": state, "result_available": true, "slot_held": false,
			"finished_at": finished, "exit_code": (*int)(nil), "result_expires_at": expires,
			"stdout": "", "stderr": "", "stdout_truncated": false, "stderr_truncated": false,
			"artifacts_incomplete": false, "artifacts": []map[string]any{},
		}
	}
	want := base("not_started")
	want["not_started_reason"] = "cli_missing"
	if got := view("not_started"); !reflect.DeepEqual(got, want) {
		t.Errorf("not_started:\n got %#v\nwant %#v", got, want)
	}
	if got := view("failed"); !reflect.DeepEqual(got, base("failed")) {
		t.Errorf("failed must not carry a reason:\n got %#v", got)
	}
}

// A task cancelled before its launch was recorded is reported as canceled.
func TestNativeJobCancelledBeforeLaunchReason(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	path := filepath.Join(t.TempDir(), "jobs.jsonl")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	m := &nativeJobs{path: path, jobs: map[string]nativeJob{}}
	done := make(chan struct{})
	job := nativeJob{nativeJobRecord: nativeJobRecord{ID: "job", Status: "starting"}, stop: func() {}}
	m.jobs[job.ID] = job
	m.execute(ctx, job, "", done)
	got := m.jobs["job"]
	if got.Status != "not_started" || got.result.NotStartedReason != "canceled" {
		t.Fatalf("status=%s reason=%q", got.Status, got.result.NotStartedReason)
	}
}

// verify keeps a launch failure's word and tells a bridge that ran but did not
// exit cleanly apart from one that answered something other than ok.
func TestVerifyFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"missing program", launchError{reason: "cli_missing"}, "cli_missing"},
		{"wrapped start failure", fmt.Errorf("run: %w", launchError{reason: "cli_start_failed"}), "cli_start_failed"},
		{"bridge exit", errBridgeExit, "verify_exit"},
		{"bridge timeout", context.DeadlineExceeded, "verify_exit"},
		{"bad record", errBridgeRecord, "verify_failed"},
		{"reply not ok", nil, "verify_failed"},
	} {
		if got := verifyFailure(tc.err); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// A start failure still ends the stage as an exit error.
	if got := stageEnd(launchError{reason: "cli_missing"}); got != stageExitError {
		t.Errorf("stageEnd = %q", got)
	}
}

// ego_tabs reports the finer verify detail and audits the same word.
func TestSpaceRefusalVerifyDetail(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{launchError{reason: "cli_missing"}, "cli_missing"},
		{errBridgeExit, "verify_exit"},
	} {
		f := newDetailFixture(t)
		f.identity(identityFile, "b1", detailNonce1, 1)
		f.hook = func(p spacePacket) (*SpaceResult, error) {
			if p.Op == "verify" {
				return nil, tc.err
			}
			return nil, nil
		}
		if got := f.call(SpaceRequest{Op: "tabs"}); !reflect.DeepEqual(got, refusal(tc.want)) {
			t.Errorf("%s: %+v", tc.want, got)
		}
		if want := []string{"before_read|tabs|", "refused|tabs|" + tc.want}; !reflect.DeepEqual(f.guard.calls, want) {
			t.Errorf("%s: audit %q", tc.want, f.guard.calls)
		}
	}
}
