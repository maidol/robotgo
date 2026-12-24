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

import "testing"

func TestSpaceReadReportsUnreadFrames(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/';
const el = (tagName, width, height, visibility = 'visible') => ({id:'e', tagName, type:'button', visibility, innerText:'',
  getAttribute:() => null, getClientRects:() => [1], getBoundingClientRect:() => ({width, height})});
globalThis.window = globalThis; window.top = window;
globalThis.location = {href:url};
globalThis.getComputedStyle = e => ({visibility:e.visibility});
const button = el('BUTTON', 80, 20);
let found = [], text = 'b';
// Like the browser, return a frame only when the selector asks for its tag.
const doc = {title:'t', body:{get innerText() { return text; }}, querySelectorAll:selector =>
  found.filter(e => e === button || selector.split(',').includes(e.tagName.toLowerCase()))};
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
const packet = {nonce, stopPath:'fixture', spaceId, tab:'p1'};
const raw = async extra => (await runSpace({...packet, ...extra}, clear)).values;
const joined = values => Object.keys(values).filter(k => k.startsWith('part_')).map(k => values[k]).join('');
const plain = '{"title":"t","text":"b","controls":[["e","BUTTON","","button"]]}';
const noted = n => '{"title":"t","unread_frames":"' + n + ' embedded frame(s) on this page were not read; ' +
  'their content is missing from text and controls.","text":"b","controls":[["e","BUTTON","","button"]]}';
const both = async (want, name) => {
  assert.equal(joined(await raw({op:'read'})), want, name);
  assert.equal(joined(await raw({op:'batch', actions:[{action:'read'}]})),
    '{"status":"ok","completed":1,"reads":[{"step":1,"data":' + want + '}]}', name + ' in a batch');
};

found = [button];
await both(plain, 'no frame');
for (const [name, frame] of Object.entries({
  'zero size':el('IFRAME', 0, 0), 'one pixel':el('IFRAME', 1, 1), 'one pixel wide':el('IFRAME', 1, 300),
  'one pixel high':el('IFRAME', 300, 1), 'visibility hidden':el('IFRAME', 300, 300, 'hidden')})) {
  found = [button, frame];
  await both(plain, name);
}
found = [button, el('IFRAME', 300, 300)];
await both(noted(1), 'one iframe');
found = [el('IFRAME', 300, 300), el('IFRAME', 1, 1), button, el('FRAME', 300, 300)];
await both(noted(2), 'iframe and frame');

// A read cut at the output limit still carries the note.
text = '汇'.repeat(1600);
found = [button, el('IFRAME', 300, 300)];
for (let i = 0; i < 12; i++) found.push({...button, id:'x'.repeat(128), getAttribute:() => '率'.repeat(72)});
const doc12 = doc.querySelectorAll;
doc.querySelectorAll = selector => [...doc12(selector), ...found.slice(2)];
const cut = await raw({op:'read'});
assert.equal(cut.truncated, 'true');
assert.ok(joined(cut).startsWith('{"title":"t","unread_frames":"1 embedded frame(s) '), 'note survives truncation');
`)
}
