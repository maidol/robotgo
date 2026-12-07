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
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var markCall = regexp.MustCompile(`(?m)^[ \t]*mark\('([a-z_]+)'\);[ \t]*$`)

// Every name a script marks is in the vocabulary Go accepts, and every name
// Go accepts is marked somewhere; a name in only one place is a silent gap.
func TestStageMarkNamesMatchVocabulary(t *testing.T) {
	used := map[string]bool{}
	for _, file := range []string{"space.mjs", "bridge.mjs"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range markCall.FindAllSubmatch(src, -1) {
			name := string(m[1])
			if !stageNames[name] {
				t.Errorf("%s marks %q, which Go would drop", file, name)
			}
			used[name] = true
		}
	}
	for name := range stageNames {
		if !used[name] {
			t.Errorf("stage %q is accepted but no script marks it", name)
		}
	}
}

// Both READMEs explain every stage, including the two Go adds itself.
func TestReadmesExplainEveryStage(t *testing.T) {
	names := []string{"prepare", "launch"}
	for name := range stageNames {
		names = append(names, name)
	}
	for _, file := range []string{"../../README.md", "../../lang/README.zh.md"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, name := range names {
			if !strings.Contains(text, "`"+name+"` (") && !strings.Contains(text, "`"+name+"`（") {
				t.Errorf("%s does not explain stage %q", file, name)
			}
		}
		for _, want := range []string{"stages.log", "2 KiB", "16 KiB", `"phase":"stages"`, "late_marks"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not mention %q", file, want)
			}
		}
		sentence := "Marks the script writes after a timeout or cancellation has killed the Ego CLI are not counted in `stuck` or `stages`; `marks` still counts every valid mark received, and `late_marks` is how many were dropped for that reason (no `late_marks` field means 0)."
		if strings.HasSuffix(file, ".zh.md") {
			sentence = "超时或取消杀掉 Ego CLI 之后脚本补写的标记不计入 `stuck` 和 `stages`，`marks` 仍按收到的合法标记数计，`late_marks` 是因此被丢掉的条数（没有 `late_marks` 字段就表示 0）"
		}
		if !strings.Contains(text, sentence) {
			t.Errorf("%s lacks the late-mark sentence", file)
		}
	}
}

// space.mjs reports each stage before it starts, in order, and reporting
// changes nothing the call returns.
func TestSpaceBridgeStageMarks(t *testing.T) {
	runSpaceBridgeFixture(t, `
const spaceId = 3, url = 'https://example.test/';
const value = {title:'t', text:'x', controls:[]};
const page = {spaceId, label:'p1', targetId:'t1', goto:async () => {}, cdp:async method => {
  if (method === 'Page.getFrameTree') return {frameTree:{frame:{id:'f', loaderId:'l', url}}};
  if (method === 'DOM.getDocument') return {root:{nodeType:9, backendNodeId:1}};
  if (method === 'DOM.resolveNode') return {object:{objectId:'o'}};
  return {result:{value}};
}};
spaces = [{id:spaceId, ownership:'agent', title}];
globalThis.taskSpace = async () => ({spaceId, tabs:async () => [{label:'p1', targetId:'t1', url, page}]});
const noClaim = async () => {};
const base = {nonce, stopPath:'fixture', spaceId, tab:'p1'};
const marked = async packet => {
  const marks = [];
  const out = await runSpace({...base, ...packet}, clear, noClaim, name => marks.push(name));
  assert.deepEqual(out, await runSpace({...base, ...packet}, clear, noClaim), 'marking changed the result');
  return marks;
};
const head = ['check_stop', 'find_space', 'list_tabs'];
const step = ['check_tab', 'action', 'verify'];
assert.deepEqual(await marked({op:'verify'}), ['check_stop', 'find_space']);
assert.deepEqual(await marked({op:'tabs', tab:''}), head);
assert.deepEqual(await marked({op:'navigate', url}), [...head, ...step]);
assert.deepEqual(await marked({op:'read'}), [...head, 'pin_document', ...step]);
assert.deepEqual(await marked({op:'batch', actions:[{action:'read'}, {action:'read'}]}), [...head, 'pin_document', ...step, ...step]);
`)
	runSpaceBridgeFixture(t, `
spaces = [{id:0, ownership:'user', title:'other'}];
globalThis.taskSpace = async key => {
  if (key === title) spaces.push({id:1, ownership:'agent', title});
  return {spaceId:1, tabs:async () => []};
};
const marks = [];
const out = await runSpace({op:'create', nonce, stopPath:'fixture', excludedSpaceId:1}, clear, async () => {}, name => marks.push(name));
assert.deepEqual(out, {status:'ok', values:{space_id:'1'}});
assert.deepEqual(marks, ['check_stop', 'find_space', 'create_space', 'verify']);
`)
}

func stageNamesOf(marks []stageMark) []string {
	var names []string
	for _, m := range marks {
		names = append(names, m.Name)
	}
	return names
}

func runBridgeIn(t *testing.T, dir, script string) bridgeRecord {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the bridge fixture")
	}
	cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", script)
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

