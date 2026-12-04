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

// A single-line input drops line breaks from its value, so a fill with one
// could never be confirmed and would leave the write lock held.
func TestSpaceBridgeFillLineBreaks(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/';
let fills = 0;
class Field {
  isConnected = true; readOnly = false;
  getClientRects() { return [1]; }
  matches() { return false; }
  dispatchEvent() { return true; }
}
class HTMLInputElement extends Field {
  type = 'text'; #value = '';
  get value() { return this.#value; }
  set value(v) { fills++; this.#value = String(v).replace(/[\r\n]/g, ''); } // as a browser does
}
class HTMLTextAreaElement extends Field {
  type = 'textarea'; #value = '';
  get value() { return this.#value; }
  set value(v) { this.#value = String(v); }
}
const line = Object.assign(new HTMLInputElement(), {id:'line'});
const note = Object.assign(new HTMLTextAreaElement(), {id:'note'});
const doc = {title:'t', body:{innerText:'b'}, querySelectorAll:() => [line, note]};
line.ownerDocument = note.ownerDocument = doc;
Object.assign(globalThis, {HTMLInputElement, HTMLTextAreaElement, HTMLButtonElement:class {}, document:doc, location:{href:url}});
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
const fill = (element, text) => runSpace({op:'fill', nonce, stopPath:'fixture', spaceId, tab:'p1', element, text}, clear);
assert.deepEqual(await fill('line', 'a\nb'), {status:'denied', reason:'element_unavailable'}, 'LF in input');
assert.deepEqual(await fill('line', 'a\rb'), {status:'denied', reason:'element_unavailable'}, 'CR in input');
assert.equal(fills, 0, 'refused before the value is set');
assert.deepEqual(await fill('line', 'ab'), {status:'ok'}, 'input without line breaks');
assert.deepEqual(await fill('note', 'a\nb'), {status:'ok'}, 'textarea keeps line breaks');
assert.equal(note.value, 'a\nb');
const out = await runSpace({op:'batch', nonce, stopPath:'fixture', spaceId, tab:'p1',
  actions:[{action:'fill', element:'line', text:'a\nb'}]}, clear, async () => {});
assert.deepEqual(JSON.parse(Object.values(out.values).join('')),
  {status:'denied', completed:0, step_state:'denied', reason:'element_unavailable', reads:[]}, 'batch');
assert.equal(fills, 1, 'only the plain fill set a value');
`)
}
