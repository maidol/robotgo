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
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const (
	detailNonce1 = "11111111111111111111111111111111"
	detailNonce2 = "22222222222222222222222222222222"
)

// detailGuard records every audit call as "phase|operation|control" and can
// fail chosen phases.
type detailGuard struct {
	calls []string
	fail  map[string]error
}

func (g *detailGuard) Stopped() (bool, error) { return false, nil }

func (g *detailGuard) Record(phase, operation, control string, _ time.Duration) error {
	g.calls = append(g.calls, phase+"|"+operation+"|"+control)
	return g.fail[phase]
}

type detailFixture struct {
	t     *testing.T
	dir   string
	guard *detailGuard
	// hook runs first for every bridge call; a non-nil result replaces the default reply.
	hook  func(p spacePacket) (*SpaceResult, error)
	space *DedicatedSpace
}

func newDetailFixture(t *testing.T) *detailFixture {
	f := &detailFixture{t: t, dir: t.TempDir(), guard: &detailGuard{fail: map[string]error{}}}
	f.space = newDedicatedSpace(f.dir, "b1", f.guard, func(_ context.Context, p spacePacket) (SpaceResult, error) {
		if f.hook != nil {
			if r, err := f.hook(p); r != nil || err != nil {
				if r == nil {
					return SpaceResult{}, err
				}
				return *r, err
			}
		}
		switch p.Op {
		case "create":
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
		case "recover":
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "7"}}, nil
		}
		return SpaceResult{Status: "ok"}, nil
	})
	return f
}

func (f *detailFixture) identity(name, boot, nonce string, id uint64) {
	f.t.Helper()
	b := fmt.Sprintf(`{"boot":%q,"nonce":%q,"spaceId":%d}`, boot, nonce, id)
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(b), 0600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *detailFixture) call(r SpaceRequest) SpaceResult {
	f.t.Helper()
	f.guard.calls = nil
	return f.space.Call(f.t.Context(), r)
}

// withTemporary saves an original and a temporary Space, then lets the first
// tabs call adopt them.
func (f *detailFixture) withTemporary() {
	f.t.Helper()
	f.identity(identityFile, "b1", detailNonce1, 1)
	f.identity(temporaryIdentityFile, "b1", detailNonce2, 2)
	if got := f.call(SpaceRequest{Op: "tabs"}); got.Status != "ok" {
		f.t.Fatal(got)
	}
}

var absentReply = &SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}

// onceAbsent makes the next tabs call report the Space gone after running mutate.
func (f *detailFixture) onceAbsent(mutate func()) {
	fired := false
	f.hook = func(p spacePacket) (*SpaceResult, error) {
		if p.Op == "tabs" && !fired {
			fired = true
			mutate()
			return absentReply, nil
		}
		return nil, nil
	}
}

// unreadable saves a valid identity the process may not open.
func (f *detailFixture) unreadable(name string) {
	f.t.Helper()
	if os.Geteuid() == 0 {
		f.t.Skip("root can open any file")
	}
	f.identity(name, "b1", detailNonce2, 2)
	if err := os.Chmod(filepath.Join(f.dir, name), 0); err != nil {
		f.t.Fatal(err)
	}
}

func refusal(detail string) SpaceResult {
	return SpaceResult{Status: "denied", Reason: "space_unavailable", Detail: detail}
}

