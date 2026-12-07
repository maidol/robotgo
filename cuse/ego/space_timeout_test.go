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
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// Test limits keep the production order call < setup < navigation. A call that
// finishes between setup and navigation is what the old single deadline broke.
var testLimits = spaceLimits{call: 50 * time.Millisecond, setup: 100 * time.Millisecond, navigation: 200 * time.Millisecond}

const block = time.Duration(-1) // the fake bridge waits for its context to end

// limitSpace returns a Space whose fake bridge takes delay[op] for each op.
// The map may be changed between calls.
func limitSpace(dir string, delay map[string]time.Duration) *DedicatedSpace {
	s := newDedicatedSpace(dir, "boot", &controllerGuard{}, func(ctx context.Context, p spacePacket) (SpaceResult, error) {
		if d := delay[p.Op]; d == block {
			<-ctx.Done()
			return SpaceResult{}, ctx.Err()
		} else if d > 0 {
			select {
			case <-time.After(d):
			case <-ctx.Done():
				return SpaceResult{}, ctx.Err()
			}
		}
		if p.Op == "create" {
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
		}
		return SpaceResult{Status: "ok"}, nil
	})
	s.limits = testLimits
	return s
}

func pendingExists(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, pendingFile))
	return err == nil
}

var (
	reqNavigate = SpaceRequest{Op: "navigate", Tab: "p1", URL: "https://example.test/"}
	reqOpen     = SpaceRequest{Op: "open", Tab: "p1", URL: "https://example.test/"}
	reqFill     = SpaceRequest{Op: "fill", Tab: "p1", ID: "q", Text: "x"}
	reqRead     = SpaceRequest{Op: "read", Tab: "p1"}
)

// Case A: navigate takes longer than call and setup but less than navigation.
func TestSpaceNavigationOutlivesCallAndSetupLimits(t *testing.T) {
	dir := t.TempDir()
	s := limitSpace(dir, map[string]time.Duration{"navigate": 150 * time.Millisecond})
	got := s.Call(t.Context(), reqNavigate)
	if want := (SpaceResult{Status: "ok"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if pendingExists(dir) {
		t.Fatal("pending marker left after a completed navigation")
	}
}

func TestSpaceOperationLimitByClass(t *testing.T) {
	for _, tc := range []struct {
		name    string
		req     SpaceRequest
		want    SpaceResult
		pending bool
		min     time.Duration
		max     time.Duration
	}{
		{"fill keeps the call limit", reqFill, SpaceResult{Status: "outcome_unknown"}, true, 0, 150 * time.Millisecond},
		{"read keeps the call limit", reqRead, SpaceResult{Status: "denied", Reason: "timeout"}, false, 0, 150 * time.Millisecond},
		{"navigate gets the navigation limit", reqNavigate, SpaceResult{Status: "outcome_unknown"}, true, 150 * time.Millisecond, time.Second},
		{"open gets the navigation limit", reqOpen, SpaceResult{Status: "outcome_unknown"}, true, 150 * time.Millisecond, time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := limitSpace(dir, map[string]time.Duration{tc.req.Op: block})
			start := time.Now()
			got := s.Call(t.Context(), tc.req)
			elapsed := time.Since(start)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if pendingExists(dir) != tc.pending {
				t.Fatalf("pending marker present=%v, want %v", !tc.pending, tc.pending)
			}
			if elapsed < tc.min || elapsed > tc.max {
				t.Fatalf("took %v, want within [%v, %v]", elapsed, tc.min, tc.max)
			}
		})
	}
}

// Case B: a cold start that outlasts the call limit must not shorten the
// operation that follows it.
func TestSpaceColdStartDoesNotConsumeOperationLimit(t *testing.T) {
	cold := 70 * time.Millisecond // longer than call, shorter than setup
	for _, tc := range []struct {
		name  string
		req   SpaceRequest
		delay time.Duration
	}{
		{"fill right after a slow cold start", reqFill, 0},
		{"open right after a slow cold start", reqOpen, 150 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := limitSpace(dir, map[string]time.Duration{"create": cold, tc.req.Op: tc.delay})
			got := s.Call(t.Context(), tc.req)
			if want := (SpaceResult{Status: "ok"}); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if pendingExists(dir) {
				t.Fatal("pending marker left after a completed call")
			}
		})
	}
}

