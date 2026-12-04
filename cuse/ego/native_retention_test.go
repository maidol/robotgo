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
	"path/filepath"
	"testing"
	"time"
)

// retentionJobs returns a manager whose runner finishes at once with result.
func retentionJobs(t *testing.T, ttl time.Duration, result nativeExecution) *nativeJobs {
	t.Helper()
	m, err := openNativeJobs(t.Context(), filepath.Join(t.TempDir(), "jobs.jsonl"),
		func(context.Context, string, string) nativeExecution { return result })
	if err != nil {
		t.Fatal(err)
	}
	if ttl != 0 {
		m.resultTTL = ttl
	}
	return m
}

func runRetained(t *testing.T, m *nativeJobs, key string) string {
	t.Helper()
	job, err := m.start("operator", key, "fixture", 0)
	if err != nil {
		t.Fatal(err)
	}
	waitSignal(t, job.done, "worker did not finish")
	return job.ID
}

// age moves a finished job into the past without recomputing its lifetime.
func age(m *nativeJobs, id string, by time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job := m.jobs[id]
	job.finished, job.expires = job.finished.Add(-by), job.expires.Add(-by)
	m.jobs[id] = job
}

// seed inserts a finished job, bypassing admission so budgets can be exceeded.
func seed(m *nativeJobs, id string, ago time.Duration, a nativeArtifact) {
	m.mu.Lock()
	defer m.mu.Unlock()
	finished := time.Now().UTC().Add(-ago)
	m.jobs[id] = nativeJob{
		nativeJobRecord: nativeJobRecord{ID: id, Owner: "operator", RequestID: "key-" + id, Status: "succeeded"},
		finished:        finished,
		expires:         finished.Add(m.resultTTL),
		result:          nativeExecution{Status: "succeeded", Stdout: "out-" + id, artifacts: []nativeArtifact{a}},
	}
}

