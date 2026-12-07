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
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// None of these tests reads a clock, HOME, the working directory, the
// environment or a daemon: every time is a fixed offset from stageBase.
const stageBase = 1_700_000_000_000 // Unix milliseconds

func stageTime(offsetMs int64) time.Time { return time.UnixMilli(stageBase + offsetMs) }

func stageAt(name string, offsetMs int64) stageMark {
	return stageMark{Name: name, At: stageBase + offsetMs}
}

func TestParseStageLog(t *testing.T) {
	long := strings.Repeat("x", 2100) + "\nclaim 1\n"
	var many strings.Builder
	for range 60 {
		many.WriteString("check_tab 7\n")
	}
	for _, tc := range []struct {
		name string
		in   string
		want []stageMark
	}{
		{"empty", "", nil},
		{"only a newline", "\n", nil},
		{"two complete lines", "claim 5\nfind_space 7\n", []stageMark{{"claim", 5}, {"find_space", 7}}},
		{"a trailing partial line is dropped", "claim 5\nfind_space 7", []stageMark{{"claim", 5}}},
		{"no newline at all", "claim 5", nil},
		{"unknown name", "claim 5\nbogus 6\nverify 7\n", []stageMark{{"claim", 5}, {"verify", 7}}},
		{"go-side names never come from the file", "prepare 1\nlaunch 2\nexit 3\nreport 4\n", []stageMark{{"report", 4}}},
		{"negative", "claim -1\nverify 2\n", []stageMark{{"verify", 2}}},
		{"plus sign", "claim +5\nverify 2\n", []stageMark{{"verify", 2}}},
		{"trailing junk", "claim 5x\nverify 2\n", []stageMark{{"verify", 2}}},
		{"no number", "claim\nverify 2\n", []stageMark{{"verify", 2}}},
		{"two spaces", "claim  5\nverify 2\n", []stageMark{{"verify", 2}}},
		{"three fields", "claim 5 6\nverify 2\n", []stageMark{{"verify", 2}}},
		{"carriage return", "claim 5\r\nverify 2\n", []stageMark{{"verify", 2}}},
		{"hex", "claim 0x5\nverify 2\n", []stageMark{{"verify", 2}}},
		{"largest safe number", "claim 9007199254740992\n", []stageMark{{"claim", 1 << 53}}},
		{"one past the safe number", "claim 9007199254740993\nverify 2\n", []stageMark{{"verify", 2}}},
		{"too many digits", "claim 12345678901234567\nverify 2\n", []stageMark{{"verify", 2}}},
		{"repeated lines are kept", "check_tab 1\ncheck_tab 1\n", []stageMark{{"check_tab", 1}, {"check_tab", 1}}},
		{"cut at the byte limit", long, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseStageLog([]byte(tc.in)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	t.Run("at most 48 marks", func(t *testing.T) {
		got := parseStageLog([]byte(many.String()))
		if len(got) != maxStageMarks {
			t.Fatalf("got %d marks, want %d", len(got), maxStageMarks)
		}
	})
}

func TestBuildStageTrace(t *testing.T) {
	seg := func(pairs ...any) []StageSegment {
		var out []StageSegment
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, StageSegment{Name: pairs[i].(string), Ms: int64(pairs[i+1].(int))})
		}
		return out
	}
	normal := []stageMark{
		stageAt("claim", 1793), stageAt("find_space", 1795), stageAt("list_tabs", 1806),
		stageAt("check_tab", 1809), stageAt("action", 1818), stageAt("verify", 3868), stageAt("report", 3880),
	}
	for _, tc := range []struct {
		name                   string
		end                    string
		prepare, spawn, finish int64
		noPrepare, noSpawn     bool
		marks                  []stageMark
		want                   StageTrace
		stages                 string
	}{
		{
			name: "normal run", end: stageDone, prepare: 0, spawn: 3, finish: 4052, marks: normal,
			want: StageTrace{Run: 1, End: "done", Total: 4052 * time.Millisecond, Marks: 7,
				Segments: seg("prepare", 3, "launch", 1790, "claim", 2, "find_space", 11, "list_tabs", 3,
					"check_tab", 9, "action", 2050, "verify", 12, "report", 172)},
			stages: "prepare=3,launch=1790,claim=2,find_space=11,list_tabs=3,check_tab=9,action=2050,verify=12,report=172",
		},
		{
			name: "timeout in the action", end: stageTimeout, prepare: 0, spawn: 3, finish: 20003,
			marks: []stageMark{stageAt("claim", 1793), stageAt("find_space", 1795), stageAt("action", 1818)},
			want: StageTrace{Run: 1, End: "timeout", Total: 20003 * time.Millisecond, Marks: 3, Stuck: "action",
				Segments: seg("prepare", 3, "launch", 1790, "claim", 2, "find_space", 23, "action", 18185)},
			stages: "prepare=3,launch=1790,claim=2,find_space=23,action=18185",
		},
		{
			name: "timeout with no mark", end: stageTimeout, prepare: 0, spawn: 3, finish: 20003,
			want: StageTrace{Run: 1, End: "timeout", Total: 20003 * time.Millisecond, Stuck: "no_marks",
				Segments: seg("prepare", 3, "launch", 20000)},
			stages: "prepare=3,launch=20000",
		},
		{
			name: "no mark but finished", end: stageDone, prepare: 0, spawn: 3, finish: 1000,
			want: StageTrace{Run: 1, End: "done", Total: time.Second,
				Segments: seg("prepare", 3, "launch", 997)},
			stages: "prepare=3,launch=997",
		},
		{
			name: "canceled in a check", end: stageCanceled, prepare: 0, spawn: 3, finish: 5000,
			marks: []stageMark{stageAt("claim", 1793), stageAt("check_tab", 1800)},
			want: StageTrace{Run: 1, End: "canceled", Total: 5 * time.Second, Marks: 2, Stuck: "check_tab",
				Segments: seg("prepare", 3, "launch", 1790, "claim", 7, "check_tab", 3200)},
			stages: "prepare=3,launch=1790,claim=7,check_tab=3200",
		},
		{
			name: "output over the limit keeps the stages", end: stageOutputLimit, prepare: 0, spawn: 3, finish: 900,
			marks: []stageMark{stageAt("claim", 10)},
			want: StageTrace{Run: 1, End: "output_limit", Total: 900 * time.Millisecond, Marks: 1, Stuck: "claim",
				Segments: seg("prepare", 3, "launch", 7, "claim", 890)},
			stages: "prepare=3,launch=7,claim=890",
		},
		{
			name: "a clock that went backwards never gives a negative", end: stageDone, prepare: 0, spawn: 3, finish: 100,
			marks: []stageMark{stageAt("claim", 1), stageAt("find_space", 0), stageAt("report", 200)},
			want: StageTrace{Run: 1, End: "done", Total: 100 * time.Millisecond, Marks: 3,
				Segments: seg("prepare", 3, "launch", 0, "claim", 0, "find_space", 200, "report", 0)},
			stages: "prepare=3,launch=0,claim=0,find_space=200,report=0",
		},
		{
			name: "the process never started", end: stageExitError, prepare: 0, finish: 50, noSpawn: true,
			want: StageTrace{Run: 1, End: "exit_error", Total: 50 * time.Millisecond, Stuck: "no_marks",
				Segments: seg("prepare", 50, "launch", 0)},
			stages: "prepare=50,launch=0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spawn := stageTime(tc.spawn)
			if tc.noSpawn {
				spawn = time.Time{}
			}
			got := buildStageTrace(1, tc.end, stageTime(tc.prepare), spawn, stageTime(tc.finish), tc.marks)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v\nwant %+v", got, tc.want)
			}
			if s := got.Stages(); s != tc.stages {
				t.Fatalf("Stages() = %q, want %q", s, tc.stages)
			}
		})
	}
}

