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
	"sync/atomic"
	"testing"
	"time"
)

var errTestIO = errors.New("synthetic I/O failure")

// Keep the controller and its state directory real; only the browser and
// action guard are substituted. In particular, Inspect never applies a write.
type controllerRunner struct {
	page                     Page
	probes, writes, confirms atomic.Int32
	beforeInspect            func()
	inspectErr               error
	dispatch                 func(context.Context, Page, Control, Request) error
	idle                     bool
}

func (r *controllerRunner) Inspect(_ context.Context, _ Binding) (Page, error) {
	r.probes.Add(1)
	if r.beforeInspect != nil {
		r.beforeInspect()
	}
	return r.page, r.inspectErr
}

func (r *controllerRunner) Dispatch(ctx context.Context, expected Page, control Control, request Request) error {
	r.writes.Add(1)
	if r.dispatch != nil {
		return r.dispatch(ctx, expected, control, request)
	}
	return nil
}

func (r *controllerRunner) ConfirmIdle(_ context.Context, _ Binding) (bool, error) {
	r.confirms.Add(1)
	return r.idle, nil
}

type controllerGuard struct {
	stopped  bool
	stopErr  error
	auditErr map[string]error
	phases   []string
	elapsed  []time.Duration
}

func (g *controllerGuard) Stopped() (bool, error) { return g.stopped, g.stopErr }

func (g *controllerGuard) Record(phase, operation, control string, elapsed time.Duration) error {
	g.phases = append(g.phases, phase)
	g.elapsed = append(g.elapsed, elapsed)
	return g.auditErr[phase]
}

type controllerFixture struct {
	binding Binding
	runner  *controllerRunner
	guard   *controllerGuard
	now     time.Time
	dir     string
}

func newControllerFixture(t *testing.T) *controllerFixture {
	return &controllerFixture{
		binding: Binding{
			SpaceID: 5, Label: "p1", TargetID: "target-1", URL: "https://example.test/form",
			Controls: map[string]Control{
				"input": {ID: "q", Operations: []string{"read", "fill"}},
				"apply": {ID: "apply", Operations: []string{"click"}},
			},
		},
		runner: &controllerRunner{page: Page{
			Owner: "agent", SpaceID: 5, Label: "p1", TargetID: "target-1",
			URL: "https://example.test/form", DocumentID: "doc-1",
			Matches: map[string]int{"input": 1, "apply": 1},
		}},
		guard: &controllerGuard{auditErr: map[string]error{}},
		now:   time.Unix(100, 0), dir: t.TempDir(),
	}
}

