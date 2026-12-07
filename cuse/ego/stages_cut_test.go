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
	"reflect"
	"testing"
	"time"
)

// Marks written after a timeout or cancellation killed the process are not
// progress. Every time is a fixed offset from stageBase; the run is prepared at
// 0 and the process starts at 101.
func TestStageTraceIgnoresMarksWrittenAfterKill(t *testing.T) {
	claim := stageAt("claim", 3632)
	late := []stageMark{claim, stageAt("report", 3700)}
	kill := func(ms int64) *int64 { return &ms }
	for _, tc := range []struct {
		name   string
		end    string
		kill   *int64
		finish int64
		marks  []stageMark
		want   StageTrace
		stages string
	}{
		{
			// The s5t2 device row: pin_document ran to the deadline and the
			// script wrote report after the kill.
			"device row", stageTimeout, kill(20000), 20697,
			[]stageMark{claim, stageAt("check_stop", 3647), stageAt("find_space", 3649), stageAt("list_tabs", 3661), stageAt("pin_document", 3665), stageAt("report", 20682)},
			StageTrace{Run: 1, End: stageTimeout, Total: 20697 * time.Millisecond, Marks: 6, LateMarks: 1, Stuck: "pin_document"},
			"prepare=101,launch=3531,claim=15,check_stop=2,find_space=12,list_tabs=4,pin_document=17032",
		},
		{
			"canceled", stageCanceled, kill(3650), 5000,
			[]stageMark{claim, stageAt("check_stop", 3647), stageAt("find_space", 3700)},
			StageTrace{Run: 1, End: stageCanceled, Total: 5000 * time.Millisecond, Marks: 3, LateMarks: 1, Stuck: "check_stop"},
			"prepare=101,launch=3531,claim=15,check_stop=1353",
		},
		{
			"every mark is late", stageTimeout, kill(200), 5000, late,
			StageTrace{Run: 1, End: stageTimeout, Total: 5000 * time.Millisecond, Marks: 2, LateMarks: 2, Stuck: "no_marks"},
			"prepare=101,launch=4899",
		},
		{
			"no marks at all", stageTimeout, kill(200), 5000, nil,
			StageTrace{Run: 1, End: stageTimeout, Total: 5000 * time.Millisecond, Stuck: "no_marks"},
			"prepare=101,launch=4899",
		},
		{
			"a mark in the same millisecond as the kill is kept", stageTimeout, kill(3647), 5000,
			[]stageMark{claim, stageAt("check_stop", 3647)},
			StageTrace{Run: 1, End: stageTimeout, Total: 5000 * time.Millisecond, Marks: 2, Stuck: "check_stop"},
			"prepare=101,launch=3531,claim=15,check_stop=1353",
		},
		{
			"after one late mark a stepped-back clock does not bring a later line back", stageTimeout, kill(3640), 5000,
			[]stageMark{claim, stageAt("check_stop", 3647), stageAt("find_space", 3600)},
			StageTrace{Run: 1, End: stageTimeout, Total: 5000 * time.Millisecond, Marks: 3, LateMarks: 2, Stuck: "claim"},
			"prepare=101,launch=3531,claim=1368",
		},
		{
			"no recorded kill filters nothing", stageTimeout, nil, 5000, late,
			StageTrace{Run: 1, End: stageTimeout, Total: 5000 * time.Millisecond, Marks: 2, Stuck: "report"},
			"prepare=101,launch=3531,claim=68,report=1300",
		},
		{
			"done keeps every mark", stageDone, kill(3640), 5000, late,
			StageTrace{Run: 1, End: stageDone, Total: 5000 * time.Millisecond, Marks: 2},
			"prepare=101,launch=3531,claim=68,report=1300",
		},
		{
			"exit_error keeps every mark", stageExitError, kill(3640), 5000, late,
			StageTrace{Run: 1, End: stageExitError, Total: 5000 * time.Millisecond, Marks: 2, Stuck: "report"},
			"prepare=101,launch=3531,claim=68,report=1300",
		},
		{
			"record_error keeps every mark", stageRecordError, kill(3640), 5000, late,
			StageTrace{Run: 1, End: stageRecordError, Total: 5000 * time.Millisecond, Marks: 2, Stuck: "report"},
			"prepare=101,launch=3531,claim=68,report=1300",
		},
		{
			"output_limit keeps every mark", stageOutputLimit, kill(3640), 5000, late,
			StageTrace{Run: 1, End: stageOutputLimit, Total: 5000 * time.Millisecond, Marks: 2, Stuck: "report"},
			"prepare=101,launch=3531,claim=68,report=1300",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &stageSink{}
			s.begin(stageTime(0))
			s.spawned(stageTime(101))
			if tc.kill != nil {
				s.killed(stageTime(*tc.kill))
			}
			s.finish(stageTime(tc.finish), tc.end, tc.marks)
			got, ok := s.trace(1)
			if !ok {
				t.Fatal("no trace")
			}
			if got.Stages() != tc.stages {
				t.Fatalf("stages %q, want %q", got.Stages(), tc.stages)
			}
			got.Segments = nil
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

func TestStageSinkKilledCountsOnlyTheFirst(t *testing.T) {
	s := &stageSink{}
	s.begin(stageTime(0))
	s.spawned(stageTime(101))
	s.killed(stageTime(3640))
	s.killed(stageTime(100)) // a second call must not move the first
	s.finish(stageTime(5000), stageTimeout, []stageMark{stageAt("claim", 3632), stageAt("verify", 3700)})
	got, _ := s.trace(1)
	if got.LateMarks != 1 || got.Stuck != "claim" {
		t.Fatalf("late %d stuck %q; the second kill time was used", got.LateMarks, got.Stuck)
	}
}

func TestStageSinkKilledOnNilSinkDoesNothing(t *testing.T) {
	var s *stageSink
	s.killed(stageTime(1))
}
