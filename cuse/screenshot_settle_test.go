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
	"reflect"
	"strings"
	"testing"
	"time"
)

func newSettleDriver() *fakeDriver {
	d := newFakeDriver()
	d.screenW, d.screenH, d.scale = 100, 100, 1
	d.captureImg = ditheredImage(100, 100)
	return d
}

func captured(d *fakeDriver) bool {
	for _, c := range d.calls {
		if c.name == "capture" {
			return true
		}
	}
	return false
}

func requireOK(t *testing.T, results []Result) {
	t.Helper()
	for i, r := range results {
		if r.Err != nil {
			t.Fatalf("action %d failed: %v", i, r.Err)
		}
	}
}

func TestScreenshotSettleAfterInputActions(t *testing.T) {
	const full = 500 * time.Millisecond
	cases := []struct {
		first Action
		want  []time.Duration
	}{
		{Action{Name: "left_click", Coordinate: point(10, 10)}, []time.Duration{full}},
		{Action{Name: "right_click", Coordinate: point(10, 10)}, []time.Duration{full}},
		{Action{Name: "middle_click", Coordinate: point(10, 10)}, []time.Duration{full}},
		{Action{Name: "double_click", Coordinate: point(10, 10)}, []time.Duration{full}},
		{Action{Name: "triple_click", Coordinate: point(10, 10)}, []time.Duration{full}},
		{Action{Name: "left_click_drag", Start: point(1, 1), End: point(2, 2)}, []time.Duration{full}},
		{Action{Name: "left_mouse_down"}, []time.Duration{full}},
		{Action{Name: "left_mouse_up"}, []time.Duration{full}},
		{Action{Name: "key", Key: "alt+tab"}, []time.Duration{full}},
		{Action{Name: "hold_key", Key: "alt"}, []time.Duration{full}},
		{Action{Name: "type", Text: "hi"}, []time.Duration{full}},
		{Action{Name: "scroll", Direction: "down", Amount: 1}, []time.Duration{full}},
		{Action{Name: "goto_cell", Cell: "A1"}, []time.Duration{gotoCellEscSettle, gotoCellModSettle, gotoCellModSettle, full}},
		{Action{Name: "mouse_move", Coordinate: point(10, 10)}, nil},
		{Action{Name: "cursor_position"}, nil},
		{Action{Name: "wait"}, nil},
		{Action{Name: "screenshot"}, nil},
	}
	for _, tc := range cases {
		for _, shot := range []Action{
			{Name: "screenshot"},
			{Name: "zoom", Region: &Region{0, 0, 50, 50}},
		} {
			t.Run(tc.first.Name+"/"+shot.Name, func(t *testing.T) {
				d := newSettleDriver()
				e := newTestExecutor(t, d, &fakeGate{})
				_, waits := attachFakeClock(e)
				requireOK(t, e.Execute(context.Background(), []Action{tc.first, shot}))
				if len(*waits) != len(tc.want) || len(tc.want) > 0 && !reflect.DeepEqual(*waits, tc.want) {
					t.Fatalf("waits = %v, want %v", *waits, tc.want)
				}
			})
		}
	}
}

func TestScreenshotSettleAfterPasteBlock(t *testing.T) {
	d := newMemoryClipboardDriver("keep")
	d.captureImg = ditheredImage(d.screenW, d.screenH)
	e, err := NewExecutor(d, &fakeGate{}, ScaleConfig{})
	if err != nil {
		t.Fatal(err)
	}
	_, waits := attachFakeClock(e)
	requireOK(t, e.Execute(context.Background(), []Action{{Name: "paste_block", Text: "a\tb"}, {Name: "screenshot"}}))
	if !reflect.DeepEqual(*waits, []time.Duration{DefaultScreenshotSettle}) {
		t.Fatalf("waits = %v, want [%v]", *waits, DefaultScreenshotSettle)
	}
}

