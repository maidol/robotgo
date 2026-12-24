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
	"strings"
	"sync"
	"testing"
	"time"
)

func attachFakeClock(e *Executor) (*time.Time, *[]time.Duration) {
	now := time.Unix(1_700_000_000, 0)
	var waits []time.Duration
	e.now = func() time.Time { return now }
	e.wait = func(ctx context.Context, d time.Duration) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		waits = append(waits, d)
		now = now.Add(d)
		return nil
	}
	return &now, &waits
}

func TestTypeSettleAfterFocusChangingActions(t *testing.T) {
	cases := []struct {
		name      string
		first     Action
		wantWaits []time.Duration
	}{
		{"left_click", Action{Name: "left_click", Coordinate: point(10, 10)}, []time.Duration{DefaultTypeSettle}},
		{"right_click", Action{Name: "right_click", Coordinate: point(10, 10)}, []time.Duration{DefaultTypeSettle}},
		{"double_click", Action{Name: "double_click", Coordinate: point(10, 10)}, []time.Duration{DefaultTypeSettle}},
		{"left_click_drag", Action{Name: "left_click_drag", Start: point(1, 1), End: point(2, 2)}, []time.Duration{DefaultTypeSettle}},
		{"left_mouse_up", Action{Name: "left_mouse_up"}, []time.Duration{DefaultTypeSettle}},
		{"key", Action{Name: "key", Key: "Return"}, []time.Duration{DefaultTypeSettle}},
		{"hold_key", Action{Name: "hold_key", Key: "alt", Duration: 0}, []time.Duration{DefaultTypeSettle}},
		{"mouse_move", Action{Name: "mouse_move", Coordinate: point(10, 10)}, nil},
		{"screenshot", Action{Name: "screenshot"}, nil},
		{"type", Action{Name: "type", Text: "first"}, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newFakeDriver()
			d.screenW, d.screenH, d.scale = 100, 100, 1
			d.captureImg = ditheredImage(100, 100)
			g := &fakeGate{}
			e := newTestExecutor(t, d, g)
			_, waits := attachFakeClock(e)

			res := e.Execute(context.Background(), []Action{
				tc.first,
				{Name: "type", Text: "hello"},
			})
			for i, r := range res {
				if r.Err != nil {
					t.Fatalf("action %d failed: %v", i, r.Err)
				}
			}
			if len(*waits) != len(tc.wantWaits) {
				t.Fatalf("waits = %v, want %v", *waits, tc.wantWaits)
			}
			for i := range tc.wantWaits {
				if (*waits)[i] != tc.wantWaits[i] {
					t.Fatalf("waits[%d] = %v, want %v", i, (*waits)[i], tc.wantWaits[i])
				}
			}
		})
	}
}

func TestTypeSettleRemainingBudgetOnly(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)
	now, waits := attachFakeClock(e)

	// Click at T=0, then advance 30ms before typing -> only 50ms remaining.
	res := e.Execute(context.Background(), []Action{{Name: "left_click", Coordinate: point(10, 10)}})
	if res[0].Err != nil {
		t.Fatalf("click failed: %v", res[0].Err)
	}
	*now = now.Add(30 * time.Millisecond)
	res = e.Execute(context.Background(), []Action{{Name: "type", Text: "a"}})
	if res[0].Err != nil {
		t.Fatalf("type failed: %v", res[0].Err)
	}
	if len(*waits) != 1 || (*waits)[0] != 50*time.Millisecond {
		t.Fatalf("waits = %v, want [50ms]", *waits)
	}

	// Click again (past the click settle), advance 100ms (> 80ms) -> 0 wait.
	*waits = nil
	*now = now.Add(DefaultClickSettle)
	res = e.Execute(context.Background(), []Action{{Name: "left_click", Coordinate: point(10, 10)}})
	if res[0].Err != nil {
		t.Fatalf("second click failed: %v", res[0].Err)
	}
	*now = now.Add(100 * time.Millisecond)
	res = e.Execute(context.Background(), []Action{{Name: "type", Text: "b"}})
	if res[0].Err != nil {
		t.Fatalf("second type failed: %v", res[0].Err)
	}
	if len(*waits) != 0 {
		t.Fatalf("expected 0 waits after 100ms elapsed, got %v", *waits)
	}
}

