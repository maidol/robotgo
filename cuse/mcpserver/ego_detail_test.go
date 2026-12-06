// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package mcpserver

import (
	"encoding/json"
	"testing"

	"github.com/go-vgo/robotgo/cuse/ego"
)

func TestSpaceBodyDetail(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   ego.SpaceResult
		want string
	}{
		{"detail", ego.SpaceResult{Status: "denied", Reason: "space_unavailable", Detail: "primary_unconfirmed"},
			`{"detail":"primary_unconfirmed","reason":"space_unavailable","status":"denied"}`},
		{"no detail", ego.SpaceResult{Status: "denied", Reason: "space_unavailable"},
			`{"reason":"space_unavailable","status":"denied"}`},
		{"other reason", ego.SpaceResult{Status: "denied", Reason: "boot_changed"},
			`{"hint":"Windows restarted since the Space was saved. The user must reset the saved Ego state; see the README.","reason":"boot_changed","status":"denied"}`},
	} {
		got, err := json.Marshal(spaceBody("tabs", tc.in))
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: %s %v", tc.name, got, err)
		}
	}
}
