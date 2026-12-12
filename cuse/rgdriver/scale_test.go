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

import "testing"

func TestPlatformScale(t *testing.T) {
	system := func(...int) float64 { return 1.5 }
	for goos, want := range map[string]float64{"windows": 1, "linux": 1.5, "darwin": 1.5} {
		if got := platformScale(goos, system)(); got != want {
			t.Errorf("platformScale(%q) = %v, want %v", goos, got, want)
		}
	}
}
