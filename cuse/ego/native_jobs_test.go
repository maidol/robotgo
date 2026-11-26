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
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartupNativeRecovery(t *testing.T) {
	const legacy = `{"ID":"job","Owner":"operator","RequestID":"first","Status":"starting"}` + "\n"
	const tracked = `{"ID":"job","Owner":"operator","RequestID":"first","Status":"starting","LaunchTracked":true}` + "\n"
	const dispatch = `{"Type":"launch_intent","TargetJobID":"job"}` + "\n"
	for _, tc := range []struct {
		name, input, decision, reason string
		fenced, invalid               bool
	}{
		{"clean", "", "", "", false, false},
		{"legacy", legacy, "kept_fenced", "legacy_admission", true, false},
		{"before dispatch", tracked, "released", "not_dispatched", false, false},
		{"after dispatch", tracked + dispatch, "kept_fenced", "dispatch_may_have_started", true, false},
		{"truncated dispatch", tracked + strings.TrimSuffix(dispatch, "\n"), "", "", false, true},
		{"duplicate dispatch", tracked + dispatch + dispatch, "", "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := os.CreateTemp(t.TempDir(), "journal")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if _, err := f.WriteString(tc.input); err != nil {
				t.Fatal(err)
			}
			var events []string
			log := func(jobID, decision, reason string) {
				events = append(events, jobID+" "+decision+" "+reason)
			}
			jobs, err := restoreNativeJournal(f, log)
			if tc.invalid {
				if !errors.Is(err, errNativeJournal) || len(events) != 0 {
					t.Fatalf("invalid journal: jobs=%v err=%v events=%v", jobs, err, events)
				}
				return
			}
			if err != nil || jobs["job"].fencesSlot() != tc.fenced {
				t.Fatalf("restore: jobs=%v err=%v", jobs, err)
			}
			want := ""
			if tc.decision != "" {
				want = "job " + tc.decision + " " + tc.reason
			}
			if strings.Join(events, ";") != want {
				t.Fatalf("events=%v, want %q", events, want)
			}
			b, err := os.ReadFile(f.Name())
			if err != nil {
				t.Fatal(err)
			}
			if tc.decision != "released" {
				if string(b) != tc.input {
					t.Fatal("journal changed without an automatic recovery")
				}
				return
			}
			if jobs["job"].Status != "outcome_unknown" || !strings.Contains(string(b), `"Type":"startup_recovery"`) {
				t.Fatal("release must be recorded without changing the original outcome")
			}
			events = nil
			jobs, err = restoreNativeJournal(f, log)
			after, readErr := os.ReadFile(f.Name())
			if err != nil || readErr != nil || jobs["job"].fencesSlot() || len(events) != 0 || string(after) != string(b) {
				t.Fatalf("second startup not idempotent: err=%v readErr=%v events=%v", err, readErr, events)
			}
		})
	}
}

type recoverySyncError struct{ *os.File }

func (recoverySyncError) Sync() error { return io.ErrClosedPipe }

func TestStartupNativeRecoveryDoesNotReleaseBeforeSync(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "journal")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	const tracked = `{"ID":"job","Owner":"operator","RequestID":"first","Status":"starting","LaunchTracked":true}` + "\n"
	if _, err := f.WriteString(tracked); err != nil {
		t.Fatal(err)
	}
	log := func(_, _, _ string) { t.Error("logged release despite failed sync") }
	for _, attempt := range []string{"append recovery", "replay unflushed recovery"} {
		if jobs, err := restoreNativeJournal(recoverySyncError{f}, log); jobs != nil || !errors.Is(err, errNativeJournal) {
			t.Fatalf("%s: jobs=%v err=%v", attempt, jobs, err)
		}
	}
}

