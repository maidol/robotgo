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
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestDedicatedSpaceInitializesOnFirstAllowedCall(t *testing.T) {
	dir := t.TempDir()
	guard := &controllerGuard{stopped: true}
	var ops []string
	s := newDedicatedSpace(dir, "boot", guard, func(_ context.Context, p spacePacket) (SpaceResult, error) {
		ops = append(ops, p.Op)
		return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
	})
	if got := s.Call(t.Context(), SpaceRequest{Op: "tabs", Tab: "p2"}); got.Reason != "arguments" {
		t.Fatal(got)
	}
	if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Reason != "guard" {
		t.Fatal(got)
	}
	if len(ops) != 0 {
		t.Fatalf("started Ego before an allowed call: %v", ops)
	}
	if _, err := os.Lstat(filepath.Join(dir, identityFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected identity before first allowed call: %v", err)
	}
	guard.stopped = false
	for range 2 {
		if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" {
			t.Fatal(got)
		}
	}
	if len(ops) != 3 || ops[0] != "create" || ops[1] != "tabs" || ops[2] != "tabs" {
		t.Fatal(ops)
	}
}

func TestDedicatedSpaceReuseAndPending(t *testing.T) {
	dir := t.TempDir()
	guard := &controllerGuard{}
	var ops []string
	run := func(_ context.Context, p spacePacket) (SpaceResult, error) {
		ops = append(ops, p.Op)
		switch p.Op {
		case "create":
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
		case "verify", "tabs":
			if p.spaceIdentity.ID != 31 || len(p.Nonce) != 32 {
				t.Fatalf("missing persisted identity: op=%s", p.Op)
			}
			return SpaceResult{Status: "ok"}, nil
		case "navigate":
			return SpaceResult{}, errors.New("fixture timeout")
		default:
			t.Fatalf("unexpected op: %s", p.Op)
			return SpaceResult{}, nil
		}
	}
	ctx := t.Context()
	open := func(boot string) (*DedicatedSpace, error) { return openDedicatedSpace(ctx, dir, boot, guard, run) }
	s, err := open("boot-a")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Call(ctx, SpaceRequest{Op: "navigate", Tab: "p1", URL: "https://example.test/"}); got.Status != "outcome_unknown" {
		t.Fatal(got)
	}
	again, err := open("boot-a")
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Call(ctx, SpaceRequest{Op: "navigate", Tab: "p1", URL: "https://example.test/"}); got.Reason != "write_locked" {
		t.Fatal(got)
	}
	if got := again.Call(ctx, SpaceRequest{Op: "tabs"}); got.Status != "ok" {
		t.Fatal(got)
	}
	if _, err := open("boot-b"); err == nil {
		t.Fatal("accepted a different Windows boot")
	}
	if len(ops) != 4 || ops[0] != "create" || ops[1] != "navigate" || ops[2] != "verify" || ops[3] != "tabs" {
		t.Fatal(ops)
	}
}

func TestDedicatedSpaceFallsBackOnlyThroughTabs(t *testing.T) {
	dir := t.TempDir()
	primary := []byte(`{"boot":"boot","nonce":"0123456789abcdef0123456789abcdef","spaceId":31}`)
	for name, data := range map[string][]byte{identityFile: primary, pendingFile: []byte("original pending\n")} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	var creates, opens int
	var originalBack, tabsReady bool
	run := func(_ context.Context, p spacePacket) (SpaceResult, error) {
		switch {
		case p.Op == "verify" && p.spaceIdentity.ID == 31 && !originalBack:
			return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
		case p.Op == "create":
			if p.ExcludedSpaceID != 31 {
				t.Fatalf("creation did not exclude the original ID: %d", p.ExcludedSpaceID)
			}
			creates++
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "32"}}, nil
		case (p.Op == "verify" || p.Op == "tabs") && p.spaceIdentity.ID == 32:
			if p.Op == "tabs" && !tabsReady {
				return SpaceResult{Status: "denied"}, nil
			}
			return SpaceResult{Status: "ok"}, nil
		case p.Op == "open" && p.spaceIdentity.ID == 32:
			opens++
			return SpaceResult{}, errors.New("fixture timeout")
		default:
			t.Fatalf("unexpected dispatch: %s to %d", p.Op, p.spaceIdentity.ID)
			return SpaceResult{}, nil
		}
	}
	makeSpace := func() *DedicatedSpace { return newDedicatedSpace(dir, "boot", &controllerGuard{}, run) }
	s := makeSpace()
	open := SpaceRequest{Op: "open", Tab: "p1", URL: "https://example.test/"}
	tabs := SpaceRequest{Op: "tabs"}
	if got := s.Call(t.Context(), open); got.Reason != "write_locked" || creates != 0 {
		t.Fatal(got, creates)
	}
	if got := s.Call(t.Context(), tabs); got.Status != "denied" || creates != 1 {
		t.Fatal(got, creates)
	}
	if got := s.Call(t.Context(), open); got.Reason != "space_select_required" || opens != 0 {
		t.Fatal(got, opens)
	}
	tabsReady = true
	if got := s.Call(t.Context(), tabs); got.Status != "ok" || got.SpaceMode != "temporary" || creates != 1 {
		t.Fatal(got, creates)
	}
	if got := s.Call(t.Context(), open); got.Status != "outcome_unknown" || opens != 1 {
		t.Fatal(got, opens)
	}
	originalBack = true // Never silently switch back to the recovered original.
	again := makeSpace()
	if got := again.Call(t.Context(), open); got.Reason != "space_select_required" || opens != 1 {
		t.Fatal(got, opens)
	}
	if got := again.Call(t.Context(), tabs); got.Status != "ok" || creates != 1 {
		t.Fatal(got, creates)
	}
	if got := again.Call(t.Context(), open); got.Reason != "write_locked" || opens != 1 {
		t.Fatal(got, opens)
	}
	for name, want := range map[string]string{identityFile: string(primary), pendingFile: "original pending\n"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Fatalf("primary %s changed: %v", name, err)
		}
	}
}

