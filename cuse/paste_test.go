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

type memoryClipboardDriver struct {
	*fakeDriver
	clipboard      string
	readErr        error
	readErrFn      func(call int) error
	writeErr       error
	writeErrFn     func(call int, text string) error
	afterWrite     func(call int, text string)
	pasteKeysErr   error
	readCalls      int
	pasteKeysCalls int
	typeCalls      int
	writes         []string
	typed          []string
	events         []string
}

func newMemoryClipboardDriver(initial string) *memoryClipboardDriver {
	return &memoryClipboardDriver{
		fakeDriver: newFakeDriver(),
		clipboard:  initial,
	}
}

func (d *memoryClipboardDriver) ReadClipboard() (string, error) {
	d.readCalls++
	d.events = append(d.events, "read_clipboard")
	if d.readErrFn != nil {
		if err := d.readErrFn(d.readCalls); err != nil {
			return "", err
		}
	}
	if d.readErr != nil {
		return "", d.readErr
	}
	return d.clipboard, nil
}

func (d *memoryClipboardDriver) WriteClipboard(text string) error {
	d.writes = append(d.writes, text)
	d.events = append(d.events, "write_clipboard")
	if d.writeErrFn != nil {
		if err := d.writeErrFn(len(d.writes), text); err != nil {
			return err
		}
	}
	if d.writeErr != nil {
		return d.writeErr
	}
	d.clipboard = text
	if d.afterWrite != nil {
		d.afterWrite(len(d.writes), text)
	}
	return nil
}

func (d *memoryClipboardDriver) PasteKeys() error {
	d.pasteKeysCalls++
	d.events = append(d.events, "paste_keys")
	return d.pasteKeysErr
}

func (d *memoryClipboardDriver) Type(text string) error {
	d.typeCalls++
	d.typed = append(d.typed, text)
	d.events = append(d.events, "type")
	return d.fakeDriver.Type(text)
}

