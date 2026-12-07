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
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// orderGuard records, in one list, the audit rows and the timing rows of a call.
type orderGuard struct {
	controllerGuard
	log      []string
	traces   []StageTrace
	stageErr error
}

func (g *orderGuard) Record(phase, operation, control string, d time.Duration) error {
	g.log = append(g.log, "row:"+phase+":"+operation)
	return g.controllerGuard.Record(phase, operation, control, d)
}

func (g *orderGuard) RecordStages(operation string, t StageTrace) error {
	g.log = append(g.log, "stages:"+operation+":"+strconv.Itoa(t.Run))
	g.traces = append(g.traces, t)
	return g.stageErr
}

// stageLines are the timing rows of the log, without the other audit rows.
func (g *orderGuard) stageLines() []string {
	var out []string
	for _, l := range g.log {
		if strings.HasPrefix(l, "stages:") {
			out = append(out, strings.TrimPrefix(l, "stages:"))
		}
	}
	return out
}

func (g *orderGuard) index(line string) int {
	for i, l := range g.log {
		if l == line {
			return i
		}
	}
	return -1
}

// fillStage does for the sink in ctx what runBridgeProcess does for a real run,
// from fixed times: 10 ms to start, a mark at 30 ms, the end at 100 ms.
func fillStage(ctx context.Context, end string, marks ...stageMark) {
	s := stageSinkFrom(ctx)
	s.begin(stageTime(0))
	s.spawned(stageTime(10))
	s.finish(stageTime(100), end, marks)
}

var wantActionDone = StageTrace{
	Run: 1, End: stageDone, Total: 100 * time.Millisecond, Marks: 1,
	Segments: []StageSegment{{"prepare", 10}, {"launch", 20}, {"action", 70}},
}

func stageSpace(dir string, g Guard, end func(op string) (string, error)) *DedicatedSpace {
	s := newDedicatedSpace(dir, "boot", g, func(ctx context.Context, p spacePacket) (SpaceResult, error) {
		e, err := end(p.Op)
		fillStage(ctx, e, stageAt("action", 30))
		if err != nil {
			return SpaceResult{}, err
		}
		if p.Op == "create" {
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
		}
		return SpaceResult{Status: "ok"}, nil
	})
	s.limits = testLimits
	return s
}

func allDone(string) (string, error) { return stageDone, nil }

