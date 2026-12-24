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

func click(name string) Action { return Action{Name: name, Coordinate: point(10, 10)} }

func drag() Action {
	return Action{Name: "left_click_drag", Start: point(1, 1), End: point(2, 2)}
}

func TestClickSettleBetweenActions(t *testing.T) {
	full := []time.Duration{300 * time.Millisecond}
	cases := []struct {
		first, second Action
		want          []time.Duration
	}{
		{click("left_click"), click("left_click"), full},
		{click("right_click"), click("left_click"), full},
		{click("middle_click"), click("left_click"), full},
		{click("double_click"), click("left_click"), full},
		{click("triple_click"), click("left_click"), full},
		{click("left_click"), click("right_click"), full},
		{click("left_click"), click("middle_click"), full},
		{click("left_click"), click("double_click"), full},
		{click("left_click"), click("triple_click"), full},
		{click("left_click"), drag(), full},
		{drag(), click("left_click"), nil},
		{click("left_click"), Action{Name: "mouse_move", Coordinate: point(5, 5)}, nil},
		{click("left_click"), Action{Name: "scroll", Direction: "down", Amount: 1}, nil},
		{click("left_click"), Action{Name: "key", Key: "Return"}, nil},
		{Action{Name: "key", Key: "Return"}, click("left_click"), nil},
		{Action{Name: "type", Text: "a"}, click("left_click"), nil},
		{Action{Name: "mouse_move", Coordinate: point(5, 5)}, click("left_click"), nil},
	}
	for _, tc := range cases {
		t.Run(tc.first.Name+"/"+tc.second.Name, func(t *testing.T) {
			e := newTestExecutor(t, newSettleDriver(), &fakeGate{})
			_, waits := attachFakeClock(e)
			requireOK(t, e.Execute(context.Background(), []Action{tc.first, tc.second}))
			if !reflect.DeepEqual(*waits, tc.want) {
				t.Fatalf("waits = %v, want %v", *waits, tc.want)
			}
		})
	}
}

func TestClickSettleWaitsOnlyForTheRest(t *testing.T) {
	for _, tc := range []struct {
		elapsed time.Duration
		want    []time.Duration
	}{
		{120 * time.Millisecond, []time.Duration{180 * time.Millisecond}},
		{300 * time.Millisecond, nil},
		{time.Second, nil},
	} {
		t.Run(tc.elapsed.String(), func(t *testing.T) {
			e := newTestExecutor(t, newSettleDriver(), &fakeGate{})
			now, waits := attachFakeClock(e)
			requireOK(t, e.Execute(context.Background(), []Action{click("left_click")}))
			*now = now.Add(tc.elapsed)
			requireOK(t, e.Execute(context.Background(), []Action{click("left_click")}))
			if !reflect.DeepEqual(*waits, tc.want) {
				t.Fatalf("waits = %v, want %v", *waits, tc.want)
			}
		})
	}
}

// A click that failed may still have been sent, so the next click settles too.
func TestClickSettleAfterFailedClick(t *testing.T) {
	d := newSettleDriver()
	d.errByCall["click"] = errors.New("click failed")
	e := newTestExecutor(t, d, &fakeGate{})
	_, waits := attachFakeClock(e)
	if res := e.Execute(context.Background(), []Action{click("left_click")}); res[0].Err == nil {
		t.Fatal("click did not fail")
	}
	delete(d.errByCall, "click")
	requireOK(t, e.Execute(context.Background(), []Action{click("left_click")}))
	if !reflect.DeepEqual(*waits, []time.Duration{DefaultClickSettle}) {
		t.Fatalf("waits = %v, want [%v]", *waits, DefaultClickSettle)
	}
}

func TestClickSettleCancelAndStop(t *testing.T) {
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
			res := e.Execute(ctx, []Action{click("left_click"), click("left_click")})
			if res[0].Err != nil || !tc.ok(res[1].Err) {
				t.Fatalf("results = %+v", res)
			}
			clicks := 0
			for _, c := range d.calls {
				if c.name == "click" {
					clicks++
				}
			}
			if clicks != 1 {
				t.Fatalf("driver clicks = %d, want only the first", clicks)
			}
		})
	}
}

func TestClickSettleOption(t *testing.T) {
	if _, err := NewExecutor(newSettleDriver(), &fakeGate{}, ScaleConfig{}, WithClickSettle(-1)); err == nil || err.Error() != "cuse: click settle must not be negative" {
		t.Fatalf("negative settle err = %v", err)
	}
	for _, tc := range []struct {
		settle time.Duration
		want   []time.Duration
	}{{0, nil}, {70 * time.Millisecond, []time.Duration{70 * time.Millisecond}}} {
		e, err := NewExecutor(newSettleDriver(), &fakeGate{}, ScaleConfig{}, WithClickSettle(tc.settle))
		if err != nil {
			t.Fatal(err)
		}
		_, waits := attachFakeClock(e)
		requireOK(t, e.Execute(context.Background(), []Action{click("left_click"), click("left_click")}))
		if !reflect.DeepEqual(*waits, tc.want) {
			t.Fatalf("settle %v: waits = %v, want %v", tc.settle, *waits, tc.want)
		}
	}
}