func TestPasteThresholdDeterminesPasteVsType(t *testing.T) {
	// 判据 8: 21个字符的文本：driver 收到 Paste，没收到 Type；20个字符：收到 Type，没收到 Paste。--paste-threshold 0：一律 Type。
	gate := &fakeGate{}

	// Case A: 21 runes with default threshold (20) -> PasteKeys called, Type not called
	d21 := newMemoryClipboardDriver("initial")
	e21, err := NewExecutor(d21, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	text21 := "123456789012345678901" // 21 runes
	res21 := e21.Execute(context.Background(), []Action{{Name: "type", Text: text21}})
	if len(res21) != 1 || res21[0].Err != nil {
		t.Fatalf("expected success, got: %+v", res21)
	}
	if d21.pasteKeysCalls != 1 || d21.typeCalls != 0 {
		t.Fatalf("expected pasteKeys=1, type=0, got pasteKeys=%d, type=%d", d21.pasteKeysCalls, d21.typeCalls)
	}

	// Case B: 20 runes with default threshold (20) -> Type called, PasteKeys not called
	d20 := newMemoryClipboardDriver("initial")
	e20, err := NewExecutor(d20, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	text20 := "12345678901234567890" // 20 runes
	res20 := e20.Execute(context.Background(), []Action{{Name: "type", Text: text20}})
	if len(res20) != 1 || res20[0].Err != nil {
		t.Fatalf("expected success, got: %+v", res20)
	}
	if d20.pasteKeysCalls != 0 || d20.typeCalls != 1 {
		t.Fatalf("expected pasteKeys=0, type=1, got pasteKeys=%d, type=%d", d20.pasteKeysCalls, d20.typeCalls)
	}

	// Case C: threshold = 0 -> always type
	dZero := newMemoryClipboardDriver("initial")
	eZero, err := NewExecutor(dZero, gate, ScaleConfig{}, WithPasteThreshold(0))
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	resZero := eZero.Execute(context.Background(), []Action{{Name: "type", Text: text21}})
	if len(resZero) != 1 || resZero[0].Err != nil {
		t.Fatalf("expected success, got: %+v", resZero)
	}
	if dZero.pasteKeysCalls != 0 || dZero.typeCalls != 1 {
		t.Fatalf("expected pasteKeys=0, type=1, got pasteKeys=%d, type=%d", dZero.pasteKeysCalls, dZero.typeCalls)
	}
}

func TestPasteRestoresOriginalClipboard(t *testing.T) {
	// 判据 9: 剪贴板原有内容是 old：粘贴之后剪贴板又是 old。
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	text := "this is a very long string that definitely exceeds twenty characters"
	res := e.Execute(context.Background(), []Action{{Name: "type", Text: text}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("expected success, got: %+v", res)
	}

	if d.clipboard != "old" {
		t.Fatalf("expected clipboard to be restored to 'old', got %q", d.clipboard)
	}
}

func TestPasteRefusedUnderProtectedWindowDoesNotModifyClipboard(t *testing.T) {
	// 判据 10: 焦点在 VS Code：粘贴被拒绝，剪贴板没有被改写，driver 没收到 Paste。
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("original-clipboard")
	d.foregroundTitle = "main.go - Visual Studio Code"

	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	text := "this is a very long text to trigger paste"
	res := e.Execute(context.Background(), []Action{{Name: "type", Text: text}})
	if len(res) != 1 || res[0].Err == nil {
		t.Fatalf("expected refusal error, got: %+v", res)
	}

	if d.clipboard != "original-clipboard" {
		t.Fatalf("clipboard modified despite protection refusal: %q", d.clipboard)
	}
	if len(d.writes) != 0 {
		t.Fatalf("WriteClipboard called despite protection refusal: %v", d.writes)
	}
	if d.pasteKeysCalls != 0 {
		t.Fatalf("PasteKeys called despite protection refusal: %d", d.pasteKeysCalls)
	}
}

func TestPasteWriteClipboardFailureDoesNotFallbackToType(t *testing.T) {
	// 判据 11: 写剪贴板失败：返回错误，driver 没收到 Type（没有退回逐字输入）。
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.writeErr = errors.New("write failed")

	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	text := "this is a very long text to trigger paste"
	res := e.Execute(context.Background(), []Action{{Name: "type", Text: text}})
	if len(res) != 1 || res[0].Err == nil {
		t.Fatalf("expected error from failed write clipboard, got %+v", res)
	}
	if d.typeCalls != 0 {
		t.Fatalf("fallback to Type detected: typeCalls=%d", d.typeCalls)
	}
}

func TestPasteReadFailureStillPastesAndRecordsAudit(t *testing.T) {
	// 判据 C6 变异 10: 读剪贴板失败时仍粘贴，但不写回，并在审计中记录 clipboard: not restored
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("initial")
	d.readErrFn = func(call int) error {
		if call == 1 {
			return errors.New("read failed")
		}
		return nil
	}

	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	text := "this is a very long text to trigger paste"
	res := e.Execute(context.Background(), []Action{{Name: "type", Text: text}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("expected success despite readErr, got: %+v", res)
	}
	if d.pasteKeysCalls != 1 {
		t.Fatalf("expected pasteKeys=1, got %d", d.pasteKeysCalls)
	}

	// Verify gate recorded clipboard: not restored
	found := false
	for _, f := range gate.fields {
		if f["clipboard"] == "not restored" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected gate audit record with clipboard: not restored, got fields: %+v", gate.fields)
	}
}

func clipboardAuditRecords(g *fakeGate) []map[string]any {
	var out []map[string]any
	recordIdx := 0
	for _, call := range g.calls {
		if !strings.HasPrefix(call, "record:") {
			continue
		}
		if call == "record:clipboard" {
			out = append(out, g.fields[recordIdx])
		}
		recordIdx++
	}
	return out
}

func TestPasteThreeClipboardStatesCallSequence(t *testing.T) {
	const longText = "this text is longer than twenty unicode runes"

	t.Run("non_text", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("untouched")
		d.readErr = fmt.Errorf("win: %w", ErrClipboardNotText)
		e, err := NewExecutor(d, gate, ScaleConfig{})
		if err != nil {
			t.Fatalf("new executor: %v", err)
		}

		res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
		if len(res) != 1 || res[0].Err != nil {
			t.Fatalf("expected success, got: %+v", res)
		}
		wantEvents := []string{"read_clipboard", "type"}
		if !reflect.DeepEqual(d.events, wantEvents) {
			t.Fatalf("driver call sequence = %v, want %v", d.events, wantEvents)
		}
		if len(d.writes) != 0 || d.pasteKeysCalls != 0 || d.typeCalls != 1 {
			t.Fatalf("writes=%v pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
		}
		if len(d.typed) != 1 || d.typed[0] != longText {
			t.Fatalf("typed = %q, want [%q]", d.typed, longText)
		}
		audits := clipboardAuditRecords(gate)
		wantAudit := []map[string]any{{
			"name":      "type",
			"clipboard": "preserved",
			"fallback":  "type",
			"reason":    "non_text",
		}}
		if !reflect.DeepEqual(audits, wantAudit) {
			t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
		}
	})

	t.Run("empty", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("")
		e, err := NewExecutor(d, gate, ScaleConfig{})
		if err != nil {
			t.Fatalf("new executor: %v", err)
		}

		res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
		if len(res) != 1 || res[0].Err != nil {
			t.Fatalf("expected success, got: %+v", res)
		}
		wantEvents := []string{"read_clipboard", "write_clipboard", "read_clipboard", "paste_keys", "write_clipboard"}
		if !reflect.DeepEqual(d.events, wantEvents) {
			t.Fatalf("driver call sequence = %v, want %v", d.events, wantEvents)
		}
		if !reflect.DeepEqual(d.writes, []string{longText, ""}) || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
			t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
		}
		if audits := clipboardAuditRecords(gate); len(audits) != 0 {
			t.Fatalf("unexpected clipboard audits for empty clipboard: %#v", audits)
		}
	})

	t.Run("text", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("old")
		e, err := NewExecutor(d, gate, ScaleConfig{})
		if err != nil {
			t.Fatalf("new executor: %v", err)
		}

		res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
		if len(res) != 1 || res[0].Err != nil {
			t.Fatalf("expected success, got: %+v", res)
		}
		wantEvents := []string{"read_clipboard", "write_clipboard", "read_clipboard", "paste_keys", "write_clipboard"}
		if !reflect.DeepEqual(d.events, wantEvents) {
			t.Fatalf("driver call sequence = %v, want %v", d.events, wantEvents)
		}
		if !reflect.DeepEqual(d.writes, []string{longText, "old"}) || d.clipboard != "old" || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
			t.Fatalf("writes=%q clipboard=%q pasteKeys=%d type=%d", d.writes, d.clipboard, d.pasteKeysCalls, d.typeCalls)
		}
		if audits := clipboardAuditRecords(gate); len(audits) != 0 {
			t.Fatalf("unexpected clipboard audits for text clipboard: %#v", audits)
		}
	})
}

