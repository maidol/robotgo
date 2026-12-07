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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// busyFixture is shared by the bridge cases: a page whose CDP calls the case
// can hold back, and a count of every Runtime.callFunctionOn that was sent.
const busyFixture = `
const spaceId = 3, url = 'https://example.test/';
let frames = 0, sent = 0, delay = 0, hangFrom = Infinity, afterSend = '', hangMethods = new Set();
const never = () => new Promise(() => {});
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const page = {spaceId, label:'p1', targetId:'t1', cdp:async (method, params) => {
  if (method === 'Runtime.callFunctionOn') {
    sent++;
    return {result:{value: params.arguments[0].value.op === 'read' ? {title:'t'} : 'ok'}};
  }
  if (hangMethods.has(method)) await never();
  if (method === 'Page.getFrameTree') {
    frames++;
    if (frames >= hangFrom) await never();
    if (sent > 0 && afterSend === 'slow') await wait(100);
    if (sent > 0 && afterSend === 'throw') throw Error('cdp');
  }
  if (delay) await wait(delay);
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'f', loaderId:'l', url}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'o'}};
  throw Error('unexpected ' + method);
}};
spaces = [{id:spaceId, ownership:'agent', title}];
globalThis.taskSpace = async () => ({spaceId, tabs:async () => [{label:'p1', targetId:'t1', url, page}]});
const busy = {status:'denied', reason:'page_busy'};
const run = (op, more = {}, busyMs = 40) => runSpace({op, nonce, stopPath:'fixture', spaceId, tab:'p1', ...more}, clear, async () => {}, () => {}, busyMs);
const reset = () => { frames = 0; sent = 0; delay = 0; hangFrom = Infinity; afterSend = ''; hangMethods = new Set(); };
`

func TestSpaceBridgePageBusyBeforeTheBoundary(t *testing.T) {
	runSpaceBridgeFixture(t, busyFixture+`
const ops = [['read'], ['click', {element:'go'}], ['fill', {element:'q', text:'x'}], ['scroll', {direction:'down'}]];
for (const [op, more] of ops) {
  for (const method of ['Page.getFrameTree', 'DOM.getDocument', 'DOM.resolveNode']) {
    reset();
    hangMethods.add(method);
    assert.deepEqual(await run(op, more), busy, op + ' ' + method);
    assert.equal(sent, 0, op + ' ' + method + ' sent an action');
  }
  // The check right before the action is the second getFrameTree call that
  // follows pinning (the first two belong to pinning itself).
  reset();
  hangFrom = 3;
  assert.deepEqual(await run(op, more), busy, op + ' check');
  assert.equal(sent, 0, op + ' check sent an action');
}
reset();
assert.deepEqual(await run('read'), {status:'ok', values:{part_00:'{"title":"t"}'}}, 'idle page');
`)
}

func TestSpaceBridgePageBusyAnswersWithinTheBudget(t *testing.T) {
	runSpaceBridgeFixture(t, busyFixture+`
reset();
delay = 20; // four pinning calls take about 80 ms, inside the 1 s budget
const out = await run('read', {}, 1000);
assert.equal(out.status, 'ok');
assert.equal(sent, 1);
`)
}

// The budget is shared by the calls of one stage; giving each call its own
// window would let three slow calls through.
func TestSpaceBridgePageBusyBudgetIsSharedPerStage(t *testing.T) {
	runSpaceBridgeFixture(t, busyFixture+`
reset();
delay = 30; // every call fits 40 ms alone; pinning needs more than 40 ms
assert.deepEqual(await run('read'), busy);
assert.equal(sent, 0);
`)
}

func TestSpaceBridgePageBusyInABatch(t *testing.T) {
	runSpaceBridgeFixture(t, busyFixture+`
const batch = (actions, busyMs = 40) => run('batch', {actions}, busyMs).then(out => JSON.parse(Object.values(out.values).join('')));
reset();
// Pinning takes two getFrameTree calls, step 1 takes two more; the fifth is
// step 2's check.
hangFrom = 5;
assert.deepEqual(await batch([{action:'read'}, {action:'read'}]),
  {status:'denied', completed:1, step_state:'not_started', reason:'page_busy', reads:[{step:1, data:{title:'t'}}]});
assert.equal(sent, 1);
reset();
hangFrom = 3;
assert.deepEqual(await batch([{action:'fill', element:'q', text:'x'}]),
  {status:'denied', completed:0, step_state:'not_started', reason:'page_busy', reads:[]});
assert.equal(sent, 0);
reset();
hangMethods.add('DOM.getDocument');
assert.deepEqual(await run('batch', {actions:[{action:'read'}]}), busy);
`)
}

