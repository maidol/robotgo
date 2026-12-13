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

// Package typetoken splits strings typed on Windows into virtual control keys
// (Tab, Return with CRLF folding) and Unicode runes so all Windows input paths
// share identical control-key handling and rune accounting.
package typetoken

import (
	"unicode/utf16"
	"unicode/utf8"
)

// Kind identifies whether a token is dispatched as a virtual control key or
// as Unicode UTF-16 code units.
type Kind int

const (
	// Unicode represents an ordinary rune dispatched via UTF-16 code units.
	Unicode Kind = iota
	// ControlKey represents a layout-independent Win32 virtual key (VK_TAB or VK_RETURN).
	ControlKey
)

// Layout-independent Win32 virtual-key codes for Tab and Return.
const (
	VKTab    uint16 = 0x09
	VKReturn uint16 = 0x0D
)

// Token describes one step of string tokenization.
type Token struct {
	Kind          Kind
	VK            uint16
	Rune          rune
	ConsumedBytes int
	ConsumedRunes int
}

// Next decodes the next token from the start of non-empty str.
// "\r\n" folds into a single VKReturn token with ConsumedRunes == 2.
func Next(str string) Token {
	if len(str) >= 2 && str[0] == '\r' && str[1] == '\n' {
		return Token{
			Kind:          ControlKey,
			VK:            VKReturn,
			Rune:          '\n',
			ConsumedBytes: 2,
			ConsumedRunes: 2,
		}
	}
	r, size := utf8.DecodeRuneInString(str)
	switch r {
	case '\t':
		return Token{
			Kind:          ControlKey,
			VK:            VKTab,
			Rune:          r,
			ConsumedBytes: size,
			ConsumedRunes: 1,
		}
	case '\r', '\n':
		return Token{
			Kind:          ControlKey,
			VK:            VKReturn,
			Rune:          r,
			ConsumedBytes: size,
			ConsumedRunes: 1,
		}
	default:
		return Token{
			Kind:          Unicode,
			Rune:          r,
			ConsumedBytes: size,
			ConsumedRunes: 1,
		}
	}
}

// Walk traverses str token by token, invoking onControl for Tab/Return and
// onUnit for each UTF-16 code unit of ordinary runes (surrogate halves sent
// back-to-back without sleeping between them). It returns the total number of
// runes fully sent, stopping at the first failed callback.
func Walk(
	str string,
	onControl func(vk uint16) bool,
	onUnit func(u uint16) bool,
	sleepKey func(),
	sleepControl func(),
) int {
	n := 0
	for len(str) > 0 {
		tok := Next(str)
		str = str[tok.ConsumedBytes:]
		if tok.Kind == ControlKey {
			if !onControl(tok.VK) {
				return n
			}
			n += tok.ConsumedRunes
			if sleepControl != nil {
				sleepControl()
			}
			continue
		}
		for _, u := range utf16.Encode([]rune{tok.Rune}) {
			if !onUnit(u) {
				return n
			}
		}
		n += tok.ConsumedRunes
		if sleepKey != nil {
			sleepKey()
		}
	}
	return n
}
