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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// retiredDone is a finished legacy task: admitted, then succeeded.
func retiredDone(id, owner, request string) string {
	return fmt.Sprintf(`{"ID":%q,"Owner":%q,"RequestID":%q,"Status":"starting"}`+"\n"+
		`{"ID":%q,"Owner":%q,"RequestID":%q,"Status":"succeeded"}`+"\n", id, owner, request, id, owner, request)
}

// retiredRotate rotates journal and returns the successor's text.
func retiredRotate(t *testing.T, journal string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	n, err := RotateNativeScriptJournal(strings.NewReader(journal), &out)
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	return out.String(), n
}

// retiredOpen loads journal text as a manager whose runner counts calls.
func retiredOpen(t *testing.T, journal string, runs *atomic.Int32) *nativeJobs {
	t.Helper()
	path := filepath.Join(t.TempDir(), "journal")
	if err := os.WriteFile(path, []byte(journal), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := openNativeJobs(t.Context(), path, func(context.Context, string, string) nativeExecution {
		runs.Add(1)
		return nativeExecution{Status: "succeeded"}
	})
	if err != nil {
		t.Fatalf("open rotated journal: %v", err)
	}
	return m
}

func retiredStartAndWait(t *testing.T, m *nativeJobs, owner, request string) error {
	t.Helper()
	job, err := m.start(owner, request, "export {};", 5)
	if err == nil {
		<-job.done
	}
	return err
}

func TestRotateNativeJournalLineFormat(t *testing.T) {
	got, n := retiredRotate(t, retiredDone("j1", "o", "r1"))
	want := `{"Type":"retired_key","Version":1,"KeySHA256":"e3f8691336fc3ae90390a02ad7fa18fa63705b7416a1fca9ee948b1af9e039e9"}` + "\n"
	if got != want || n != 1 {
		t.Fatalf("rotated journal %q (n=%d), want %q", got, n, want)
	}
}

func TestRotatedKeyIsRefusedAndUncounted(t *testing.T) {
	var old strings.Builder
	for i := range nativeJobLimit {
		old.WriteString(retiredDone(fmt.Sprintf("j%d", i), "o", fmt.Sprintf("r%d", i)))
	}
	if _, _, err := readNativeJournal(strings.NewReader(old.String())); err != nil {
		t.Fatalf("full journal must still load: %v", err)
	}
	next, n := retiredRotate(t, old.String())
	if n != nativeJobLimit {
		t.Fatalf("retired %d keys, want %d", n, nativeJobLimit)
	}
	var runs atomic.Int32
	m := retiredOpen(t, next, &runs)
	if _, err := m.start("o", "r7", "export {};", 5); !errors.Is(err, ErrNativeRetired) {
		t.Fatalf("retired key: err=%v, want ErrNativeRetired", err)
	}
	if runs.Load() != 0 || len(m.jobs) != 0 {
		t.Fatalf("retired key ran or was admitted: runs=%d jobs=%d", runs.Load(), len(m.jobs))
	}
	if err := retiredStartAndWait(t, m, "o", "fresh"); err != nil {
		t.Fatalf("new key after rotating a full journal: %v", err)
	}
	if err := retiredStartAndWait(t, m, "other", "r7"); err != nil {
		t.Fatalf("same request ID under another owner: %v", err)
	}
	if runs.Load() != 2 {
		t.Fatalf("runs=%d, want 2", runs.Load())
	}
}

func TestRotateNativeJournalInheritsRetiredKeys(t *testing.T) {
	first, _ := retiredRotate(t, retiredDone("j1", "o", "r1"))
	second, n := retiredRotate(t, first+retiredDone("j2", "o", "r2"))
	if n != 2 {
		t.Fatalf("second rotation retired %d keys, want 2", n)
	}
	var runs atomic.Int32
	m := retiredOpen(t, second, &runs)
	for _, request := range []string{"r1", "r2"} {
		if _, err := m.start("o", request, "export {};", 5); !errors.Is(err, ErrNativeRetired) {
			t.Fatalf("%s after two rotations: err=%v", request, err)
		}
	}
	if runs.Load() != 0 {
		t.Fatalf("runs=%d, want 0", runs.Load())
	}
}

func TestRotateNativeJournalRefusesFencedJobs(t *testing.T) {
	const tracked = `{"ID":"%s","Owner":"o","RequestID":"%s","Status":"starting","LaunchTracked":true}` + "\n"
	const dispatch = `{"Type":"launch_intent","TargetJobID":"%s"}` + "\n"
	// Each fenced job ends its task before the next is admitted, as the
	// loader requires; only the last one stays fenced.
	for _, tc := range []struct{ name, journal, want string }{
		{"legacy", retiredDone("j1", "o", "r1") + `{"ID":"j2","Owner":"o","RequestID":"r2","Status":"starting"}` + "\n",
			"native script journal rotation refused: still fencing the slot: j2; inspect and recover each job first"},
		{"after dispatch", fmt.Sprintf(tracked+dispatch, "j3", "r3", "j3"),
			"native script journal rotation refused: still fencing the slot: j3; inspect and recover each job first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			n, err := RotateNativeScriptJournal(strings.NewReader(tc.journal), &out)
			if err == nil || err.Error() != tc.want || n != 0 || out.Len() != 0 {
				t.Fatalf("err=%v n=%d out=%q, want refusal %q and nothing written", err, n, out.String(), tc.want)
			}
		})
	}
}

