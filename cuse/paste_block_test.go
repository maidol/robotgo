// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package cuse

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func newPasteBlockExecutor(t *testing.T, d *memoryClipboardDriver, g Gate) *Executor {
	t.Helper()
	e, err := NewExecutor(d, g, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	return e
}

func TestPasteBlockShortTextUsesClipboard(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("paste_block failed: %+v", res)
	}
	wantEvents := []string{"read_clipboard", "write_clipboard", "read_clipboard", "paste_keys", "write_clipboard"}
	if !reflect.DeepEqual(d.events, wantEvents) {
		t.Fatalf("events = %v, want %v", d.events, wantEvents)
	}
	if !reflect.DeepEqual(d.writes, []string{"x", "old"}) || d.clipboard != "old" || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
		t.Fatalf("writes=%q clipboard=%q pasteKeys=%d type=%d", d.writes, d.clipboard, d.pasteKeysCalls, d.typeCalls)
	}
}

func TestPasteBlockNonTextClipboardErrorsWithoutTyping(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("untouched")
	d.readErr = fmt.Errorf("win: %w", ErrClipboardNotText)
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "a\tb\n1\t2"}})
	const wantErr = "cuse: paste_block: clipboard holds non-text data (for example an image); clear the clipboard or copy plain text first, then retry"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.events, []string{"read_clipboard"}) {
		t.Fatalf("events = %v, want [read_clipboard]", d.events)
	}
	if len(d.writes) != 0 || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%v pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "paste_block",
		"clipboard": "preserved",
		"reason":    "non_text",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteBlockReadClipboardFailurePreservesClipboard(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("untouched")
	d.readErr = errors.New("read failed")
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	const wantErr = "cuse: paste_block: read clipboard: read failed"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.events, []string{"read_clipboard"}) {
		t.Fatalf("events = %v, want [read_clipboard]", d.events)
	}
	if len(d.writes) != 0 || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%v pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "paste_block",
		"clipboard": "preserved",
		"reason":    "read_failed",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteBlockWriteClipboardFailureDoesNotFallback(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.writeErr = errors.New("write failed")
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	const wantErr = "cuse: paste_block: write clipboard: write failed"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("pasteKeys=%d type=%d", d.pasteKeysCalls, d.typeCalls)
	}
}

func TestPasteBlockPasteKeysFailureDoesNotFallback(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.pasteKeysErr = errors.New("paste failed")
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	const wantErr = "cuse: paste_block: send paste keys: paste failed"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if d.typeCalls != 0 {
		t.Fatalf("typeCalls=%d, want 0", d.typeCalls)
	}
}

func TestPasteBlockRestoreFailureStillSucceeds(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.writeErrFn = func(call int, _ string) error {
		if call == 2 {
			return errors.New("restore write failed")
		}
		return nil
	}
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("paste_block failed: %+v", res)
	}
	if !reflect.DeepEqual(d.writes, []string{"x", "old"}) || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
		t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "paste_block",
		"clipboard": "not restored",
		"reason":    "restore_failed",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteBlockRefusedUnderProtectedWindow(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("untouched")
	d.foregroundTitle = "main.go - Visual Studio Code"
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	want := `cuse: keyboard input refused: the focused window is protected (matched "Visual Studio Code"); click the target window first, then retry`
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != want {
		t.Fatalf("paste_block result = %+v, want %q", res, want)
	}
	if d.readCalls != 0 || len(d.writes) != 0 || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("driver touched on refusal: read=%d writes=%v paste=%d type=%d", d.readCalls, d.writes, d.pasteKeysCalls, d.typeCalls)
	}
}

func TestPasteBlockValidationRejectsEmptyAndOversize(t *testing.T) {
	for _, tc := range []struct {
		name, text, wantErr string
	}{
		{"empty", "", "cuse: paste_block text is empty"},
		{"oversize", strings.Repeat("a", 65537), "cuse: paste_block text is too long (max 65536 bytes)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gate := &fakeGate{}
			d := newMemoryClipboardDriver("untouched")
			e := newPasteBlockExecutor(t, d, gate)
			res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: tc.text}})
			if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != tc.wantErr {
				t.Fatalf("paste_block result = %+v, want %q", res, tc.wantErr)
			}
			if d.readCalls != 0 || len(d.writes) != 0 || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
				t.Fatalf("driver touched on invalid text: read=%d writes=%v paste=%d type=%d", d.readCalls, d.writes, d.pasteKeysCalls, d.typeCalls)
			}
		})
	}
}