// After callFunctionOn has been sent nothing is budgeted: a slow read-back
// is waited for, and a failing one is outcome_unknown, never page_busy.
func TestSpaceBridgePageBusyIgnoredAfterTheBoundary(t *testing.T) {
	runSpaceBridgeFixture(t, busyFixture+`
const fill = {element:'q', text:'x'};
reset();
afterSend = 'slow'; // 100 ms against a 20 ms budget
assert.deepEqual(await run('fill', fill, 20), {status:'ok'});
assert.equal(sent, 1);
reset();
afterSend = 'throw';
assert.deepEqual(await run('fill', fill, 20), {status:'outcome_unknown'});
assert.equal(sent, 1);
`)
}

// A budget whose call came back must not keep the process alive for the rest
// of the window: with a 60 s budget the script still has to end at once.
func TestSpaceBridgePageBusyTimerDoesNotHoldTheProcess(t *testing.T) {
	runSpaceBridgeFixtureWithin(t, busyFixture+`
reset();
const out = await run('read', {}, 60000);
assert.equal(out.status, 'ok');
`, 2*time.Second)
}

// A page call the budget gave up on can keep Ego's connection open; the real
// bridge must still print its record and leave, or the Go side kills it and
// loses the record. The fixture keeps a handle open, as the connection does.
func TestDedicatedBridgeExitsWithAbandonedPageCall(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	dir := t.TempDir()
	space, err := os.ReadFile("space.mjs")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "space.mjs"), space, 0600); err != nil {
		t.Fatal(err)
	}
	if err := stageBridgePacket(dir, map[string]any{
		"mode": "dedicated", "op": "read", "nonce": "2123456789abcdef0123456789abcdef",
		"spaceId": 3, "stopPath": filepath.Join(dir, "STOP"), "tab": "p1",
	}); err != nil {
		t.Fatal(err)
	}
	const fixture = `
setInterval(() => {}, 60000); // the connection to Ego
const url = 'https://example.test/';
const page = {spaceId:3, label:'p1', targetId:'t1', cdp:() => new Promise(() => {})};
globalThis.listTaskSpaces = async () => [{id:3, ownership:'agent', title:'RobotGo dedicated 2123456789abcdef0123456789abcdef'}];
globalThis.taskSpace = async () => ({spaceId:3, tabs:async () => [{label:'p1', targetId:'t1', url, page}]});
await import("./bridge.mjs");
`
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--input-type=module", "-e", fixture)
	cmd.Dir = dir
	start := time.Now()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("bridge did not exit by itself after %v: %v", time.Since(start), err)
	}
	record, err := parseBridgeResult(0, out, nil)
	if err != nil || record.Status != "denied" || record.Reason != "page_busy" {
		t.Fatalf("%+v %v", record, err)
	}
}

const pageBusyHint = "The page is running a script and is not responding. Nothing was sent. Wait a few seconds and call again; ego_tabs still works."

func TestPageBusyReasonHintAndReadmes(t *testing.T) {
	if got := denialReason("page_busy"); got != "page_busy" {
		t.Fatal(got)
	}
	if got := Hint("denied", "page_busy"); got != pageBusyHint {
		t.Fatal(got)
	}
	example := `{"hint":"` + pageBusyHint + `","reason":"page_busy","space_mode":"temporary","status":"denied"}`
	for _, path := range []string{"../../README.md", "../../lang/README.zh.md"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "`"+example+"`") {
			t.Errorf("%s lacks the page_busy example", path)
		}
	}
}

func TestSpaceCallPageBusyLeavesWritesUnlocked(t *testing.T) {
	dir := t.TempDir()
	var replies []SpaceResult
	replies = append(replies, SpaceResult{Status: "denied", Reason: "page_busy"}, SpaceResult{Status: "ok"})
	calls := 0
	s := newDedicatedSpace(dir, "boot", &controllerGuard{}, func(_ context.Context, p spacePacket) (SpaceResult, error) {
		if p.Op != "fill" {
			return SpaceResult{Status: "ok"}, nil
		}
		calls++
		return replies[calls-1], nil
	})
	s.identity.ID = 3
	fill := SpaceRequest{Op: "fill", Tab: "p1", ID: "q", Text: "x"}
	got := s.Call(t.Context(), fill)
	if got.Status != "denied" || got.Reason != "page_busy" {
		t.Fatal(got)
	}
	if got := s.Call(t.Context(), fill); got.Status != "ok" || calls != 2 {
		t.Fatal(got, calls)
	}
}
