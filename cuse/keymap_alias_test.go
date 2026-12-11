package cuse

import (
	"context"
	"strings"
	"testing"
)

func TestParseChordModifierAnyCaseAndWinAlias(t *testing.T) {
	cases := []struct {
		chord string
		key   string
		mods  []string
	}{
		{"CTRL+L", "l", []string{"ctrl"}},
		{"CTRL+SHIFT+S", "s", []string{"ctrl", "shift"}},
		{"Ctrl+Shift+S", "s", []string{"ctrl", "shift"}},
		{"ALT+F4", "f4", []string{"alt"}},
		{"SUPER+r", "r", []string{"cmd"}},
		{"win+r", "r", []string{"cmd"}},
		{"Win+R", "r", []string{"cmd"}},
		{"WIN+e", "e", []string{"cmd"}},
		{"windows+d", "d", []string{"cmd"}},
	}
	for _, c := range cases {
		key, mods, err := ParseChord(c.chord)
		if err != nil {
			t.Errorf("ParseChord(%q) error: %v", c.chord, err)
			continue
		}
		if key != c.key || strings.Join(mods, ",") != strings.Join(c.mods, ",") {
			t.Errorf("ParseChord(%q) = %q %v; want %q %v", c.chord, key, mods, c.key, c.mods)
		}
	}
}

func TestMapModifierAnyCaseAndWinAlias(t *testing.T) {
	cases := map[string]string{"CTRL": "ctrl", "SHIFT": "shift", "ALT": "alt", "win": "cmd", "WIN": "cmd", "Windows": "cmd"}
	for in, want := range cases {
		got, err := mapModifier(in)
		if err != nil || got != want {
			t.Errorf("mapModifier(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := mapModifier("mystery"); err == nil {
		t.Error("mapModifier accepted an unknown modifier")
	}
}

func TestExecuteKeyUppercaseChordTaps(t *testing.T) {
	d := newFakeDriver()
	e := newTestExecutor(t, d, nil)
	results := e.Execute(context.Background(), []Action{{Name: "key", Key: "CTRL+L"}})
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("key CTRL+L failed: %+v", results)
	}
	found := false
	for _, call := range d.calls {
		if call.name == "key_tap" && call.key == "l" && strings.Join(call.mods, ",") == "ctrl" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no key_tap l with ctrl; calls = %+v", d.calls)
	}
}

func TestDefaultProtectedWindowsIncludesWindTerm(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "0-local-dev-p - WindTerm"
	e := newTestExecutor(t, d, nil)
	results := e.Execute(context.Background(), []Action{{Name: "type", Text: "explorer"}})
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("expected typing into WindTerm to be refused, got: %+v", results)
	}
	if !strings.Contains(results[0].Err.Error(), `matched "WindTerm"`) {
		t.Fatalf("error should name WindTerm: %v", results[0].Err)
	}
	for _, call := range d.calls {
		if call.name == "type" || call.name == "key_tap" {
			t.Fatalf("driver received %s while WindTerm had focus", call.name)
		}
	}
}
