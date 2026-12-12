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
	"errors"
	"strings"
	"testing"
)

func TestReportDPIAwareness(t *testing.T) {
	var out strings.Builder
	reportDPIAwareness(&out, func() error { return nil })
	if out.String() != "" {
		t.Fatalf("success wrote %q", out.String())
	}
	reportDPIAwareness(&out, func() error { return errors.New("boom") })
	if want := "robotgo-mcp: warning: could not enable DPI awareness: boom\n"; out.String() != want {
		t.Fatalf("failure wrote %q, want %q", out.String(), want)
	}
}
