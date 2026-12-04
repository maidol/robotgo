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
	"testing"
)

func TestSpaceBatchBridgeDenialReasons(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/';
let loader = 1, value = 'ok', broken = false, nav = false, badRegistry = false;
const page = {spaceId, label:'p1', targetId:'t1', cdp:async method => {
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'f', loaderId:loader, url}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'o'}};
  if (nav) loader++;
  if (badRegistry) spaces = 'not an array';
  if (broken) throw Error('cdp');
  return {result:{value}};
}};
spaces = [{id:spaceId, ownership:'agent', title}];
globalThis.taskSpace = async () => ({spaceId, tabs:async () => [{label:'p1', targetId:'t1', url, page}]});
const fill = {action:'fill', element:'q', text:'x'}, read = {action:'read'};
const call = async (actions, stop = clear) => {
  const out = await runSpace({op:'batch', nonce, stopPath:'fixture', spaceId, tab:'p1', actions}, stop, async () => {});
  return JSON.parse(Object.values(out.values).join(''));
};
const denied = (step_state, reason) => ({status:'denied', completed:0, step_state, ...(reason && {reason}), reads:[]});
value = 'denied';
assert.deepEqual(await call([fill]), denied('denied', 'element_unavailable'));
value = 'ok';
let stops = 0;
assert.deepEqual(await call([fill], async () => { if (++stops === 2) throw Error('STOP'); }), denied('not_started', 'stopped'));
broken = true;
assert.deepEqual(await call([read]), denied('denied'));
assert.deepEqual(await call([fill]), {status:'outcome_unknown', completed:0, step_state:'unknown', reads:[]});
broken = false;
nav = true; // the step replaces the document
assert.deepEqual(await call([read]), denied('denied', 'page_changed'));
assert.deepEqual(await call([fill]), {status:'outcome_unknown', completed:0, step_state:'unknown', reads:[]});
nav = false;
const listed = spaces;
badRegistry = true; // the registry turns invalid during the step
assert.deepEqual(await call([read]), denied('denied', 'registry_not_array'));
badRegistry = false;
spaces = listed;
assert.deepEqual(await call([read]), denied('denied'));
`)
}

func TestSpaceBatchRouteChangedReason(t *testing.T) {
	clicks := []spaceAction{{Action: "click", Element: "apply"}, {Action: "click", Element: "next"}}
	const route = `{"status":"denied","completed":1,"step_state":"not_started","stop_reason":"route_changed",`
	status, reason, err := spaceBatchStatus(map[string]string{"part_00": route + `"reads":[]}`}, clicks)
	if status != "denied" || reason != "" || err != nil {
		t.Errorf("route_changed: got %q %q %v", status, reason, err)
	}
	status, reason, err = spaceBatchStatus(map[string]string{"part_00": route + `"reason":"page_changed","reads":[]}`}, clicks)
	if status != "" || reason != "" || !errors.Is(err, errBridgeRecord) {
		t.Errorf("route_changed with reason: got %q %q %v", status, reason, err)
	}
}

func TestSpaceBatchDenialReasonReceipt(t *testing.T) {
	click := []spaceAction{{Action: "click", Element: "apply"}}
	for _, tc := range []struct {
		receipt, status, reason string
		bad                     bool
	}{
		{`{"status":"denied","completed":0,"step_state":"denied","reason":"element_unavailable","reads":[]}`, "denied", "element_unavailable", false},
		{`{"status":"denied","completed":0,"step_state":"denied","reads":[]}`, "denied", "browser_or_guard", false},
		{`{"status":"denied","completed":0,"step_state":"denied","reason":"not_listed","reads":[]}`, "denied", "browser_or_guard", false},
		{`{"status":"ok","completed":1,"reads":[]}`, "ok", "", false},
		{`{"status":"ok","completed":1,"reason":"stopped","reads":[]}`, "", "", true},
		{`{"status":"outcome_unknown","completed":0,"step_state":"unknown","reason":"stopped","reads":[]}`, "", "", true},
		{`{"status":"denied","completed":0,"step_state":"denied","reason":"Error: page text","reads":[]}`, "", "", true},
		{`{"status":"denied","completed":0,"step_state":"denied","reason":1,"reads":[]}`, "", "", true},
	} {
		status, reason, err := spaceBatchStatus(map[string]string{"part_00": tc.receipt}, click)
		if status != tc.status || reason != tc.reason || (err != nil) != tc.bad {
			t.Errorf("%s: got %q %q %v", tc.receipt, status, reason, err)
		}
	}
}

func TestSpaceBatchDenialReasonCall(t *testing.T) {
	s := newDedicatedSpace(t.TempDir(), "boot", &controllerGuard{}, func(context.Context, spacePacket) (SpaceResult, error) {
		return SpaceResult{Status: "ok", Values: map[string]string{"part_00": `{"status":"denied","completed":0,"step_state":"denied","reason":"element_unavailable","reads":[]}`}}, nil
	})
	s.identity.ID = 3
	for range 2 { // a denied batch must release the write lock
		got := s.Call(t.Context(), SpaceRequest{Op: "batch", Tab: "p1", ActionsJSON: `[{"action":"click","element":"apply"}]`})
		if got.Status != "denied" || got.Reason != "element_unavailable" {
			t.Fatal(got)
		}
	}
}

func TestSpaceBridgeReadControlTypes(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/';
const el = (id, tagName, type) => ({id, tagName, type, innerText:'', getAttribute:() => null, getClientRects:() => [1]});
globalThis.window = globalThis; window.top = window;
globalThis.location = {href:url};
const doc = {title:'t', body:{innerText:'b'}, querySelectorAll:() =>
  [el('mail','INPUT','email'), el('send','BUTTON','submit'), el('note','TEXTAREA','textarea'), el('secret','INPUT','password')]};
globalThis.document = doc;
const page = {spaceId, label:'p1', targetId:'t1', cdp:async (method, args) => {
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'f', loaderId:'l', url}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'o'}};
  const operate = new Function('return ' + args.functionDeclaration)();
  return {result:{value:operate.call(doc, args.arguments[0].value)}};
}};
spaces = [{id:spaceId, ownership:'agent', title}];
globalThis.taskSpace = async () => ({spaceId, tabs:async () => [{label:'p1', targetId:'t1', url, page}]});
const out = await runSpace({op:'read', nonce, stopPath:'fixture', spaceId, tab:'p1'}, clear);
assert.deepEqual(JSON.parse(Object.values(out.values).join('')).controls,
  [['mail','INPUT','','email'], ['send','BUTTON','','submit'], ['note','TEXTAREA','','']]);
`)
}
