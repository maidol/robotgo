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

package mcpserver

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse"
)

func TestTranslateDurationSeconds(t *testing.T) {
	for _, tc := range []struct {
		name string
		json string
		want time.Duration
	}{
		{name: "one second", json: `{"duration":1}`, want: time.Second},
		{name: "fractional seconds", json: `{"duration":2.5}`, want: 2500 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			action, err := translateAction("wait", json.RawMessage(tc.json))
			if err != nil {
				t.Fatalf("M3-T5-UNIT: translation failed: %v", err)
			}
			if action.Duration != tc.want {
				t.Fatalf("M3-T5-UNIT: duration=%s, want %s", action.Duration, tc.want)
			}
		})
	}
}

func TestTranslateModifierText(t *testing.T) {
	action, err := translateAction("left_click", json.RawMessage(`{"text":"ctrl+shift"}`))
	if err != nil {
		t.Fatalf("M3-T5-MODS: translation failed: %v", err)
	}
	if len(action.Modifiers) != 2 || action.Modifiers[0] != "ctrl" || action.Modifiers[1] != "shift" {
		t.Fatalf("M3-T5-MODS: modifiers=%#v, want [ctrl shift]", action.Modifiers)
	}
}

func TestTranslateActionFields(t *testing.T) {
	tests := []struct {
		name  string
		input string
		check func(*testing.T, cuse.Action)
	}{
		{name: "region", input: `{"region":[1,2,30,40]}`, check: func(t *testing.T, action cuse.Action) {
			if action.Region == nil || action.Region.X0 != 1 || action.Region.Y0 != 2 || action.Region.X1 != 30 || action.Region.Y1 != 40 {
				t.Fatalf("M3-TRANSLATE: region=%+v", action.Region)
			}
		}},
		{name: "drag points", input: `{"start_coordinate":[1,2],"coordinate":[3,4]}`, check: func(t *testing.T, action cuse.Action) {
			if action.Start == nil || action.Start.X != 1 || action.Start.Y != 2 || action.End == nil || action.End.X != 3 || action.End.Y != 4 {
				t.Fatalf("M3-TRANSLATE: start=%+v end=%+v", action.Start, action.End)
			}
		}},
		{name: "scroll", input: `{"scroll_direction":"left","scroll_amount":7}`, check: func(t *testing.T, action cuse.Action) {
			if action.Direction != "left" || action.Amount != 7 {
				t.Fatalf("M3-TRANSLATE: direction=%q amount=%d", action.Direction, action.Amount)
			}
		}},
		{name: "optional repeat default", input: `{"text":"a"}`, check: func(t *testing.T, action cuse.Action) {
			if action.Repeat != 1 {
				t.Fatalf("M3-TRANSLATE: repeat=%d, want default 1", action.Repeat)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			action, err := translateAction(map[string]string{"region": "zoom", "drag points": "left_click_drag", "scroll": "scroll", "optional repeat default": "key"}[tc.name], json.RawMessage(tc.input))
			if err != nil {
				t.Fatalf("M3-TRANSLATE: translation failed: %v", err)
			}
			tc.check(t, action)
		})
	}
}

func TestTranslateRejectsInvalidDuration(t *testing.T) {
	for _, value := range []string{`-1`, `1e20`, `9.223372036854776e9`} {
		t.Run(value, func(t *testing.T) {
			if _, err := translateAction("wait", json.RawMessage(`{"duration":`+value+`}`)); err == nil {
				t.Fatalf("M3-T5-UNIT: accepted invalid duration %s", value)
			}
		})
	}
}