func TestDedicatedSpaceFallsBackAfterCachedSpaceDisappears(t *testing.T) {
	var missing bool
	var creates int
	s := newDedicatedSpace(t.TempDir(), "boot", &controllerGuard{}, func(_ context.Context, p spacePacket) (SpaceResult, error) {
		if p.Op == "create" {
			creates++
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": strconv.Itoa(creates + 30)}}, nil
		}
		if p.spaceIdentity.ID == 31 && missing {
			return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
		}
		return SpaceResult{Status: "ok"}, nil
	})
	tabs := SpaceRequest{Op: "tabs"}
	if got := s.Call(t.Context(), tabs); got.Status != "ok" || got.SpaceMode != "" || creates != 1 {
		t.Fatal(got, creates)
	}
	missing = true
	if got := s.Call(t.Context(), tabs); got.Status != "ok" || got.SpaceMode != "temporary" || creates != 2 {
		t.Fatal(got, creates)
	}
}

func TestDedicatedSpaceReplacesMissingTemporary(t *testing.T) {
	for _, mode := range []string{"cold", "warm", "unconfirmed", "replacement_vanished"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			const nonce = "1123456789abcdef0123456789abcdef"
			primary := `{"boot":"boot","nonce":"0123456789abcdef0123456789abcdef","spaceId":31}`
			old := `{"boot":"boot","nonce":"` + nonce + `","spaceId":32}`
			for name, data := range map[string]string{identityFile: primary, pendingFile: "original pending", temporaryIdentityFile: old, temporaryPendingFile: "temporary pending"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var creates, writes int
			var absent bool
			run := func(_ context.Context, p spacePacket) (SpaceResult, error) {
				switch p.Op {
				case "create":
					creates++
					if p.Nonce == nonce || p.ExcludedSpaceID != 31 || p.RetiredSpaceID != 32 {
						t.Fatalf("replacement did not isolate the old identities: %+v", p)
					}
					if mode == "unconfirmed" {
						return SpaceResult{}, errors.New("creation timeout")
					}
					return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "33"}}, nil
				case "recover":
					if mode != "unconfirmed" {
						t.Fatal("unexpected recovery")
					}
					return SpaceResult{Status: "ok", Values: map[string]string{"space_failure": "recovery_unconfirmed"}}, nil
				case "verify", "tabs":
					if (p.spaceIdentity.ID == 32 && absent) || (p.spaceIdentity.ID == 33 && mode == "replacement_vanished") {
						return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
					}
				case "open":
					writes++
					if p.spaceIdentity.ID != 33 {
						t.Fatalf("write reached stale Space: %d", p.spaceIdentity.ID)
					}
				default:
					t.Fatalf("unexpected op: %s", p.Op)
				}
				return SpaceResult{Status: "ok"}, nil
			}
			makeSpace := func() *DedicatedSpace { return newDedicatedSpace(dir, "boot", &controllerGuard{}, run) }
			s, stale := makeSpace(), makeSpace()
			tabs := SpaceRequest{Op: "tabs"}
			open := SpaceRequest{Op: "open", Tab: "p1", URL: "https://example.test/"}
			if got := stale.Call(t.Context(), tabs); got.Status != "ok" || creates != 0 {
				t.Fatal(got, creates)
			}
			if mode == "warm" {
				if got := s.Call(t.Context(), tabs); got.Status != "ok" || creates != 0 {
					t.Fatal(got, creates)
				}
			}
			absent = true
			if got := s.Call(t.Context(), open); got.Status != "denied" || creates != 0 || writes != 0 {
				t.Fatal(got, creates, writes)
			}
			got := s.Call(t.Context(), tabs)
			if mode == "unconfirmed" {
				if got.Status != "denied" || s.Call(t.Context(), tabs).Status != "denied" || makeSpace().Call(t.Context(), tabs).Status != "denied" {
					t.Fatal("retried unconfirmed creation", got)
				}
			} else if mode == "replacement_vanished" {
				if got.Reason != "temporary_space_absent" || s.Call(t.Context(), open).Reason != "space_select_required" {
					t.Fatal(got)
				}
			} else {
				if got.Status != "ok" || got.SpaceMode != "temporary" || writes != 0 {
					t.Fatal(got, writes)
				}
				if got := stale.Call(t.Context(), open); got.Reason != "space_select_required" || writes != 0 {
					t.Fatal(got, writes)
				}
				if got := stale.Call(t.Context(), tabs); got.Status != "ok" || stale.Call(t.Context(), open).Status != "ok" || writes != 1 {
					t.Fatal(got, writes)
				}
			}
			if creates != 1 {
				t.Fatal(creates)
			}
			for name, want := range map[string]string{identityFile: primary, pendingFile: "original pending", "space-temporary-retired-" + nonce + ".json": old, temporaryPendingFile + "-" + nonce: "temporary pending"} {
				if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
					t.Fatalf("state %s not preserved: %v", name, err)
				}
			}
		})
	}
}

