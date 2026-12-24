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
	"strings"
	"testing"
)

// Many query pages have a button without a DOM ID, often <input type=button>.
func TestSpaceBridgeButtonLabel(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/';
class El {
  isConnected = true; id = ''; innerText = ''; shown = true; disabled = false; clicks = 0; aria = null;
  constructor(props) { Object.assign(this, props); this.ownerDocument = doc; }
  getClientRects() { return this.shown ? [1] : []; }
  getAttribute(name) { return name === 'aria-label' ? this.aria : null; }
  matches() { return this.disabled; }
  click() { this.clicks++; }
  dispatchEvent() { return true; }
}
class HTMLButtonElement extends El { tagName = 'BUTTON'; }
class HTMLInputElement extends El {
  tagName = 'INPUT';
  get value() { return this.text ?? ''; }
  set value(v) { this.text = v; }
}
class HTMLTextAreaElement extends El { tagName = 'TEXTAREA'; }
let els = [];
// Like the browser, honor the ID, tag and type parts of the selectors in use.
const hit = (e, s) => s === '[id]' ? e.id !== '' : s === 'button' ? e.tagName === 'BUTTON' :
  s === 'input[type="button" i]' ? e.tagName === 'INPUT' && e.type === 'button' :
  s === e.tagName.toLowerCase() + '[id]' && e.id !== '';
const doc = {title:'t', body:{innerText:'b'}, querySelectorAll:selector => els.filter(e => selector.split(',').some(s => hit(e, s)))};
Object.assign(globalThis, {HTMLInputElement, HTMLTextAreaElement, HTMLButtonElement, document:doc, location:{href:url}});
globalThis.window = globalThis; window.top = window;
const page = {spaceId, label:'p1', targetId:'t1', cdp:async (method, args) => {
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'f', loaderId:'l', url}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'o'}};
  const operate = new Function('return ' + args.functionDeclaration)();
  return {result:{value:operate.call(doc, args.arguments[0].value)}};
}};
spaces = [{id:spaceId, ownership:'agent', title}];
globalThis.taskSpace = async () => ({spaceId, tabs:async () => [{label:'p1', targetId:'t1', url, page}]});
const run = extra => runSpace({nonce, stopPath:'fixture', spaceId, tab:'p1', ...extra}, clear, async () => {});
const controls = async () => JSON.parse(Object.values((await run({op:'read'})).values).join('')).controls;
const click = element => run({op:'click', element});
const refused = {status:'denied', reason:'element_unavailable'};

const from = new HTMLInputElement({id:'startDateId', type:'text', value:'private'});
const query = new HTMLInputElement({type:'button', value:' 查询 '});
const next = new HTMLButtonElement({type:'button', innerText:'Next\n page'});
const named = new HTMLInputElement({id:'export', type:'button', value:'导出'});
const send = new HTMLButtonElement({type:'submit', innerText:'Send'});
const hidden = new HTMLButtonElement({type:'button', innerText:'Hidden', shown:false});
const off = new HTMLButtonElement({type:'button', innerText:'Off', disabled:true});
const blank = new HTMLButtonElement({type:'button'});
const long = new HTMLButtonElement({type:'button', innerText:'x'.repeat(73)});
const twins = [1, 2].map(() => new HTMLButtonElement({type:'button', innerText:'Twin'}));
const half = new HTMLButtonElement({id:'half', type:'button', innerText:'Half'});
const half2 = new HTMLButtonElement({type:'button', innerText:'Half'});
els = [query, next, from, named, send, hidden, off, blank, long, ...twins, half, half2];
assert.deepEqual(await controls(), [
  ['startDateId','INPUT','','text'], ['export','INPUT','导出','button'], ['half','BUTTON','Half','button'],
  ['button=查询','INPUT','查询','button'], ['button=Next page','BUTTON','Next page','button'], ['button=Off','BUTTON','Off','button'],
], 'IDs first, then buttons whose label is unique; a text value is never shown');

const out = await run({op:'batch', actions:[{action:'fill', element:'startDateId', text:'2026-12-01'}, {action:'click', element:'button=查询'}, {action:'read'}]});
const receipt = JSON.parse(Object.values(out.values).join(''));
assert.deepEqual([receipt.status, receipt.completed, query.clicks, from.clicks], ['ok', 3, 1, 0], 'fill, query, read in one batch');
assert.deepEqual(await click('button=Next page'), {status:'ok'});
assert.equal(next.clicks, 1);
assert.deepEqual(await click('export'), {status:'ok'}, 'input button by ID');
for (const label of ['Twin', 'Half', 'Send', 'Hidden', 'Off', 'Missing', 'x'.repeat(72), '查']) {
  assert.deepEqual(await click('button=' + label), refused, label);
}
for (const e of els) assert.equal(e.clicks, [query, next, named].includes(e) ? 1 : 0, e.innerText || e.value);
for (const element of ['button=', 'button=' + 'x'.repeat(73), '#export', '查询', 'button[type=button]']) {
  assert.equal((await click(element)).status, 'denied', element);
  assert.equal((await run({op:'batch', actions:[{action:'click', element}]})).status, 'denied', element);
}
assert.equal((await run({op:'fill', element:'button=查询', text:'x'})).status, 'denied', 'fill needs an ID');

// Unnamed buttons only use the slots the controls with an ID leave free.
els = [query, ...Array.from({length:12}, (_, i) => new HTMLInputElement({id:'i' + i, type:'text'}))];
assert.deepEqual((await controls()).map(c => c[0]), els.slice(1).map(e => e.id));
`)
}

func TestSpaceButtonLabelArguments(t *testing.T) {
	for element, want := range map[string]bool{
		"apply": true, "button=查询": true, "button=Next page": true, "button=" + strings.Repeat("查", 72): true,
		"查询": false, "#apply": false, `input[value="查询"]`: false, "button": true, "button=": false, "button= x": false,
		"button=x ": false, "button=a\nb": false, "button=\xff": false, "button=" + strings.Repeat("查", 73): false, "Button=x": false,
	} {
		if _, ok := validSpaceRequest(SpaceRequest{Op: "click", Tab: "p1", ID: element}); ok != want {
			t.Errorf("click %q: valid = %v, want %v", element, ok, want)
		}
	}
	if _, ok := validSpaceRequest(SpaceRequest{Op: "fill", Tab: "p1", ID: "button=x", Text: "y"}); ok {
		t.Error("fill accepted a button label")
	}
	if a, write := parseSpaceActions(`[{"action":"fill","element":"d","text":"1"},{"action":"click","element":"button=查询"}]`); len(a) != 2 || !write {
		t.Errorf("batch rejected a button label: %v %v", a, write)
	}
}