func TestPasteBlockAuditOmitsText(t *testing.T) {
	const payload = "unique-private-marker-段\t中文"
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.foregroundTitle = "工作簿1 - WPS 表格"
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: payload}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("paste_block failed: %+v", res)
	}
	for _, fields := range gate.fields {
		for _, value := range fields {
			if strings.Contains(fmt.Sprint(value), payload) {
				t.Fatalf("paste_block text leaked in audit fields: %#v", fields)
			}
		}
	}
	var actionAudit map[string]any
	recordIdx := 0
	for _, call := range gate.calls {
		if !strings.HasPrefix(call, "record:") {
			continue
		}
		if call == "record:action" {
			actionAudit = gate.fields[recordIdx]
		}
		recordIdx++
	}
	wantAudit := map[string]any{"name": "paste_block", "mode": "paste"}
	if !reflect.DeepEqual(actionAudit, wantAudit) {
		t.Fatalf("action audit = %#v, want %#v", actionAudit, wantAudit)
	}
}

func TestPasteBlockAfterClickWaitsTypeSettle(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	e := newPasteBlockExecutor(t, d, gate)
	_, waits := attachFakeClock(e)

	res := e.Execute(context.Background(), []Action{
		{Name: "left_click", Coordinate: point(10, 10)},
		{Name: "paste_block", Text: "x"},
	})
	for i, r := range res {
		if r.Err != nil {
			t.Fatalf("action %d failed: %v", i, r.Err)
		}
	}
	if !reflect.DeepEqual(*waits, []time.Duration{DefaultTypeSettle}) {
		t.Fatalf("waits = %v, want [%v]", *waits, DefaultTypeSettle)
	}
	if d.pasteKeysCalls != 1 {
		t.Fatalf("pasteKeysCalls = %d, want 1", d.pasteKeysCalls)
	}
}

func TestPasteBlockVerbatimText(t *testing.T) {
	const text = "=SUM(A1:B2)\t\"引号\"\n中文"
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: text}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("paste_block failed: %+v", res)
	}
	if len(d.writes) != 2 || d.writes[0] != text || d.typeCalls != 0 {
		t.Fatalf("writes = %q, typeCalls = %d", d.writes, d.typeCalls)
	}
}

func TestPasteBlockReadbackMismatchErrorsWithoutPasteKeys(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.afterWrite = func(_ int, _ string) { d.clipboard = "changed" }
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	const wantErr = "cuse: paste_block: clipboard content changed after write; another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.events, []string{"read_clipboard", "write_clipboard", "read_clipboard"}) {
		t.Fatalf("events = %v", d.events)
	}
	if !reflect.DeepEqual(d.writes, []string{"x"}) || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "paste_block",
		"clipboard": "not restored",
		"reason":    "readback_mismatch",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteBlockReadbackNonTextErrorsWithoutPasteKeys(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.readErrFn = func(call int) error {
		if call == 2 {
			return ErrClipboardNotText
		}
		return nil
	}
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	const wantErr = "cuse: paste_block: clipboard holds non-text data after write (for example an image); another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.events, []string{"read_clipboard", "write_clipboard", "read_clipboard"}) {
		t.Fatalf("events = %v", d.events)
	}
	if !reflect.DeepEqual(d.writes, []string{"x"}) || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "paste_block",
		"clipboard": "not restored",
		"reason":    "readback_non_text",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteBlockReadbackReadFailureErrorsWithoutPasteKeys(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.readErrFn = func(call int) error {
		if call == 2 {
			return errors.New("read failed")
		}
		return nil
	}
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "x"}})
	const wantErr = "cuse: paste_block: read clipboard after write: read failed; another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.writes, []string{"x"}) || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "paste_block",
		"clipboard": "not restored",
		"reason":    "readback_failed",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteBlockReadbackNewlineDifferenceIsMismatch(t *testing.T) {
	const text = "a\nb"
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.afterWrite = func(_ int, _ string) {
		d.clipboard = strings.ReplaceAll(text, "\n", "\r\n")
	}
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: text}})
	const wantErr = "cuse: paste_block: clipboard content changed after write; another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
	}
	if d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("pasteKeys=%d type=%d", d.pasteKeysCalls, d.typeCalls)
	}
}