func TestSpaceRefusalDetail(t *testing.T) {
	tabs := SpaceRequest{Op: "tabs"}
	open := SpaceRequest{Op: "open", Tab: "p1", URL: "https://example.test/"}
	for _, tc := range []struct {
		name  string
		setup func(f *detailFixture)
		req   SpaceRequest
		want  SpaceResult
		calls []string
	}{
		{"state_missing", func(f *detailFixture) {
			f.withTemporary()
			if err := os.Remove(filepath.Join(f.dir, temporaryIdentityFile)); err != nil {
				t.Fatal(err)
			}
		}, tabs, refusal("state_missing"), []string{"refused|tabs|state_missing"}},
		{"temporary state invalid", func(f *detailFixture) {
			f.identity(identityFile, "b1", detailNonce1, 1)
			if err := os.WriteFile(filepath.Join(f.dir, temporaryIdentityFile), []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
		}, tabs, refusal("state_invalid"), []string{"refused|temporary_tabs|state_invalid"}},
		{"temporary state unreadable", func(f *detailFixture) {
			f.identity(identityFile, "b1", detailNonce1, 1)
			f.unreadable(temporaryIdentityFile)
		}, tabs, refusal("state_unreadable"), []string{"refused|temporary_tabs|state_unreadable"}},
		{"original state invalid", func(f *detailFixture) {
			if err := os.WriteFile(filepath.Join(f.dir, identityFile), []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
		}, tabs, refusal("state_invalid"), []string{"before_read|tabs|", "refused|tabs|state_invalid"}},
		{"original state unreadable", func(f *detailFixture) {
			f.unreadable(identityFile)
		}, tabs, refusal("state_unreadable"), []string{"before_read|tabs|", "refused|tabs|state_unreadable"}},
		{"identity_incomplete", func(f *detailFixture) {
			f.identity(identityFile, "b1", detailNonce1, 0)
		}, tabs, refusal("identity_incomplete"), []string{"before_read|tabs|", "refused|tabs|identity_incomplete"}},
		{"verify_failed", func(f *detailFixture) {
			f.identity(identityFile, "b1", detailNonce1, 1)
			f.hook = func(p spacePacket) (*SpaceResult, error) {
				if p.Op == "verify" {
					return nil, errors.New("bridge down")
				}
				return nil, nil
			}
		}, tabs, refusal("verify_failed"), []string{"before_read|tabs|", "refused|tabs|verify_failed"}},
		{"space_absent", func(f *detailFixture) {
			f.identity(identityFile, "b1", detailNonce1, 1)
			f.hook = func(p spacePacket) (*SpaceResult, error) {
				if p.Op == "verify" {
					return absentReply, nil
				}
				return nil, nil
			}
		}, open, refusal("space_absent"), []string{"before_write|open|", "refused|open|space_absent"}},
		{"retire_refused", func(f *detailFixture) {
			f.withTemporary()
			f.onceAbsent(func() {
				if err := os.WriteFile(filepath.Join(f.dir, temporaryIdentityFile), []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			})
		}, tabs, refusal("retire_refused"), []string{"before_read|temporary_tabs|", "refused|temporary_tabs|retire_refused"}},
		{"primary_unconfirmed", func(f *detailFixture) {
			f.withTemporary()
			f.onceAbsent(func() {
				if err := os.Remove(filepath.Join(f.dir, identityFile)); err != nil {
					t.Fatal(err)
				}
			})
		}, tabs, refusal("primary_unconfirmed"), []string{"before_read|temporary_tabs|", "refused|temporary_tabs|primary_unconfirmed"}},
		{"unresolved_state", func(f *detailFixture) {
			f.withTemporary()
			f.onceAbsent(func() {
				if err := os.Mkdir(filepath.Join(f.dir, temporaryPendingFile), 0700); err != nil {
					t.Fatal(err)
				}
			})
		}, tabs, refusal("unresolved_state"), []string{"before_read|temporary_tabs|", "refused|temporary_tabs|unresolved_state"}},
		{"guard_blocked", func(f *detailFixture) {
			f.withTemporary()
			f.onceAbsent(func() { f.guard.fail["before_write"] = errors.New("audit") })
		}, tabs, refusal("guard_blocked"), []string{
			"before_read|temporary_tabs|", "before_write|create_temporary_space|", "refused|temporary_tabs|guard_blocked"}},
		{"creation_unconfirmed", func(f *detailFixture) {
			f.withTemporary()
			f.onceAbsent(func() {})
			base := f.hook
			f.hook = func(p spacePacket) (*SpaceResult, error) {
				if p.Op == "create" {
					return &SpaceResult{Status: "denied"}, nil
				}
				return base(p)
			}
		}, tabs, refusal("creation_unconfirmed"), []string{
			"before_read|temporary_tabs|", "before_write|create_temporary_space|",
			"outcome_unknown|create_temporary_space|", "refused|temporary_tabs|creation_unconfirmed"}},
		{"audit_failed", func(f *detailFixture) {
			f.withTemporary()
			f.onceAbsent(func() { f.guard.fail["after_write"] = errors.New("audit") })
			base := f.hook
			f.hook = func(p spacePacket) (*SpaceResult, error) {
				if p.Op == "create" {
					return &SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
				}
				return base(p)
			}
		}, tabs, refusal("audit_failed"), []string{
			"before_read|temporary_tabs|", "before_write|create_temporary_space|",
			"after_write|create_temporary_space|", "refused|temporary_tabs|audit_failed"}},
		{"state_write_failed", func(f *detailFixture) {
			f.withTemporary()
			f.onceAbsent(func() {
				// The retired copy of the current temporary identity already exists.
				f.identity("space-temporary-retired-"+detailNonce2+".json", "b1", detailNonce2, 2)
			})
		}, tabs, refusal("state_write_failed"), []string{
			"before_read|temporary_tabs|", "before_write|create_temporary_space|", "refused|temporary_tabs|state_write_failed"}},
		{"state_write_failed while recovering", func(f *detailFixture) {
			f.identity(identityFile, "b1", detailNonce1, 1)
			f.identity(temporaryIdentityFile, "b1", detailNonce2, 0)
			f.identity("space-temporary-next.json", "b1", detailNonce2, 0)
		}, tabs, refusal("state_write_failed"), []string{
			"before_read|temporary_tabs|", "after_read|recover_temporary_space|", "refused|temporary_tabs|state_write_failed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDetailFixture(t)
			tc.setup(f)
			if got := f.call(tc.req); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(f.guard.calls, tc.calls) {
				t.Fatalf("audit %q, want %q", f.guard.calls, tc.calls)
			}
		})
	}
}

// A failed audit write never changes what the caller sees.
func TestSpaceRefusalDetailSurvivesAuditFailure(t *testing.T) {
	f := newDetailFixture(t)
	f.identity(identityFile, "b1", detailNonce1, 1)
	f.hook = func(p spacePacket) (*SpaceResult, error) {
		if p.Op == "verify" {
			return nil, errors.New("bridge down")
		}
		return nil, nil
	}
	f.guard.fail["refused"] = errors.New("audit down")
	if got := f.call(SpaceRequest{Op: "tabs"}); !reflect.DeepEqual(got, refusal("verify_failed")) {
		t.Fatalf("%+v", got)
	}
	if want := []string{"before_read|tabs|", "refused|tabs|verify_failed"}; !reflect.DeepEqual(f.guard.calls, want) {
		t.Fatalf("audit %q, want %q", f.guard.calls, want)
	}
}

// Refusals that already have their own reason keep it, carry no detail and are
// not audited as refused.
func TestSpaceRefusalDetailLeavesOtherReasons(t *testing.T) {
	f := newDetailFixture(t)
	f.identity(identityFile, "b0", detailNonce1, 1)
	got := f.call(SpaceRequest{Op: "tabs"})
	if want := (SpaceResult{Status: "denied", Reason: "boot_changed"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if want := []string{"before_read|tabs|"}; !reflect.DeepEqual(f.guard.calls, want) {
		t.Fatalf("audit %q", f.guard.calls)
	}
	g := newDetailFixture(t)
	if err := os.WriteFile(filepath.Join(g.dir, pendingFile), []byte("x\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got = g.call(SpaceRequest{Op: "navigate", Tab: "p1", URL: "https://example.test/"})
	if want := (SpaceResult{Status: "denied", Reason: "write_locked"}); !reflect.DeepEqual(got, want) || len(g.guard.calls) != 0 {
		t.Fatalf("%+v %q", got, g.guard.calls)
	}
}

func TestDetailOf(t *testing.T) {
	if got := detailOf(spaceDetail("verify_failed")); got != "verify_failed" {
		t.Fatal(got)
	}
	if got := detailOf(fmt.Errorf("wrap: %w", spaceDetail("verify_failed"))); got != "verify_failed" {
		t.Fatal(got)
	}
	if got := detailOf(errors.New("anything else")); got != "other" {
		t.Fatal(got)
	}
}
