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
	"strings"
	"testing"
)

func refuseJobs(t *testing.T, check func() error) *nativeJobs {
	t.Helper()
	m, err := openNativeJobs(t.Context(), filepath.Join(t.TempDir(), "journal"), func(context.Context, string, string) nativeExecution {
		return nativeExecution{Status: "succeeded"}
	})
	if err != nil {
		t.Fatal(err)
	}
	m.check = check
	return m
}

func TestWorkspaceCheckText(t *testing.T) {
	stopOK := func() (bool, error) { return false, nil }
	space := func(free uint64, err error) func() (uint64, error) {
		return func() (uint64, error) { return free, err }
	}
	pathErr := errors.New(`open C:\Users\someone\secret: access denied`)
	for _, tc := range []struct {
		name    string
		stopped func() (bool, error)
		space   func() (uint64, error)
		want    string // "" admits
	}{
		{"low space", stopOK, space(3<<20, nil),
			"native script refused: workspace free space too low (free 3.0 MiB, required 8 MiB)"},
		{"one byte short", stopOK, space(8<<20-1, nil),
			"native script refused: workspace free space too low (free 8.0 MiB, required 8 MiB)"},
		{"exactly the threshold", stopOK, space(8<<20, nil), ""},
		{"space unreadable", stopOK, space(0, pathErr),
			"native script refused: cannot read workspace free space"},
		{"stop file", func() (bool, error) { return true, nil }, space(1<<30, nil),
			"native script refused: stop file present"},
		{"stop unreadable", func() (bool, error) { return false, pathErr }, space(1<<30, nil),
			"native script refused: stop file state unreadable"},
		{"stop wins over space", func() (bool, error) { return true, nil }, space(0, pathErr),
			"native script refused: stop file present"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := NewWorkspaceCheck(tc.stopped, tc.space)()
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("err = %q, want admit", err.Error())
			case tc.want != "" && (err == nil || err.Error() != tc.want):
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if err != nil {
				if errors.Is(err, errNativeBusy) {
					t.Fatal("a named refusal must not match errNativeBusy")
				}
				if strings.ContainsAny(err.Error(), `\/`) || strings.Contains(err.Error(), "Users") {
					t.Fatalf("refusal leaks a path: %q", err.Error())
				}
			}
		})
	}
}

// The check admits exactly what the earlier boolean expression admitted.
func TestWorkspaceCheckMatchesOldReady(t *testing.T) {
	boom := errors.New("boom")
	for _, stopped := range []bool{false, true} {
		for _, stopErr := range []error{nil, boom} {
			for _, spaceErr := range []error{nil, boom} {
				for _, free := range []uint64{0, 8<<20 - 1, 8 << 20, 8<<20 + 1, 1 << 40} {
					old := stopErr == nil && !stopped && spaceErr == nil && free >= 8<<20
					got := NewWorkspaceCheck(
						func() (bool, error) { return stopped, stopErr },
						func() (uint64, error) { return free, spaceErr })() == nil
					if got != old {
						t.Errorf("stopped=%v stopErr=%v spaceErr=%v free=%d: check admits %v, old ready %v", stopped, stopErr, spaceErr, free, got, old)
					}
				}
			}
		}
	}
}

func TestStartRefusalsAreDistinct(t *testing.T) {
	deny := func(err error) func() error { return func() error { return err } }
	full := func(m *nativeJobs) {
		for i := range nativeJobLimit {
			m.jobs[fmt.Sprint("j", i)] = nativeJob{}
		}
	}
	for _, tc := range []struct {
		name  string
		check func() error
		setup func(*nativeJobs)
		want  string
	}{
		{"low space", deny(refuseLowSpace(3 << 20)), nil,
			"native script refused: workspace free space too low (free 3.0 MiB, required 8 MiB)"},
		{"space unreadable", deny(errRefuseSpaceUnreadable), nil,
			"native script refused: cannot read workspace free space"},
		{"stop file", deny(errRefuseStopped), nil,
			"native script refused: stop file present"},
		{"stop unreadable", deny(errRefuseStopUnreadable), nil,
			"native script refused: stop file state unreadable"},
		{"job log full", deny(nil), full,
			"native script refused: job log full (256 entries); stop the service, then run: robotgo-mcp.exe ego-script-journal rotate"},
		{"slot held", deny(nil), func(m *nativeJobs) { m.busy = true },
			"native script slot unavailable"},
		{"slot held and log full reports the slot", deny(nil), func(m *nativeJobs) { full(m); m.busy = true },
			"native script slot unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := refuseJobs(t, tc.check)
			if tc.setup != nil {
				tc.setup(m)
			}
			_, err := m.start("operator", "new", "fixture", 0)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if got := errors.Is(err, errNativeBusy); got != (tc.want == errNativeBusy.Error()) {
				t.Fatalf("errors.Is(err, errNativeBusy) = %v for %q", got, tc.want)
			}
			if len(m.jobs) > nativeJobLimit || (tc.setup == nil && len(m.jobs) != 0) {
				t.Fatalf("a refusal admitted a job: %d", len(m.jobs))
			}
		})
	}
}
