package cuse

import (
	"strings"
	"testing"
)

func TestMapKeyAcceptsLowerCaseNamedKeys(t *testing.T) {
	cases := map[string]string{
		"f1": "f1", "f4": "f4", "f12": "f12", "f24": "f24",
		"up": "up", "down": "down", "left": "left", "right": "right",
		"home": "home", "end": "end", "page_up": "pageup", "page_down": "pagedown",
		"return": "enter", "escape": "esc", "caps_lock": "capslock",
		"kp_enter": "num_enter", "HOME": "home", "F4": "f4",
	}
	for in, want := range cases {
		got, err := MapKey(in)
		if err != nil || got != want {
			t.Errorf("MapKey(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestMapKeyLowerCaseMatchesEveryKnownName(t *testing.T) {
	for in, want := range keyNames {
		got, err := MapKey(strings.ToLower(in))
		if err != nil || got != want {
			t.Errorf("MapKey(%q) = %q, %v; want %q (from %q)", strings.ToLower(in), got, err, want, in)
		}
	}
}

func TestMapKeyLowerCaseStillRejectsUnknown(t *testing.T) {
	for _, name := range []string{"f25", "f0", "notakey"} {
		if _, err := MapKey(name); err == nil {
			t.Errorf("MapKey(%q) was accepted", name)
		}
	}
}

func TestParseChordAcceptsAltF4(t *testing.T) {
	key, mods, err := ParseChord("alt+f4")
	if err != nil {
		t.Fatal(err)
	}
	if key != "f4" || len(mods) != 1 || mods[0] != "alt" {
		t.Fatalf("ParseChord(%q) = %q %v", "alt+f4", key, mods)
	}
}