func TestNativeLaunchIsJournaledBeforeRunner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal")
	seen := make(chan bool, 1)
	m, err := openNativeJobs(t.Context(), path, func(_ context.Context, id, _ string) nativeExecution {
		jobs, err := readNativeJobs(path)
		seen <- err == nil && jobs[id].launchIntent
		return nativeExecution{Status: "succeeded"}
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := m.start("operator", "first", "fixture", 0)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-job.done:
		if !<-seen {
			t.Fatal("runner called before writing launch intent")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not finish")
	}
}

func TestApplyNativeRecoveryPreservesOutcome(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal")
	const admitted = `{"ID":"job","Owner":"operator","RequestID":"first","Status":"starting"}` + "\n"
	if err := os.WriteFile(path, []byte(admitted), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	proof := nativeRecoveryProof{Operator: "operator", EffectReview: "read-only", Reason: "reviewed", Verifier: "fixture", EvidenceSHA256: strings.Repeat("a", 64)}
	denied := func() (nativeRecoveryProof, error) { return proof, errors.New("host still live") }
	if err := applyNativeRecovery(f, "job", denied); err == nil {
		t.Fatal("recovered despite failed verification")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != admitted {
		t.Fatal("rejected recovery changed journal", err)
	}
	if err := ApplyAdministratorNativeRecovery(f, "job", "operator", "read-only", "reviewed", func() (string, error) {
		return "no_candidates_observed", nil
	}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || strings.Count(string(b), "manual_recovery") != 1 || !strings.Contains(string(b), "windows-administrator-attestation-v1") {
		t.Fatal("expected one recovery record", err)
	}
	if err := applyNativeRecovery(f, "job", denied); err != nil {
		t.Fatal("already recovered job should not re-verify", err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(b) {
		t.Fatal("repeat changed journal", err)
	}
	state, fenced, err := InspectNativeScriptJournal(strings.NewReader(string(b)), "job")
	if err != nil || state != "outcome_unknown" || fenced {
		t.Fatalf("state = %q, fenced = %v, error = %v", state, fenced, err)
	}
	second := strings.ReplaceAll(strings.ReplaceAll(admitted, `"job"`, `"second"`), `"first"`, `"second"`)
	for _, corrupt := range []string{strings.TrimSuffix(string(b), "\n"), strings.Replace(string(b), admitted, strings.Replace(admitted, `"operator"`, `"other"`, 1), 1), string(b) + strings.TrimPrefix(string(b), admitted)} {
		if _, err := readNativeJobRecords(strings.NewReader(corrupt)); err == nil {
			t.Fatal("accepted incomplete, mismatched, or duplicate recovery")
		}
	}
	jobs, err := readNativeJobRecords(strings.NewReader(string(b) + second))
	if err != nil || jobs["job"].fencesSlot() || !jobs["second"].fencesSlot() {
		t.Fatal("new admission did not preserve separate old and new fence states", err)
	}
}

func TestInspectNativeScriptJournal(t *testing.T) {
	const admitted = `{"ID":"job","Owner":"private-owner","RequestID":"private-request","Status":"starting"}` + "\n"
	for _, tc := range []struct {
		name, journal, id, state string
		fenced, wantError        bool
	}{
		{"unresolved", admitted, "job", "outcome_unknown", true, false},
		{"terminal", admitted + strings.Replace(admitted, `"starting"`, `"succeeded"`, 1), "job", "succeeded", false, false},
		{"missing", admitted, "other", "", false, true},
		{"truncated", strings.TrimSuffix(admitted, "\n"), "job", "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, fenced, err := InspectNativeScriptJournal(strings.NewReader(tc.journal), tc.id)
			if (err != nil) != tc.wantError || state != tc.state || fenced != tc.fenced {
				t.Fatalf("state = %q, fenced = %v, error = %v", state, fenced, err)
			}
		})
	}
}

func TestNativeJobsCancelRetainsFence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.jsonl")
	entered := make(chan struct{})
	m, err := openNativeJobs(t.Context(), path, func(ctx context.Context, _, _ string) nativeExecution {
		close(entered)
		<-ctx.Done()
		return nativeExecution{Status: "succeeded"} // A late receipt must not override cancellation.
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := m.start("operator", "first", "fixture", 0)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("runner not called")
	}
	if _, ok := m.cancel("other", job.ID); ok {
		t.Fatal("wrong owner cancelled the job")
	}
	if stopping, ok := m.cancel("operator", job.ID); !ok || stopping.Status != "stopping" {
		t.Fatalf("cancel = %v, %v", stopping, ok)
	}
	select {
	case <-job.done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not release the worker")
	}
	if stopped, ok := m.status("operator", job.ID); !ok || stopped.Status != "outcome_unknown" {
		t.Fatalf("final = %v, %v", stopped, ok)
	}
}

func TestNativeJobsAdmissionAndRecovery(t *testing.T) {
	for _, terminal := range []string{"succeeded", "outcome_unknown"} {
		t.Run(terminal, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "jobs.jsonl")
			entered := make(chan struct{}, 2)
			release := make(chan struct{})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			run := func(ctx context.Context, _, _ string) nativeExecution {
				entered <- struct{}{}
				select {
				case <-release:
					return nativeExecution{Status: terminal}
				case <-ctx.Done():
					return nativeExecution{Status: "outcome_unknown"}
				}
			}
			m, err := openNativeJobs(ctx, path, run)
			if err != nil {
				t.Fatal(err)
			}
			job, err := m.start("operator", "first", "fixture", 0)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("runner not called")
			}
			// Read the real journal as crash recovery would, before the worker exits.
			recovered, err := readNativeJobs(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := recovered[job.ID].Status; got != "outcome_unknown" {
				t.Fatalf("recovered in-flight status = %q", got)
			}
			if same, err := m.start("operator", "first", "fixture", 120); err != nil || same.ID != job.ID {
				t.Fatalf("retry = %v, %v", same, err)
			}
			if _, err := m.start("operator", "first", "other", 0); !errors.Is(err, errNativeConflict) {
				t.Fatalf("changed request: %v", err)
			}
			if _, err := m.start("operator", "second", "fixture", 0); !errors.Is(err, errNativeBusy) {
				t.Fatalf("active slot: %v", err)
			}
			if _, ok := m.status("another operator", job.ID); ok {
				t.Fatal("wrong owner can see the job")
			}
			close(release)
			select {
			case <-job.done:
			case <-time.After(5 * time.Second):
				t.Fatal("worker did not finish")
			}
			m, err = openNativeJobs(ctx, path, run)
			if err != nil {
				t.Fatal(err)
			}
			if same, err := m.start("operator", "first", "fixture", 0); err != nil || same.ID != job.ID || same.Status != terminal {
				t.Fatalf("retry after restart = %v, %v", same, err)
			}
			second, err := m.start("operator", "second", "fixture", 0)
			if terminal == "outcome_unknown" {
				if !errors.Is(err, errNativeBusy) {
					t.Fatalf("unknown execution must retain slot: %v", err)
				}
				select {
				case <-entered:
					t.Fatal("unknown job was replayed or another job was started")
				default:
				}
			} else {
				if err != nil {
					t.Fatalf("confirmed result must release slot: %v", err)
				}
				select {
				case <-second.done:
				case <-time.After(5 * time.Second):
					t.Fatal("second worker did not finish")
				}
			}
		})
	}
}
