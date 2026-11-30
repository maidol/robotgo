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
	"bufio"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

//go:embed space.mjs
var permitTestBridge []byte

// The child survives adjudication, just as browser work can outlive its CLI.
// Pause either a prefix read or the first dispatched write, then resume over stdin.
func TestBatchPermitLateBridge(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("requires Node")
	}
	for _, claimFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("claimed=%t", claimFirst), func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "space.mjs"), permitTestBridge, 0600); err != nil {
				t.Fatal(err)
			}
			const fixture = `
import {runSpace} from './space.mjs';
import {once} from 'node:events';
const url='https://example.test/',nonce='a'.repeat(32),claimed=process.argv[1]==='true';
let writes=0,paused=false;
const page={spaceId:3,label:'p1',targetId:'t',cdp:async(method,args)=>{
 if(method==='Page.getFrameTree')return {frameTree:{frame:{id:'f',loaderId:'l',url}}};
 if(method==='DOM.getDocument')return {root:{nodeType:9,backendNodeId:1}};
 if(method==='DOM.resolveNode')return {object:{objectId:'d'}};
 if(method!=='Runtime.callFunctionOn')throw Error('fixture');
 const {op}=args.arguments[0].value;
 if(op==='fill'||op==='click')writes++;
 if(!paused && (claimed ? op==='fill' : op==='read')){paused=true;console.log('paused');await once(process.stdin,'data');process.stdin.pause()}
 return {result:{value:op==='read'?{text:'fixture'}:op==='click'?{status:'ok',url}:'ok'}};
}};
globalThis.listTaskSpaces=async()=>[{id:3,title:'RobotGo dedicated '+nonce,ownership:'agent'}];
globalThis.taskSpace=async()=>({spaceId:3,tabs:async()=>[{label:'p1',targetId:'t',url,page}]});
await runSpace({op:'batch',nonce,spaceId:3,tab:'p1',stopPath:'fixture',actions:[{action:'read'},{action:'fill',element:'q',text:'x'},{action:'click',element:'b'}]},async()=>{});
console.log('writes='+writes);
`
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, node, "--input-type=module", "-e", fixture, fmt.Sprint(claimFirst))
			cmd.Dir = dir
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer stdin.Close()
			cmd.Stderr = os.Stderr
			if err := os.WriteFile(filepath.Join(dir, "write.ready"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			}()
			scan := bufio.NewScanner(stdout)
			if !scan.Scan() || scan.Text() != "paused" {
				t.Fatal("bridge did not reach barrier", scan.Text())
			}
			revoked := os.Rename(filepath.Join(dir, "write.ready"), filepath.Join(dir, "write.revoked")) == nil
			if _, err := fmt.Fprintln(stdin, "resume"); err != nil {
				t.Fatal(err)
			}
			want := "writes=0"
			if claimFirst {
				want = "writes=2"
			}
			if !scan.Scan() || scan.Text() != want || revoked == claimFirst {
				t.Fatalf("revoked=%v got %q want %q", revoked, scan.Text(), want)
			}
			if err := cmd.Wait(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBatchTimeoutAdmission(t *testing.T) {
	for _, mode := range []string{"revoked", "claimed", "missing", "audit", "foreign", "cancel"} {
		for _, temporary := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/temp=%t", mode, temporary), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				work := t.TempDir()
				g := &controllerGuard{}
				if mode == "audit" {
					g.auditErr = map[string]error{"timeout_before_write": errors.New("audit")}
				}
				pending := pendingFile
				identity := identityFile
				if temporary {
					pending = temporaryPendingFile
					identity = temporaryIdentityFile
				}
				id := spaceIdentity{ID: 3, Boot: "boot", Nonce: strings.Repeat("a", 32)}
				root, err := os.OpenRoot(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				if err := saveSpaceIdentity(root, identity, "", id); err != nil {
					t.Fatal(err)
				}
				calls := 0
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				run := func(c context.Context, p spacePacket) (SpaceResult, error) {
					if p.Op != "batch" {
						return SpaceResult{Status: "ok"}, nil
					}
					calls++
					if calls > 1 {
						return SpaceResult{Status: "ok", Values: map[string]string{"part_00": `{"status":"ok","completed":1,"reads":[]}`}}, nil
					}
					_, err := withBatchPermit(c, work, func() (bridgeRecord, error) {
						switch mode {
						case "claimed":
							if err := os.Rename(filepath.Join(work, "write.ready"), filepath.Join(work, "write.claimed")); err != nil {
								t.Fatal(err)
							}
						case "missing":
							if err := os.Remove(filepath.Join(work, "write.ready")); err != nil {
								t.Fatal(err)
							}
						case "foreign":
							if err := os.WriteFile(filepath.Join(dir, pending), []byte("older marker"), 0600); err != nil {
								t.Fatal(err)
							}
						case "cancel":
							cancel()
						}
						<-c.Done()
						return bridgeRecord{}, c.Err()
					})
					return SpaceResult{}, err
				}
				s := newDedicatedSpace(dir, "boot", g, run)
				s.identity = id
				s.temporary = temporary
				s.temporaryReady = temporary
				req := SpaceRequest{Op: "batch", Tab: "p1", ActionsJSON: `[{"action":"fill","element":"probe","text":"x"}]`}
				got := s.Call(ctx, req)
				unlocked := mode == "revoked"
				if unlocked {
					if got.Status != "denied" || got.Reason != "timeout_before_write" || got.Values != nil {
						t.Fatal(got)
					}
				} else if got.Status != "outcome_unknown" {
					t.Fatal(got)
				}
				_, err = os.Stat(filepath.Join(dir, pending))
				if unlocked && !os.IsNotExist(err) || !unlocked && err != nil {
					t.Fatal("wrong pending state", err)
				}
				other := newDedicatedSpace(dir, "boot", g, run)
				if got := other.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" {
					t.Fatal(got)
				}
				next := other.Call(t.Context(), req)
				if unlocked && (next.Status != "ok" || calls != 2) || !unlocked && (next.Reason != "write_locked" || calls != 1) {
					t.Fatal(next, calls)
				}
			})
		}
	}
}
