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
	"testing"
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
assert.equal((await runSpace({...packet, op:'verify', spaceId:9}, clear)).status, 'denied');
assert.equal((await runSpace({...packet, op:'create'}, clear)).status, 'denied');
assert.equal((await runSpace({...packet, op:'open', tab:'p1', url:'https://example.test/'}, async () => { throw Error(); })).status, 'denied');
assert.deepEqual(selected, [title,3,3]);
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
const page = {goto:async dest => { calls++; listed = [{...target, url:dest, targetId:replacement ?? target.targetId, page}]; }};
const stub = () => ({...target, page});
globalThis.listTaskSpaces = async () => [{id:3, ownership:'agent', title:'RobotGo dedicated ' + nonce}];
globalThis.taskSpace = async () => ({tabs:async () => listed});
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