type failOnKindGate struct {
	*fakeGate
	failKind string
	failErr  error
}

func (g *failOnKindGate) Record(kind string, fields map[string]any) error {
	_ = g.fakeGate.Record(kind, fields)
	if kind == g.failKind {
		return g.failErr
	}
	return nil
}

func TestPasteNonTextAuditFailurePreventsTyping(t *testing.T) {
	auditErr := errors.New("disk full")
	gate := &failOnKindGate{fakeGate: &fakeGate{}, failKind: "clipboard", failErr: auditErr}
	d := newMemoryClipboardDriver("untouched")
	d.readErr = ErrClipboardNotText
	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	res := e.Execute(context.Background(), []Action{{Name: "type", Text: "long text exceeding twenty runes"}})
	if len(res) != 1 || !errors.Is(res[0].Err, auditErr) {
		t.Fatalf("expected audit error %v, got %+v", auditErr, res)
	}
	if d.typeCalls != 0 || len(d.writes) != 0 || d.pasteKeysCalls != 0 {
		t.Fatalf("driver invoked despite audit failure: type=%d writes=%v paste=%d", d.typeCalls, d.writes, d.pasteKeysCalls)
	}
}

func TestPasteAuditReasonsForReadAndRestoreFailure(t *testing.T) {
	const longText = "long text exceeding twenty runes"

	t.Run("read_failed", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("old")
		d.readErrFn = func(call int) error {
			if call == 1 {
				return errors.New("open clipboard failed")
			}
			return nil
		}
		e, err := NewExecutor(d, gate, ScaleConfig{})
		if err != nil {
			t.Fatalf("new executor: %v", err)
		}

		res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
		if len(res) != 1 || res[0].Err != nil {
			t.Fatalf("expected success, got %+v", res)
		}
		if !reflect.DeepEqual(d.writes, []string{longText}) || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
			t.Fatalf("writes=%q paste=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
		}
		audits := clipboardAuditRecords(gate)
		wantAudit := []map[string]any{{
			"name":      "type",
			"clipboard": "not restored",
			"reason":    "read_failed",
		}}
		if !reflect.DeepEqual(audits, wantAudit) {
			t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
		}
	})

	t.Run("restore_failed", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("old")
		d.writeErrFn = func(call int, _ string) error {
			if call == 2 {
				return errors.New("restore write failed")
			}
			return nil
		}
		e, err := NewExecutor(d, gate, ScaleConfig{})
		if err != nil {
			t.Fatalf("new executor: %v", err)
		}

		res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
		if len(res) != 1 || res[0].Err != nil {
			t.Fatalf("expected success, got %+v", res)
		}
		if !reflect.DeepEqual(d.writes, []string{longText, "old"}) || d.pasteKeysCalls != 1 || d.typeCalls != 0 {
			t.Fatalf("writes=%q paste=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
		}
		audits := clipboardAuditRecords(gate)
		wantAudit := []map[string]any{{
			"name":      "type",
			"clipboard": "not restored",
			"reason":    "restore_failed",
		}}
		if !reflect.DeepEqual(audits, wantAudit) {
			t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
		}
	})
}

