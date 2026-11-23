// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

//go:build !windows && !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd
// +build !windows,!linux,!darwin,!dragonfly,!freebsd,!netbsd,!openbsd

package ego

import (
	"errors"
	"os"
)

func tryLease(*os.File) (func(), error) {
	return nil, errors.New("ego: state directory leases are unsupported on this platform")
}
