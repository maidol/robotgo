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

package rgdriver

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetCursorPos = windows.NewLazySystemDLL("user32.dll").NewProc("GetCursorPos")

// cursorReadable reports why Windows cannot read the pointer position, for
// example on the lock screen or a permission prompt. robotgo.Location returns
// (0, 0) for that, the same as a pointer in the top-left corner.
func cursorReadable() error {
	var p struct{ x, y int32 }
	if ok, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
		return fmt.Errorf("GetCursorPos: %w", err)
	}
	return nil
}
