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

// gridDriver is a fakeDriver that tracks a selected spreadsheet cell as
// held Ctrl, home, right and down key input arrives.
type gridDriver struct {
	*fakeDriver
	cell        string
	ctrlDown    bool
	afterKeyTap func(key string, mods []string)
	keyTapErr   func(key string, mods []string) error
}

func (d *gridDriver) KeyToggle(key string, down bool) error {
	if key == "ctrl" {
		d.ctrlDown = down
	}
	return d.fakeDriver.KeyToggle(key, down)
}

func (d *gridDriver) KeyTap(key string, mods ...string) error {
	if d.keyTapErr != nil {
		if err := d.keyTapErr(key, mods); err != nil {
			return err
		}
	}
	if err := d.fakeDriver.KeyTap(key, mods...); err != nil {
		return err
	}
	if d.cell != "" {
		ctrlMod := false
		for _, m := range mods {
			if m == "ctrl" {
				ctrlMod = true
			}
		}
		if key == "home" && (d.ctrlDown || ctrlMod) {
			d.cell = "A1"
		} else if key == "home" && len(mods) == 0 {
			row := 0
			for i := 0; i < len(d.cell); i++ {
				if d.cell[i] >= '0' && d.cell[i] <= '9' {
					row = row*10 + int(d.cell[i]-'0')
				}
			}
			d.cell = fmt.Sprintf("A%d", row)
		} else if key == "right" && len(mods) == 0 {
			d.moveCell(1, 0)
		} else if key == "down" && len(mods) == 0 {
			d.moveCell(0, 1)
		}
	}
	if d.afterKeyTap != nil {
		d.afterKeyTap(key, mods)
	}
	return nil
}

func (d *gridDriver) moveCell(dc, dr int) {
	col := 0
	letters := 0
	for letters < len(d.cell) && d.cell[letters] >= 'A' && d.cell[letters] <= 'Z' {
		col = col*26 + int(d.cell[letters]-'A') + 1
		letters++
	}
	row := 0
	for i := letters; i < len(d.cell); i++ {
		row = row*10 + int(d.cell[i]-'0')
	}
	col += dc
	row += dr
	name := ""
	for c := col; c > 0; c = (c - 1) / 26 {
		name = string(rune('A'+(c-1)%26)) + name
	}
	d.cell = fmt.Sprintf("%s%d", name, row)
}

func newGridDriver(start string) *gridDriver {
	return &gridDriver{fakeDriver: newFakeDriver(), cell: start}
}

func keyTapCalls(d *fakeDriver) []driverCall {
	var out []driverCall
	for _, c := range d.calls {
		if c.name == "key_tap" {
			out = append(out, c)
		}
	}
	return out
}

func inputCalls(d *fakeDriver) []driverCall {
	var out []driverCall
	for _, c := range d.calls {
		if c.name == "key_tap" || c.name == "key_toggle" {
			out = append(out, c)
		}
	}
	return out
}

func newGotoExecutor(t *testing.T, d Driver, g Gate) (*Executor, *[]time.Duration) {
	t.Helper()
	e, err := NewExecutor(d, g, ScaleConfig{})
	if err != nil {
		t.Fatalf("new executor: %v", err)
	}
	_, waits := attachFakeClock(e)
	return e, waits
}

func TestGotoCellEventSequence(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "工作簿1 - WPS 表格"
	g := &fakeGate{}
	e, waits := newGotoExecutor(t, d, g)

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "h2"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("goto_cell failed: %+v", res)
	}
	events := inputCalls(d)
	want := []driverCall{
		{name: "key_tap", key: "esc"},
		{name: "key_toggle", key: "ctrl", down: true},
		{name: "key_tap", key: "home"},
		{name: "key_toggle", key: "ctrl", down: false},
	}
	for range 7 {
		want = append(want, driverCall{name: "key_tap", key: "right"})
	}
	want = append(want, driverCall{name: "key_tap", key: "down"})
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("input events = %+v, want %+v", events, want)
	}
	if !reflect.DeepEqual(*waits, []time.Duration{150 * time.Millisecond, 30 * time.Millisecond, 30 * time.Millisecond}) {
		t.Fatalf("waits = %v, want [150ms 30ms 30ms]", *waits)
	}
	for _, c := range d.calls {
		if c.name == "type" {
			t.Fatalf("goto_cell must not type the address: %+v", d.calls)
		}
	}
	var actionAudit map[string]any
	recordIdx := 0
	for _, call := range g.calls {
		if !strings.HasPrefix(call, "record:") {
			continue
		}
		if call == "record:action" {
			actionAudit = g.fields[recordIdx]
		}
		recordIdx++
	}
	wantAudit := map[string]any{"name": "goto_cell", "cell": "H2"}
	if !reflect.DeepEqual(actionAudit, wantAudit) {
		t.Fatalf("action audit = %#v, want %#v", actionAudit, wantAudit)
	}
}

