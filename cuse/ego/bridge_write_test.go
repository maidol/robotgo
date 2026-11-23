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
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const writeFixtureURL = "http://127.0.0.1:8080/form"
const writeFixtureText = "rg-42 \"quoted\"\n中文"

// Run the embedded bridge itself against a narrow CDP/DOM fixture. The fixture
// executes the bridge's supplied function; it does not decide authorization.
const bridgeWriteFixture = `
import { writeFileSync } from 'node:fs';
let loader = fault === 'stale-document' ? 'new-loader' : 'old-loader';
let ownerChecks = 0, tabChecks = 0;
const trace = { pins: 0, dispatches: 0, clicks: 0, fills: 0, value: '' };
class Input {
  tagName = 'INPUT';
  localName = 'input';
  type = fault === 'wrong-type' ? 'password' : 'text';
  isConnected = true;
  disabled = false;
  readOnly = false;
  get value() { return trace.value; }
  set value(value) { trace.fills++; trace.value = value; }
  dispatchEvent() { return true; }
  getAttribute(name) { return name === 'type' ? this.type : null; }
  matches() { return false; }
}
class Button {
  tagName = 'BUTTON';
  localName = 'button';
  type = fault === 'wrong-type' ? 'submit' : 'button';
  isConnected = true;
  disabled = false;
  click() { trace.clicks++; }
  getAttribute(name) { return name === 'type' ? this.type : null; }
  matches() { return false; }
}
const element = operation === 'click' ? new Button() : new Input();
const doc = { nodeType: 9, querySelectorAll: selector => {
  if (selector !== '[id="fixture"]') throw new Error('unexpected selector');
  if (fault === 'missing-control') return [];
  if (fault === 'duplicate-control') return [element, element];
  return [element];
}};
element.ownerDocument = doc;
globalThis.document = doc;
globalThis.window = globalThis;
globalThis.top = globalThis;
globalThis.location = {href: address};
globalThis.HTMLButtonElement = Button;
globalThis.HTMLInputElement = Input;
globalThis.HTMLTextAreaElement = class {};
const page = { cdp: async (method, params) => {
  if (method === 'Page.getFrameTree') {
    return {frameTree: {frame: {id:'frame-1', loaderId:loader, url:address}}};
  }
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:42}};
  if (method === 'DOM.resolveNode') {
    if (params.backendNodeId !== 42) throw new Error('unexpected document node');
    trace.pins++;
    if (fault === 'reload-during-pin') loader = 'new-loader';
    if (fault === 'late-stop' || fault === 'stop-unreadable') writeFileSync(stopFile, 'stop');
    return {object:{objectId:'fixture-document'}};
  }
  if (method === 'Runtime.callFunctionOn') {
    trace.dispatches++;
    if (params.objectId !== 'fixture-document') throw new Error('action did not use the pinned receiver');
    if (fault === 'lost-dispatch') throw new Error('synthetic transport failure');
    const fun = (0, eval)('(' + params.functionDeclaration + ')');
    const result = await Reflect.apply(fun, doc, (params.arguments ?? []).map(arg => arg.value));
    return {result:{value:result}};
  }
  throw new Error('unexpected CDP method');
}};
globalThis.listTaskSpaces = async () => [{id: 5,
  ownership: fault === 'late-owner' && ++ownerChecks > 1 ? 'user' : 'agent',
}];
globalThis.taskSpace = async () => ({tabs: async () => [{label:'p1', url:address, page,
  targetId: (fault === 'wrong-target' || (fault === 'late-target' && ++tabChecks > 1)) ? 'target-2' : 'target-1',
}]});
await import('./bridge.mjs');
console.log('EGO_TEST_WRITE_TRACE=' + JSON.stringify(trace));
`