func (f *controllerFixture) open(t *testing.T) *Controller {
	t.Helper()
	c, err := NewController(f.binding, f.runner, f.guard, ControllerOptions{
		StateDir: f.dir, Now: func() time.Time { return f.now }, ObservationTTL: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func observe(t *testing.T, c *Controller) string {
	t.Helper()
	r := c.Read(t.Context())
	if r.Status != "ok" || r.Observation == "" {
		t.Fatalf("read: status=%q, has observation=%t", r.Status, r.Observation != "")
	}
	return r.Observation
}

func fillRequest(observation string) Request {
	return Request{Operation: "fill", Control: "input", Observation: observation, Text: "rg-42"}
}

func wantStatus(t *testing.T, got Result, want string) {
	t.Helper()
	if got.Status != want {
		t.Fatalf("status=%q, want %q", got.Status, want)
	}
}

func wantCalls(t *testing.T, r *controllerRunner, probes, writes int32) {
	t.Helper()
	if p, w := r.probes.Load(), r.writes.Load(); p != probes || w != writes {
		t.Fatalf("probes=%d writes=%d; want %d and %d", p, w, probes, writes)
	}
}

func TestEgoAuditMeasuresCompletedOperations(t *testing.T) {
	for _, fault := range []bool{false, true} {
		f := newControllerFixture(t)
		c := f.open(t)
		f.runner.beforeInspect = func() { f.now = f.now.Add(42 * time.Millisecond) }
		obs := observe(t, c)
		if f.guard.phases[1] != "after_read" || f.guard.elapsed[1] != 42*time.Millisecond {
			t.Fatalf("read audit: phases=%v elapsed=%v", f.guard.phases, f.guard.elapsed)
		}
		f.runner.dispatch = func(context.Context, Page, Control, Request) error {
			f.now = f.now.Add(125 * time.Millisecond)
			if fault {
				return errTestIO
			}
			return nil
		}
		phase, elapsed, status := "after_write", 209*time.Millisecond, "ok"
		if fault {
			phase, elapsed, status = "outcome_unknown", 167*time.Millisecond, "outcome_unknown"
		}
		wantStatus(t, c.Write(t.Context(), fillRequest(obs)), status)
		i := len(f.guard.phases) - 1
		if f.guard.phases[i] != phase || f.guard.elapsed[i] != elapsed {
			t.Fatalf("write audit: phase=%q elapsed=%v; want %q %v", f.guard.phases[i], f.guard.elapsed[i], phase, elapsed)
		}
	}
}

func TestEgoReadAuditFailureWithholdsObservation(t *testing.T) {
	f := newControllerFixture(t)
	f.runner.page.Values = map[string]string{"input": "synthetic"}
	f.guard.auditErr["after_read"] = errTestIO
	c := f.open(t)
	r := c.Read(t.Context())
	if r.Status != "denied" || r.Observation != "" || len(r.Values) != 0 || c.last.token != "" {
		t.Fatal("read released an observation or values without completion audit")
	}
	wantCalls(t, f.runner, 1, 0)
}

func TestEgoBindingRejectsBeforeWrite(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Page, *Request)
	}{
		{"owner", func(p *Page, _ *Request) { p.Owner = "user" }},
		{"space", func(p *Page, _ *Request) { p.SpaceID++ }},
		{"label", func(p *Page, _ *Request) { p.Label = "p2" }},
		{"target", func(p *Page, _ *Request) { p.TargetID = "target-2" }},
		{"address", func(p *Page, _ *Request) { p.URL += "?changed=1" }},
		{"document", func(p *Page, _ *Request) { p.DocumentID = "doc-2" }},
		{"missing document", func(p *Page, _ *Request) { p.DocumentID = "" }},
		{"missing control", func(p *Page, _ *Request) { delete(p.Matches, "input") }},
		{"ambiguous control", func(p *Page, _ *Request) { p.Matches["input"] = 2 }},
		{"wrong permission", func(_ *Page, r *Request) { r.Control = "apply" }},
		{"unknown control", func(_ *Page, r *Request) { r.Control = "other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newControllerFixture(t)
			c := f.open(t)
			r := fillRequest(observe(t, c))
			tc.change(&f.runner.page, &r)
			wantStatus(t, c.Write(t.Context(), r), "denied")
			if n := f.runner.writes.Load(); n != 0 {
				t.Fatalf("invalid binding dispatched %d writes", n)
			}
		})
	}
}

func TestEgoObservationSingleUse(t *testing.T) {
	t.Run("success then replay", func(t *testing.T) {
		f := newControllerFixture(t)
		c := f.open(t)
		r := fillRequest(observe(t, c))
		f.runner.dispatch = func(_ context.Context, expected Page, control Control, got Request) error {
			if expected.DocumentID != "doc-1" || expected.TargetID != "target-1" || control.ID != "q" || got.Operation != "fill" || got.Control != "input" || got.Text != "rg-42" {
				t.Error("dispatch did not receive the observed page and authorized action")
			}
			if n := len(f.guard.phases); n == 0 || f.guard.phases[n-1] != "before_write" {
				t.Error("write dispatched before its audit record")
			}
			return nil
		}
		wantStatus(t, c.Write(t.Context(), r), "ok")
		wantCalls(t, f.runner, 3, 1) // read, preflight, readback
		wantStatus(t, c.Write(t.Context(), r), "denied")
		wantCalls(t, f.runner, 3, 1)
	})
	t.Run("expires", func(t *testing.T) {
		f := newControllerFixture(t)
		c := f.open(t)
		r := fillRequest(observe(t, c))
		f.now = f.now.Add(2 * time.Second)
		wantStatus(t, c.Write(t.Context(), r), "denied")
		wantCalls(t, f.runner, 1, 0)
	})
	t.Run("new observation revokes the old one", func(t *testing.T) {
		f := newControllerFixture(t)
		c := f.open(t)
		old, current := observe(t, c), observe(t, c)
		if old == current {
			t.Fatal("successive reads shared an observation")
		}
		wantStatus(t, c.Write(t.Context(), fillRequest(old)), "denied")
		wantCalls(t, f.runner, 2, 0)
		wantStatus(t, c.Write(t.Context(), fillRequest(current)), "ok")
		wantCalls(t, f.runner, 4, 1)
	})
}

func TestEgoStopAuditAndBusyRejectBeforeWrite(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*controllerGuard)
	}{
		{"late STOP", func(g *controllerGuard) { g.stopped = true }},
		{"late STOP read error", func(g *controllerGuard) { g.stopErr = errTestIO }},
		{"write-ahead audit fails", func(g *controllerGuard) { g.auditErr["before_write"] = errTestIO }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newControllerFixture(t)
			c := f.open(t)
			r := fillRequest(observe(t, c))
			// Flip the guard inside the second probe, after entry was allowed.
			f.runner.beforeInspect = func() { tc.fail(f.guard) }
			wantStatus(t, c.Write(t.Context(), r), "denied")
			wantCalls(t, f.runner, 2, 0)
			f.runner.beforeInspect = nil
			f.guard.stopped, f.guard.stopErr = false, nil
			delete(f.guard.auditErr, "before_write")
			// A write admitted for preflight consumes the observation even when denied late.
			wantStatus(t, c.Write(t.Context(), r), "denied")
			wantCalls(t, f.runner, 2, 0)
		})
	}
	t.Run("entry STOP also blocks reads", func(t *testing.T) {
		f := newControllerFixture(t)
		c := f.open(t)
		f.guard.stopped = true
		wantStatus(t, c.Read(t.Context()), "denied")
		wantCalls(t, f.runner, 0, 0)
	})
	t.Run("busy calls do not queue", func(t *testing.T) {
		f := newControllerFixture(t)
		c := f.open(t)
		r := fillRequest(observe(t, c))
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		entered, release := make(chan struct{}, 1), make(chan struct{})
		f.runner.dispatch = func(ctx context.Context, _ Page, _ Control, _ Request) error {
			select {
			case entered <- struct{}{}:
			default:
			}
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		first, second := make(chan Result, 1), make(chan Result, 1)
		go func() { first <- c.Write(ctx, r) }()
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal("first write never dispatched")
		}
		go func() { second <- c.Write(ctx, r) }()
		select {
		case got := <-second:
			wantStatus(t, got, "denied")
			if got.Reason != "busy" {
				t.Fatalf("concurrent write reason=%q, want busy (not token rejection)", got.Reason)
			}
		case <-ctx.Done():
			t.Fatal("second write did not return while first write was in flight")
		}
		wantCalls(t, f.runner, 2, 1)
		// Another controller over the same state directory must not reconcile
		// or dispatch while the first still owns the browser operation.
		other := f.open(t)
		got := other.Reconcile(ctx)
		wantStatus(t, got, "denied")
		if got.Reason != "busy" || f.runner.confirms.Load() != 0 {
			t.Fatal("competing controller reached reconciliation while a write was in flight")
		}
		close(release)
		select {
		case got := <-first:
			wantStatus(t, got, "ok")
		case <-ctx.Done():
			t.Fatal("first write did not finish after release")
		}
		wantCalls(t, f.runner, 3, 1)
	})
}

