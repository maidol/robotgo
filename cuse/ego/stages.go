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
	"strconv"
	"strings"
	"sync"
	"time"
)

// A bridge run is timed in stages. The script appends one "<name> <ms>" line
// to a file in its private directory at the start of each stage. Output pipes
// cannot carry this: a killed Ego CLI loses everything written to them, while
// an appended file survives. Go reads the file once, after the process ends.
const (
	maxStageBytes    = 2 << 10 // file bytes read; independent of maxBridgeOutput
	maxStageMarks    = 48      // marks kept, and the most a script writes
	maxStageSegments = 64      // segments shown in the audit row
	maxStageAt       = 1 << 53 // a Date.now() value that survives a JS number
)

// Why a bridge run ended; see stageEnd.
const (
	stageDone        = "done"
	stageTimeout     = "timeout"
	stageCanceled    = "canceled"
	stageOutputLimit = "output_limit"
	stageExitError   = "exit_error"
	stageRecordError = "record_error"
)

// stageNames are the names a script may write. prepare and launch are added by
// Go; nothing else, including exit, is accepted from the file.
var stageNames = map[string]bool{
	"claim": true, "check_stop": true, "check_owner": true, "find_space": true,
	"list_tabs": true, "check_tab": true, "pin_document": true, "create_space": true,
	"action": true, "verify": true, "report": true,
}

type stageMark struct {
	Name string
	At   int64 // Date.now() in the script, milliseconds
}

// parseStageLog keeps the valid marks of a stage file. Only complete lines of
// exactly "<known name> <decimal digits>" count, so nothing the script wrote
// can reach the audit except a name from stageNames and a number.
func parseStageLog(b []byte) []stageMark {
	if len(b) > maxStageBytes {
		b = b[:maxStageBytes]
	}
	end := strings.LastIndexByte(string(b), '\n')
	if end < 0 {
		return nil // no complete line; a trailing partial line never counts
	}
	var marks []stageMark
	for line := range strings.SplitSeq(string(b[:end]), "\n") {
		name, num, ok := strings.Cut(line, " ")
		if !ok || !stageNames[name] || len(num) == 0 || len(num) > 16 || strings.Trim(num, "0123456789") != "" {
			continue
		}
		at, err := strconv.ParseInt(num, 10, 64)
		if err != nil || at > maxStageAt {
			continue
		}
		marks = append(marks, stageMark{Name: name, At: at})
		if len(marks) == maxStageMarks {
			break
		}
	}
	return marks
}

// StageSegment is how long one stage lasted.
type StageSegment struct {
	Name string
	Ms   int64
}

// StageTrace is the timing of one bridge run.
type StageTrace struct {
	Run       int // which run of the call this is, from 1
	End       string
	Total     time.Duration
	Marks     int    // valid marks received; 0 means the script reported none
	LateMarks int    // received marks written after a timeout or cancellation killed the process; not in Segments or Stuck
	Stuck     string // the stage in progress when the run did not finish; "no_marks" if none was reported
	Segments  []StageSegment
	Truncated bool // more than maxStageSegments stages
}

// Stages renders the segments as "name=ms" pairs in the order they happened.
func (t StageTrace) Stages() string {
	parts := make([]string, 0, len(t.Segments)+1)
	for _, s := range t.Segments {
		parts = append(parts, s.Name+"="+strconv.FormatInt(s.Ms, 10))
	}
	if t.Truncated {
		parts = append(parts, "+truncated")
	}
	return strings.Join(parts, ",")
}

// buildStageTrace turns the observed times into a trace. It reads no clock.
// The last mark's stage lasts until the process ended, so the time to exit is
// part of it. Differences are never negative, whatever the clocks did.
func buildStageTrace(run int, end string, prepareAt, spawnAt, finishAt time.Time, marks []stageMark) StageTrace {
	if spawnAt.IsZero() {
		spawnAt = finishAt // the process never started
	}
	if prepareAt.IsZero() {
		prepareAt = spawnAt
	}
	t := StageTrace{Run: run, End: end, Total: max(0, finishAt.Sub(prepareAt)), Marks: len(marks)}
	add := func(name string, ms int64) {
		if len(t.Segments) == maxStageSegments {
			t.Truncated = true
			return
		}
		t.Segments = append(t.Segments, StageSegment{Name: name, Ms: max(0, ms)})
	}
	spawn, finish := spawnAt.UnixMilli(), finishAt.UnixMilli()
	add("prepare", spawnAt.Sub(prepareAt).Milliseconds())
	if len(marks) == 0 {
		add("launch", finish-spawn)
		if end != stageDone {
			t.Stuck = "no_marks"
		}
		return t
	}
	add("launch", marks[0].At-spawn)
	for i, m := range marks {
		next := finish
		if i+1 < len(marks) {
			next = marks[i+1].At
		}
		add(m.Name, next-m.At)
	}
	if end != stageDone {
		t.Stuck = marks[len(marks)-1].Name
	}
	return t
}

