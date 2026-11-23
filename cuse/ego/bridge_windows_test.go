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
	"slices"
	"testing"
)

func TestEgoFixedBridgeImportsAbsoluteFileURI(t *testing.T) {
	got, err := fixedBridgeArgs(`C:\Test Dir\100% #1\ego`)
	want := []string{"nodejs", "-e", `await import("file:///C:/Test%20Dir/100%25%20%231/ego/bridge.mjs");`}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("fixed bridge args = %q, err=%v; want %q", got, err, want)
	}
	for _, path := range []string{`relative\ego`, `\\example.test\shared\ego`} {
		if args, err := fixedBridgeArgs(path); err == nil || len(args) != 0 {
			t.Errorf("accepted a non-local absolute drive path: %q", path)
		}
	}
}