func retentionView(t *testing.T, m *nativeJobs, id string) map[string]any {
	t.Helper()
	view, err := (&NativeService{jobs: m}).Status("operator", id)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

// wantKept asserts that a job still serves its artifact and is not marked.
func wantKept(t *testing.T, m *nativeJobs, id string) {
	t.Helper()
	view := retentionView(t, m, id)
	if _, marked := view["artifacts_evicted"]; marked {
		t.Errorf("%s: unexpected artifacts_evicted", id)
	}
	if _, err := (&NativeService{jobs: m}).Artifact("operator", id, 0, 0); err != nil {
		t.Errorf("%s: artifact lost: %v", id, err)
	}
}

func TestNativeRetention(t *testing.T) {
	small := newNativeArtifact("small.bin", []byte("small"))
	thirty := newNativeArtifact("thirty.bin", make([]byte, 30<<20))
	twentyFive := newNativeArtifact("twentyfive.bin", make([]byte, 25<<20))
	done := nativeExecution{Status: "succeeded", Stdout: "kept", artifacts: []nativeArtifact{small}}

	t.Run("default", func(t *testing.T) {
		m := retentionJobs(t, 0, done)
		job, _ := m.status("operator", runRetained(t, m, "a"))
		if got := job.expires.Sub(job.finished); got != 30*time.Minute {
			t.Fatalf("lifetime = %v", got)
		}
	})

	for _, tc := range []struct {
		name      string
		ttl, ago  time.Duration
		available bool
	}{
		{"long", 2 * time.Hour, time.Hour, true},
		{"short", time.Minute, 2 * time.Minute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := retentionJobs(t, tc.ttl, done)
			id := runRetained(t, m, "a")
			job, _ := m.status("operator", id)
			if got := job.expires.Sub(job.finished); got != tc.ttl {
				t.Fatalf("lifetime = %v, want %v", got, tc.ttl)
			}
			age(m, id, tc.ago)
			view := retentionView(t, m, id)
			if view["result_available"] != tc.available {
				t.Fatalf("result_available = %v", view["result_available"])
			}
			_, err := (&NativeService{jobs: m}).Artifact("operator", id, 0, 0)
			if tc.available && (view["stdout"] != "kept" || err != nil) {
				t.Fatalf("stdout=%v artifact error=%v", view["stdout"], err)
			}
			if !tc.available && err == nil {
				t.Fatal("expired artifact was served")
			}
		})
	}

	t.Run("evict_oldest_only", func(t *testing.T) {
		m := retentionJobs(t, 24*time.Hour, done)
		seed(m, "h3", 3*time.Hour, thirty)
		seed(m, "h2", 2*time.Hour, thirty)
		seed(m, "h1", time.Hour, thirty)
		seed(m, "m40", 40*time.Minute, thirty)
		runRetained(t, m, "new")
		view := retentionView(t, m, "h3")
		if view["artifacts_evicted"] != true || view["stdout"] != "out-h3" || len(view["artifacts"].([]map[string]any)) != 0 {
			t.Fatalf("oldest: evicted=%v stdout=%v artifacts=%v", view["artifacts_evicted"], view["stdout"], view["artifacts"])
		}
		for _, id := range []string{"h2", "h1", "m40"} {
			wantKept(t, m, id)
		}
	})

	t.Run("within_floor_refused", func(t *testing.T) {
		m := retentionJobs(t, 24*time.Hour, done)
		ids := []string{"m29", "m20", "m10", "m0"}
		for i, id := range ids {
			seed(m, id, []time.Duration{29 * time.Minute, 20 * time.Minute, 10 * time.Minute, 0}[i], thirty)
		}
		if _, err := m.start("operator", "new", "fixture", 0); !errors.Is(err, errNativeBusy) {
			t.Fatalf("start: %v", err)
		}
		for _, id := range ids {
			wantKept(t, m, id)
		}
	})

	t.Run("mixed_refused", func(t *testing.T) {
		m := retentionJobs(t, 24*time.Hour, done)
		seed(m, "old", 40*time.Minute, thirty)
		for i := range 4 {
			seed(m, fmt.Sprint("recent", i), time.Duration(i)*time.Minute, twentyFive)
		}
		if _, err := m.start("operator", "new", "fixture", 0); !errors.Is(err, errNativeBusy) {
			t.Fatalf("start: %v", err)
		}
		wantKept(t, m, "old")
	})

	t.Run("replay_does_not_evict", func(t *testing.T) {
		m := retentionJobs(t, 24*time.Hour, done)
		first := runRetained(t, m, "first")
		ids := []string{"h4", "h3", "h2", "h1"}
		for i, id := range ids {
			seed(m, id, time.Duration(4-i)*time.Hour, thirty)
		}
		if same, err := m.start("operator", "first", "fixture", 0); err != nil || same.ID != first {
			t.Fatalf("replay: %v %v", same.ID, err)
		}
		if _, err := m.start("operator", "first", "other", 0); !errors.Is(err, errNativeConflict) {
			t.Fatalf("conflict: %v", err)
		}
		for _, id := range ids {
			wantKept(t, m, id)
		}
	})

	t.Run("evicted_artifact_read", func(t *testing.T) {
		m := retentionJobs(t, 24*time.Hour, done)
		for i, id := range []string{"h4", "h3", "h2", "h1"} {
			seed(m, id, time.Duration(4-i)*time.Hour, thirty)
		}
		runRetained(t, m, "new")
		_, err := (&NativeService{jobs: m}).Artifact("operator", "h4", 0, 0)
		if err == nil || err.Error() != "native script artifact not found" {
			t.Fatalf("evicted read: %v", err)
		}
	})

	t.Run("expires_at", func(t *testing.T) {
		m := retentionJobs(t, 2*time.Hour, done)
		id := runRetained(t, m, "a")
		view := retentionView(t, m, id)
		expires, ok := view["result_expires_at"].(time.Time)
		finished, ok2 := view["finished_at"].(time.Time)
		if !ok || !ok2 || expires.Sub(finished) != 2*time.Hour || expires.Location() != time.UTC {
			t.Fatalf("finished=%v expires=%v", view["finished_at"], view["result_expires_at"])
		}
		age(m, id, 3*time.Hour)
		if _, present := retentionView(t, m, id)["result_expires_at"]; present {
			t.Fatal("expired result still reports result_expires_at")
		}
	})
}
