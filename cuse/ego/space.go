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
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

const identityFile = "space.json"
const maxSpaceID = 1<<53 - 1

// SpaceRequest contains only parameters for fixed browser operations.
type SpaceRequest struct {
	Op        string `json:"op"`
	Tab       string `json:"tab,omitempty"`
	URL       string `json:"url,omitempty"`
	ID        string `json:"element,omitempty"`
	Text      string `json:"text"`
	Direction string `json:"direction,omitempty"`
}

type SpaceResult struct {
	Status, Reason string
	Values         map[string]string
	Image          []byte
}

type spaceIdentity struct {
	Boot  string `json:"boot"`
	Nonce string `json:"nonce"`
	ID    uint64 `json:"spaceId"`
}

type spacePacket struct {
	SpaceRequest
	spaceIdentity
	StopPath string `json:"stopPath,omitempty"`
}

type spaceRunner func(context.Context, spacePacket) (SpaceResult, error)

// DedicatedSpace serializes access to one browser-owned Space and the durable
// pending marker shared by instances using the same local state directory.
type DedicatedSpace struct {
	mu       sync.Mutex
	dir      string
	boot     string
	identity spaceIdentity
	guard    Guard
	run      spaceRunner
}

func newDedicatedSpace(dir, boot string, guard Guard, run spaceRunner) *DedicatedSpace {
	return &DedicatedSpace{dir: dir, boot: boot, guard: guard, run: run}
}

func openDedicatedSpace(ctx context.Context, dir, boot string, guard Guard, run spaceRunner) (*DedicatedSpace, error) {
	s := newDedicatedSpace(dir, boot, guard, run)
	root, done, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if err := s.initialize(ctx, root); err != nil {
		return nil, err
	}
	return s, nil
}

// initialize creates or verifies the Space while the caller holds the state lease.
func (s *DedicatedSpace) initialize(ctx context.Context, root *os.Root) error {
	existing, err := readSpaceIdentity(root)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if _, err := root.Lstat(pendingFile); !errors.Is(err, os.ErrNotExist) {
			return errors.New("ego: dedicated Space has unresolved state")
		}
		if !s.allowed(ctx) || s.guard.Record("before_write", "create_space", "", 0) != nil || !s.allowed(ctx) {
			return errors.New("ego: dedicated Space creation blocked by guard")
		}
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		existing = spaceIdentity{Boot: s.boot, Nonce: hex.EncodeToString(nonce[:])}
		// A crash or timeout leaves an intent, never permission to create again.
		if err := saveSpaceIdentity(root, "", existing); err != nil {
			return err
		}
		started := time.Now()
		reply, err := s.run(ctx, spacePacket{SpaceRequest: SpaceRequest{Op: "create"}, spaceIdentity: existing})
		id, parseErr := strconv.ParseUint(reply.Values["space_id"], 10, 64)
		if err != nil || ctx.Err() != nil || reply.Status != "ok" || parseErr != nil || id == 0 || id > maxSpaceID {
			_ = s.guard.Record("outcome_unknown", "create_space", "", time.Since(started))
			return errors.New("ego: dedicated Space creation unconfirmed; not retrying")
		}
		existing.ID = id
		if err := s.guard.Record("after_write", "create_space", "", time.Since(started)); err != nil {
			return errors.New("ego: dedicated Space creation audit failed")
		}
		if err := saveSpaceIdentity(root, identityFile, existing); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		if existing.Boot != s.boot || existing.ID == 0 {
			return errors.New("ego: dedicated Space cannot be reused; boot changed or creation unconfirmed")
		}
		if !s.allowed(ctx) {
			return errors.New("ego: dedicated Space verification blocked by guard")
		}
		reply, err := s.run(ctx, spacePacket{SpaceRequest: SpaceRequest{Op: "verify"}, spaceIdentity: existing})
		if err != nil || ctx.Err() != nil || reply.Status != "ok" {
			return errors.New("ego: cannot verify original dedicated Space; not replacing it")
		}
	}
	s.identity = existing
	return nil
}

func readSpaceIdentity(root *os.Root) (spaceIdentity, error) {
	var id spaceIdentity
	f, err := root.Open(identityFile)
	if err != nil {
		return id, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1025))
	if err != nil || len(b) > 1024 || json.Unmarshal(b, &id) != nil || id.Boot == "" || len(id.Nonce) != 32 || id.ID > maxSpaceID {
		return id, errors.New("ego: invalid dedicated Space state")
	}
	if _, err := hex.DecodeString(id.Nonce); err != nil {
		return id, errors.New("ego: invalid dedicated Space state")
	}
	return id, nil
}