func TestGotoCellA1OnlyEscAndHome(t *testing.T) {
	d := newFakeDriver()
	e, _ := newGotoExecutor(t, d, &fakeGate{})

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "A1"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("goto_cell A1 failed: %+v", res)
	}
	events := inputCalls(d)
	want := []driverCall{
		{name: "key_tap", key: "esc"},
		{name: "key_toggle", key: "ctrl", down: true},
		{name: "key_tap", key: "home"},
		{name: "key_toggle", key: "ctrl", down: false},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("input events = %+v, want %+v", events, want)
	}
}

func TestGotoCellAZ200KeyCounts(t *testing.T) {
	d := newFakeDriver()
	e, _ := newGotoExecutor(t, d, &fakeGate{})

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "AZ200"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("goto_cell AZ200 failed: %+v", res)
	}
	rights, downs, taps, toggles := 0, 0, 0, 0
	for _, c := range inputCalls(d) {
		switch c.name {
		case "key_tap":
			taps++
			switch c.key {
			case "right":
				rights++
			case "down":
				downs++
			}
		case "key_toggle":
			toggles++
		}
	}
	if rights != 51 || downs != 199 || taps != 252 || toggles != 2 {
		t.Fatalf("AZ200: right=%d down=%d key_tap=%d key_toggle=%d, want 51, 199, 252, 2", rights, downs, taps, toggles)
	}
	for _, c := range d.calls {
		if c.name == "type" {
			t.Fatalf("unexpected driver call for goto_cell: %+v", c)
		}
	}
}

func TestGotoCellRejectsOutOfRangeAddressesWithoutKeys(t *testing.T) {
	for _, in := range []string{"", "0A", "A0", "A01", "AAA1", "BA1", "A201", " H2", "Sheet1!H2"} {
		t.Run(fmt.Sprintf("%q", in), func(t *testing.T) {
			d := newFakeDriver()
			e, _ := newGotoExecutor(t, d, &fakeGate{})
			res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: in}})
			want := fmt.Sprintf("cuse: invalid cell address %q: want A1 form like H2 (columns A-AZ, rows 1-200)", in)
			if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != want {
				t.Fatalf("goto_cell %q result = %+v, want %q", in, res, want)
			}
			if len(d.calls) != 0 {
				for _, c := range d.calls {
					if c.name == "key_tap" || c.name == "type" || c.name == "key_toggle" {
						t.Fatalf("driver input called for invalid address %q: %+v", in, d.calls)
					}
				}
			}
		})
	}
}

func TestGotoCellFromD5ToH2(t *testing.T) {
	d := newGridDriver("D5")
	e, _ := newGotoExecutor(t, d, &fakeGate{})

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "H2"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("goto_cell failed: %+v", res)
	}
	if d.cell != "H2" {
		t.Fatalf("selected cell = %q, want H2", d.cell)
	}
}

func TestGotoCellStartsWithEsc(t *testing.T) {
	d := newFakeDriver()
	e, _ := newGotoExecutor(t, d, &fakeGate{})

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "H2"}})
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("goto_cell failed: %+v", res)
	}
	taps := keyTapCalls(d)
	if len(taps) == 0 || taps[0].key != "esc" || len(taps[0].mods) != 0 {
		t.Fatalf("first key tap = %+v, want esc", taps)
	}
}

func TestGotoCellRefusedUnderProtectedWindow(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "main.go - Visual Studio Code"
	e, _ := newGotoExecutor(t, d, &fakeGate{})

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "H2"}})
	want := `cuse: keyboard input refused: the focused window is protected (matched "Visual Studio Code"); click the target window first, then retry`
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != want {
		t.Fatalf("goto_cell result = %+v, want %q", res, want)
	}
	for _, c := range d.calls {
		if c.name == "key_tap" || c.name == "type" || c.name == "key_toggle" {
			t.Fatalf("keyboard call on protected window: %+v", c)
		}
	}
}