func TestDedicatedSpaceRecoversExistingIntentWithoutCreating(t *testing.T) {
	dir := t.TempDir()
	const nonce = "2123456789abcdef0123456789abcdef"
	const retired = "space-temporary-retired-1123456789abcdef0123456789abcdef.json"
	for name, data := range map[string]string{
		identityFile:          `{"boot":"boot","nonce":"0123456789abcdef0123456789abcdef","spaceId":31}`,
		temporaryIdentityFile: `{"boot":"boot","nonce":"` + nonce + `","spaceId":0}`,
		retired:               `{"boot":"boot","nonce":"1123456789abcdef0123456789abcdef","spaceId":32}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	s := newDedicatedSpace(dir, "boot", &controllerGuard{}, func(_ context.Context, p spacePacket) (SpaceResult, error) {
		calls++
		if p.Nonce != nonce {
			t.Fatal("dispatched with the wrong identity")
		}
		switch p.Op {
		case "recover":
			if p.spaceIdentity.ID != 0 || p.ExcludedSpaceID != 31 {
				t.Fatal("invalid recovery packet")
			}
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "32"}}, nil
		case "tabs", "open":
			if p.spaceIdentity.ID != 32 {
				t.Fatal("did not use the recovered ID")
			}
			return SpaceResult{Status: "ok"}, nil
		default:
			t.Fatalf("recovery must not dispatch %s", p.Op)
			return SpaceResult{}, nil
		}
	})
	open := SpaceRequest{Op: "open", Tab: "p1", URL: "https://example.test/"}
	if got := s.Call(t.Context(), open); got.Reason != "space_select_required" || calls != 0 {
		t.Fatal(got, calls)
	}
	if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" || got.SpaceMode != "temporary" || calls != 2 {
		t.Fatal(got, calls)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if id, err := readSpaceIdentity(root, temporaryIdentityFile); err != nil || id.ID != 32 || id.Nonce != nonce {
		t.Fatal(id, err)
	}
	if _, err := root.Stat(retired); err != nil {
		t.Fatal(err)
	}
	if got := s.Call(t.Context(), open); got.Status != "ok" || calls != 3 {
		t.Fatal(got, calls)
	}
}

// Ego may give the original numeric ID to a new Space after Ego alone restarts.
func TestDedicatedSpaceAcceptsReusedOriginalID(t *testing.T) {
	const primary = `{"boot":"boot","nonce":"0123456789abcdef0123456789abcdef","spaceId":1}`
	const nonce = "2123456789abcdef0123456789abcdef"
	for _, mode := range []string{"create", "recover"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{identityFile: primary, pendingFile: "original pending"}
			if mode == "recover" {
				files[temporaryIdentityFile] = `{"boot":"boot","nonce":"` + nonce + `","spaceId":0}`
			}
			for name, data := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var ops []string
			var temporary, opened string
			s := newDedicatedSpace(dir, "boot", &controllerGuard{}, func(_ context.Context, p spacePacket) (SpaceResult, error) {
				ops = append(ops, p.Op)
				switch {
				case p.Op == "verify" && p.Nonce == "0123456789abcdef0123456789abcdef":
					return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
				case p.Op == "create" || p.Op == "recover":
					temporary = p.Nonce
					return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "1"}}, nil
				case p.Op == "open":
					opened = p.Nonce
				}
				return SpaceResult{Status: "ok"}, nil
			})
			if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" || got.SpaceMode != "temporary" {
				t.Fatal(got, ops)
			}
			if got := s.Call(t.Context(), SpaceRequest{Op: "open", Tab: "p1", URL: "https://example.test/"}); got.Status != "ok" || opened != temporary {
				t.Fatal(got, ops)
			}
			want := []string{"verify", "create", "tabs", "open"}
			if mode == "recover" {
				want = []string{"recover", "tabs", "open"}
				if temporary != nonce {
					t.Fatal("recovered another intent")
				}
			}
			if !slices.Equal(ops, want) {
				t.Fatal(ops)
			}
			for name, content := range map[string]string{identityFile: primary, pendingFile: "original pending"} {
				if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != content {
					t.Fatalf("original %s changed: %v", name, err)
				}
			}
		})
	}
}

func runSpaceBridgeFixture(t *testing.T, body string) {
	t.Helper()
	runSpaceBridgeFixtureWithin(t, body, 0)
}

// runSpaceBridgeFixtureWithin also fails the fixture when the node process is
// still running after limit; zero means no limit.
func runSpaceBridgeFixtureWithin(t *testing.T, body string, limit time.Duration) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	path, err := filepath.Abs("space.mjs")
	if err != nil {
		t.Fatal(err)
	}
	const head = `
import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';
const { runSpace } = await import(pathToFileURL(process.argv[1]));
const nonce = '2123456789abcdef0123456789abcdef';
const title = 'RobotGo dedicated ' + nonce;
const original = 'RobotGo dedicated 0123456789abcdef0123456789abcdef';
const clear = async () => {};
let spaces, selected = [];
globalThis.listTaskSpaces = async () => spaces;
`
	ctx := t.Context()
	if limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limit)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, node, "--input-type=module", "-e", head+body, path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixed bridge fixture: %v: %s", err, output)
	}
}

func TestDedicatedSpaceBridgeAcceptsReusedOriginalID(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:0, ownership:'user', title:'other'}];
globalThis.taskSpace = async key => {
  if (key === title) spaces.push({id:1, ownership:'agent', title});
  return {spaceId:1, tabs:async () => []};
};
assert.deepEqual(await runSpace({op:'create', nonce, stopPath:'fixture', excludedSpaceId:1}, clear), {status:'ok', values:{space_id:'1'}});
`)
}

