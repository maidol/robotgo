// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/go-vgo/robotgo/cuse/guard"
)

// The timing row is compared whole. guard.Record stamps ts from the clock, so
// the test only checks that it parses and compares the rest.
func TestEgoActionGuardRecordStagesWholeLine(t *testing.T) {
	var audit bytes.Buffer
	g, err := guard.New(guard.Config{Token: strings.Repeat("t", guard.MinTokenLen), StopFile: "unused", Audit: &audit})
	if err != nil {
		t.Fatal(err)
	}
	trace := ego.StageTrace{
		Run: 2, End: "timeout", Total: 20_500 * time.Millisecond, Marks: 2, Stuck: "action",
		Segments: []ego.StageSegment{{Name: "prepare", Ms: 12}, {Name: "launch", Ms: 240}, {Name: "claim", Ms: 5}, {Name: "action", Ms: 20243}},
	}
	if err := (egoActionGuard{guard: g}).RecordStages("temporary_navigate", trace); err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(audit.Bytes()), &row); err != nil {
		t.Fatal(err)
	}
	if ts, _ := row["ts"].(string); ts == "" {
		t.Fatalf("no ts in %v", row)
	} else if _, err := time.Parse(time.RFC3339Nano, ts); err != nil {
		t.Fatalf("ts %q: %v", ts, err)
	}
	delete(row, "ts")
	want := map[string]any{
		"kind": "ego_action",
		"fields": map[string]any{
			"phase": "stages", "operation": "temporary_navigate", "control": "", "duration_ms": float64(20500),
			"run": float64(2), "end": "timeout", "marks": float64(2), "stuck": "action",
			"stages": "prepare=12,launch=240,claim=5,action=20243",
		},
	}
	if !reflect.DeepEqual(row, want) {
		t.Fatalf("got  %v\nwant %v", row, want)
	}
}

// late_marks appears only when marks were dropped, so a row without any is the
// same as before and no field means 0.
func TestEgoActionGuardRecordStagesLateMarksOnlyWhenPositive(t *testing.T) {
	for _, late := range []int{0, 1} {
		var audit bytes.Buffer
		g, err := guard.New(guard.Config{Token: strings.Repeat("t", guard.MinTokenLen), StopFile: "unused", Audit: &audit})
		if err != nil {
			t.Fatal(err)
		}
		trace := ego.StageTrace{
			Run: 1, End: "timeout", Total: 20_697 * time.Millisecond, Marks: 6, LateMarks: late, Stuck: "pin_document",
			Segments: []ego.StageSegment{{Name: "prepare", Ms: 101}, {Name: "pin_document", Ms: 17032}},
		}
		if err := (egoActionGuard{guard: g}).RecordStages("temporary_read", trace); err != nil {
			t.Fatal(err)
		}
		var row map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(audit.Bytes()), &row); err != nil {
			t.Fatal(err)
		}
		delete(row, "ts")
		fields := map[string]any{
			"phase": "stages", "operation": "temporary_read", "control": "", "duration_ms": float64(20697),
			"run": float64(1), "end": "timeout", "marks": float64(6), "stuck": "pin_document",
			"stages": "prepare=101,pin_document=17032",
		}
		if late > 0 {
			fields["late_marks"] = float64(late)
		}
		if want := (map[string]any{"kind": "ego_action", "fields": fields}); !reflect.DeepEqual(row, want) {
			t.Fatalf("late %d:\ngot  %v\nwant %v", late, row, want)
		}
	}
}

// egoActionGuard is the Guard that ego audits through; it must also take timing.
var _ ego.StageGuard = egoActionGuard{}
