// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd
// +build linux darwin dragonfly freebsd netbsd openbsd

package ego

import (
	"os"

	"golang.org/x/sys/unix"
)

func tryLease(f *os.File) (func(), error) {
	fd := int(f.Fd())
	switch err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err {
	case unix.EWOULDBLOCK:
		return nil, nil
	case nil:
		return func() { _ = unix.Flock(fd, unix.LOCK_UN) }, nil
	default:
		return nil, err
	}
}