func TestBuildStageTraceTruncatesLongRuns(t *testing.T) {
	var marks []stageMark
	for i := range 70 {
		marks = append(marks, stageAt("check_tab", int64(10+i)))
	}
	got := buildStageTrace(2, stageDone, stageTime(0), stageTime(3), stageTime(100), marks)
	if len(got.Segments) != maxStageSegments || !got.Truncated || got.Marks != 70 || got.Run != 2 {
		t.Fatalf("got %d segments truncated=%v marks=%d run=%d", len(got.Segments), got.Truncated, got.Marks, got.Run)
	}
	if s := got.Stages(); !strings.HasSuffix(s, ",+truncated") || strings.Count(s, ",") != maxStageSegments {
		t.Fatalf("Stages() = %q", s)
	}
}

func TestStageEnd(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, "done"},
		{"output", errBridgeOutput, "output_limit"},
		{"deadline", context.DeadlineExceeded, "timeout"},
		{"canceled", context.Canceled, "canceled"},
		{"exit", errBridgeExit, "exit_error"},
		{"record", errBridgeRecord, "record_error"},
		{"anything else", errors.New("other"), "record_error"},
		{"wrapped deadline", fmt.Errorf("wrapped: %w", context.DeadlineExceeded), "timeout"},
		{"wrapped cancel", fmt.Errorf("wrapped: %w", context.Canceled), "canceled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := stageEnd(tc.err); got != tc.want {
				t.Fatalf("stageEnd(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func TestStageSink(t *testing.T) {
	var none *stageSink
	none.begin(stageTime(0))
	none.spawned(stageTime(1))
	none.finish(stageTime(2), stageDone, nil)
	if _, ok := none.trace(1); ok {
		t.Fatal("a nil sink produced a trace")
	}
	if stageSinkFrom(context.Background()) != nil {
		t.Fatal("a context without a sink returned one")
	}

	s := &stageSink{}
	ctx := withStageSink(context.Background(), s)
	if stageSinkFrom(ctx) != s {
		t.Fatal("the sink did not travel in the context")
	}
	if _, ok := s.trace(1); ok {
		t.Fatal("an unfinished sink produced a trace")
	}
	s.begin(stageTime(0))
	s.begin(stageTime(9)) // only the first call counts
	s.spawned(stageTime(3))
	s.spawned(stageTime(8))
	s.finish(stageTime(1000), stageTimeout, []stageMark{stageAt("claim", 1793)})
	s.finish(stageTime(2000), stageDone, nil)
	got, ok := s.trace(3)
	want := StageTrace{Run: 3, End: "timeout", Total: time.Second, Marks: 1, Stuck: "claim",
		Segments: []StageSegment{{"prepare", 3}, {"launch", 1790}, {"claim", 0}}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v ok=%v\nwant %+v", got, ok, want)
	}
}

type stagePlainGuard struct{}

func (stagePlainGuard) Stopped() (bool, error) { return false, nil }
func (stagePlainGuard) Record(string, string, string, time.Duration) error {
	return nil
}

type stageRecorder struct {
	stagePlainGuard
	ops    []string
	traces []StageTrace
	err    error
}

func (g *stageRecorder) RecordStages(operation string, t StageTrace) error {
	g.ops, g.traces = append(g.ops, operation), append(g.traces, t)
	return g.err
}

func TestRecordStages(t *testing.T) {
	done := &stageSink{}
	done.begin(stageTime(0))
	done.spawned(stageTime(3))
	done.finish(stageTime(40), stageDone, nil)
	want := StageTrace{Run: 2, End: "done", Total: 40 * time.Millisecond,
		Segments: []StageSegment{{"prepare", 3}, {"launch", 37}}}

	t.Run("a guard without timing gets nothing and nothing panics", func(t *testing.T) {
		recordStages(stagePlainGuard{}, "read", 1, done)
		recordStages(nil, "read", 1, done)
	})
	t.Run("a finished run is audited once", func(t *testing.T) {
		g := &stageRecorder{}
		recordStages(g, "navigate", 2, done)
		if !reflect.DeepEqual(g.ops, []string{"navigate"}) || !reflect.DeepEqual(g.traces, []StageTrace{want}) {
			t.Fatalf("got ops=%v traces=%+v", g.ops, g.traces)
		}
	})
	t.Run("an unfinished or missing sink is not audited", func(t *testing.T) {
		g := &stageRecorder{}
		recordStages(g, "navigate", 1, &stageSink{})
		recordStages(g, "navigate", 1, nil)
		if len(g.ops) != 0 {
			t.Fatalf("audited %v", g.ops)
		}
	})
	t.Run("a failed write is not retried and not reported", func(t *testing.T) {
		g := &stageRecorder{err: errors.New("disk full")}
		recordStages(g, "navigate", 1, done)
		if len(g.ops) != 1 {
			t.Fatalf("RecordStages called %d times, want 1", len(g.ops))
		}
	})
}

// A mark file the script cannot make larger than the audit allows.
func TestStageLimitsAgree(t *testing.T) {
	longest := len("pin_document ") + len(strconv.FormatInt(maxStageAt, 10)) + 1
	if maxStageMarks*longest > maxStageBytes {
		t.Fatalf("%d marks of %d bytes do not fit %d bytes", maxStageMarks, longest, maxStageBytes)
	}
}
