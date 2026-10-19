package cuse

import (
	"context"
	"errors"
	"testing"
)

type memoryClipboardDriver struct {
	*fakeDriver
	clipboard      string
	readErr        error
	writeErr       error
	pasteKeysErr   error
	pasteKeysCalls int
	typeCalls      int
	writes         []string
}

func newMemoryClipboardDriver(initial string) *memoryClipboardDriver {
	return &memoryClipboardDriver{
		fakeDriver: newFakeDriver(),
		clipboard:  initial,
	}
}

func (d *memoryClipboardDriver) ReadClipboard() (string, error) {
	if d.readErr != nil {
		return "", d.readErr
	}
	return d.clipboard, nil
}

func (d *memoryClipboardDriver) WriteClipboard(text string) error {
	d.writes = append(d.writes, text)
	if d.writeErr != nil {
		return d.writeErr
	}
	d.clipboard = text
	return nil
}

func (d *memoryClipboardDriver) PasteKeys() error {
	d.pasteKeysCalls++
	return d.pasteKeysErr
}

func (d *memoryClipboardDriver) Type(text string) error {
	d.typeCalls++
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
	d.readErr = errors.New("read failed")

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
