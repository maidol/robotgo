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
	"os/exec"
	"testing"
)

func TestSpaceNewTabAdmission(t *testing.T) {
	for _, label := range []string{"p7", "", "p01"} {
		t.Run("receipt_"+label, func(t *testing.T) {
			calls := 0
			s := newDedicatedSpace(t.TempDir(), "boot", &controllerGuard{}, func(_ context.Context, p spacePacket) (SpaceResult, error) {
				calls++
				if p.Op == "new_tab" {
					return SpaceResult{Status: "ok", Values: map[string]string{"tab": label}}, nil
				}
				return SpaceResult{Status: "ok", Values: map[string]string{"part_00": `{"status":"ok","completed":1,"reads":[]}`}}, nil
			})
			s.identity.ID = 3
			for _, r := range []SpaceRequest{{Op: "new_tab", Tab: "p1"}, {Op: "new_tab", URL: "https://example.test/"}, {Op: "read", Tab: "p0"}, {Op: "batch", Tab: "p2/../p1", ActionsJSON: `[{"action":"read"}]`}} {
				if got := s.Call(t.Context(), r); got.Reason != "arguments" || calls != 0 {
					t.Fatal(r, got, calls)
				}
			}
			got := s.Call(t.Context(), SpaceRequest{Op: "new_tab"})
			if calls != 1 {
				t.Fatal(got, calls)
			}
			for _, tab := range []string{"p1", "p7"} {
				next := s.Call(t.Context(), SpaceRequest{Op: "batch", Tab: tab, ActionsJSON: `[{"action":"fill","element":"query","text":"x"}]`})
				if label == "p7" {
					if got.Status != "ok" || got.Values["tab"] != label || next.Status != "ok" {
						t.Fatal(got, next)
					}
				} else if got.Status != "outcome_unknown" || next.Reason != "write_locked" || calls != 1 {
					t.Fatal(got, next, calls)
				}
			}
		})
	}
}

func TestSpaceNewTabBridge(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required for the bridge fixture")
	}
	const fixture = `
import assert from 'node:assert/strict';
import {runSpace} from './space.mjs';
const nonce='a'.repeat(32),spaceId=3,url='https://example.test/';
for(const mode of ['ok','stop','missing-api','throw','closed','replaced','foreign','ambiguous','reused','unmanaged']){
 let created=0, moved=[], rows=[];
 const row=(label,targetId)=>{const page={label,targetId,spaceId,goto:async dest=>{moved.push(label);r.url=dest}};const r={label,targetId,page,openedBy:'agent',url:'chrome://newtab/'};return r};
 rows.push(row('p1','original'));
 const task={spaceId,tabs:async()=>rows,newPage:async()=>{
  created++;if(mode==='throw')throw Error('lost receipt');if(mode==='reused')return rows[0].page;
  const r=row('p7','fresh');rows.push(r);const result={...r.page};if(mode==='closed')rows.pop();if(mode==='replaced')rows[1]=row('p7','different');if(mode==='foreign')result.spaceId++;if(mode==='ambiguous')rows.push(r);if(mode==='unmanaged')delete r.page;return result;
 }};
 if(mode==='missing-api')delete task.newPage;
 globalThis.listTaskSpaces=async()=>[{id:spaceId,ownership:'agent',title:'RobotGo dedicated '+nonce}];globalThis.taskSpace=async id=>{assert.equal(id,spaceId);return task};
 let checks=0;
 const call=(op,args={})=>runSpace({spaceId,nonce,op,stopPath:'fixture',...args},async()=>{if(mode==='stop'&&++checks===2)throw Error('STOP')});
 const got=await call('new_tab');if(mode==='stop'||mode==='missing-api'){assert.equal(got.status,'denied',mode);assert.equal(created,0);continue}
 assert.equal(created,1,mode);
 if(mode!=='ok'){assert.equal(got.status,'outcome_unknown',mode);continue}
 assert.deepEqual(got,{status:'ok',values:{tab:'p7'}});assert.deepEqual(moved,[]);
 assert.equal((await call('navigate',{tab:got.values.tab,url})).status,'ok');assert.deepEqual(moved,['p7']);assert.equal(rows[0].url,'chrome://newtab/');
 const seen=[];rows[1].page.cdp=async(method,args)=>{
  if(method==='Page.getFrameTree')return {frameTree:{frame:{id:'frame7',loaderId:'loader7',url}}};
  if(method==='DOM.getDocument')return {root:{nodeType:9,backendNodeId:7}};
  if(method==='DOM.resolveNode')return {object:{objectId:'doc7'}};
  assert.equal(method,'Runtime.callFunctionOn');assert.equal(args.objectId,'doc7');seen.push(args.arguments[0].value.op);return {result:{value:{text:'only p7'}}};
 };
 const b=await call('batch',{tab:'p7',actions:[{action:'read'}]});assert.equal(JSON.parse(Object.values(b.values).join('')).reads[0].data.text,'only p7');assert.deepEqual(seen,['read']);
 rows[1].page.spaceId=4;assert.equal((await call('navigate',{tab:'p7',url})).status,'denied');rows.pop();assert.equal((await call('navigate',{tab:'p7',url})).status,'denied');assert.deepEqual(moved,['p7']);
}
`
	if b, err := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", fixture).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
}
