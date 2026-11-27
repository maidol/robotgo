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
	"testing"
)

func TestSpaceBatchWriteLease(t *testing.T) {
	for _, status := range []string{"ok", "denied", "outcome_unknown", "malformed"} {
		t.Run(status, func(t *testing.T) {
			dir := t.TempDir()
			var calls int
			s := newDedicatedSpace(dir, "boot", &controllerGuard{}, func(_ context.Context, p spacePacket) (SpaceResult, error) {
				calls++
				if p.ActionsJSON != "" || len(p.Actions) != 2 || p.Actions[0].Action != "read" || p.Actions[1].Element != "apply" {
					t.Fatal("runner did not receive the validated actions", p.Actions)
				}
				if _, err := os.Stat(filepath.Join(dir, pendingFile)); err != nil {
					t.Fatal("write dispatched without marker", err)
				}
				receipt := `{"status":"` + status + `","completed":1,"step_state":"unknown","reads":[{"step":1,"data":{}}]}`
				if status == "ok" {
					receipt = `{"status":"ok","completed":2,"reads":[{"step":1,"data":{}}]}`
				} else if status == "denied" {
					receipt = `{"status":"denied","completed":1,"step_state":"not_started","reads":[{"step":1,"data":{}}]}`
				}
				return SpaceResult{Status: "ok", Values: map[string]string{"part_00": receipt}}, nil
			})
			s.identity.ID = 3
			request := func(actions string) SpaceRequest {
				return SpaceRequest{Op: "batch", Tab: "p1", ActionsJSON: actions}
			}
			if got := s.Call(t.Context(), request(`[{"action":"click","element":"apply"},{"action":"read","text":""}]`)); got.Reason != "arguments" || calls != 0 {
				t.Fatal(got, calls)
			}
			r := request(`[{"action":"read"},{"action":"click","element":"apply"}]`)
			want := status
			if status == "malformed" {
				want = "outcome_unknown"
			}
			if got := s.Call(t.Context(), r); got.Status != want || calls != 1 || (got.Values != nil) != (status != "malformed") {
				t.Fatal(got, calls)
			}
			_, err := os.Stat(filepath.Join(dir, pendingFile))
			if want == "outcome_unknown" && err != nil || want != "outcome_unknown" && !os.IsNotExist(err) {
				t.Fatal("unexpected pending marker status", err)
			}
		})
	}
}

func TestSpaceBatchBridge(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	const fixture = `
import assert from 'node:assert/strict';
import { runSpace } from './space.mjs';
const nonce = '0123456789abcdef0123456789abcdef';
const url = 'https://example.test/';
const read = {action:'read'}, click = {action:'click',element:'apply'};
let mode, loader, calls, fragment, tabURL = url;
const page = {cdp: async (method, args) => {
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'one',loaderId:String(loader),url,urlFragment:fragment}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9,backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'doc'}};
  assert.equal(method, 'Runtime.callFunctionOn');
  assert.equal(args.objectId, 'doc');
  const {op} = args.arguments[0].value;
  calls.push(op);
  if (op === 'read') {
    if (mode === 'changed-fragment') fragment = '#other';
    return {result:{value:{text:mode === 'large' ? '汉'.repeat(1000) : 'observed-'+calls.length}}};
  }
  if (mode === 'changed') loader++;
  if (mode === 'error') throw Error('post-send');
  return {result:{value:mode === 'denied' ? 'denied' : 'ok'}};
}};
globalThis.listTaskSpaces = async () => [{id:3,ownership:'agent',title:'RobotGo dedicated '+nonce}];
globalThis.taskSpace = async id => ({spaceId:id,tabs:async () => [{label:'p1',targetId:'target',url:tabURL,page}]});
const packet = {nonce,spaceId:3,op:'batch',tab:'p1',stopPath:'fixture'};
for (const [fault,status,completed,state,expected] of [
  ['ok','ok',3,undefined,['read','click','read']],
  ['STOP','denied',1,'not_started',['read']],
  ['denied','denied',1,'denied',['read','click']],
  ['changed','outcome_unknown',1,'unknown',['read','click']],
  ['error','outcome_unknown',1,'unknown',['read','click']],
]) {
  mode = fault; loader = 1; calls = [];
  const result = await runSpace({...packet,actions:[read,click,read]}, async () => {
    if (fault === 'STOP' && calls.length) throw Error('STOP');
  });
  assert.equal(result.status,'ok',fault+' receipt transport');
  const receipt = JSON.parse(Object.values(result.values).join(''));
  assert.equal(receipt.status,status,fault);
  assert.equal(receipt.completed,completed,fault);
  assert.equal(receipt.step_state,state,fault);
  assert.deepEqual(calls,expected,fault);
  assert.deepEqual(receipt.reads,status === 'ok' ? [
    {step:1,data:{text:'observed-1'}},{step:3,data:{text:'observed-3'}},
  ] : [{step:1,data:{text:'observed-1'}}],fault);
}
calls = [];
assert.equal((await runSpace({...packet,actions:[click,{action:'navigate'}]}, async () => {})).status,'denied');
assert.deepEqual(calls,[]);
mode = 'large'; loader = 1;
const bounded = await runSpace({...packet,actions:[read,read,click]}, async () => {});
const receipt = JSON.parse(Object.values(bounded.values).join(''));
assert.equal(receipt.completed,3);
assert.deepEqual(receipt.reads,[{step:1,data:{text:'汉'.repeat(1000)}},{step:2,data:null}]);

// CDP splits the fragment out of frame.url, while Ego reports the full tab URL.
const readPacket = {...packet,op:'read'};
tabURL = url + '#inbox';
for (const [name, initial, expectedStatus, expectedCalls] of [
  ['matching-fragment','#inbox','ok',['read']],
  ['wrong-fragment','#other','denied',[]],
  ['changed-fragment','#inbox','denied',['read']],
]) {
  mode = name; fragment = initial; calls = [];
  const result = await runSpace(readPacket, async () => {});
  assert.equal(result.status,expectedStatus,name);
  assert.deepEqual(calls,expectedCalls,name);
  if (expectedStatus === 'ok') assert.deepEqual(JSON.parse(Object.values(result.values).join('')),{text:'observed-1'});
  else assert.equal(result.values,undefined,name);
}

globalThis.taskSpace = async id => ({spaceId:id,tabs:async () => [
  {label:'p1',url:'https://user:fixture@EXAMPLE.test/mail?session=fixture#inbox'},
  {label:'p2',url:'chrome://newtab/'},
  {label:'p3',url:'data:text/plain,fixture'},
  {label:'p4',url:'not a URL'},
]});
const tabs = await runSpace({...packet,op:'tabs',tab:''}, async () => {});
assert.equal(tabs.status,'ok');
assert.deepEqual(Object.values(tabs.values).join('').split('\n').map(line => JSON.parse(line)), [
  {tab:'p1',url:'https://example.test/mail'},
  {tab:'p2',url:'chrome://newtab/'},
  {tab:'p3',url:''},
  {tab:'p4',url:''},
]);
`
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", fixture)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("batch bridge fixture: %v: %s", err, output)
	}
}