func TestTypeAfterGotoCellWaitsTypeSettle(t *testing.T) {
	d := newFakeDriver()
	e, waits := newGotoExecutor(t, d, &fakeGate{})

	res := e.Execute(context.Background(), []Action{
		{Name: "goto_cell", Cell: "H2"},
		{Name: "type", Text: "x"},
	})
	for i, r := range res {
		if r.Err != nil {
			t.Fatalf("action %d failed: %v", i, r.Err)
		}
	}
	want := []time.Duration{150 * time.Millisecond, 30 * time.Millisecond, 30 * time.Millisecond, DefaultTypeSettle}
	if !reflect.DeepEqual(*waits, want) {
		t.Fatalf("waits = %v, want %v", *waits, want)
	}
}

func TestGotoCellStepErrorWraps(t *testing.T) {
	t.Run("esc", func(t *testing.T) {
		sentinel := errors.New("key failed")
		d := newFakeDriver()
		d.errByCall["key_tap"] = sentinel
		e, _ := newGotoExecutor(t, d, &fakeGate{})

		res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "H2"}})
		if len(res) != 1 || res[0].Err == nil || !errors.Is(res[0].Err, sentinel) || !strings.HasPrefix(res[0].Err.Error(), "cuse: goto_cell: press esc:") {
			t.Fatalf("goto_cell esc error = %+v", res)
		}
		if len(keyTapCalls(d)) != 1 {
			t.Fatalf("expected only the failed esc tap, got %+v", d.calls)
		}
	})

	t.Run("home+ctrl", func(t *testing.T) {
		sentinel := errors.New("home failed")
		d := &gridDriver{fakeDriver: newFakeDriver(), keyTapErr: func(key string, mods []string) error {
			if key == "home" {
				return sentinel
			}
			return nil
		}}
		e, _ := newGotoExecutor(t, d, &fakeGate{})

		res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "H2"}})
		if len(res) != 1 || res[0].Err == nil || !errors.Is(res[0].Err, sentinel) || !strings.HasPrefix(res[0].Err.Error(), "cuse: goto_cell: press home+ctrl:") {
			t.Fatalf("goto_cell home+ctrl error = %+v", res)
		}
		taps := keyTapCalls(d.fakeDriver)
		if len(taps) != 1 || taps[0].key != "esc" {
			t.Fatalf("expected only esc before failed home+ctrl, got %+v", taps)
		}
		events := inputCalls(d.fakeDriver)
		if len(events) == 0 {
			t.Fatalf("expected input events, got none")
		}
		last := events[len(events)-1]
		if last.name != "key_toggle" || last.key != "ctrl" || last.down {
			t.Fatalf("last input event = %+v, want key_toggle ctrl up", last)
		}
	})
}

func TestGotoCellReleasesCtrlWhenHoldFails(t *testing.T) {
	sentinel := errors.New("ctrl hold failed")
	d := newFakeDriver()
	d.errByCall["key_toggle"] = sentinel
	e, _ := newGotoExecutor(t, d, &fakeGate{})

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "H2"}})
	if len(res) != 1 || res[0].Err == nil || !errors.Is(res[0].Err, sentinel) || !strings.HasPrefix(res[0].Err.Error(), "cuse: goto_cell: hold ctrl:") {
		t.Fatalf("goto_cell hold ctrl error = %+v", res)
	}
	for _, c := range inputCalls(d) {
		if c.name == "key_tap" && (c.key == "home" || c.key == "right" || c.key == "down") {
			t.Fatalf("key %q sent after ctrl hold failed: %+v", c.key, d.calls)
		}
	}
}

func TestGotoCellStopsWhenGateStopsDuringMoves(t *testing.T) {
	g := &fakeGate{}
	d := newGridDriver("D5")
	d.afterKeyTap = func(key string, mods []string) {
		if key == "right" {
			g.stopped = true
		}
	}
	e, _ := newGotoExecutor(t, d, g)

	res := e.Execute(context.Background(), []Action{{Name: "goto_cell", Cell: "H2"}})
	if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != "cuse: execution stopped by gate" {
		t.Fatalf("goto_cell result = %+v, want gate stop", res)
	}
	rights := 0
	for _, c := range keyTapCalls(d.fakeDriver) {
		if c.key == "right" {
			rights++
		}
		if c.key == "down" {
			t.Fatalf("down sent after gate stopped: %+v", d.fakeDriver.calls)
		}
	}
	if rights != 1 {
		t.Fatalf("right taps = %d, want 1", rights)
	}
}