// stageLogLines checks the raw file the script wrote: complete lines, and times
// that never go backwards.
func stageLogLines(t *testing.T, dir string) []stageMark {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, stageFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("stage file ends in a partial line: %q", raw)
	}
	marks := readStageLog(dir)
	if lines := strings.Count(string(raw), "\n"); len(marks) != lines {
		t.Fatalf("%d lines but %d valid marks: %q", lines, len(marks), raw)
	}
	for i := 1; i < len(marks); i++ {
		if marks[i].At < marks[i-1].At {
			t.Fatalf("time went backwards at %s: %v", marks[i].Name, marks)
		}
	}
	return marks
}

func writeFixtureRun(t *testing.T, dir string) bridgeRecord {
	t.Helper()
	stopFile := filepath.Join(dir, "STOP")
	page := Page{Owner: "agent", SpaceID: 5, Label: "p1", TargetID: "target-1", URL: writeFixtureURL, DocumentID: `["frame-1","old-loader"]`}
	control := Control{ID: "fixture", Operations: []string{"fill"}}
	if err := stageBridgeWrite(dir, stopFile, page, control, Request{Operation: "fill", Text: writeFixtureText}); err != nil {
		t.Fatal(err)
	}
	args, err := json.Marshal([]string{"success", "fill", writeFixtureURL, stopFile})
	if err != nil {
		t.Fatal(err)
	}
	return runBridgeIn(t, dir, "const [fault, operation, address, stopFile] = "+string(args)+";\n"+bridgeWriteFixture)
}

// The fixed-binding bridge marks its stages, in order, around the real checks.
func TestFixedBridgeStageMarks(t *testing.T) {
	dir := t.TempDir()
	if r := writeFixtureRun(t, dir); r.Status != "ok" {
		t.Fatalf("write status %q", r.Status)
	}
	want := []string{"claim", "check_stop", "check_owner", "find_space", "check_tab", "pin_document", "action", "verify", "report"}
	if got := stageNamesOf(stageLogLines(t, dir)); !slices.Equal(got, want) {
		t.Fatalf("write marks %v, want %v", got, want)
	}

	dir = t.TempDir()
	binding := Binding{SpaceID: 5, Label: "p1", TargetID: "target-1", URL: "http://127.0.0.1:8080/form", Controls: map[string]Control{
		"input": {ID: "q", Operations: []string{"read", "fill"}},
		"apply": {ID: "apply", Operations: []string{"click"}},
	}}
	if err := stageBridgeRead(dir, binding); err != nil {
		t.Fatal(err)
	}
	// The last mark is written before the result is printed, not after: the
	// snapshot is taken at the moment the bridge prints its record.
	snapshot := `import { readFileSync, writeFileSync } from 'node:fs';
const realLog = console.log;
console.log = (...a) => { writeFileSync('at-report.txt', readFileSync('stages.log', 'utf8')); realLog(...a); };
`
	if r := runBridgeIn(t, dir, snapshot+bridgeTestEgo+`await import("./bridge.mjs");`); r.Status != "ok" {
		t.Fatalf("read status %q", r.Status)
	}
	want = []string{"claim", "check_owner", "find_space", "check_tab", "pin_document", "action", "verify", "report"}
	if got := stageNamesOf(stageLogLines(t, dir)); !slices.Equal(got, want) {
		t.Fatalf("read marks %v, want %v", got, want)
	}
	b, err := os.ReadFile(filepath.Join(dir, "at-report.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := stageNamesOf(parseStageLog(b)); len(got) == 0 || got[len(got)-1] != "report" {
		t.Fatalf("report was not marked before the record was printed: %v", got)
	}
}

// The bridge hands its marker to the dedicated-Space script, so the Space
// stages appear between claim and report.
func TestDedicatedBridgeStageMarks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "space.mjs"), permitTestBridge, 0600); err != nil {
		t.Fatal(err)
	}
	if err := stageBridgePacket(dir, map[string]any{
		"mode": "dedicated", "op": "tabs", "nonce": "2123456789abcdef0123456789abcdef",
		"spaceId": 3, "stopPath": filepath.Join(dir, "STOP"), "tab": "",
	}); err != nil {
		t.Fatal(err)
	}
	const fixture = `
globalThis.listTaskSpaces = async () => [{id:3, ownership:'agent', title:'RobotGo dedicated 2123456789abcdef0123456789abcdef'}];
globalThis.taskSpace = async () => ({spaceId:3, tabs:async () => [{label:'p1', targetId:'t1', url:'chrome://newtab/'}]});
await import("./bridge.mjs");
`
	if r := runBridgeIn(t, dir, fixture); r.Status != "ok" {
		t.Fatalf("status %q", r.Status)
	}
	want := []string{"claim", "check_stop", "find_space", "list_tabs", "report"}
	if got := stageNamesOf(stageLogLines(t, dir)); !slices.Equal(got, want) {
		t.Fatalf("marks %v, want %v", got, want)
	}
}

// A stage file that cannot be written, here because a directory holds its
// name, loses the marks and nothing else.
func TestFixedBridgeStageMarkFailureChangesNothing(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, stageFile), 0700); err != nil {
		t.Fatal(err)
	}
	if r := writeFixtureRun(t, dir); r.Status != "ok" {
		t.Fatalf("write status %q with an unwritable stage file", r.Status)
	}
	if got := readStageLog(dir); !reflect.DeepEqual(got, []stageMark(nil)) {
		t.Fatalf("marks from an unwritable stage file: %v", got)
	}
}