func TestTypeSettleContextCancelAndStopGate(t *testing.T) {
	t.Run("context canceled during settle", func(t *testing.T) {
		d := newFakeDriver()
		g := &fakeGate{}
		e := newTestExecutor(t, d, g)
		now := time.Unix(1_700_000_000, 0)
		e.now = func() time.Time { return now }
		ctx, cancel := context.WithCancel(context.Background())
		e.wait = func(ctx context.Context, _ time.Duration) error {
			cancel()
			return ctx.Err()
		}

		res := e.Execute(ctx, []Action{
			{Name: "left_click", Coordinate: point(10, 10)},
			{Name: "type", Text: "never"},
		})
		if res[0].Err != nil {
			t.Fatalf("click failed: %v", res[0].Err)
		}
		if !errors.Is(res[1].Err, context.Canceled) {
			t.Fatalf("type err = %v, want context.Canceled", res[1].Err)
		}
		for _, c := range d.calls {
			if c.name == "type" {
				t.Fatalf("driver.Type called after context cancel: %+v", d.calls)
			}
		}
	})

	t.Run("stop gate triggered during settle", func(t *testing.T) {
		d := newFakeDriver()
		g := &fakeGate{}
		e := newTestExecutor(t, d, g)
		now := time.Unix(1_700_000_000, 0)
		e.now = func() time.Time { return now }
		e.wait = func(_ context.Context, _ time.Duration) error {
			g.stopped = true
			return nil
		}

		res := e.Execute(context.Background(), []Action{
			{Name: "left_click", Coordinate: point(10, 10)},
			{Name: "type", Text: "never"},
		})
		if res[0].Err != nil {
			t.Fatalf("click failed: %v", res[0].Err)
		}
		if res[1].Err == nil || !strings.Contains(res[1].Err.Error(), "stopped by gate") {
			t.Fatalf("type err = %v, want stopped by gate", res[1].Err)
		}
		for _, c := range d.calls {
			if c.name == "type" {
				t.Fatalf("driver.Type called after stop gate triggered: %+v", d.calls)
			}
		}
	})
}

func TestTypeSettleOptionValidation(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{}

	if _, err := NewExecutor(d, g, ScaleConfig{}, WithTypeSettle(-time.Millisecond)); err == nil || err.Error() != "cuse: type settle must not be negative" {
		t.Fatalf("negative WithTypeSettle err = %v, want %q", err, "cuse: type settle must not be negative")
	}

	e, err := NewExecutor(d, g, ScaleConfig{}, WithTypeSettle(0))
	if err != nil {
		t.Fatalf("WithTypeSettle(0) failed: %v", err)
	}
	_, waits := attachFakeClock(e)
	res := e.Execute(context.Background(), []Action{
		{Name: "left_click", Coordinate: point(10, 10)},
		{Name: "type", Text: "fast"},
	})
	for i, r := range res {
		if r.Err != nil {
			t.Fatalf("action %d failed: %v", i, r.Err)
		}
	}
	if len(*waits) != 0 {
		t.Fatalf("WithTypeSettle(0) waited %v, want none", *waits)
	}
}

func TestTypeSettleRunsBeforeProtectedWindowCheck(t *testing.T) {
	d := newFakeDriver()
	d.foregroundTitle = "Untitled - Notepad"
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)
	now := time.Unix(1_700_000_000, 0)
	e.now = func() time.Time { return now }
	e.wait = func(_ context.Context, dur time.Duration) error {
		now = now.Add(dur)
		// Focus switches to a protected terminal window during settle.
		d.foregroundTitle = "WindTerm - production"
		return nil
	}

	res := e.Execute(context.Background(), []Action{
		{Name: "left_click", Coordinate: point(10, 10)},
		{Name: "type", Text: "rm -rf\n"},
	})
	if res[0].Err != nil {
		t.Fatalf("click failed: %v", res[0].Err)
	}
	if res[1].Err == nil || !strings.Contains(res[1].Err.Error(), "WindTerm") {
		t.Fatalf("expected type after settle to be refused on WindTerm, got: %v", res[1].Err)
	}
	for _, c := range d.calls {
		if c.name == "type" || c.name == "key_tap" || c.name == "paste_keys" {
			t.Fatalf("driver received keyboard call %q while protected window focused after settle", c.name)
		}
	}
}

func TestProtectedWindowRefusesTypeWithNewlineAndTab(t *testing.T) {
	for _, text := range []string{
		"x\n",
		"a\tb",
		"line1\r\nline2\tcolumn2\nmore text over paste threshold",
	} {
		t.Run(text, func(t *testing.T) {
			d := newMemoryClipboardDriver("keep")
			d.foregroundTitle = "main.go - Visual Studio Code"
			g := &fakeGate{}
			e, err := NewExecutor(d, g, ScaleConfig{})
			if err != nil {
				t.Fatal(err)
			}
			res := e.Execute(context.Background(), []Action{{Name: "type", Text: text}})
			wantErr := `cuse: keyboard input refused: the focused window is protected (matched "Visual Studio Code"); click the target window first, then retry`
			if len(res) != 1 || res[0].Err == nil || res[0].Err.Error() != wantErr {
				t.Fatalf("expected protected window refusal %q for %q, got %+v", wantErr, text, res)
			}
			if d.typeCalls != 0 || d.pasteKeysCalls != 0 || len(d.writes) != 0 {
				t.Fatalf("driver touched keyboard/clipboard on refused type %q: type=%d paste=%d writes=%v",
					text, d.typeCalls, d.pasteKeysCalls, d.writes)
			}
		})
	}
}

func TestTypeSettleConcurrentExecuteRaceFree(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{}
	e, err := NewExecutor(d, g, ScaleConfig{}, WithTypeSettle(time.Millisecond), WithClickSettle(time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				res := e.Execute(context.Background(), []Action{
					{Name: "left_click", Coordinate: point(10, 10)},
					{Name: "type", Text: "ok"},
				})
				for _, r := range res {
					if r.Err != nil {
						t.Errorf("concurrent execute failed: %v", r.Err)
					}
				}
			}
		}()
	}
	wg.Wait()
}
