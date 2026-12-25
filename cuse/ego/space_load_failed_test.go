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
	"testing"
)

// When a load fails the browser shows its own error page: the tab still reports
// the requested address, while the frame names it in unreachableUrl.
const loadFailedFixture = `
const spaceId = 3, url = 'https://down.test/', other = 'https://example.test/';
const errorPage = (loaderId, unreachableUrl) => ({id:'f', loaderId, url:'chrome-error://chromewebdata/', unreachableUrl});
let frame, goto, tabURL, targetId, sent;
const reset = () => { frame = {id:'f', loaderId:'l1', url:other}; tabURL = other; targetId = 't1'; sent = []; };
const page = {spaceId, label:'p1', targetId:'t1', goto:dest => goto(dest), cdp:async method => {
  sent.push(method);
  if (method === 'Page.getFrameTree') { if (frame === null) throw Error('cdp'); return {frameTree:{frame}}; }
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'o'}};
  return {result:{value:'ok'}};
}};
spaces = [{id:spaceId, ownership:'agent', title}];
globalThis.taskSpace = async () => ({spaceId, tabs:async () => [{label:'p1', targetId, url:tabURL, page:{...page, targetId}}]});
const call = (op, more = {}) => runSpace({op, nonce, stopPath:'fixture', spaceId, tab:'p1', ...more}, clear, async () => {}, () => {}, 300);
const failed = {status:'denied', reason:'page_load_failed'}, unknown = {status:'outcome_unknown'};
reset();
`

func TestSpaceBridgeNavigationLoadFailed(t *testing.T) {
	runSpaceBridgeFixture(t, loadFailedFixture+`
const lose = (loaderId, address = url) => { tabURL = url; frame = errorPage(loaderId, address); };
goto = async () => { lose('l2'); throw Error('net::ERR'); };
assert.deepEqual(await call('navigate', {url}), failed, 'goto throws');
reset(); goto = async () => { lose('l2'); };
assert.deepEqual(await call('navigate', {url}), failed, 'goto returns on the error page');
reset(); goto = async () => { setTimeout(() => lose('l2'), 60); throw Error('net::ERR'); };
assert.deepEqual(await call('navigate', {url}), failed, 'error page appears just after goto throws');
reset(); goto = async () => { lose('l2', 'https://www.down.test/'); throw Error('net::ERR'); };
assert.deepEqual(await call('navigate', {url}), failed, 'the redirect target failed');
reset(); lose('l2'); goto = async () => { lose('l3'); throw Error('net::ERR'); };
assert.deepEqual(await call('navigate', {url}), failed, 'the same address failed again');
reset(); tabURL = 'chrome://newtab/'; frame.url = tabURL; goto = async () => { lose('l2'); throw Error('net::ERR'); };
assert.deepEqual(await call('open', {url}), failed, 'open');
`)
}

func TestSpaceBridgeNavigationStaysUnconfirmed(t *testing.T) {
	runSpaceBridgeFixture(t, loadFailedFixture+`
const slow = async () => { throw Error('timeout'); };
goto = slow;
assert.deepEqual(await call('navigate', {url}), unknown, 'no failure mark');
reset(); tabURL = url; frame = errorPage('l1', url); goto = slow;
assert.deepEqual(await call('navigate', {url}), unknown, 'error page left by an earlier navigation');
reset(); tabURL = other; frame = errorPage('l1', other); goto = async () => { frame = errorPage('l2', other); throw Error('timeout'); };
assert.deepEqual(await call('navigate', {url}), unknown, 'the earlier error page reloaded itself');
reset(); goto = async () => { targetId = 't2'; frame = errorPage('l2', url); throw Error('net::ERR'); };
assert.deepEqual(await call('navigate', {url}), unknown, 'tab replaced');
reset(); goto = async () => { frame = null; throw Error('net::ERR'); };
assert.deepEqual(await call('navigate', {url}), unknown, 'frame unreadable afterwards');
reset(); frame = null; goto = async () => { frame = errorPage('l2', url); throw Error('net::ERR'); };
assert.deepEqual(await call('navigate', {url}), unknown, 'frame unreadable beforehand');
reset(); goto = async () => { tabURL = url; frame = {id:'f', loaderId:'l2', url}; };
assert.deepEqual(await call('navigate', {url}), {status:'ok'}, 'a page with content, such as a 404');
`)
}

func TestSpaceBridgeErrorPageRefusesUse(t *testing.T) {
	runSpaceBridgeFixture(t, loadFailedFixture+`
const uses = [['read'], ['screenshot'], ['click', {element:'go'}], ['fill', {element:'q', text:'x'}],
  ['scroll', {direction:'down'}], ['batch', {actions:[{action:'read'}]}]];
for (const [op, more] of uses) {
  reset(); tabURL = url; frame = errorPage('l1', url);
  assert.deepEqual(await call(op, more), failed, op);
  assert.deepEqual(sent, ['Page.getFrameTree'], op + ' reached the page');
}
`)
	// A click that ends on an error page was made: it stays unconfirmed.
	runSpaceBridgeFixture(t, loadFailedFixture+`
const base = page.cdp;
page.cdp = async method => {
  const reply = await base(method);
  if (method === 'Runtime.callFunctionOn') { tabURL = url; frame = errorPage('l2', url); }
  return reply;
};
assert.deepEqual(await call('click', {element:'go'}), unknown);
reset();
assert.deepEqual(await call('fill', {element:'q', text:'x'}), unknown);
`)
}

// A failed load releases the write lock; an unconfirmed one keeps it.
func TestSpaceLoadFailedReleasesWriteLock(t *testing.T) {
	for _, tc := range []struct {
		first SpaceResult
		next  string
		calls int
	}{
		{SpaceResult{Status: "denied", Reason: denialReason("page_load_failed")}, "", 2},
		{SpaceResult{Status: "outcome_unknown"}, "write_locked", 1},
	} {
		calls := 0
		run := func(_ context.Context, p spacePacket) (SpaceResult, error) {
			switch p.Op {
			case "create":
				return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
			case "navigate":
				if calls++; calls == 1 {
					return tc.first, nil
				}
			}
			return SpaceResult{Status: "ok"}, nil
		}
		s := newDedicatedSpace(t.TempDir(), "boot", &controllerGuard{}, run)
		if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" {
			t.Fatal(got)
		}
		nav := SpaceRequest{Op: "navigate", Tab: "p1", URL: "https://down.test/"}
		if got := s.Call(t.Context(), nav); got.Status != tc.first.Status || got.Reason != tc.first.Reason {
			t.Fatal(got)
		}
		nav.URL = "https://example.test/"
		if got := s.Call(t.Context(), nav); got.Reason != tc.next || calls != tc.calls {
			t.Fatal(tc.first, got, calls)
		}
	}
	if got := denialReason("page_load_failed"); got != "page_load_failed" {
		t.Errorf("denialReason = %q", got)
	}
}