func TestPasteNonTextStillEnforcesProtectedWindowAndTypeSettle(t *testing.T) {
	const longText = "long text exceeding twenty runes"

	t.Run("protected_window", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("untouched")
		d.readErr = ErrClipboardNotText
		d.foregroundTitle = "main.go - Visual Studio Code"
		e, err := NewExecutor(d, gate, ScaleConfig{})
		if err != nil {
			t.Fatalf("new executor: %v", err)
		}

		res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
		if len(res) != 1 || res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "Visual Studio Code") {
			t.Fatalf("expected protected window refusal, got %+v", res)
		}
		if d.readCalls != 0 || len(d.writes) != 0 || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
			t.Fatalf("driver touched clipboard/keyboard on refusal: read=%d writes=%v paste=%d type=%d",
				d.readCalls, d.writes, d.pasteKeysCalls, d.typeCalls)
		}
	})

	t.Run("type_settle", func(t *testing.T) {
		gate := &fakeGate{}
		d := newMemoryClipboardDriver("untouched")
		d.readErr = ErrClipboardNotText
		e, err := NewExecutor(d, gate, ScaleConfig{})
		if err != nil {
			t.Fatalf("new executor: %v", err)
		}
		_, waits := attachFakeClock(e)

		res := e.Execute(context.Background(), []Action{
			{Name: "left_click", Coordinate: point(10, 10)},
			{Name: "type", Text: longText},
		})
		for i, r := range res {
			if r.Err != nil {
				t.Fatalf("action %d failed: %v", i, r.Err)
			}
		}
		if !reflect.DeepEqual(*waits, []time.Duration{DefaultTypeSettle}) {
			t.Fatalf("waits = %v, want [%v]", *waits, DefaultTypeSettle)
		}
		if d.typeCalls != 1 || len(d.writes) != 0 || d.pasteKeysCalls != 0 {
			t.Fatalf("type=%d writes=%v paste=%d", d.typeCalls, d.writes, d.pasteKeysCalls)
		}
	})
}