func TestEgoUnknownBlocksWritesAcrossReconnect(t *testing.T) {
	for _, fault := range []string{"disconnect", "cancel", "timeout", "readback", "post-write audit"} {
		t.Run(fault, func(t *testing.T) {
			f := newControllerFixture(t)
			c := f.open(t)
			r := fillRequest(observe(t, c))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.runner.dispatch = func(ctx context.Context, _ Page, _ Control, _ Request) error {
				switch fault {
				case "disconnect":
					return errTestIO
				case "cancel":
					cancel()
					return ctx.Err()
				case "timeout":
					return context.DeadlineExceeded
				case "readback":
					f.runner.inspectErr = errTestIO
				case "post-write audit":
					f.guard.auditErr["after_write"] = errTestIO
				}
				return nil
			}
			wantStatus(t, c.Write(ctx, r), "outcome_unknown")
			probes := int32(2)
			if fault == "readback" || fault == "post-write audit" {
				probes++
			}
			wantCalls(t, f.runner, probes, 1)
			f.runner.dispatch, f.runner.inspectErr = nil, nil
			delete(f.guard.auditErr, "after_write")
			assertLocked := func(c *Controller) {
				t.Helper()
				// A new request context and a fresh observation cannot clear an uncertain write.
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				fresh := fillRequest(observe(t, c))
				got := c.Write(ctx, fresh)
				wantStatus(t, got, "denied")
				if got.Reason != "write_locked" || f.runner.writes.Load() != 1 {
					t.Fatalf("write lock not enforced: reason=%q writes=%d", got.Reason, f.runner.writes.Load())
				}
			}
			assertLocked(c)
			// Replace the runner and controller, retain only their disk-backed state directory.
			f.runner = &controllerRunner{page: f.runner.page}
			c = f.open(t)
			got := c.Write(t.Context(), fillRequest(observe(t, c)))
			wantStatus(t, got, "denied")
			if got.Reason != "write_locked" || f.runner.writes.Load() != 0 {
				t.Fatalf("recreated controller lost lock: reason=%q writes=%d", got.Reason, f.runner.writes.Load())
			}
			wantStatus(t, c.Reconcile(t.Context()), "denied")
			wantCalls(t, f.runner, 1, 0)
			f.runner.idle, f.runner.inspectErr = true, errTestIO
			wantStatus(t, c.Reconcile(t.Context()), "denied")
			wantCalls(t, f.runner, 2, 0)
			f.runner.inspectErr = nil
			wantStatus(t, c.Reconcile(t.Context()), "ok")
			wantCalls(t, f.runner, 3, 0)
			if n := f.runner.confirms.Load(); n != 3 {
				t.Fatalf("idle confirmations=%d, want 3", n)
			}
			wantStatus(t, c.Write(t.Context(), fillRequest(observe(t, c))), "ok")
			wantCalls(t, f.runner, 6, 1)
		})
	}
}