func saveSpaceIdentity(root *os.Root, replace string, id spaceIdentity) error {
	name := identityFile
	if replace != "" {
		name = "space-next.json"
	}
	b, err := json.Marshal(id)
	if err != nil {
		return err
	}
	if err := writeSpaceFile(root, name, b); err != nil {
		return err
	}
	if replace != "" {
		return root.Rename(name, replace)
	}
	return nil
}

func writeSpaceFile(root *os.Root, name string, b []byte) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Sync(), f.Close())
}

func (s *DedicatedSpace) lock() (*os.Root, func(), error) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, nil, err
	}
	f, err := root.OpenFile(leaseFile, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		root.Close()
		return nil, nil, err
	}
	done, err := tryLease(f)
	if err != nil || done == nil {
		f.Close()
		root.Close()
		return nil, nil, errors.New("ego: dedicated Space is busy or unavailable")
	}
	return root, func() { done(); f.Close(); root.Close() }, nil
}

func (s *DedicatedSpace) allowed(ctx context.Context) bool {
	stopped, err := s.guard.Stopped()
	return err == nil && !stopped && ctx.Err() == nil
}

func (s *DedicatedSpace) Call(ctx context.Context, r SpaceRequest) SpaceResult {
	deny := func(reason string) SpaceResult { return SpaceResult{Status: "denied", Reason: reason} }
	write, valid := validSpaceRequest(r)
	if !valid {
		return deny("arguments")
	}
	if !s.mu.TryLock() {
		return deny("busy")
	}
	defer s.mu.Unlock()
	root, done, err := s.lock()
	if err != nil {
		return deny("busy_or_unavailable")
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	start := time.Now()
	before, after := "before_read", "after_read"
	if write {
		before, after = "before_write", "after_write"
		if _, err := root.Lstat(pendingFile); !errors.Is(err, os.ErrNotExist) {
			return deny("write_locked")
		}
	}
	if !s.allowed(ctx) || s.guard.Record(before, r.Op, "", time.Since(start)) != nil || !s.allowed(ctx) {
		return deny("guard")
	}
	if s.identity.ID == 0 {
		if err := s.initialize(ctx, root); err != nil {
			return deny("space_unavailable")
		}
		if !s.allowed(ctx) {
			return deny("guard")
		}
	}
	if write {
		if err := writeSpaceFile(root, pendingFile, []byte("dedicated-space\n")); err != nil {
			return deny("write_locked")
		}
		if !s.allowed(ctx) {
			_ = root.Remove(pendingFile)
			return deny("guard")
		}
	}
	out, err := s.run(ctx, spacePacket{SpaceRequest: r, spaceIdentity: s.identity})
	if err == nil && ctx.Err() == nil && (out.Status == "ok" || out.Status == "denied") &&
		s.guard.Record(after, r.Op, "", time.Since(start)) == nil && ctx.Err() == nil {
		if !write || root.Remove(pendingFile) == nil {
			return out
		}
	}
	if !write {
		return deny("browser_or_guard")
	}
	_ = s.guard.Record("outcome_unknown", r.Op, "", time.Since(start))
	return SpaceResult{Status: "outcome_unknown"}
}

func validSpaceRequest(r SpaceRequest) (write, ok bool) {
	if r.Op == "tabs" {
		return false, r.Tab == "" && r.URL == "" && r.ID == "" && r.Text == "" && r.Direction == ""
	}
	if r.Tab != "p1" {
		return false, false
	}
	switch r.Op {
	case "read", "screenshot":
		return false, r.URL == "" && r.ID == "" && r.Text == "" && r.Direction == ""
	case "open", "navigate":
		u, err := url.Parse(r.URL)
		return true, err == nil && len(r.URL) <= 2048 && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && r.ID == "" && r.Text == "" && r.Direction == ""
	case "click", "fill":
		return true, bridgeIdentifier.MatchString(r.ID) && len(r.Text) <= 2048 && utf8.ValidString(r.Text) && (r.Op == "fill" || r.Text == "") && r.URL == "" && r.Direction == ""
	case "scroll":
		return true, (r.Direction == "up" || r.Direction == "down") && r.URL == "" && r.ID == "" && r.Text == ""
	default:
		return false, false
	}
}