// Creation reports an ID that existed beforehand, and the registry then shows
// it under the new title, so only the pre-create ID set can reject it.
func TestDedicatedSpaceBridgeRejectsPresentOriginalID(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:1, ownership:'agent', title:original}];
globalThis.taskSpace = async key => {
  selected.push(key);
  if (key === title) spaces = [{id:1, ownership:'agent', title}];
  return {spaceId:1, tabs:async () => []};
};
assert.deepEqual(await runSpace({op:'create', nonce, stopPath:'fixture', excludedSpaceId:1, retiredSpaceId:2}, clear), {status:'outcome_unknown'});
assert.deepEqual(selected, [title]);
`)
}

// The ownership changes between the two registry reads, so only the check in
// recover itself can reject the first observation.
func TestDedicatedSpaceBridgeRecoverChecksFirstOwnership(t *testing.T) {
	runSpaceBridgeFixture(t, `
let reads = 0;
globalThis.listTaskSpaces = async () => [{id:3, ownership: ++reads === 1 ? 'user' : 'agent', title}];
globalThis.taskSpace = async id => ({spaceId:id, tabs:async () => []});
assert.deepEqual((await runSpace({op:'recover', nonce, stopPath:'fixture', spaceId:0, excludedSpaceId:9}, clear)).values, {space_failure:'identity_mismatch'});
`)
}

// After Ego restarts, a saved ID may belong to a Space RobotGo never created.
// It counts as absent, and that Space is never opened.
func TestDedicatedSpaceBridgeTreatsOccupiedIDAsAbsent(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:0, ownership:'user', title:'home'}, {id:1, ownership:'user', title:'someone else'}];
globalThis.taskSpace = async key => { selected.push(key); return {spaceId:key, tabs:async () => []}; };
for (const op of ['verify', 'tabs'])
  assert.deepEqual((await runSpace({op, nonce, stopPath:'fixture', spaceId:1}, clear)).values, {space_absent:'true'});
assert.equal((await runSpace({op:'open', nonce, stopPath:'fixture', spaceId:1, tab:'p1', url:'https://example.test/'}, clear)).status, 'denied');
assert.deepEqual(selected, []);
`)
}