func TestScreenshotSettleWaitsOnlyForTheRest(t *testing.T) {
	for _, tc := range []struct {
		elapsed time.Duration
		want    []time.Duration
	}{
		{120 * time.Millisecond, []time.Duration{380 * time.Millisecond}},
		{500 * time.Millisecond, nil},
		{time.Second, nil},
	} {
		t.Run(tc.elapsed.String(), func(t *testing.T) {
			e := newTestExecutor(t, newSettleDriver(), &fakeGate{})
			now, waits := attachFakeClock(e)
			requireOK(t, e.Execute(context.Background(), []Action{{Name: "left_click", Coordinate: point(10, 10)}}))
			*now = now.Add(tc.elapsed)
			requireOK(t, e.Execute(context.Background(), []Action{{Name: "screenshot"}}))
			if !reflect.DeepEqual(*waits, tc.want) {
				t.Fatalf("waits = %v, want %v", *waits, tc.want)
			}
		})
	}
}

// An action that failed may still have sent input, so the next screenshot settles too.
func TestScreenshotSettleAfterFailedInput(t *testing.T) {
	d := newSettleDriver()
	d.errByCall["click"] = errors.New("click failed")
	e := newTestExecutor(t, d, &fakeGate{})
	_, waits := attachFakeClock(e)
	if res := e.Execute(context.Background(), []Action{{Name: "left_click", Coordinate: point(10, 10)}}); res[0].Err == nil {
		t.Fatal("click did not fail")
	}
	requireOK(t, e.Execute(context.Background(), []Action{{Name: "screenshot"}}))
	if !reflect.DeepEqual(*waits, []time.Duration{DefaultScreenshotSettle}) {
		t.Fatalf("waits = %v, want [%v]", *waits, DefaultScreenshotSettle)
	}
}

func TestScreenshotSettleCancelAndStop(t *testing.T) {
	for _, tc := range []struct {
		name string
		wait func(cancel func(), g *fakeGate, ctx context.Context) error
		ok   func(error) bool
	}{
		{"cancel", func(cancel func(), _ *fakeGate, ctx context.Context) error { cancel(); return ctx.Err() },
			func(err error) bool { return errors.Is(err, context.Canceled) }},
		{"stop", func(_ func(), g *fakeGate, _ context.Context) error { g.stopped = true; return nil },
			func(err error) bool { return err != nil && strings.Contains(err.Error(), "stopped by gate") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, g := newSettleDriver(), &fakeGate{}
			e := newTestExecutor(t, d, g)
			now := time.Unix(1_700_000_000, 0)
			e.now = func() time.Time { return now }
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			e.wait = func(ctx context.Context, _ time.Duration) error { return tc.wait(cancel, g, ctx) }
			res := e.Execute(ctx, []Action{{Name: "left_click", Coordinate: point(10, 10)}, {Name: "screenshot"}})
			if res[0].Err != nil || !tc.ok(res[1].Err) {
				t.Fatalf("results = %+v", res)
			}
			if captured(d) {
				t.Fatal("captured the screen after being told to stop")
			}
		})
	}
}

func TestScreenshotSettleOption(t *testing.T) {
	if _, err := NewExecutor(newSettleDriver(), &fakeGate{}, ScaleConfig{}, WithScreenshotSettle(-1)); err == nil || err.Error() != "cuse: screenshot settle must not be negative" {
		t.Fatalf("negative settle err = %v", err)
	}
	for _, tc := range []struct {
		settle time.Duration
		want   []time.Duration
	}{{0, nil}, {70 * time.Millisecond, []time.Duration{70 * time.Millisecond}}} {
		e, err := NewExecutor(newSettleDriver(), &fakeGate{}, ScaleConfig{}, WithScreenshotSettle(tc.settle))
		if err != nil {
			t.Fatal(err)
		}
		_, waits := attachFakeClock(e)
		requireOK(t, e.Execute(context.Background(), []Action{{Name: "left_click", Coordinate: point(10, 10)}, {Name: "screenshot"}}))
		if !reflect.DeepEqual(*waits, tc.want) {
			t.Fatalf("settle %v: waits = %v, want %v", tc.settle, *waits, tc.want)
		}
	}
}
