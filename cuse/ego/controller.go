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
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	callTimeout = 20 * time.Second
	// spaceSetupTimeout bounds creating, recovering or verifying a Space. It is
	// a separate segment so a cold Ego start does not eat the operation's time.
	spaceSetupTimeout = 30 * time.Second
	// navigationTimeout bounds open and navigate, which wait for a page to load.
	// The bridge's page.goto timeout (space.mjs) must stay 10s below it.
	navigationTimeout = 50 * time.Second
	pendingFile       = "ego-write-pending"
	leaseFile         = "ego-browser.lock"
)

type Binding struct {
	SpaceID              uint64
	Label, TargetID, URL string
	Controls             map[string]Control
}

type Control struct {
	ID         string
	Operations []string
}

type Page struct {
	Owner, Label, TargetID, URL, DocumentID string
	SpaceID                                 uint64
	Matches                                 map[string]int
	Values                                  map[string]string
}

type Request struct {
	Operation, Control, Observation, Text string
}

type Result struct {
	Status, Reason, Observation string
	Values                      map[string]string
}

type Runner interface {
	Inspect(context.Context, Binding) (Page, error)
	// Dispatch must recheck expected page identity and the unique authorized
	// control at the action boundary. A nil error confirms the action; other
	// errors are treated as uncertain, not as proof that nothing happened.
	Dispatch(ctx context.Context, expected Page, control Control, request Request) error
	// ConfirmIdle requires evidence from the browser. A process exit, a
	// missing request file, or a successful inspection is not such evidence.
	ConfirmIdle(context.Context, Binding) (bool, error)
}

type Guard interface {
	Stopped() (bool, error)
	Record(phase, operation, control string, elapsed time.Duration) error
}

type ControllerOptions struct {
	StateDir       string // private, stable across restarts and config changes
	Now            func() time.Time
	ObservationTTL time.Duration
}

type Controller struct {
	binding Binding
	runner  Runner
	guard   Guard
	opts    ControllerOptions
	mark    string
	mu      sync.Mutex // serializes in-memory observation access
	last    observation
}

type observation struct {
	token, document string
	expires         time.Time
}

func NewController(binding Binding, runner Runner, guard Guard, opts ControllerOptions) (*Controller, error) {
	if binding.SpaceID == 0 || binding.Label == "" || binding.TargetID == "" || binding.URL == "" ||
		len(binding.Controls) == 0 || len(binding.Controls) > 32 || runner == nil || guard == nil ||
		!filepath.IsAbs(opts.StateDir) || opts.ObservationTTL <= 0 || opts.ObservationTTL > time.Minute {
		return nil, errors.New("ego: invalid controller configuration")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	binding.Controls = maps.Clone(binding.Controls)
	for name, control := range binding.Controls {
		control.Operations = slices.Clone(control.Operations)
		binding.Controls[name] = control
	}
	encoded, err := json.Marshal(binding)
	if err != nil {
		return nil, errors.New("ego: invalid binding")
	}
	digest := sha256.Sum256(encoded)
	return &Controller{binding: binding, runner: runner, guard: guard, opts: opts, mark: hex.EncodeToString(digest[:])}, nil
}

func (c *Controller) Read(ctx context.Context) Result {
	started := c.opts.Now()
	return c.run(ctx, func(ctx context.Context, _ *os.Root) Result {
		var runs stageRuns
		defer runs.record(c.guard, "read") // after the call's own rows
		c.last = observation{}
		if c.record(started, "before_read", "read", "") != nil || !c.allowed(ctx) {
			return denied("guard")
		}
		page, err := c.runner.Inspect(runs.next(ctx), c.binding)
		if err != nil || ctx.Err() != nil || !c.matches(page) {
			return denied("binding")
		}
		values := make(map[string]string)
		for name, control := range c.binding.Controls {
			if value, ok := page.Values[name]; ok && slices.Contains(control.Operations, "read") {
				if page.Matches[name] != 1 || len(value) > 256 || !utf8.ValidString(value) {
					return denied("readback")
				}
				values[name] = value
			}
		}
		var nonce [32]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return denied("observation")
		}
		if c.record(started, "after_read", "read", "") != nil || ctx.Err() != nil {
			return denied("guard")
		}
		c.last = observation{hex.EncodeToString(nonce[:]), page.DocumentID, c.opts.Now().Add(c.opts.ObservationTTL)}
		return Result{Status: "ok", Observation: c.last.token, Values: values}
	})
}

