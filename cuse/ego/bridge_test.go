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
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const bridgeTestEgo = `
const url = 'http://127.0.0.1:8080/form';
globalThis.listTaskSpaces = async () => [{id: 5, ownership: 'agent'}];
globalThis.window = globalThis;
globalThis.top = globalThis;
globalThis.location = {href: url};
globalThis.document = {querySelectorAll: selector => {
  if (selector === '[id="apply"]') return [{tagName:'BUTTON'}];
  if (selector !== '[id="q"]') throw new Error('unexpected selector');
  return [{tagName:'TEXTAREA', value:'rg-42 "quoted"\n中文'}];
}};
globalThis.taskSpace = async () => ({ tabs: async () => [{label:'p1', targetId:'target-1', url, page: {
  cdp: async (method, params) => {
    if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'frame-1', loaderId:'old-loader', url}}};
    if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:42}};
    if (method === 'DOM.resolveNode') return {object:{objectId:'doc'}};
    if (method !== 'Runtime.callFunctionOn' || params.objectId !== 'doc') throw new Error('unexpected method');
    const arg = params.arguments[0].value;
    if (arg.url !== url || JSON.stringify(arg.controls) !== '{"apply":{"id":"apply","read":false},"input":{"id":"q","read":true}}') throw new Error('unexpected scope');
    const fn = (0, eval)('(' + params.functionDeclaration + ')');
    return {result:{value:fn.call(document, arg)}};
  },
}}] });
`

func TestEgoFixedBridgeObservesPinnedDocument(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	for _, tc := range []struct{ fault, want string }{
		{"success", `"documentId":"[\"frame-1\",\"old-loader\"]","matches":{"apply":1,"input":1},"values":{"input":""}`},
		{"duplicate-control", `"documentId":"[\"frame-1\",\"old-loader\"]","matches":{"apply":2,"input":1},"values":{"input":""}`},
		{"reload-during-pin", `EGO_BRIDGE_RECORD={"status":"denied"}`},
	} {
		t.Run(tc.fault, func(t *testing.T) {
			dir := t.TempDir()
			binding := Binding{SpaceID: 5, Label: "p1", TargetID: "target-1", URL: writeFixtureURL, Controls: map[string]Control{
				"input": {ID: "q", Operations: []string{"read"}},
				"apply": {ID: "fixture", Operations: []string{"click"}},
			}}
			if err := stageBridgeRead(dir, binding); err != nil {
				t.Fatal(err)
			}
			fixture := `const fault = '` + tc.fault + `', operation = 'fill', address = '` + writeFixtureURL + `';` + bridgeWriteFixture
			fixture = strings.Replace(fixture, `if (selector !== '[id="fixture"]')`, `if (selector === '[id="q"]') return [element]; if (selector !== '[id="fixture"]')`, 1)
			cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", fixture)
			cmd.Dir = dir
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(out, []byte(tc.want)) {
				t.Fatalf("unexpected observation: %s", out)
			}
			record, err := parseBridgeResult(0, out, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.fault == "reload-during-pin" {
				if _, err := observedPage(binding, record); err == nil {
					t.Fatal("stale document accepted")
				}
				return
			}
			page, err := observedPage(binding, record)
			if err != nil || page.Owner != "agent" || page.TargetID != binding.TargetID || page.DocumentID != `["frame-1","old-loader"]` {
				t.Fatalf("bridge observation not bound: %v", err)
			}
			delete(record.Matches, "apply")
			if _, err := observedPage(binding, record); err == nil {
				t.Fatal("observation missing write-only control accepted")
			}
		})
	}
}

func TestEgoFixedBridgeConsumesRequestOnce(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	for _, tc := range []struct{ name, fault, status string }{
		{"valid", "", "ok"},
		{"unowned", "unowned", "denied"},
		{"changed target", "target", "denied"},
		{"oversize", "size", "denied"},
		{"password", "password", "denied"},
		{"duplicate control", "duplicate", "denied"},
		{"write not supported", "write", "denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			binding := Binding{SpaceID: 5, Label: "p1", TargetID: "target-1", URL: "http://127.0.0.1:8080/form", Controls: map[string]Control{
				"input": {ID: "q", Operations: []string{"read", "fill"}},
				"apply": {ID: "apply", Operations: []string{"click"}},
			}}
			if tc.fault == "target" {
				binding.TargetID = "target-2"
			}
			if err := stageBridgeRead(dir, binding); err != nil {
				t.Fatal(err)
			}
			if err := stageBridgeRead(dir, binding); err == nil {
				t.Fatal("second staging overwrote an existing invocation")
			}
			fixture := bridgeTestEgo
			switch tc.fault {
			case "unowned":
				fixture = strings.Replace(fixture, "ownership: 'agent'", "ownership: 'user'", 1)
			case "password":
				fixture = strings.Replace(fixture, "tagName:'TEXTAREA'", "tagName:'INPUT', type:'password'", 1)
			case "duplicate":
				fixture = strings.Replace(fixture, "return [{tagName:'TEXTAREA',", "return [{tagName:'TEXTAREA'}, {tagName:'TEXTAREA',", 1)
			}
			if tc.fault == "size" || tc.fault == "write" {
				request := strings.Repeat("x", 16385)
				if tc.fault == "write" {
					request = `{"op":"fill","spaceId":5,"label":"p1","targetId":"target-1","url":"http://127.0.0.1:8080/form","controls":{"input":"q"}}`
				}
				if err := os.WriteFile(filepath.Join(dir, "request.json"), []byte(request), 0600); err != nil {
					t.Fatal(err)
				}
			}
			run := func() bridgeRecord {
				t.Helper()
				cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", fixture+`await import("./bridge.mjs");`)
				cmd.Dir = dir
				out, err := cmd.Output()
				if err != nil {
					t.Fatal(err)
				}
				record, err := parseBridgeResult(0, out, nil)
				if err != nil {
					t.Fatal(err)
				}
				return record
			}
			if r := run(); r.Status != tc.status || (r.Status == "ok" && (len(r.Values) != 1 || r.Values["input"] != "rg-42 \"quoted\"\n中文")) || (r.Status != "ok" && len(r.Values) != 0) {
				t.Fatalf("unexpected bridge status=%q, value count=%d", r.Status, len(r.Values))
			}
			if r := run(); r.Status != "denied" || len(r.Values) != 0 {
				t.Fatalf("consumed request replayed: status=%q", r.Status)
			}
			for _, name := range []string{"request.json", "inflight.json"} {
				if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Fatalf("%s was not cleaned up", name)
				}
			}
		})
	}
}
