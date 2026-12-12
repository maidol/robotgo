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

//go:build windows
// +build windows

package main

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// perMonitorAwareV2 is DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, (HANDLE)-4.
const perMonitorAwareV2 = ^uintptr(3)

// enableDPIAwareness makes screen sizes, captures and the cursor use physical
// pixels. It must run before any GDI or window call.
func enableDPIAwareness() error {
	user32 := windows.NewLazySystemDLL("user32.dll")

	setContext := user32.NewProc("SetProcessDpiAwarenessContext")
	contextErr := setContext.Find()
	if contextErr == nil {
		ok, _, err := setContext.Call(perMonitorAwareV2)
		// Access denied means awareness was already set, e.g. by a manifest.
		if ok != 0 || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil
		}
		contextErr = err
	}

	// Windows before 10 1703 only has the system-wide variant.
	setAware := user32.NewProc("SetProcessDPIAware")
	awareErr := setAware.Find()
	if awareErr == nil {
		ok, _, err := setAware.Call()
		if ok != 0 {
			return nil
		}
		awareErr = err
	}
	return fmt.Errorf("SetProcessDpiAwarenessContext: %v; SetProcessDPIAware: %v", contextErr, awareErr)
}