// A cold start runs the bridge twice: once to create the Space, once for the
// operation. Both are audited, in the order they happened, after the call's rows.
func TestSpaceStagesColdStartCreateThenNavigate(t *testing.T) {
	g := &orderGuard{}
	got := stageSpace(t.TempDir(), g, allDone).Call(t.Context(), reqNavigate)
	if want := (SpaceResult{Status: "ok"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if want := []string{"create:1", "navigate:1"}; !reflect.DeepEqual(g.stageLines(), want) {
		t.Fatalf("timing rows %v, want %v", g.stageLines(), want)
	}
	for i, tr := range g.traces {
		if !reflect.DeepEqual(tr, wantActionDone) {
			t.Fatalf("trace %d = %+v, want %+v", i, tr, wantActionDone)
		}
	}
	// The call's own final row comes before its timing row.
	if g.index("row:after_write:navigate") < 0 || g.index("row:after_write:navigate") > g.index("stages:navigate:1") {
		t.Fatalf("timing row is not after the final row: %v", g.log)
	}
	if g.log[len(g.log)-1] != "stages:navigate:1" {
		t.Fatalf("timing row is not last: %v", g.log)
	}
}

func TestSpaceStagesTimeoutAfterMarks(t *testing.T) {
	g := &orderGuard{}
	s := stageSpace(t.TempDir(), g, func(op string) (string, error) {
		if op == "navigate" {
			return stageTimeout, context.DeadlineExceeded
		}
		return stageDone, nil
	})
	got := s.Call(t.Context(), reqNavigate)
	if want := (SpaceResult{Status: "outcome_unknown"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	last := g.traces[len(g.traces)-1]
	want := StageTrace{
		Run: 1, End: stageTimeout, Total: 100 * time.Millisecond, Marks: 1, Stuck: "action",
		Segments: []StageSegment{{"prepare", 10}, {"launch", 20}, {"action", 70}},
	}
	if !reflect.DeepEqual(last, want) {
		t.Fatalf("got %+v, want %+v", last, want)
	}
	if g.log[len(g.log)-1] != "stages:navigate:1" || g.index("row:outcome_unknown:navigate") > g.index("stages:navigate:1") {
		t.Fatalf("timing row is not after the outcome row: %v", g.log)
	}
}

func TestSpaceStagesOutputLimitAndCancel(t *testing.T) {
	for end, err := range map[string]error{stageOutputLimit: errBridgeOutput, stageCanceled: context.Canceled} {
		g := &orderGuard{}
		s := stageSpace(t.TempDir(), g, func(op string) (string, error) {
			if op == "read" {
				return end, err
			}
			return stageDone, nil
		})
		s.Call(t.Context(), reqRead)
		if got := g.traces[len(g.traces)-1].End; got != end {
			t.Fatalf("end = %q, want %q", got, end)
		}
		if stageEnd(err) != end {
			t.Fatalf("stageEnd(%v) = %q, want %q", err, stageEnd(err), end)
		}
	}
}

// A tabs call whose Space vanished runs the bridge twice for the operation, and
// once more to rebuild the Space; each run has its own row.
func TestSpaceStagesTabsRebuildTwoRuns(t *testing.T) {
	dir := t.TempDir()
	const nonce = "1123456789abcdef0123456789abcdef"
	for name, data := range map[string]string{
		identityFile:          `{"boot":"boot","nonce":"0123456789abcdef0123456789abcdef","spaceId":31}`,
		temporaryIdentityFile: `{"boot":"boot","nonce":"` + nonce + `","spaceId":32}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	g := &orderGuard{}
	var absent bool
	s := newDedicatedSpace(dir, "boot", g, func(ctx context.Context, p spacePacket) (SpaceResult, error) {
		fillStage(ctx, stageDone, stageAt("action", 30))
		switch {
		case p.Op == "create":
			return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "33"}}, nil
		case (p.Op == "tabs" || p.Op == "verify") && p.spaceIdentity.ID == 32 && absent:
			return SpaceResult{Status: "ok", Values: map[string]string{"space_absent": "true"}}, nil
		}
		return SpaceResult{Status: "ok"}, nil
	})
	s.limits = testLimits
	if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" {
		t.Fatal(got)
	}
	absent, g.log, g.traces = true, nil, nil
	if got := s.Call(t.Context(), SpaceRequest{Op: "tabs"}); got.Status != "ok" || got.SpaceMode != "temporary" {
		t.Fatalf("got %+v", got)
	}
	if want := []string{"create:1", "temporary_tabs:1", "temporary_tabs:2"}; !reflect.DeepEqual(g.stageLines(), want) {
		t.Fatalf("timing rows %v, want %v", g.stageLines(), want)
	}
}

// A failed timing write changes nothing the caller sees and is not retried.
func TestSpaceStagesAuditFailureKeepsResult(t *testing.T) {
	plain := stageSpace(t.TempDir(), &controllerGuard{}, allDone).Call(t.Context(), reqNavigate)
	g := &orderGuard{stageErr: errors.New("audit disk full")}
	got := stageSpace(t.TempDir(), g, allDone).Call(t.Context(), reqNavigate)
	if !reflect.DeepEqual(got, plain) {
		t.Fatalf("got %+v, want %+v", got, plain)
	}
	if want := []string{"create:1", "navigate:1"}; !reflect.DeepEqual(g.stageLines(), want) {
		t.Fatalf("timing rows %v, want exactly %v", g.stageLines(), want)
	}
}

// A Guard that cannot audit timing gets none, and a runner that never reports
// a finish produces no row.
func TestSpaceStagesAbsentWhenNothingReported(t *testing.T) {
	g := &orderGuard{}
	s := newDedicatedSpace(t.TempDir(), "boot", g, func(context.Context, spacePacket) (SpaceResult, error) {
		return SpaceResult{Status: "ok", Values: map[string]string{"space_id": "31"}}, nil
	})
	s.limits = testLimits
	if got := s.Call(t.Context(), reqRead); got.Status != "ok" {
		t.Fatalf("got %+v", got)
	}
	if len(g.stageLines()) != 0 {
		t.Fatalf("timing rows without a reported run: %v", g.stageLines())
	}
}

type stageFakeRunner struct{ *controllerRunner }

func (r stageFakeRunner) Inspect(ctx context.Context, b Binding) (Page, error) {
	fillStage(ctx, stageDone, stageAt("action", 30))
	return r.controllerRunner.Inspect(ctx, b)
}

func (r stageFakeRunner) Dispatch(ctx context.Context, p Page, c Control, req Request) error {
	fillStage(ctx, stageDone, stageAt("action", 30))
	return r.controllerRunner.Dispatch(ctx, p, c, req)
}

// The fixed-binding path audits each of its bridge runs: one for a read; an
// inspection, the dispatch and the read-back for a write.
func TestControllerStagesReadAndWrite(t *testing.T) {
	f := newControllerFixture(t)
	g := &orderGuard{controllerGuard: controllerGuard{auditErr: map[string]error{}}}
	c, err := NewController(f.binding, stageFakeRunner{f.runner}, g, ControllerOptions{
		StateDir: f.dir, Now: func() time.Time { return f.now }, ObservationTTL: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	obs := observe(t, c)
	if want := []string{"read:1"}; !reflect.DeepEqual(g.stageLines(), want) {
		t.Fatalf("after read: %v, want %v", g.stageLines(), want)
	}
	if g.log[len(g.log)-1] != "stages:read:1" || g.index("row:after_read:read") > g.index("stages:read:1") {
		t.Fatalf("timing row is not after the final row: %v", g.log)
	}
	g.log = nil
	wantStatus(t, c.Write(t.Context(), fillRequest(obs)), "ok")
	if want := []string{"fill:1", "fill:2", "fill:3"}; !reflect.DeepEqual(g.stageLines(), want) {
		t.Fatalf("after write: %v, want %v", g.stageLines(), want)
	}
	if g.index("row:after_write:fill") > g.index("stages:fill:1") {
		t.Fatalf("timing rows are not after the final row: %v", g.log)
	}
}

func TestReadStageLog(t *testing.T) {
	dir := t.TempDir()
	if got := readStageLog(dir); got != nil {
		t.Fatalf("missing file gave %v", got)
	}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, stageFile), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("claim 100\nreport 250\nbogus 1\n")
	want := []stageMark{{"claim", 100}, {"report", 250}}
	if got := readStageLog(dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// Only the first 2 KiB are read, whatever the file holds.
	write(strings.Repeat("claim 1\n", 1000))
	if got := readStageLog(dir); len(got) != maxStageMarks {
		t.Fatalf("got %d marks, want the cap of %d", len(got), maxStageMarks)
	}
	// A link is not a stage file.
	other := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.WriteFile(other, []byte("claim 5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, stageFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, stageFile)); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if got := readStageLog(dir); got != nil {
		t.Fatalf("followed a link: %v", got)
	}
}
