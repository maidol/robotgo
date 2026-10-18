package cuse

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestProtectedWindowRefusesKeyboardActions(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "main.go - robotgo - Visual Studio Code"
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)

	// 1. key alt+f4
	results := e.Execute(context.Background(), []Action{{Name: "key", Key: "alt+f4"}})
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected key alt+f4 to fail, got: %+v", results)
	}
	if !strings.Contains(results[0].Err.Error(), "Visual Studio Code") || !strings.Contains(results[0].Err.Error(), "click the target window first") {
		t.Fatalf("error text mismatch: %v", results[0].Err)
	}

	// 2. type "x"
	results = e.Execute(context.Background(), []Action{{Name: "type", Text: "x"}})
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected type to fail, got: %+v", results)
	}
	if !strings.Contains(results[0].Err.Error(), "Visual Studio Code") || !strings.Contains(results[0].Err.Error(), "click the target window first") {
		t.Fatalf("error text mismatch: %v", results[0].Err)
	}

	// 3. hold_key shift
	results = e.Execute(context.Background(), []Action{{Name: "hold_key", Key: "shift"}})
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected hold_key to fail, got: %+v", results)
	}
	if !strings.Contains(results[0].Err.Error(), "Visual Studio Code") || !strings.Contains(results[0].Err.Error(), "click the target window first") {
		t.Fatalf("error text mismatch: %v", results[0].Err)
	}

	// Assert driver key methods were never called
	for _, call := range d.calls {
		if call.name == "key_tap" || call.name == "type" || call.name == "key_toggle" {
			t.Fatalf("driver received keyboard call %s while protected window had focus", call.name)
		}
	}

	// 4. Edge allows all three
	d.resetCalls()
	d.foregroundTitle = "YouTube - Microsoft Edge"
	results = e.Execute(context.Background(), []Action{
		{Name: "key", Key: "alt+f4"},
		{Name: "type", Text: "x"},
		{Name: "hold_key", Key: "shift"},
	})
	for i, res := range results {
		if res.Err != nil {
			t.Fatalf("action %d failed on Edge: %v", i, res.Err)
		}
	}
	hasKeyTap, hasType, hasKeyToggle := false, false, false
	for _, call := range d.calls {
		switch call.name {
		case "key_tap":
			hasKeyTap = true
		case "type":
			hasType = true
		case "key_toggle":
			hasKeyToggle = true
		}
	}
	if !hasKeyTap || !hasType || !hasKeyToggle {
		t.Fatalf("expected driver calls on Edge, got: %v", d.calls)
	}
}

func TestProtectedWindowEvaluatesPerActionInBatch(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "main.go - robotgo - Visual Studio Code"
	d.afterCall = func(c driverCall) {
		if c.name == "click" {
			d.foregroundTitle = "YouTube - Microsoft Edge"
		}
	}
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)

	// Case 1: [left_click, type] -> click changes focus to Edge -> type allowed
	results := e.Execute(context.Background(), []Action{
		{Name: "left_click"},
		{Name: "type", Text: "hello"},
	})
	if len(results) != 2 || results[0].Err != nil || results[1].Err != nil {
		t.Fatalf("expected [click, type] to succeed, got: %+v", results)
	}

	// Case 2: [type, left_click] with focus in VS Code -> type refused -> click not executed
	d.resetCalls()
	d.foregroundTitle = "main.go - robotgo - Visual Studio Code"
	results = e.Execute(context.Background(), []Action{
		{Name: "type", Text: "hello"},
		{Name: "left_click"},
	})
	if len(results) != 2 || results[0].Err == nil || results[1].Err == nil {
		t.Fatalf("expected type failure and not executed click, got: %+v", results)
	}
	if !strings.Contains(results[0].Err.Error(), "Visual Studio Code") {
		t.Fatalf("type error = %v", results[0].Err)
	}
	if results[1].Text != notExecutedText {
		t.Fatalf("click result text = %q, want %q", results[1].Text, notExecutedText)
	}
	for _, call := range d.calls {
		if call.name == "type" || call.name == "click" {
			t.Fatalf("unexpected driver call: %+v", call)
		}
	}
}

func TestProtectedWindowCaseInsensitive(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "visual studio code"
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)

	results := e.Execute(context.Background(), []Action{{Name: "type", Text: "abc"}})
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected lowercase title to be refused, got: %+v", results)
	}
	if !strings.Contains(results[0].Err.Error(), "Visual Studio Code") {
		t.Fatalf("error should contain matched item Visual Studio Code: %v", results[0].Err)
	}
}

func TestProtectedWindowEmptyTitleAllowedWithAudit(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = ""
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)

	results := e.Execute(context.Background(), []Action{{Name: "type", Text: "abc"}})
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("expected empty title to be allowed, got: %+v", results)
	}
	if len(g.fields) != 1 || g.fields[0]["focus"] != "unknown" {
		t.Fatalf("audit fields = %#v, want focus=unknown", g.fields)
	}
}

func TestProtectedWindowCustomListAndDisabled(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "Visual Studio Code"
	g := &fakeGate{}

	// Custom list: "Foo"
	e1, err := NewExecutor(d, g, ScaleConfig{}, WithProtectedWindows([]string{"Foo"}))
	if err != nil {
		t.Fatal(err)
	}
	// VS Code allowed because not in custom list
	results := e1.Execute(context.Background(), []Action{{Name: "type", Text: "abc"}})
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("expected VS Code allowed on custom list [Foo]: %v", results[0].Err)
	}

	// Foo Bar rejected
	d.foregroundTitle = "Foo Bar"
	results = e1.Execute(context.Background(), []Action{{Name: "type", Text: "abc"}})
	if len(results) != 1 || results[0].Err == nil || !strings.Contains(results[0].Err.Error(), "Foo") {
		t.Fatalf("expected Foo Bar rejected: %+v", results)
	}

	// Disabled: empty list
	d.foregroundTitle = "Visual Studio Code"
	e2, err := NewExecutor(d, g, ScaleConfig{}, WithProtectedWindows([]string{}))
	if err != nil {
		t.Fatal(err)
	}
	results = e2.Execute(context.Background(), []Action{{Name: "type", Text: "abc"}})
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("expected VS Code allowed when disabled: %v", results[0].Err)
	}
}

func TestProtectedWindowNonKeyboardActionsAllowed(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "main.go - robotgo - Visual Studio Code"
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)

	actions := []Action{
		{Name: "left_click"},
		{Name: "mouse_move", Coordinate: point(10, 10)},
		{Name: "scroll", Amount: 5, Direction: "down"},
	}
	results := e.Execute(context.Background(), actions)
	for i, res := range results {
		if res.Err != nil {
			t.Fatalf("action %d (%s) failed on VS Code: %v", i, actions[i].Name, res.Err)
		}
	}
}

func TestProtectedWindowAuditOmitsFullTitleAndKey(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "secret_project/secret_file.go - Visual Studio Code"
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)

	_ = e.Execute(context.Background(), []Action{{Name: "key", Key: "alt+SECRET"}})

	encoded, err := json.Marshal(g.fields)
	if err != nil {
		t.Fatal(err)
	}
	str := string(encoded)
	if strings.Contains(str, "secret_file") || strings.Contains(str, "secret_project") {
		t.Fatalf("audit leaked full title: %s", str)
	}
	if strings.Contains(str, "SECRET") {
		t.Fatalf("audit leaked key: %s", str)
	}
	if len(g.fields) != 1 || g.fields[0]["refused"] != "protected_window" || g.fields[0]["matched"] != "Visual Studio Code" {
		t.Fatalf("audit fields = %#v", g.fields)
	}
}