func (c *Controller) Write(ctx context.Context, req Request) Result {
	started := c.opts.Now()
	return c.run(ctx, func(ctx context.Context, root *os.Root) Result {
		var runs stageRuns
		defer func() { runs.record(c.guard, req.Operation) }() // after the call's own rows
		if _, err := root.Lstat(pendingFile); !errors.Is(err, os.ErrNotExist) {
			return denied("write_locked")
		}
		obs := c.last
		if obs.token == "" || obs.token != req.Observation || !c.opts.Now().Before(obs.expires) {
			return denied("observation")
		}
		c.last = observation{}
		control, ok := c.binding.Controls[req.Control]
		if !ok || control.ID == "" || !slices.Contains(control.Operations, req.Operation) ||
			(req.Operation != "fill" && req.Operation != "click") ||
			(req.Operation == "click" && req.Text != "") || len(req.Text) > 256 || !utf8.ValidString(req.Text) {
			return denied("control")
		}
		page, err := c.runner.Inspect(runs.next(ctx), c.binding)
		if err != nil || !c.matchesWrite(page, obs.document, req.Control) {
			return denied("binding")
		}
		if !c.allowed(ctx) || c.record(started, "before_write", req.Operation, req.Control) != nil {
			return denied("guard")
		}
		if err := c.arm(root); err != nil {
			return denied("write_locked")
		}
		if !c.allowed(ctx) || !c.opts.Now().Before(obs.expires) {
			// No dispatch occurred. A failed removal errs on the side of locking.
			_ = root.Remove(pendingFile)
			return denied("pre_dispatch")
		}
		req.Observation = ""
		page.Values = nil
		if err := c.runner.Dispatch(runs.next(ctx), page, control, req); err != nil || ctx.Err() != nil {
			return c.unknown(started, req)
		}
		back, err := c.runner.Inspect(runs.next(ctx), c.binding)
		if err != nil || ctx.Err() != nil || !c.matchesWrite(back, obs.document, req.Control) ||
			c.record(started, "after_write", req.Operation, req.Control) != nil || ctx.Err() != nil || root.Remove(pendingFile) != nil {
			return c.unknown(started, req)
		}
		return Result{Status: "ok"}
	})
}

// Reconcile is a local operation, not an MCP action. Only confirmed idle and
// a fresh read of the same authorization can release an unresolved write.
func (c *Controller) Reconcile(ctx context.Context) Result {
	started := c.opts.Now()
	return c.run(ctx, func(ctx context.Context, root *os.Root) Result {
		f, err := root.Open(pendingFile)
		if err != nil {
			return denied("write_locked")
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(len(c.mark)+1)))
		closeErr := f.Close()
		if err != nil || closeErr != nil || string(data) != c.mark {
			return denied("write_locked")
		}
		idle, err := c.runner.ConfirmIdle(ctx, c.binding)
		if err != nil || !idle || ctx.Err() != nil {
			return denied("write_locked")
		}
		page, err := c.runner.Inspect(ctx, c.binding)
		if err != nil || !c.matches(page) || !c.allowed(ctx) ||
			c.record(started, "reconciled", "reconcile", "") != nil || ctx.Err() != nil || root.Remove(pendingFile) != nil {
			return denied("write_locked")
		}
		c.last = observation{}
		return Result{Status: "ok"}
	})
}

func (c *Controller) run(ctx context.Context, fn func(context.Context, *os.Root) Result) Result {
	if !c.mu.TryLock() {
		return denied("busy")
	}
	defer c.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	root, err := os.OpenRoot(c.opts.StateDir)
	if err != nil {
		return denied("state_unavailable")
	}
	defer root.Close()
	lease, err := root.OpenFile(leaseFile, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return denied("state_unavailable")
	}
	defer lease.Close()
	release, err := tryLease(lease)
	if err != nil {
		return denied("state_unavailable")
	}
	if release == nil {
		return denied("busy")
	}
	defer release()
	if !c.allowed(ctx) {
		return denied("guard")
	}
	return fn(ctx, root)
}

func (c *Controller) allowed(ctx context.Context) bool {
	stopped, err := c.guard.Stopped()
	return err == nil && !stopped && ctx.Err() == nil
}

func (c *Controller) matches(p Page) bool {
	b := c.binding
	return p.Owner == "agent" && p.SpaceID == b.SpaceID && p.Label == b.Label && p.TargetID == b.TargetID && p.URL == b.URL && p.DocumentID != ""
}

func (c *Controller) matchesWrite(p Page, document, control string) bool {
	return c.matches(p) && p.DocumentID == document && p.Matches[control] == 1
}

func (c *Controller) arm(root *os.Root) error {
	f, err := root.OpenFile(pendingFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(c.mark)
	return errors.Join(writeErr, f.Sync(), f.Close())
}

func (c *Controller) record(started time.Time, phase, operation, control string) error {
	return c.guard.Record(phase, operation, control, max(0, c.opts.Now().Sub(started)))
}

func (c *Controller) unknown(started time.Time, req Request) Result {
	_ = c.record(started, "outcome_unknown", req.Operation, req.Control)
	return Result{Status: "outcome_unknown"}
}

func denied(reason string) Result { return Result{Status: "denied", Reason: reason} }