func TestRotateNativeJournalAllowsReleasedJob(t *testing.T) {
	const tracked = `{"ID":"j1","Owner":"o","RequestID":"r1","Status":"starting","LaunchTracked":true}` + "\n"
	f, err := os.CreateTemp(t.TempDir(), "journal")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(tracked); err != nil {
		t.Fatal(err)
	}
	if _, err := restoreNativeJournal(f, nil); err != nil { // records startup_recovery
		t.Fatal(err)
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	next, n := retiredRotate(t, string(b))
	if n != 1 {
		t.Fatalf("released job: retired %d keys, want 1", n)
	}
	var runs atomic.Int32
	if _, err := retiredOpen(t, next, &runs).start("o", "r1", "export {};", 5); !errors.Is(err, ErrNativeRetired) {
		t.Fatalf("released job's key: err=%v", err)
	}
}

func TestRotateNativeJournalEmptyAndInvalid(t *testing.T) {
	next, n := retiredRotate(t, "")
	if next != "" || n != 0 {
		t.Fatalf("empty journal: %q n=%d", next, n)
	}
	var out bytes.Buffer
	truncated := strings.TrimSuffix(retiredDone("j1", "o", "r1"), "\n")
	if n, err := RotateNativeScriptJournal(strings.NewReader(truncated), &out); !errors.Is(err, errNativeJournal) || n != 0 || out.Len() != 0 {
		t.Fatalf("truncated journal: n=%d err=%v out=%q", n, err, out.String())
	}
}

func TestNativeJournalRetiredLineRules(t *testing.T) {
	first, _ := retiredRotate(t, retiredDone("j1", "o", "r1"))
	for name, journal := range map[string]string{
		"after a job":          retiredDone("j2", "o", "r2") + first,
		"bad hash":             `{"Type":"retired_key","Version":1,"KeySHA256":"zz"}` + "\n",
		"unknown version":      strings.Replace(first, `"Version":1`, `"Version":2`, 1),
		"admits a retired key": first + retiredDone("j9", "o", "r1"),
	} {
		if _, _, err := readNativeJournal(strings.NewReader(journal)); !errors.Is(err, errNativeJournal) {
			t.Errorf("%s: err=%v, want errNativeJournal", name, err)
		}
	}
	// A binary without the retired_key branch sends the line here and must
	// refuse it, so an old binary cannot start on a rotated journal.
	if replayNativeRecovery(map[string]nativeJobRecord{}, []byte(strings.TrimSuffix(first, "\n"))) {
		t.Fatal("recovery replay accepted a retired_key line")
	}
}
