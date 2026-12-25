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
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

func TestSpaceBridgeDenialReasons(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/';
let tabURL = 'chrome://newtab/', value = 'denied', pinned = true, broken = false;
const page = {spaceId, label:'p1', targetId:'t1', goto:async () => { throw Error('slow'); }, cdp:async method => {
  if (broken) throw Error('cdp');
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'f', loaderId:'l', url:pinned ? tabURL : 'https://other.test/'}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'o'}};
  return {result:{value}};
}};
spaces = [{id:spaceId, ownership:'agent', title}];
globalThis.taskSpace = async () => ({spaceId, tabs:async () => [{label:'p1', targetId:'t1', url:tabURL, page}]});
const call = (op, more = {}, stop = clear) => runSpace({op, nonce, stopPath:'fixture', spaceId, tab:'p1', ...more}, stop);
const denied = reason => ({status:'denied', reason});
const halt = async () => { throw Error('STOP'); };
assert.deepEqual(await call('read'), denied('tab_not_web'));
assert.deepEqual(await call('read', {tab:'p9'}), denied('tab_unavailable'));
assert.deepEqual(await call('read', {}, halt), denied('stopped'));
let stops = 0;
assert.deepEqual(await call('navigate', {url}, async () => { if (++stops === 2) throw Error('STOP'); }), denied('stopped'));
assert.deepEqual(await call('navigate', {url}), {status:'outcome_unknown'});
tabURL = url;
assert.deepEqual(await call('open', {url}), denied('tab_occupied'));
assert.deepEqual(await call('click', {element:'gone'}), denied('element_unavailable'));
pinned = false;
assert.deepEqual(await call('read'), denied('page_changed'));
broken = true;
assert.deepEqual(await call('read'), {status:'denied'});
broken = false;
assert.deepEqual(await call('read', {spaceId:7}), denied('space_absent'));
spaces = [{id:spaceId, ownership:'user', title}];
assert.deepEqual(await call('read'), denied('identity_mismatch'));
`)
}

func TestBridgeDenialReasonRecord(t *testing.T) {
	for _, tc := range []struct {
		body, want string
		bad        bool
	}{
		{`{"status":"denied"}`, "", false},
		{`{"status":"denied","reason":"tab_not_web"}`, "tab_not_web", false},
		{`{"status":"ok","reason":"tab_not_web"}`, "", true},
		{`{"status":"outcome_unknown","reason":"stopped"}`, "", true},
		{`{"status":"denied","reason":"Error: secret page text"}`, "", true},
		{`{"status":"denied","reason":1}`, "", true},
		{`{"status":"denied","reason":"stopped","values":{}}`, "", true},
	} {
		got, err := parseBridgeResult(0, []byte(bridgeRecordPrefix+tc.body), nil)
		if (err != nil) != tc.bad || got.Reason != tc.want {
			t.Errorf("%s: %+v %v", tc.body, got, err)
		}
	}
	for code, want := range map[string]string{"tab_not_web": "tab_not_web", "": "browser_or_guard", "anything_else": "browser_or_guard"} {
		if got := denialReason(code); got != want {
			t.Errorf("denialReason(%q) = %q", code, got)
		}
	}
}

// The saved identity belongs to an earlier Windows boot. The call names that,
// creates nothing, and works again after the README reset.
func TestSpaceBootChangedAndReset(t *testing.T) {
	dir := t.TempDir()
	creates := 0
	run := func(_ context.Context, p spacePacket) (SpaceResult, error) {
		if p.Op == "create" {
			creates++
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
		}
		return SpaceResult{Status: "ok"}, nil
	}
	tabs := SpaceRequest{Op: "tabs"}
	snapshot := func() map[string]string {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		for _, e := range entries {
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			files[e.Name()] = string(b)
		}
		return files
	}
	call := func(boot string) SpaceResult {
		return newDedicatedSpace(dir, boot, &controllerGuard{}, run).Call(t.Context(), tabs)
	}
	for _, name := range []string{identityFile, temporaryIdentityFile} {
		if got := call("boot-a"); got.Status != "ok" {
			t.Fatal(got)
		}
		if name == temporaryIdentityFile {
			b := []byte(`{"boot":"boot-a","nonce":"1123456789abcdef0123456789abcdef","spaceId":32}`)
			if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
				t.Fatal(err)
			}
		}
		before, files := creates, snapshot()
		if got := call("boot-b"); got.Status != "denied" || got.Reason != "boot_changed" || creates != before {
			t.Fatal(name, got, creates)
		}
		if after := snapshot(); !reflect.DeepEqual(after, files) {
			t.Fatal(name, files, after)
		}
		if err := os.WriteFile(filepath.Join(dir, pendingFile), []byte("unconfirmed\n"), 0600); err != nil {
			t.Fatal(err)
		}
		matches, err := filepath.Glob(filepath.Join(dir, "space*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matches {
			if err := os.Remove(m); err != nil {
				t.Fatal(err)
			}
		}
		// A leftover write lock blocks creation, so the reset must move it too.
		if got := call("boot-b"); got.Reason != "space_unavailable" || creates != before {
			t.Fatal(name, got, creates)
		}
		if err := os.Remove(filepath.Join(dir, pendingFile)); err != nil {
			t.Fatal(err)
		}
		if got := call("boot-b"); got.Status != "ok" || creates != before+1 {
			t.Fatal(name, got, creates)
		}
		for _, m := range []string{identityFile} {
			if err := os.Remove(filepath.Join(dir, m)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Every fixed code the bridge can send must pass the protocol check and the
// whitelist; a code that fails the protocol check would lock writes.
func TestBridgeDenialCodesWhitelisted(t *testing.T) {
	src, err := os.ReadFile("space.mjs")
	if err != nil {
		t.Fatal(err)
	}
	codes := regexp.MustCompile(`(?:refuse|new SpaceFailure)\('([^']*)'\)`).FindAllStringSubmatch(string(src), -1)
	if len(codes) < 16 {
		t.Fatalf("found %d codes", len(codes))
	}
	for _, m := range codes {
		if !bridgeReason.MatchString(m[1]) || denialReason(m[1]) != m[1] {
			t.Errorf("code %q", m[1])
		}
	}
}