func TestEgoFixedBridgeWriteChecksBeforeAction(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	for _, op := range []string{"click", "fill"} {
		for _, tc := range []struct {
			fault, status    string
			pins, dispatches int
		}{
			{"success", "ok", 1, 1},
			{"wrong-permission", "denied", 0, 0},
			{"wrong-target", "denied", 0, 0},
			{"stale-document", "denied", 0, 0},
			{"reload-during-pin", "denied", 1, 0},
			{"late-owner", "denied", 1, 0},
			{"late-target", "denied", 1, 0},
			{"late-stop", "denied", 1, 0},
			{"stop-unreadable", "denied", 1, 0},
			{"missing-control", "denied", 1, 1},
			{"duplicate-control", "denied", 1, 1},
			{"wrong-type", "denied", 1, 1},
			{"lost-dispatch", "outcome_unknown", 1, 1},
		} {
			t.Run(op+"/"+tc.fault, func(t *testing.T) {
				dir := t.TempDir()
				stopFile := filepath.Join(dir, "STOP")
				stopPath := stopFile
				if tc.fault == "stop-unreadable" {
					// Absent initially, then the parent becomes a regular file.
					stopPath = filepath.Join(stopFile, "marker")
				}
				allowed, text := []string{op}, ""
				if tc.fault == "wrong-permission" {
					allowed = []string{"read"}
				}
				if op == "fill" {
					text = writeFixtureText
				}
				page := Page{Owner: "agent", SpaceID: 5, Label: "p1", TargetID: "target-1", URL: writeFixtureURL, DocumentID: `["frame-1","old-loader"]`}
				control := Control{ID: "fixture", Operations: allowed}
				if tc.fault == "wrong-permission" {
					// Bypass Go staging only in this fixture to exercise JS's
					// independent permission check on an invalid packet.
					if err := stageBridgePacket(dir, map[string]any{
						"op": op, "spaceId": page.SpaceID, "label": page.Label, "targetId": page.TargetID, "url": page.URL,
						"documentId": page.DocumentID, "stopPath": stopPath, "text": text,
						"control": map[string]any{"id": control.ID, "operations": allowed},
					}); err != nil {
						t.Fatal(err)
					}
				} else if err := stageBridgeWrite(dir, stopPath, page, control, Request{Operation: op, Text: text}); err != nil {
					t.Fatal(err)
				}
				args, err := json.Marshal([]string{tc.fault, op, writeFixtureURL, stopFile})
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e",
					"const [fault, operation, address, stopFile] = "+string(args)+";\n"+bridgeWriteFixture)
				cmd.Dir = dir
				out, err := cmd.Output()
				if err != nil {
					t.Fatal(err)
				}
				record, err := parseBridgeResult(0, out, nil)
				if err != nil {
					t.Fatal(err)
				}
				if record.Status != tc.status || record.Values != nil {
					t.Errorf("status=%q, fields=%d; want status=%q and no fields", record.Status, len(record.Values), tc.status)
				}
				var trace struct {
					Pins, Dispatches, Clicks, Fills int
					Value                           string
				}
				_, payload, ok := bytes.Cut(out, []byte("\nEGO_TEST_WRITE_TRACE="))
				if !ok || json.Unmarshal(payload, &trace) != nil {
					t.Fatal("missing fixture trace")
				}
				if trace.Pins != tc.pins || trace.Dispatches != tc.dispatches {
					t.Errorf("pins=%d dispatches=%d; want %d, %d", trace.Pins, trace.Dispatches, tc.pins, tc.dispatches)
				}
				wantClicks, wantFills, wantValue := 0, 0, ""
				if tc.fault == "success" && op == "click" {
					wantClicks = 1
				} else if tc.fault == "success" && op == "fill" {
					wantFills, wantValue = 1, writeFixtureText
				}
				if trace.Clicks != wantClicks || trace.Fills != wantFills || trace.Value != wantValue {
					t.Errorf("clicks=%d fills=%d value match=%t; want clicks=%d fills=%d exact value", trace.Clicks, trace.Fills, trace.Value == wantValue, wantClicks, wantFills)
				}
				for _, name := range []string{"request.json", "inflight.json"} {
					if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
						t.Errorf("%s was not cleaned up", name)
					}
				}
			})
		}
	}
}