// Case C: the caller's own cancellation ends both segments and is not a deadline.
func TestSpaceParentCancellationKeepsOutcomeRules(t *testing.T) {
	for _, tc := range []struct {
		name    string
		req     SpaceRequest
		want    SpaceResult
		pending bool
	}{
		{"read is browser_or_guard", reqRead, SpaceResult{Status: "denied", Reason: "browser_or_guard"}, false},
		{"navigate stays unknown", reqNavigate, SpaceResult{Status: "outcome_unknown"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := limitSpace(dir, map[string]time.Duration{tc.req.Op: block})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			time.AfterFunc(20*time.Millisecond, cancel)
			got := s.Call(ctx, tc.req)
			if !reflect.DeepEqual(got, tc.want) || pendingExists(dir) != tc.pending {
				t.Fatalf("got %+v pending=%v, want %+v pending=%v", got, pendingExists(dir), tc.want, tc.pending)
			}
		})
	}
}

// A tabs call whose Space vanished runs setup and the second tabs with fresh
// segments: 40 + 70 + 40 ms is more than call and would not fit one 50 ms deadline.
func TestSpaceTabsRebuildGetsFreshSegments(t *testing.T) {
	dir := t.TempDir()
	const nonce = "1123456789abcdef0123456789abcdef"
	for name, data := range map[string]string{
		identityFile:          `{"boot":"boot","nonce":"0123456789abcdef0123456789abcdef","spaceId":31}`,
		temporaryIdentityFile: `{"boot":"boot","nonce":"` + nonce + `","spaceId":32}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var absent bool
	var tabsDelay, createDelay time.Duration
	s := newDedicatedSpace(dir, "boot", &controllerGuard{}, func(ctx context.Context, p spacePacket) (SpaceResult, error) {
		d := time.Duration(0)
		switch p.Op {
		case "tabs":
			d = tabsDelay
		case "create":
			d = createDelay
		}
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return SpaceResult{}, ctx.Err()
		}
		switch {
		case p.Op == "create":
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "33"}}, nil
		case (p.Op == "tabs" || p.Op == "verify") && p.spaceIdentity.ID == 32 && absent:
			return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
		}
		return SpaceResult{Status: "ok"}, nil
	})
	s.limits = testLimits
	if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" {
		t.Fatal(got)
	}
	absent, tabsDelay, createDelay = true, 40*time.Millisecond, 70*time.Millisecond
	got := s.Call(t.Context(), SpaceRequest{Op: "tabs"})
	if got.Status != "ok" || got.SpaceMode != "temporary" {
		t.Fatalf("got %+v", got)
	}
}

func TestSpaceLimitDefaultsAndOrder(t *testing.T) {
	s := newDedicatedSpace(t.TempDir(), "boot", &controllerGuard{}, nil)
	if want := (spaceLimits{call: callTimeout, setup: spaceSetupTimeout, navigation: navigationTimeout}); s.limits != want {
		t.Fatalf("got %+v, want %+v", s.limits, want)
	}
	if !(callTimeout < spaceSetupTimeout && spaceSetupTimeout < navigationTimeout) {
		t.Fatal("limits must satisfy call < setup < navigation")
	}
	for op, want := range map[string]time.Duration{
		"open": navigationTimeout, "navigate": navigationTimeout,
		"tabs": callTimeout, "new_tab": callTimeout, "read": callTimeout, "fill": callTimeout,
		"click": callTimeout, "scroll": callTimeout, "screenshot": callTimeout, "batch": callTimeout,
	} {
		if got := s.limits.of(op); got != want {
			t.Errorf("limit for %s = %v, want %v", op, got, want)
		}
	}
}

var gotoTimeout = regexp.MustCompile(`page\.goto\(p\.url, \{timeout:(\d+)\}\)`)

// The bridge's own goto timeout must leave room, inside the navigation limit,
// for the checks that follow the navigation.
func TestNavigationTimeoutsAreConsistent(t *testing.T) {
	src, err := os.ReadFile("space.mjs")
	if err != nil {
		t.Fatal(err)
	}
	m := gotoTimeout.FindSubmatch(src)
	if m == nil {
		t.Fatal("space.mjs: no page.goto(p.url, {timeout:N}) found")
	}
	ms, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(errors.Join(err, errors.New("space.mjs: unreadable goto timeout")))
	}
	gotoLimit := time.Duration(ms) * time.Millisecond
	if gotoLimit+10*time.Second > navigationTimeout {
		t.Fatalf("goto timeout %v leaves under 10s of the %v navigation limit", gotoLimit, navigationTimeout)
	}
	if gotoLimit <= callTimeout {
		t.Fatalf("goto timeout %v is not longer than the %v call limit, so slow pages still fail first", gotoLimit, callTimeout)
	}
}