func TestHintText(t *testing.T) {
	for _, tc := range []struct{ status, reason, want string }{
		{"outcome_unknown", "", "The write may or may not have happened. Do not repeat it. Further writes stay locked; reads still work. To write again, the user can close this Space in Ego, then call ego_tabs for a new temporary Space."},
		{"denied", "write_locked", "An earlier write is unconfirmed. Reads still work. Check the page and do not repeat that write. To write again, the user can close this Space in Ego, then call ego_tabs for a new temporary Space."},
		{"denied", "boot_changed", "Windows restarted since the Space was saved. The user must reset the saved Ego state; see the README."},
		{"denied", "busy", "Another Ego call holds the Space, or its state directory cannot be opened."},
		{"denied", "busy_or_unavailable", "Another Ego call holds the Space, or its state directory cannot be opened."},
		{"denied", "stopped", "The STOP file is active."},
		{"denied", "space_absent", "Call ego_tabs first."},
		{"denied", "space_select_required", "Call ego_tabs first."},
		{"denied", "tab_unavailable", "Call ego_tabs and use a listed managed tab."},
		{"denied", "tab_occupied", "The tab already holds a page; use ego_navigate."},
		{"denied", "tab_not_web", "The tab has no web page; use ego_open or ego_navigate first."},
		{"denied", "page_changed", "The page changed during the call; call ego_read again, except on a signed-in page, where read must not be used."},
		{"denied", "page_load_failed", "The page did not load: the tab shows the browser's error page, so reading it again will not help. Writes are not locked by this. Use ego_navigate to try another address, or this one again later."},
		{"denied", "element_unavailable", "Call ego_read for current control IDs, except on a signed-in page, where read must not be used; only visible, enabled controls work: fill needs a textarea or a text/search input (no line breaks in an input), click needs a button of type button, by ID or, if it has no ID, as button=<label> with a label only one button has."},
		{"denied", "browser_or_guard", "Unclassified browser failure; this does not by itself mean a guard blocked the call."},
		{"denied", "timeout", "The call ran out of time. You may call it again."},
		{"denied", "space_replaced_retry", "A replacement temporary Space was created. Call ego_tabs again; if that also fails, stop and check Ego."},
		{"denied", "guard", ""},
		{"denied", "arguments", "The arguments are invalid. Nothing was sent, and this is not a permission refusal: correct them and call again. ego_batch takes 1 to 12 actions, only these three: fill (element, text), click (element) and read (no other fields). element is a control name copied exactly from the first column of ego_read, never a CSS selector; a button without an ID is named button=<label>."},
		{"denied", "space_unavailable", ""},
		{"ok", "", ""},
	} {
		if got := Hint(tc.status, tc.reason); got != tc.want {
			t.Errorf("Hint(%q, %q) = %q", tc.status, tc.reason, got)
		}
	}
}