// Ego kept the name but moved it to another ID: not absent, and not adopted.
func TestDedicatedSpaceBridgeKeepsMismatchWhenNameElsewhere(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:1, ownership:'user', title:'someone else'}, {id:4, ownership:'agent', title}];
globalThis.taskSpace = async key => { selected.push(key); return {spaceId:key, tabs:async () => []}; };
assert.deepEqual((await runSpace({op:'verify', nonce, stopPath:'fixture', spaceId:1}, clear)).values, {space_failure:'identity_mismatch'});
assert.deepEqual(selected, []);
`)
}

func TestDedicatedSpaceBridgeKeepsMismatchForDuplicateID(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:1, ownership:'user', title:'someone else'}, {id:1, ownership:'agent', title:'another'}];
globalThis.taskSpace = async key => { selected.push(key); return {spaceId:key, tabs:async () => []}; };
assert.deepEqual((await runSpace({op:'verify', nonce, stopPath:'fixture', spaceId:1}, clear)).values, {space_failure:'identity_mismatch'});
assert.deepEqual(selected, []);
`)
}

// The original ID is held by another Space and the original name is gone.
func TestDedicatedSpaceBridgeCreatesPastOccupiedOriginalID(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:0, ownership:'user', title:'home'}, {id:1, ownership:'user', title:'someone else'}];
globalThis.taskSpace = async key => {
  selected.push(key);
  if (key === title) spaces.push({id:2, ownership:'agent', title});
  return {spaceId:2, tabs:async () => []};
};
assert.deepEqual(await runSpace({op:'create', nonce, stopPath:'fixture', excludedSpaceId:1, excludedNonce:'0123456789abcdef0123456789abcdef'}, clear), {status:'ok', values:{space_id:'2'}});
assert.deepEqual(selected, [title, 2]);
`)
}

// Without the replaced Space's nonce, an occupied ID still blocks creation.
func TestDedicatedSpaceBridgeNeedsNonceForOccupiedID(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:0, ownership:'user', title:'home'}, {id:1, ownership:'user', title:'someone else'}];
globalThis.taskSpace = async key => {
  selected.push(key);
  if (key === title) spaces.push({id:2, ownership:'agent', title});
  return {spaceId:2, tabs:async () => []};
};
assert.equal((await runSpace({op:'create', nonce, stopPath:'fixture', excludedSpaceId:1}, clear)).status, 'denied');
assert.deepEqual(selected, []);
`)
}

// Rotation checks the retired temporary Space, not the original one.
func TestDedicatedSpaceBridgeRotatesPastOccupiedRetiredID(t *testing.T) {
	runSpaceBridgeFixture(t, `
spaces = [{id:0, ownership:'user', title:'home'}, {id:1, ownership:'agent', title:original}, {id:2, ownership:'user', title:'someone else'}];
globalThis.taskSpace = async key => {
  selected.push(key);
  if (key === title) spaces.push({id:3, ownership:'agent', title});
  return {spaceId:3, tabs:async () => []};
};
assert.deepEqual(await runSpace({op:'create', nonce, stopPath:'fixture', excludedSpaceId:1, retiredSpaceId:2, retiredNonce:'1123456789abcdef0123456789abcdef'}, clear), {status:'ok', values:{space_id:'3'}});
assert.deepEqual(selected, [title, 3]);
`)
}

// Creation tells the bridge which random name the replaced Space had.
func TestDedicatedSpaceSendsReplacedNonces(t *testing.T) {
	const primaryNonce = "0123456789abcdef0123456789abcdef"
	const oldNonce = "1123456789abcdef0123456789abcdef"
	for _, mode := range []string{"original", "temporary"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{identityFile: `{"boot":"boot","nonce":"` + primaryNonce + `","spaceId":1}`}
			want := [2]string{primaryNonce, ""}
			if mode == "temporary" {
				files[temporaryIdentityFile] = `{"boot":"boot","nonce":"` + oldNonce + `","spaceId":2}`
				want[1] = oldNonce
			}
			for name, data := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var got [2]string
			creates := 0
			s := newDedicatedSpace(dir, "boot", &controllerGuard{}, func(_ context.Context, p spacePacket) (SpaceResult, error) {
				switch p.Op {
				case "verify":
					return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
				case "create":
					creates++
					got = [2]string{p.ExcludedNonce, p.RetiredNonce}
					return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "3"}}, nil
				}
				return SpaceResult{Status: "ok"}, nil
			})
			if r := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); r.Status != "ok" || r.SpaceMode != "temporary" {
				t.Fatal(r)
			}
			if creates != 1 || got != want {
				t.Fatalf("create packet nonces = %q, want %q (creates %d)", got, want, creates)
			}
		})
	}
}

