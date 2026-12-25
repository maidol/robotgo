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

func TestSpaceReadFindsLinks(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/home?s=1';
const box = {getAttribute:() => null, getClientRects:() => [1], getBoundingClientRect:() => ({width:300, height:300})};
const link = (innerText, href, extra) => ({...box, tagName:'A', id:'', innerText, href, protocol:new URL(href).protocol, ...extra});
const iframe = src => ({...box, tagName:'IFRAME', id:'', innerText:'', src});
globalThis.window = globalThis; window.top = window;
globalThis.location = {href:url, origin:'https://example.test'};
globalThis.getComputedStyle = () => ({visibility:'visible'});
let els = [];
const doc = {title:'t', body:{innerText:'b'}, querySelectorAll:selector => els.filter(e => {
  const tags = selector.split(',');
  return e.tagName === 'A' ? tags.includes('a[href]') || (e.id !== '' && tags.includes('a[id]')) : tags.includes(e.tagName.toLowerCase());
})};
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
const read = async find => {
  const {values} = await runSpace({nonce, stopPath:'fixture', spaceId, tab:'p1', op:'read', find}, clear);
  assert.equal(values.truncated, undefined);
  return JSON.parse(Object.keys(values).sort().map(k => values[k]).join(''));
};

const rate = link('Daily\n  Rates', 'https://example.test/rates/index.html');
els = [rate, link('Daily Rates', rate.href), link('Rates archive', 'https://other.test/a?id=7'),
  link('Rates hidden', 'https://example.test/hidden', {getClientRects:() => []}),
  link('Rates script', 'javascript:void(0)'), link('Rates here', url + '#top'),
  link('Rates long', 'https://example.test/' + 'x'.repeat(300)), link('News', 'https://example.test/news')];
assert.deepEqual(await read('daily rates'), {title:'t', links:[['Daily Rates', rate.href]]}, 'ignores case, spacing and repeats');
assert.deepEqual(await read('rates'), {title:'t', links:[['Daily Rates', rate.href], ['Rates archive', 'https://other.test/a?id=7']]});
assert.deepEqual(await read('nothing'), {title:'t', links:[],
  links_note:'No link text contains that. find searches link texts only: call ego_read with find empty for the page text, controls and embedded pages.'});
assert.deepEqual(await read(''), await read(), 'an empty find is a plain read');
assert.deepEqual(await read(), {title:'t',
  links_note:'3 links not listed. For an address, call ego_read with find=<part of the link text>.',
  text:'b', controls:[]}, 'a plain read says how to get addresses');

els = Array.from({length:12}, (_, i) => link('Page ' + i + '汇'.repeat(80), 'https://example.test/' + i + 'x'.repeat(270)));
const many = await read('page');
assert.equal(many.links.length, 10);
assert.equal(many.links[0][0].length, 72);
assert.equal(many.links_note, 'Showing 10 of 12 links. Use a longer part of the text.');

els = [iframe('https://example.test/app/Query.do'), iframe('https://example.test/app?token=1'), iframe('https://other.test/ad'), iframe('')];
const framed = await read();
assert.deepEqual(framed.frame_urls, ['https://example.test/app/Query.do'], 'same site, without a query');
assert.ok(framed.unread_frames.startsWith('4 embedded frame(s) '));
const {unread_frames, frame_urls} = framed;
assert.deepEqual(await read('query'), {title:'t', unread_frames, frame_urls, links:[],
  links_note:'No link text contains that. find searches link texts only: call ego_read with find empty for the page text, controls and embedded pages.'}, 'a search reports frames too');
`)
}

func TestSpaceReadFindArgument(t *testing.T) {
	for find, want := range map[string]bool{
		"":                      true,
		"汇率":                    true,
		strings.Repeat("汇", 72): true,
		strings.Repeat("汇", 73): false,
		" ":                     false,
		"a\nb":                  false,
		"\xff":                  false,
	} {
		if _, ok := validSpaceRequest(SpaceRequest{Op: "read", Tab: "p1", Find: find}); ok != want {
			t.Errorf("read find %q = %v, want %v", find, ok, want)
		}
	}
	for _, r := range []SpaceRequest{{Op: "tabs"}, {Op: "new_tab"}, {Op: "screenshot", Tab: "p1"}, {Op: "scroll", Tab: "p1", Direction: "up"},
		{Op: "click", Tab: "p1", ID: "x"}, {Op: "fill", Tab: "p1", ID: "x"}, {Op: "navigate", Tab: "p1", URL: "https://example.test/"}} {
		if _, ok := validSpaceRequest(r); !ok {
			t.Errorf("%s without find was refused", r.Op)
		}
		r.Find = "x"
		if _, ok := validSpaceRequest(r); ok {
			t.Errorf("%s accepted find", r.Op)
		}
	}
}
