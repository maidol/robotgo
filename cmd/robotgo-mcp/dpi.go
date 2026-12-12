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

package main

import (
	"fmt"
	"io"
)

// reportDPIAwareness runs enable and warns on stderr when it fails. The server
// still starts: clicks stay aligned, screenshots are only lower resolution.
func reportDPIAwareness(stderr io.Writer, enable func() error) {
	if err := enable(); err != nil {
		fmt.Fprintf(stderr, "robotgo-mcp: warning: could not enable DPI awareness: %v\n", err)
	}
}