func TestDedicatedSpaceRejectsUnsupportedTabBeforeDispatch(t *testing.T) {
	s := &DedicatedSpace{dir: t.TempDir(), guard: &controllerGuard{}, run: func(context.Context, spacePacket) (SpaceResult, error) {
		t.Error("unsupported tab reached the runner")
		return SpaceResult{}, errors.New("fixture timeout")
	}}
	for _, tab := range []string{"p2", "p3", "rg-test-example"} {
		if got := s.Call(t.Context(), SpaceRequest{Op: "open", Tab: tab, URL: "https://example.test/"}); got.Status != "denied" || got.Reason != "arguments" {
			t.Errorf("tab %q: %+v", tab, got)
		}
	}
	if _, err := os.Lstat(filepath.Join(s.dir, pendingFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected pending marker: %v", err)
	}
}

func TestDedicatedSpaceRejectsCloseBeforeDispatch(t *testing.T) {
	s := &DedicatedSpace{dir: t.TempDir(), guard: &controllerGuard{}, run: func(context.Context, spacePacket) (SpaceResult, error) {
		t.Error("close reached the runner")
		return SpaceResult{}, errors.New("fixture timeout")
	}}
	if got := s.Call(t.Context(), SpaceRequest{Op: "close", Tab: "p1"}); got.Status != "denied" || got.Reason != "arguments" {
		t.Errorf("close: %+v", got)
	}
	if _, err := os.Lstat(filepath.Join(s.dir, pendingFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected pending marker: %v", err)
	}
}

func TestDedicatedSpaceBridgeRejectsForeignSpaceAndStop(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	path, err := filepath.Abs("space.mjs")
	if err != nil {
		t.Fatal(err)
	}
	const fixture = `
import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';
const { runSpace } = await import(pathToFileURL(process.argv[1]));
const nonce = '0123456789abcdef0123456789abcdef';
const title = 'RobotGo dedicated ' + nonce;
const packet = {nonce, stopPath:'fixture', spaceId:3};
let spaces = [{id:9, ownership:'agent', title:'other account tab'}], selected = [];
globalThis.listTaskSpaces = async () => spaces;
globalThis.taskSpace = async key => {
  selected.push(key);
  if (key === title) spaces.push({id:3, ownership:'agent', title});
  return {spaceId:3, tabs:async () => []};
};
const clear = async () => {};
assert.equal((await runSpace({...packet, op:'create'}, clear)).values.space_id, '3');
assert.equal((await runSpace({...packet, op:'verify'}, clear)).status, 'ok');
assert.deepEqual((await runSpace({...packet, op:'verify', spaceId:9}, clear)).values, {space_failure:'identity_mismatch'});
assert.equal((await runSpace({...packet, op:'create'}, clear)).status, 'denied');
assert.equal((await runSpace({...packet, op:'open', tab:'p1', url:'https://example.test/'}, async () => { throw Error(); })).status, 'denied');
assert.deepEqual(selected, [title,3,3]);
assert.deepEqual((await runSpace({...packet, op:'tabs', spaceId:77}, clear)).values, {space_absent:'true'});
assert.deepEqual((await runSpace({...packet, op:'tabs', spaceId:9}, clear)).values, {space_failure:'identity_mismatch'});
assert.equal((await runSpace({...packet, op:'create', excludedSpaceId:3, nonce:'f'.repeat(32)}, clear)).status, 'denied', 'original reappeared');
assert.deepEqual(selected, [title,3,3]);
for (const [registry, reason] of [
  [{spaces:[]}, 'registry_not_array'],
  [[null], 'registry_id_missing'],
  [[{}], 'registry_id_missing'],
  [[{id:1.5}], 'registry_id_invalid_number'],
  [[{id:'3'}], 'registry_id_decimal_string'],
  [[{id:'03'}], 'registry_id_other'],
]) {
  spaces = registry;
  assert.deepEqual((await runSpace({...packet, op:'verify'}, clear)).values, {space_failure:reason});
}
spaces = [{id:0}, {id:-1}, {id:3, ownership:'agent', title}];
assert.deepEqual(await runSpace({...packet, op:'verify'}, clear), {status:'ok'});
assert.deepEqual((await runSpace({...packet, op:'tabs', spaceId:77}, clear)).values, {space_absent:'true'});
spaces.push({id:3, ownership:'user', title});
assert.deepEqual((await runSpace({...packet, op:'verify'}, clear)).values, {space_failure:'identity_mismatch'});
assert.equal((await runSpace({...packet, op:'create', excludedSpaceId:77, retiredSpaceId:3, nonce:'f'.repeat(32)}, clear)).status, 'denied');
globalThis.listTaskSpaces = async () => { throw Error('unavailable'); };
assert.deepEqual((await runSpace({...packet, op:'tabs'}, clear)).values, {space_failure:'registry_unavailable'});
spaces = [{id:3, ownership:'user', title}];
globalThis.listTaskSpaces = async () => spaces;
assert.deepEqual((await runSpace({...packet, op:'tabs'}, clear)).values, {space_failure:'identity_mismatch'});
spaces[0].ownership = 'agent';
globalThis.taskSpace = async id => ({spaceId:id, tabs:async () => { throw Error('unavailable'); }});
assert.deepEqual((await runSpace({...packet, op:'tabs'}, clear)).values, {space_failure:'tabs_unavailable'});
const recover = {...packet, op:'recover', spaceId:0, excludedSpaceId:9};
assert.deepEqual((await runSpace(recover, clear)).values, {space_failure:'tabs_unavailable'});
globalThis.taskSpace = async id => {
  assert.equal(id, 3, 'recover by numeric ID only');
  return {spaceId:id, tabs:async () => []};
};
assert.deepEqual((await runSpace(recover, clear)).values, {space_id:'3'});
assert.deepEqual((await runSpace({...recover, excludedSpaceId:3}, clear)).values, {space_id:'3'});
spaces.push({id:4, ownership:'agent', title});
assert.deepEqual((await runSpace(recover, clear)).values, {space_failure:'identity_mismatch'});
spaces = [{id:3, ownership:'agent', title}, {id:3, ownership:'user', title:'other'}];
assert.deepEqual((await runSpace(recover, clear)).values, {space_failure:'identity_mismatch'});
spaces = [{id:3, ownership:'user', title}];
assert.deepEqual((await runSpace(recover, clear)).values, {space_failure:'identity_mismatch'});
spaces = [{id:9, ownership:'user', title:'other'}];
assert.deepEqual((await runSpace(recover, clear)).values, {space_failure:'recovery_unconfirmed'});
globalThis.taskSpace = async key => {
  if (key === title) spaces.push({id:3, ownership:'agent', title});
  else assert.equal(key, 3);
  return {spaceId:3};
};
assert.deepEqual((await runSpace({...packet, op:'create', excludedSpaceId:9, retiredSpaceId:3}, clear)).values, {space_id:'3'});
`
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", fixture, path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixed bridge fixture: %v: %s", err, output)
	}
}

