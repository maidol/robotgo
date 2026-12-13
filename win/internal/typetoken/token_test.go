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

package typetoken

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/go-vgo/robotgo/pub"
)

func TestWalkTabUsesControlKey(t *testing.T) {
	var events []string
	n := Walk("A1\tB1",
		func(vk uint16) bool {
			events = append(events, fmt.Sprintf("vk:%#02x", vk))
			return true
		},
		func(u uint16) bool {
			events = append(events, fmt.Sprintf("u:%#04x", u))
			return true
		},
		func() { events = append(events, "sleep:key") },
		func() { events = append(events, "sleep:ctrl") },
	)
	if n != 5 {
		t.Fatalf("Walk returned %d, want 5", n)
	}
	want := []string{
		"u:0x0041", "sleep:key",
		"u:0x0031", "sleep:key",
		"vk:0x09", "sleep:ctrl",
		"u:0x0042", "sleep:key",
		"u:0x0031", "sleep:key",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v\nwant     %v", events, want)
	}
}

func TestWalkCRLFFoldsToSingleReturnAndCountsTwoRunes(t *testing.T) {
	var events []string
	n := Walk("A\r\nB\rC\nD",
		func(vk uint16) bool {
			events = append(events, fmt.Sprintf("vk:%#02x", vk))
			return true
		},
		func(u uint16) bool {
			events = append(events, fmt.Sprintf("u:%#04x", u))
			return true
		},
		func() { events = append(events, "sleep:key") },
		func() { events = append(events, "sleep:ctrl") },
	)
	// 8 runes: A, \r, \n, B, \r, C, \n, D.
	if n != 8 {
		t.Fatalf("Walk returned %d, want 8", n)
	}
	want := []string{
		"u:0x0041", "sleep:key",
		"vk:0x0d", "sleep:ctrl",
		"u:0x0042", "sleep:key",
		"vk:0x0d", "sleep:ctrl",
		"u:0x0043", "sleep:key",
		"vk:0x0d", "sleep:ctrl",
		"u:0x0044", "sleep:key",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v\nwant     %v", events, want)
	}
}

func TestWalkCJKAndEmojiSurrogatePairs(t *testing.T) {
	var events []string
	input := "产品\t😀\r\n测试"
	n := Walk(input,
		func(vk uint16) bool {
			events = append(events, fmt.Sprintf("vk:%#02x", vk))
			return true
		},
		func(u uint16) bool {
			events = append(events, fmt.Sprintf("u:%#04x", u))
			return true
		},
		func() { events = append(events, "sleep:key") },
		func() { events = append(events, "sleep:ctrl") },
	)
	// Runes: 产(1), 品(2), \t(3), 😀(4), \r(5), \n(6), 测(7), 试(8).
	if n != 8 {
		t.Fatalf("Walk returned %d, want 8", n)
	}
	// Surrogate halves 0xd83d and 0xde00 must be sent consecutively with no sleep between them.
	want := []string{
		"u:0x4ea7", "sleep:key",
		"u:0x54c1", "sleep:key",
		"vk:0x09", "sleep:ctrl",
		"u:0xd83d", "u:0xde00", "sleep:key",
		"vk:0x0d", "sleep:ctrl",
		"u:0x6d4b", "sleep:key",
		"u:0x8bd5", "sleep:key",
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v\nwant     %v", events, want)
	}
}

func TestWalkStopsOnFailureWithExactRuneCount(t *testing.T) {
	// Failure on control key after 1 rune.
	if n := Walk("a\tb", func(uint16) bool { return false }, func(uint16) bool { return true }, nil, nil); n != 1 {
		t.Fatalf("fail on tab: got %d, want 1", n)
	}
	// Failure on CRLF control key does not advance past either \r or \n.
	if n := Walk("a\r\nb", func(uint16) bool { return false }, func(uint16) bool { return true }, nil, nil); n != 1 {
		t.Fatalf("fail on crlf: got %d, want 1", n)
	}
	// Failure on second half of surrogate pair does not count the emoji.
	units := 0
	n := Walk("😀a", func(uint16) bool { return true }, func(uint16) bool {
		units++
		return units < 2
	}, nil, nil)
	if n != 0 {
		t.Fatalf("fail mid-surrogate: got %d, want 0", n)
	}
}

func TestWalkRuntimeControlKeySleep(t *testing.T) {
	oldControl, oldKey := pub.ControlKeySleep, pub.KeySleep
	t.Cleanup(func() {
		pub.ControlKeySleep, pub.KeySleep = oldControl, oldKey
	})
	pub.KeySleep = 10
	pub.ControlKeySleep = 80

	var ctrlDelays []int
	recordCtrl := func() { ctrlDelays = append(ctrlDelays, pub.ControlKeyDelay()) }

	Walk("a\tb", func(uint16) bool { return true }, func(uint16) bool { return true }, nil, recordCtrl)
	pub.ControlKeySleep = 135
	Walk("a\nb", func(uint16) bool { return true }, func(uint16) bool { return true }, nil, recordCtrl)
	pub.ControlKeySleep = 0
	Walk("a\r\nb", func(uint16) bool { return true }, func(uint16) bool { return true }, nil, recordCtrl)

	want := []int{80, 135, 10}
	if !reflect.DeepEqual(ctrlDelays, want) {
		t.Fatalf("ctrlDelays = %v, want %v", ctrlDelays, want)
	}
}
