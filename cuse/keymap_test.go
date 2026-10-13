package cuse

import (
	"strconv"
	"strings"
	"testing"
)

func TestMapKeyExplicitAliases(t *testing.T) {
	cases := map[string]string{
		"Return": "enter", "Enter": "enter", "Escape": "esc", "Esc": "esc",
		"BackSpace": "backspace", "Delete": "delete", "Page_Up": "pageup",
		"Prior": "pageup", "Page_Down": "pagedown", "Next": "pagedown",
		"Up": "up", "Down": "down", "Left": "left", "Right": "right",
		"Home": "home", "End": "end", "Tab": "tab", "space": "space",
		"super": "cmd", "meta": "cmd", "cmd": "cmd", "Control": "ctrl",
		"Caps_Lock": "capslock", "Num_Lock": "num_lock", "Pause": "pause_break",
	}
	for in, want := range cases {
		got, err := MapKey(in)
		if err != nil || got != want {
			t.Errorf("MapKey(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestMapKeyLettersDigitsAndFunctionKeys(t *testing.T) {
	for key := 'a'; key <= 'z'; key++ {
		if got, err := MapKey(string(key)); err != nil || got != string(key) {
			t.Errorf("MapKey(%q) = %q, %v", key, got, err)
		}
	}
	for key := '0'; key <= '9'; key++ {
		if got, err := MapKey(string(key)); err != nil || got != string(key) {
			t.Errorf("MapKey(%q) = %q, %v", key, got, err)
		}
	}
	for key := 1; key <= 24; key++ {
		name := "F" + strconv.Itoa(key)
		if got, err := MapKey(name); err != nil || got != strings.ToLower(name) {
			t.Errorf("MapKey(%q) = %q, %v", name, got, err)
		}
	}
}

func TestMapKeyUnknownIsRejected(t *testing.T) {
	if _, err := MapKey("DefinitelyNotAKey"); err == nil {
		t.Fatal("unknown key was guessed instead of rejected")
	}
}

func TestParseChordAndModifierAliases(t *testing.T) {
	key, mods, err := ParseChord("ctrl+shift+s")
	if err != nil {
		t.Fatal(err)
	}
	if key != "s" || len(mods) != 2 || mods[0] != "ctrl" || mods[1] != "shift" {
		t.Fatalf("ParseChord result = %q %v", key, mods)
	}
	for _, chord := range []string{"super+a", "meta+a", "cmd+a"} {
		_, mods, err := ParseChord(chord)
		if err != nil || len(mods) != 1 || mods[0] != "cmd" {
			t.Errorf("ParseChord(%q) modifiers = %v, %v", chord, mods, err)
		}
	}
}

func TestParseChordRejectsUnknownModifier(t *testing.T) {
	if _, _, err := ParseChord("mystery+s"); err == nil {
		t.Fatal("unknown modifier was accepted")
	}
}

func TestParseChordRejectsMalformedInput(t *testing.T) {
	for _, chord := range []string{"", "+s", "ctrl+", "ctrl++s", "ctrl+s+alt"} {
		if _, _, err := ParseChord(chord); err == nil {
			t.Errorf("ParseChord(%q) accepted malformed input", chord)
		}
	}
}
