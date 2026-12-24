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

const routeStoppedReceipt = `{"status":"denied","completed":1,"step_state":"not_started","stop_reason":"route_changed","reads":[]}`

func TestSpaceBatchRouteReceipt(t *testing.T) {
	click := spaceAction{Action: "click", Element: "apply"}
	read := spaceAction{Action: "read"}
	fill := spaceAction{Action: "fill", Element: "query"}
	for _, tc := range []struct {
		name    string
		actions []spaceAction
		receipt string
		want    string
	}{
		{"remaining steps", []spaceAction{click, read}, routeStoppedReceipt, "denied"},
		{"final click", []spaceAction{read, click}, `{"status":"ok","completed":2,"stop_reason":"route_changed","reads":[{"step":1,"data":{}}]}`, "ok"},
		{"unknown write", []spaceAction{click, click}, `{"status":"outcome_unknown","completed":1,"step_state":"unknown","stop_reason":"route_changed","reads":[]}`, ""},
		{"last completed action not click", []spaceAction{fill, read}, routeStoppedReceipt, ""},
		{"no completed action", []spaceAction{click, read}, `{"status":"denied","completed":0,"step_state":"not_started","stop_reason":"route_changed","reads":[]}`, ""},
		{"next step denied", []spaceAction{click, read}, `{"status":"denied","completed":1,"step_state":"denied","stop_reason":"route_changed","reads":[]}`, ""},
		{"null marker", []spaceAction{click}, `{"status":"ok","completed":1,"stop_reason":null,"reads":[]}`, ""},
		{"unrecognized marker", []spaceAction{click}, `{"status":"ok","completed":1,"stop_reason":"other","reads":[]}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := spaceBatchStatus(map[string]string{"part_00": tc.receipt}, tc.actions)
			if tc.want == "" {
				if got != "" || !errors.Is(err, errBridgeRecord) {
					t.Fatalf("want invalid receipt error, got status=%q err=%v", got, err)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("want valid route receipt with status=%q, got status=%q err=%v", tc.want, got, err)
			}
		})
	}
}

func TestSpaceBatchRouteWriteLease(t *testing.T) {
	for _, tc := range []struct {
		name, receipt string
		auditErr      error
		wantLocked    bool
	}{
		{"confirmed route change", routeStoppedReceipt, nil, false},
		{"post-write audit fails", routeStoppedReceipt, errors.New("fixture audit failure"), true},
		{"invalid route receipt", `{"status":"denied","completed":1,"step_state":"not_started","stop_reason":null,"reads":[]}`, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			pending := filepath.Join(dir, pendingFile)
			guard := &controllerGuard{auditErr: map[string]error{"after_write": tc.auditErr}}
			var calls int
			s := newDedicatedSpace(dir, "boot", guard, func(_ context.Context, p spacePacket) (SpaceResult, error) {
				calls++
				if _, err := os.Stat(pending); err != nil {
					t.Fatalf("call %d dispatched without pending marker: %v", calls, err)
				}
				receipt := tc.receipt
				switch calls {
				case 1:
					if len(p.Actions) != 2 || p.Actions[0].Action != "click" || p.Actions[0].Element != "apply" || p.Actions[1].Action != "read" {
						t.Fatalf("unexpected route batch: %+v", p.Actions)
					}
				case 2:
					if len(p.Actions) != 1 || p.Actions[0].Action != "click" || p.Actions[0].Element != "probe" {
						t.Fatalf("unexpected follow-up batch: %+v", p.Actions)
					}
					receipt = `{"status":"ok","completed":1,"reads":[]}`
				default:
					t.Fatalf("unexpected dispatch %d", calls)
				}
				return SpaceResult{Status: "ok", Values: map[string]string{"part_00": receipt}}, nil
			})
			s.identity.ID = 3

			first := s.Call(t.Context(), SpaceRequest{Op: "batch", Tab: "p1", ActionsJSON: `[{"action":"click","element":"apply"},{"action":"read"}]`})
			_, pendingErr := os.Stat(pending)
			probe := SpaceRequest{Op: "batch", Tab: "p1", ActionsJSON: `[{"action":"click","element":"probe"}]`}
			if tc.wantLocked {
				if first.Status != "outcome_unknown" || pendingErr != nil || calls != 1 {
					t.Fatalf("want unknown outcome with retained pending marker, got %+v, pending=%v, calls=%d", first, pendingErr, calls)
				}
				if next := s.Call(t.Context(), probe); next.Status != "denied" || next.Reason != "write_locked" || calls != 1 {
					t.Fatalf("want locked probe without dispatch, got %+v, calls=%d", next, calls)
				}
				return
			}
			if first.Status != "denied" || first.Values["part_00"] != routeStoppedReceipt || !os.IsNotExist(pendingErr) || calls != 1 {
				t.Fatalf("want stopped route receipt with pending marker removed, got %+v, pending=%v, calls=%d", first, pendingErr, calls)
			}
			if next := s.Call(t.Context(), probe); next.Status != "ok" || calls != 2 {
				t.Fatalf("want successful probe dispatch, got %+v, calls=%d", next, calls)
			}
		})
	}
}

func TestSpaceBatchRouteBridge(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	const fixture = `
import assert from 'node:assert/strict';
import {runSpace as runBridge} from './space.mjs';
const runSpace = (packet, noStop) => runBridge(packet, noStop, async () => {});
const nonce = '0123456789abcdef0123456789abcdef';
const initial = 'https://example.test/';
const click = {action:'click', element:'apply'}, read = {action:'read'};
const input = {action:'fill', element:'query', text:'fixture'};
const changed = {status:'denied', completed:1, step_state:'not_started', stop_reason:'route_changed', reads:[]};
const unknown = {status:'outcome_unknown', completed:0, step_state:'unknown', reads:[]};

for (const mode of ['hash', 'pushState', 'stale-tab', 'last', 'before-dispatch', 'normal',
  'reload-same-url', 'reload-last', 'new-document', 'new-document-cross-origin', 'new-frame', 'new-target', 'new-space', 'cross-origin', 'third-tab-url',
  'cdp-mismatch', 'no-ack', 'replaced-document', 'fill-textarea', 'fill-text', 'fill-search', 'single-click']) {
  const fill = mode.startsWith('fill-');
  const location = {href:initial};
  const window = {}; window.top = window;
  let document, loader = 'loader', frameID = 'frame', clicks = 0, tabChecks = 0, target = 'target', owner = 'agent';
  let tabURL = initial, frameURL = initial;
  const dispatched = [];
  const change = url => { location.href = frameURL = tabURL = url; };
  class HTMLButtonElement {
    id = 'apply'; type = 'button'; isConnected = true;
    get ownerDocument() { return pinned; }
    getClientRects() { return [1]; }
    matches() { return false; }
    getAttribute() { return ''; }
    click() {
      clicks++;
      if (mode === 'normal' || mode === 'single-click') return;
      change(mode === 'pushState' ? new URL('/done?fixture=1', initial).href : initial+'#done');
      if (mode === 'stale-tab') tabURL = initial;
      if (mode === 'reload-same-url' || mode === 'reload-last') { change(initial); loader = 'other'; }
      if (mode.startsWith('new-document')) loader = 'other';
      if (mode === 'new-document-cross-origin') change('https://other.test/');
      if (mode === 'new-frame') { frameID = 'other'; loader = 'other'; }
      if (mode === 'new-target') target = 'other';
      if (mode === 'new-space') owner = 'other';
      if (mode === 'cross-origin') change('https://other.test/');
      if (mode === 'third-tab-url') tabURL = initial+'#third';
      if (mode === 'cdp-mismatch') frameURL = initial+'#third';
      if (mode === 'replaced-document') document = {};
    }
  }
  const events = [];
  let tracked = 'initial', state = tracked, updates = 0;
  class Field extends HTMLButtonElement {
    id = 'query';
    dispatchEvent(event) {
      events.push([event.type, event.bubbles, event.composed]);
      if (event.type === 'input' && this.value !== tracked) {
        state = tracked = this.value;
        updates++;
      }
    }
  }
  class HTMLTextAreaElement extends Field {
    type = 'textarea';
    #value = 'initial';
    get value() { return this.#value; }
    set value(value) { this.#value = value; }
  }
  class HTMLInputElement extends Field {
    type = mode.slice('fill-'.length);
    #value = 'initial';
    get value() { return this.#value; }
    set value(value) { this.#value = value; }
  }
  const button = new HTMLButtonElement();
  const field = !fill || mode === 'fill-textarea' ? new HTMLTextAreaElement() : new HTMLInputElement();
  // Model a controlled field's instance accessor and its input-time value check.
  const value = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(field), 'value');
  Object.defineProperty(field, 'value', {
    get() { return value.get.call(this); },
    set(next) { tracked = next; value.set.call(this, next); }
  });
  const pinned = document = {title:'Fixture',
    body:{get innerText() { return 'state='+state+' updates='+updates; }},
    querySelectorAll:() => [button,field]};
  const page = {spaceId:3,label:'p1',targetId:'target',async cdp(method, args) {
    if (method === 'Page.getFrameTree') {
      const u = new URL(frameURL), urlFragment = u.hash;
      u.hash = '';
      return {frameTree:{frame:{id:frameID,loaderId:loader,url:u.href,urlFragment}}};
    }
    if (method === 'DOM.getDocument') return {root:{nodeType:9,backendNodeId:1}};
    if (method === 'DOM.resolveNode') return {object:{objectId:'pinned'}};
    assert.equal(method, 'Runtime.callFunctionOn');
    assert.equal(args.objectId, 'pinned');
    const arg = args.arguments[0].value;
    dispatched.push(arg.op);
    const value = eval('('+args.functionDeclaration+')').call(pinned, arg);
    if (mode === 'no-ack') throw new Error('receipt lost after dispatch');
    return {result:{value}};
  }};
  globalThis.listTaskSpaces = async () => [{id:3,ownership:owner,title:'RobotGo dedicated '+nonce}];
  globalThis.taskSpace = async id => ({spaceId:id,tabs:async () => {
    if (++tabChecks === 2 && mode === 'before-dispatch') change(initial+'#early');
    return [{label:'p1',targetId:target,url:tabURL,page}];
  }});
  const packet = {nonce,spaceId:3,tab:'p1',stopPath:'fixture'};
  if (!fill && mode !== 'before-dispatch') {
    // The same click on its own: done, or done and the page reloaded, else unconfirmed.
    const single = await runSpace({...packet,op:'click',element:'apply'}, async () => {});
    const done = ['normal','single-click','reload-same-url','reload-last','new-document'].includes(mode);
    assert.deepEqual(single, {status:done ? 'ok' : 'outcome_unknown'}, mode+' single');
    assert.equal(clicks, 1, mode+' single');
    if (mode === 'single-click') continue;
    change(initial);
    [document, loader, frameID, target, owner, clicks, tabChecks] = [pinned, 'loader', 'frame', 'target', 'agent', 0, 0];
    dispatched.length = 0;
  }
  const actions = ['last','reload-last'].includes(mode) ? [click] : fill ? [input,read] : [click,read];
  const result = await runSpace({...packet,op:'batch',actions}, async () => {});
  assert.equal(result.status, 'ok', mode+' transport');
  const receipt = JSON.parse(Object.values(result.values).join(''));
  if (mode === 'before-dispatch') {
    assert.deepEqual(receipt, {status:'denied',completed:0,step_state:'not_started',reads:[],reason:'page_changed'}, mode);
    assert.deepEqual(dispatched, [], mode);
    assert.equal(clicks, 0, mode);
  } else if (mode === 'normal' || fill) {
    assert.equal(receipt.status, 'ok', mode);
    assert.equal(receipt.completed, 2, mode);
    assert.equal(receipt.reads[0].step, 2, mode);
    assert.equal(receipt.stop_reason, undefined, mode);
    assert.deepEqual(dispatched, [fill ? 'fill' : 'click','read'], mode);
    assert.equal(clicks, fill ? 0 : 1, mode);
    if (fill) {
      assert.equal(field.value, input.text, mode+' DOM value');
      assert.deepEqual(events, [['input', true, true]], mode+' events');
      assert.equal(receipt.reads[0].data.text, 'state=fixture updates=1', mode+' application state');
    }
  } else {
    const expected = ['hash','pushState','stale-tab','reload-same-url','new-document'].includes(mode) ? changed :
      ['last','reload-last'].includes(mode) ?
      {status:'ok',completed:1,stop_reason:'route_changed',reads:[]} : unknown;
    assert.deepEqual(receipt, expected, mode);
    assert.deepEqual(dispatched, ['click'], mode);
    assert.equal(clicks, 1, mode);
  }
}
`
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", fixture)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("batch route bridge fixture: %v: %s", err, output)
	}
}

func TestSpaceBatchBridge(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	const fixture = `
import assert from 'node:assert/strict';
import {runSpace as runBridge} from './space.mjs';
const runSpace = (packet, noStop) => runBridge(packet, noStop, async () => {});
const nonce = '0123456789abcdef0123456789abcdef';
const url = 'https://example.test/';
const read = {action:'read'}, click = {action:'click',element:'apply'};
let mode, loader, calls, fragment, tabURL = url;
const page = {spaceId:3,label:'p1',targetId:'target',cdp: async (method, args) => {
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'one',loaderId:String(loader),url,urlFragment:fragment}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9,backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'doc'}};
  assert.equal(method, 'Runtime.callFunctionOn');
  assert.equal(args.objectId, 'doc');
  const {op,observeClick} = args.arguments[0].value;
  calls.push(op);
  if (op === 'read') {
    if (mode === 'changed-fragment') fragment = '#other';
    return {result:{value:{text:mode === 'large' ? '汉'.repeat(1000) : 'observed-'+calls.length}}};
  }
  if (mode === 'changed') loader++;
  if (mode === 'error') throw Error('post-send');
  return {result:{value:mode === 'denied' ? 'denied' : observeClick ? {status:'ok',url} : 'ok'}};
}};
globalThis.listTaskSpaces = async () => [{id:3,ownership:'agent',title:'RobotGo dedicated '+nonce}];
globalThis.taskSpace = async id => ({spaceId:id,tabs:async () => [{label:'p1',targetId:'target',url:tabURL,page}]});
const packet = {nonce,spaceId:3,op:'batch',tab:'p1',stopPath:'fixture'};
for (const [fault,status,completed,state,expected] of [
  ['ok','ok',3,undefined,['read','click','read']],
  ['STOP','denied',1,'not_started',['read']],
  ['denied','denied',1,'denied',['read','click']],
  ['changed','denied',2,'not_started',['read','click']],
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
