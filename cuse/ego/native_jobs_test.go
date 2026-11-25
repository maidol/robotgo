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
	"path/filepath"
	"testing"
	"time"
)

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