func TestPasteBlockEmptyOldClipboardRestoredToEmpty(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("")
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "a\tb\n1\t2"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("paste_block failed: %+v", res)
	}
	if !reflect.DeepEqual(d.writes, []string{"a\tb\n1\t2", ""}) || d.clipboard != "" || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
		t.Fatalf("writes=%q clipboard=%q pasteKeys=%d type=%d", d.writes, d.clipboard, d.pasteKeysCalls, d.typeCalls)
	}
	if audits := clipboardAuditRecords(gate); len(audits) != 0 {
		t.Fatalf("unexpected clipboard audits: %#v", audits)
	}
}

func longPasteBlockText() string {
	var b strings.Builder
	for row := 1; row <= 20; row++ {
		if row > 1 {
			b.WriteByte('\n')
		}
		for col := 1; col <= 11; col++ {
			if col > 1 {
				b.WriteByte('\t')
			}
			fmt.Fprintf(&b, "r%02dc%02d", row, col)
		}
	}
	return b.String()
}

func TestPasteBlockLongTextReadbackVerbatim(t *testing.T) {
	text := longPasteBlockText()

	t.Run("success", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("old")
		e := newPasteBlockExecutor(t, d, gate)

		res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: text}})
		if len(res) != 1 || res[0].Err != nil {
			t.Fatalf("paste_block failed: %+v", res)
		}
		if !reflect.DeepEqual(d.writes, []string{text, "old"}) || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
			t.Fatalf("writes=%d pasteKeys=%d type=%d", len(d.writes), d.pasteKeysCalls, d.typeCalls)
		}
	})

	t.Run("tail_changed", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("old")
		d.afterWrite = func(_ int, _ string) {
			d.clipboard = text[:len(text)-1] + "X"
		}
		e := newPasteBlockExecutor(t, d, gate)

		res := e.Execute(context.Background(), []Action{{Name: "paste_block", Text: text}})
		const wantErr = "cuse: paste_block: clipboard content changed after write; another program may have taken over the clipboard; no paste keys were sent; retry once"
		if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
			t.Fatalf("paste_block result = %+v, want %q", res, wantErr)
		}
		if d.pasteKeysCalls != 0 || d.typeCalls != 0 {
			t.Fatalf("pasteKeys=%d type=%d", d.pasteKeysCalls, d.typeCalls)
		}
	})
}

func TestPasteBlockConsecutiveInBatchRestoreBetween(t *testing.T) {
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	e := newPasteBlockExecutor(t, d, gate)

	res := e.Execute(context.Background(), []Action{
		{Name: "paste_block", Text: "first"},
		{Name: "paste_block", Text: "second"},
	})
	for i, r := range res {
		if r.Err != nil {
			t.Fatalf("action %d failed: %v", i, r.Err)
		}
	}
	wantWrites := []string{"first", "old", "second", "old"}
	if !reflect.DeepEqual(d.writes, wantWrites) || d.clipboard != "old" || d.pasteKeysCalls != 2 || d.typeCalls != 0 {
		t.Fatalf("writes=%q clipboard=%q pasteKeys=%d type=%d", d.writes, d.clipboard, d.pasteKeysCalls, d.typeCalls)
	}
	wantEvents := []string{
		"read_clipboard", "write_clipboard", "read_clipboard", "paste_keys", "write_clipboard",
		"read_clipboard", "write_clipboard", "read_clipboard", "paste_keys", "write_clipboard",
	}
	if !reflect.DeepEqual(d.events, wantEvents) {
		t.Fatalf("events = %v, want %v", d.events, wantEvents)
	}
}
