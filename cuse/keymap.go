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
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	errUnknownKey     = errors.New("cuse: unknown key")
	errMalformedChord = errors.New("cuse: malformed key chord")
)

var keyNames = buildKeyNames()

// lowerKeyNames lets MapKey accept any letter case, such as "f4" or "home",
// which models send more often than the xdotool spelling.
var lowerKeyNames = buildLowerKeyNames(keyNames)

// modifierNames is keyed by lowercase name; lookupModifier accepts any letter
// case, so "CTRL", "Ctrl" and "ctrl" all work. "win" and "windows" name the
// Windows key, which the backend calls "cmd", the same as "super".
var modifierNames = map[string]string{
	"ctrl": "ctrl", "control": "ctrl",
	"shift": "shift",
	"alt":   "alt",
	"super": "cmd", "meta": "cmd", "cmd": "cmd", "win": "cmd", "windows": "cmd",
}

func lookupModifier(name string) (string, bool) {
	mapped, ok := modifierNames[strings.ToLower(name)]
	return mapped, ok
}

func buildKeyNames() map[string]string {
	keys := make(map[string]string, 120)
	for key := 'a'; key <= 'z'; key++ {
		lower := string(key)
		keys[lower] = lower
		keys[strings.ToUpper(lower)] = lower
	}
	for key := '0'; key <= '9'; key++ {
		name := string(key)
		keys[name] = name
	}
	for n := 1; n <= 24; n++ {
		name := "F" + strconv.Itoa(n)
		keys[name] = strings.ToLower(name)
	}
	for input, output := range map[string]string{
		"Return": "enter", "Enter": "enter", "enter": "enter",
		"Escape": "esc", "Esc": "esc", "esc": "esc",
		"BackSpace": "backspace", "Backspace": "backspace", "backspace": "backspace",
		"Delete": "delete", "delete": "delete", "Insert": "insert", "insert": "insert",
		"Tab": "tab", "tab": "tab", "space": "space", "Space": "space",
		"Page_Up": "pageup", "PageUp": "pageup", "Prior": "pageup", "pageup": "pageup",
		"Page_Down": "pagedown", "PageDown": "pagedown", "Next": "pagedown", "pagedown": "pagedown",
		"Up": "up", "Down": "down", "Left": "left", "Right": "right",
		"Home": "home", "End": "end", "Print": "print", "PrintScreen": "printscreen",
		"Menu": "menu", "Caps_Lock": "capslock", "CapsLock": "capslock",
		"Num_Lock": "num_lock", "NumLock": "num_lock", "Pause": "pause_break", "Break": "pause_break",
		"grave": "`", "asciitilde": "`", "quotedbl": `"`, "apostrophe": "'",
		"minus": "-", "equal": "=", "bracketleft": "[", "bracketright": "]",
		"backslash": "\\", "semicolon": ";", "comma": ",", "period": ".", "slash": "/",
		"KP_0": "num0", "KP_1": "num1", "KP_2": "num2", "KP_3": "num3", "KP_4": "num4",
		"KP_5": "num5", "KP_6": "num6", "KP_7": "num7", "KP_8": "num8", "KP_9": "num9",
		"KP_Decimal": "num.", "KP_Add": "num+", "KP_Subtract": "num-", "KP_Multiply": "num*",
		"KP_Divide": "num/", "KP_Enter": "num_enter", "KP_Equal": "num_equal",
	} {
		keys[input] = output
	}
	for input, output := range modifierNames {
		keys[input] = output
	}
	return keys
}

func buildLowerKeyNames(keys map[string]string) map[string]string {
	lower := make(map[string]string, len(keys))
	for input, output := range keys {
		lower[strings.ToLower(input)] = output
	}
	return lower
}

// MapKey maps an xdotool-style key name, in any letter case, to the backend
// key name.
func MapKey(name string) (string, error) {
	if key, ok := keyNames[name]; ok {
		return key, nil
	}
	if key, ok := lowerKeyNames[strings.ToLower(name)]; ok {
		return key, nil
	}
	return "", fmt.Errorf("%w: %q", errUnknownKey, name)
}

// ParseChord maps a key chord into a key and its modifiers.
func ParseChord(chord string) (key string, modifiers []string, err error) {
	if chord == "" || strings.TrimSpace(chord) != chord {
		return "", nil, fmt.Errorf("%w: %q", errMalformedChord, chord)
	}
	parts := strings.Split(chord, "+")
	if len(parts) == 0 {
		return "", nil, fmt.Errorf("%w: %q", errMalformedChord, chord)
	}
	for _, part := range parts {
		if part == "" || strings.TrimSpace(part) != part {
			return "", nil, fmt.Errorf("%w: %q", errMalformedChord, chord)
		}
	}
	for _, part := range parts[:len(parts)-1] {
		modifier, ok := lookupModifier(part)
		if !ok {
			return "", nil, fmt.Errorf("cuse: unknown modifier %q", part)
		}
		modifiers = append(modifiers, modifier)
	}
	key, err = MapKey(parts[len(parts)-1])
	if err != nil {
		return "", nil, err
	}
	return key, modifiers, nil
}
