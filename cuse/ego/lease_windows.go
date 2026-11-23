// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package ego

import (
	"os"

	"golang.org/x/sys/windows"
)

func tryLease(f *os.File) (func(), error) {
	h := windows.Handle(f.Fd())
	var offset windows.Overlapped
	switch err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &offset); err {
	case windows.ERROR_LOCK_VIOLATION:
		return nil, nil
	case nil:
		return func() { _ = windows.UnlockFileEx(h, 0, 1, 0, &offset) }, nil
	default:
		return nil, err
	}
}