func TestPasteTextReadbackMismatchDoesNotFallbackToType(t *testing.T) {
	const longText = "long text exceeding twenty runes"
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.afterWrite = func(_ int, _ string) { d.clipboard = "changed" }
	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
	const wantErr = "cuse: paste: clipboard content changed after write; another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("type result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.events, []string{"read_clipboard", "write_clipboard", "read_clipboard"}) {
		t.Fatalf("events = %v", d.events)
	}
	if !reflect.DeepEqual(d.writes, []string{longText}) || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "type",
		"clipboard": "not restored",
		"reason":    "readback_mismatch",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteTextReadbackNonTextDoesNotFallbackToType(t *testing.T) {
	const longText = "long text exceeding twenty runes"
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.readErrFn = func(call int) error {
		if call == 2 {
			return ErrClipboardNotText
		}
		return nil
	}
	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
	const wantErr = "cuse: paste: clipboard holds non-text data after write (for example an image); another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("type result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.events, []string{"read_clipboard", "write_clipboard", "read_clipboard"}) {
		t.Fatalf("events = %v", d.events)
	}
	if !reflect.DeepEqual(d.writes, []string{longText}) || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "type",
		"clipboard": "not restored",
		"reason":    "readback_non_text",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteTextReadbackReadFailureDoesNotFallbackToType(t *testing.T) {
	const longText = "long text exceeding twenty runes"
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.readErrFn = func(call int) error {
		if call == 2 {
			return errors.New("read failed")
		}
		return nil
	}
	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	res := e.Execute(context.Background(), []Action{{Name: "type", Text: longText}})
	const wantErr = "cuse: paste: read clipboard after write: read failed; another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("type result = %+v, want %q", res, wantErr)
	}
	if !reflect.DeepEqual(d.writes, []string{longText}) || d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("writes=%q pasteKeys=%d type=%d", d.writes, d.pasteKeysCalls, d.typeCalls)
	}
	wantAudit := []map[string]any{{
		"name":      "type",
		"clipboard": "not restored",
		"reason":    "readback_failed",
	}}
	if audits := clipboardAuditRecords(gate); !reflect.DeepEqual(audits, wantAudit) {
		t.Fatalf("clipboard audits = %#v, want %#v", audits, wantAudit)
	}
}

func TestPasteTextReadbackNewlineDifferenceIsMismatch(t *testing.T) {
	const text = "first line\nsecond line"
	gate := &fakeGate{}
	d := newMemoryClipboardDriver("old")
	d.afterWrite = func(_ int, _ string) {
		d.clipboard = strings.ReplaceAll(text, "\n", "\r\n")
	}
	e, err := NewExecutor(d, gate, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}

	res := e.Execute(context.Background(), []Action{{Name: "type", Text: text}})
	const wantErr = "cuse: paste: clipboard content changed after write; another program may have taken over the clipboard; no paste keys were sent; retry once"
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
		t.Fatalf("type result = %+v, want %q", res, wantErr)
	}
	if d.pasteKeysCalls != 0 || d.typeCalls != 0 {
		t.Fatalf("pasteKeys=%d type=%d", d.pasteKeysCalls, d.typeCalls)
	}
}