func TestDedicatedSpaceBridgeOpensOnlyDefaultP1(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	path, err := filepath.Abs("space.mjs")
	if err != nil {
		t.Fatal(err)
	}
	const fixture = `
import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';
const { runSpace } = await import(pathToFileURL(process.argv[1]));
const nonce = '0123456789abcdef0123456789abcdef';
const target = {label:'p1', url:'chrome://newtab/', targetId:'target-1'};
const url = 'https://example.test/';
let listed = [], replacement = null, calls = 0;
const page = {spaceId:3,label:'p1',targetId:target.targetId,goto:async dest => { calls++; listed = [{...target, url:dest, targetId:replacement ?? target.targetId, page}]; }};
const stub = () => ({...target, page});
globalThis.listTaskSpaces = async () => [{id:3, ownership:'agent', title:'RobotGo dedicated ' + nonce}];
globalThis.taskSpace = async id => ({spaceId:id, tabs:async () => listed});
const open = (tab = 'p1', noStop = async () => {}) => runSpace({nonce, stopPath:'fixture', spaceId:3, op:'open', tab, url}, noStop);
assert.equal((await open()).status, 'denied', 'missing p1');
listed = [stub(), stub()];
assert.equal((await open()).status, 'denied', 'ambiguous p1');
listed = [stub()];
assert.equal((await open('p2')).status, 'denied', 'unsupported label');
let stops = 0;
assert.equal((await open('p1', async () => { if (++stops === 2) throw Error('STOP'); })).status, 'denied');
assert.equal(calls, 0);
assert.equal((await open()).status, 'ok', 'default p1');
assert.equal((await open()).status, 'denied', 'must not overwrite a web page');
assert.equal(calls, 1);
listed = [stub()];
replacement = 'target-2';
assert.equal((await open()).status, 'outcome_unknown', 'target changed after dispatch');
`
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", fixture, path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("default tab fixture: %v: %s", err, output)
	}
}

func TestDedicatedSpaceDoesNotRetryUnconfirmedCreation(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	run := func(context.Context, spacePacket) (SpaceResult, error) {
		calls++
		return SpaceResult{}, errors.New("fixture timeout")
	}
	for range 2 {
		if _, err := openDedicatedSpace(t.Context(), dir, "boot", &controllerGuard{}, run); err == nil {
			t.Fatal("accepted unconfirmed creation")
		}
	}
	if calls != 1 {
		t.Fatalf("creation attempts=%d", calls)
	}
}