// stageEnd names why a bridge run ended, from the error runBridgeProcess
// returned. It adds no decision of its own: the result was already decided.
func stageEnd(err error) string {
	switch {
	case err == nil:
		return stageDone
	case errors.Is(err, errBridgeOutput):
		return stageOutputLimit
	case errors.Is(err, context.DeadlineExceeded):
		return stageTimeout
	case errors.Is(err, context.Canceled):
		return stageCanceled
	case errors.Is(err, errBridgeExit):
		return stageExitError
	default:
		return stageRecordError
	}
}

// cutLateMarks drops the marks a script wrote after a timeout or cancellation
// killed it: its error path still runs once the connection breaks, and those
// marks name where it was cleaning up, not where it was when time ran out.
// A mark in the same millisecond as the kill counts as before it. Once one
// mark is late every later one is dropped, even if a clock stepped back. Any
// other end, or no recorded kill, leaves the marks alone.
func cutLateMarks(end string, killAt time.Time, marks []stageMark) (kept []stageMark, late int) {
	if (end != stageTimeout && end != stageCanceled) || killAt.IsZero() {
		return marks, 0
	}
	kill := killAt.UnixMilli()
	for i, m := range marks {
		if m.At > kill {
			return marks[:i], len(marks) - i
		}
	}
	return marks, 0
}

// stageSink collects the times of one bridge run. A nil sink ignores
// everything, so callers that did not ask for timing pay nothing.
type stageSink struct {
	mu                           sync.Mutex
	prepareAt, spawnAt, finishAt time.Time
	killAt                       time.Time
	end                          string
	marks                        []stageMark
	finished                     bool
}

func (s *stageSink) begin(t time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prepareAt.IsZero() {
		s.prepareAt = t
	}
}

func (s *stageSink) spawned(t time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.spawnAt.IsZero() {
		s.spawnAt = t
	}
}

// killed records when the process was told to stop; only the first call counts.
func (s *stageSink) killed(t time.Time) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.killAt.IsZero() {
		s.killAt = t
	}
}

// finish records the end of the run; only the first call counts.
func (s *stageSink) finish(t time.Time, end string, marks []stageMark) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return
	}
	s.finished, s.finishAt, s.end, s.marks = true, t, end, marks
}

// trace reports the finished run as run number run.
func (s *stageSink) trace(run int) (StageTrace, bool) {
	if s == nil {
		return StageTrace{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.finished {
		return StageTrace{}, false
	}
	kept, late := cutLateMarks(s.end, s.killAt, s.marks)
	t := buildStageTrace(run, s.end, s.prepareAt, s.spawnAt, s.finishAt, kept)
	t.Marks, t.LateMarks = len(s.marks), late
	return t, true
}

type stageSinkKey struct{}

func withStageSink(ctx context.Context, s *stageSink) context.Context {
	return context.WithValue(ctx, stageSinkKey{}, s)
}

// stageSinkFrom returns the sink in ctx, or nil.
func stageSinkFrom(ctx context.Context) *stageSink {
	s, _ := ctx.Value(stageSinkKey{}).(*stageSink)
	return s
}

// StageGuard is implemented by a Guard that also audits the timing of a
// bridge run. A Guard without it simply gets no timing rows.
type StageGuard interface {
	RecordStages(operation string, t StageTrace) error
}

// recordStages audits a finished run. A failed write is ignored and never
// retried: timing must not change what a call returns.
func recordStages(g Guard, operation string, run int, s *stageSink) {
	sg, ok := g.(StageGuard)
	if !ok {
		return
	}
	if t, ok := s.trace(run); ok {
		_ = sg.RecordStages(operation, t)
	}
}
