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
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// gatedRunner ignores cancellation on purpose: the test decides when each
// call returns and with which status, so a late receipt can be simulated.
type gatedRunner struct {
	calls   atomic.Int32
	entered chan struct{}
	release chan string
}

func newGatedRunner() *gatedRunner {
	return &gatedRunner{entered: make(chan struct{}, 4), release: make(chan string)}
}

func (g *gatedRunner) run(context.Context, string, string) nativeExecution {
	g.calls.Add(1)
	g.entered <- struct{}{}
	return nativeExecution{Status: <-g.release}
}

func waitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal(what)
	}
}

// slotHeld rejects a missing or non-boolean field; absence is not false.
func slotHeld(t *testing.T, view map[string]any) bool {
	t.Helper()
	held, ok := view["slot_held"].(bool)
	if !ok {
		t.Fatalf("slot_held missing or not bool: %#v", view["slot_held"])
	}
	return held
}

func TestNativeJobViewSlotHeld(t *testing.T) {
	for _, tc := range []struct {
		state    string
		released bool
		want     bool
	}{
		{"starting", false, true},
		{"running", false, true},
		{"stopping", false, true},
		{"not_started", false, false},
		{"succeeded", false, false},
		{"failed", false, false},
		{"outcome_unknown", false, true},
		{"outcome_unknown", true, false}, // released by recovery, state stays unknown
	} {
		view := jobView(nativeJob{nativeJobRecord: nativeJobRecord{ID: "job", Status: tc.state, fenceReleased: tc.released}})
		if got := slotHeld(t, view); got != tc.want || view["state"] != tc.state {
			t.Errorf("%s released=%v: state=%v slot_held=%v, want %v", tc.state, tc.released, view["state"], got, tc.want)
		}
	}
}

func TestNativeCancelSlotAdmission(t *testing.T) {
	for _, late := range []string{"not_started", "succeeded"} {
		t.Run(late, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "jobs.jsonl")
			g := newGatedRunner()
			m, err := openNativeJobs(t.Context(), path, g.run)
			if err != nil {
				t.Fatal(err)
			}
			s := NativeService{jobs: m}
			a, err := s.Start("operator", "a", "fixture", 0)
			if err != nil {
				t.Fatal(err)
			}
			if !slotHeld(t, a) {
				t.Fatalf("new job must hold the slot: %v", a)
			}
			id := a["job_id"].(string)
			waitSignal(t, g.entered, "runner not called")

			// A cancel receipt is not a release.
			stopping, err := s.Cancel("operator", id)
			if err != nil || stopping["state"] != "stopping" || !slotHeld(t, stopping) {
				t.Fatalf("cancel receipt = %v, %v", stopping, err)
			}
			if _, err := s.Start("operator", "b", "fixture", 0); !errors.Is(err, errNativeBusy) {
				t.Fatalf("new key while stopping: %v", err)
			}
			if same, err := s.Start("operator", "a", "fixture", 0); err != nil || same["job_id"] != id || !slotHeld(t, same) {
				t.Fatalf("same key = %v, %v", same, err)
			}
			if _, err := s.Start("operator", "a", "changed", 0); !errors.Is(err, errNativeConflict) {
				t.Fatalf("same key, different source: %v", err)
			}
			// Another owner gets exactly the not-found answer, with no job fields.
			for name, call := range map[string]func(string, string) (map[string]any, error){"status": s.Status, "cancel": s.Cancel} {
				_, missing := call("operator", "no-such-job")
				view, err := call("intruder", id)
				if err == nil || missing == nil || err.Error() != missing.Error() || view != nil {
					t.Fatalf("%s by another owner = %v, %v; missing job = %v", name, view, err, missing)
				}
			}

			g.release <- late
			job, _ := m.status("operator", id)
			waitSignal(t, job.done, "worker did not finish")
			wantState, wantHeld := "not_started", false
			if late == "succeeded" {
				wantState, wantHeld = "outcome_unknown", true // a late success cannot override cancellation
			}
			final, err := s.Status("operator", id)
			if err != nil || final["state"] != wantState || slotHeld(t, final) != wantHeld {
				t.Fatalf("after late %s: %v, %v", late, final, err)
			}

			// Repeating cancel writes nothing and changes nothing.
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			again, err := s.Cancel("operator", id)
			if err != nil || again["state"] != wantState || slotHeld(t, again) != wantHeld {
				t.Fatalf("repeated cancel = %v, %v", again, err)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("repeated cancel wrote to the journal: %d -> %d bytes, %v", len(before), len(after), err)
			}

			b, err := s.Start("operator", "b", "fixture", 0)
			if late == "succeeded" {
				if !errors.Is(err, errNativeBusy) {
					t.Fatalf("unknown job must keep the slot: %v", err)
				}
			} else {
				if err != nil {
					t.Fatalf("released slot must admit a new key: %v", err)
				}
				waitSignal(t, g.entered, "second runner not called")
				bid := b["job_id"].(string)
				viewA, errA := s.Status("operator", id)
				viewB, errB := s.Status("operator", bid)
				if errA != nil || errB != nil || slotHeld(t, viewA) || !slotHeld(t, viewB) {
					t.Fatalf("A=%v B=%v (%v, %v): only B may hold the slot", viewA, viewB, errA, errB)
				}
				if _, err := s.Start("operator", "c", "fixture", 0); !errors.Is(err, errNativeBusy) {
					t.Fatalf("A released but B holds the slot: %v", err)
				}
				g.release <- "succeeded"
				jb, _ := m.status("operator", bid)
				waitSignal(t, jb.done, "second worker did not finish")
			}

			// A manager rereading the same journal reports the same ownership.
			reopened, err := openNativeJobs(t.Context(), path, g.run)
			if err != nil {
				t.Fatal(err)
			}
			r := NativeService{jobs: reopened}
			view, err := r.Status("operator", id)
			if err != nil || view["state"] != wantState || slotHeld(t, view) != wantHeld {
				t.Fatalf("after reopen: %v, %v", view, err)
			}
			wantCalls := int32(1)
			if late == "not_started" {
				wantCalls = 2 // job A plus job B, never a replay of A
			}
			if got := g.calls.Load(); got != wantCalls {
				t.Fatalf("runner calls = %d, want %d", got, wantCalls)
			}
		})
	}
}