func TestSpaceCallTimeoutReasons(t *testing.T) {
	tabs := SpaceRequest{Op: "tabs"}
	replacedWant := SpaceResult{Status: "denied", Reason: "space_replaced_retry", SpaceMode: "temporary"}
	timeoutWant := SpaceResult{Status: "denied", Reason: "timeout"}
	otherWant := SpaceResult{Status: "denied", Reason: "browser_or_guard"}
	for _, tc := range []struct {
		name       string
		req        SpaceRequest
		lose, cold bool
		end        string
		want       SpaceResult
		creates    int
	}{
		{"replaced_cached", tabs, true, false, "deadline", replacedWant, 2},
		{"replaced_cold", tabs, true, true, "deadline", replacedWant, 2},
		{"tabs", tabs, false, false, "deadline", timeoutWant, 1},
		{"read", SpaceRequest{Op: "read", Tab: "p1"}, false, false, "deadline", timeoutWant, 1},
		{"cancelled", tabs, false, false, "cancel", otherWant, 1},
		{"runner_error", tabs, false, false, "error", otherWant, 1},
		{"write", SpaceRequest{Op: "scroll", Tab: "p1", Direction: "down"}, false, false, "deadline", SpaceResult{Status: "outcome_unknown"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			guard := &controllerGuard{}
			var creates int
			var lost, hang bool
			var cancel context.CancelFunc
			run := func(ctx context.Context, p spacePacket) (SpaceResult, error) {
				switch {
				case p.Op == "create":
					creates++
					return SpaceResult{Status: "ok", Values: map[string]string{"space_id": strconv.Itoa(creates + 30)}}, nil
				case lost && p.spaceIdentity.ID == 31:
					return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
				case hang:
					switch tc.end {
					case "error":
						return SpaceResult{}, errors.New("cli failed")
					case "cancel":
						cancel()
					}
					<-ctx.Done()
					return SpaceResult{}, ctx.Err()
				}
				return SpaceResult{Status: "ok"}, nil
			}
			s := newDedicatedSpace(dir, "boot", guard, run)
			if got := s.Call(t.Context(), tabs); got.Status != "ok" {
				t.Fatal(got)
			}
			if tc.cold {
				s = newDedicatedSpace(dir, "boot", guard, run)
			}
			lost, hang = tc.lose, true
			ctx, stop := context.WithTimeout(t.Context(), time.Second)
			defer stop()
			cancel = stop
			if got := s.Call(ctx, tc.req); !reflect.DeepEqual(got, tc.want) || creates != tc.creates {
				t.Fatalf("got %+v creates %d", got, creates)
			}
			audited := guard.phases[len(guard.phases)-1] == "timeout"
			if wantAudit := tc.want.Reason == "timeout" || tc.want.Reason == "space_replaced_retry"; audited != wantAudit {
				t.Fatal(guard.phases)
			}
			if tc.req.Op != "tabs" {
				return
			}
			hang = false
			if got := s.Call(t.Context(), tabs); got.Status != "ok" || creates != tc.creates {
				t.Fatal(got, creates)
			}
		})
	}
}

func TestSpaceCallTimeoutReasonsRetire(t *testing.T) {
	for _, cold := range []bool{false, true} {
		dir := t.TempDir()
		guard := &controllerGuard{}
		var creates int
		lost := map[uint64]bool{}
		var hang bool
		run := func(ctx context.Context, p spacePacket) (SpaceResult, error) {
			switch {
			case p.Op == "create":
				creates++
				return SpaceResult{Status: "ok", Values: map[string]string{"space_id": strconv.Itoa(creates + 30)}}, nil
			case lost[p.spaceIdentity.ID]:
				return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
			case hang:
				<-ctx.Done()
				return SpaceResult{}, ctx.Err()
			}
			return SpaceResult{Status: "ok"}, nil
		}
		s := newDedicatedSpace(dir, "boot", guard, run)
		tabs := SpaceRequest{Op: "tabs"}
		s.Call(t.Context(), tabs)
		lost[31] = true
		if got := s.Call(t.Context(), tabs); got.Status != "ok" || got.SpaceMode != "temporary" || creates != 2 {
			t.Fatal(got, creates)
		}
		if cold {
			s = newDedicatedSpace(dir, "boot", guard, run)
		}
		lost[32], hang = true, true
		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		got := s.Call(ctx, tabs)
		stop()
		want := SpaceResult{Status: "denied", Reason: "space_replaced_retry", SpaceMode: "temporary"}
		if !reflect.DeepEqual(got, want) || creates != 3 {
			t.Fatalf("cold=%v got %+v creates %d phases %v", cold, got, creates, guard.phases)
		}
		hang = false
		if got := s.Call(t.Context(), tabs); got.Status != "ok" || creates != 3 {
			t.Fatal(got, creates)
		}
	}
}
