// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import "testing"

// The result line names why a task did not start, and only then.
func TestEgoRunHeadNotStartedReason(t *testing.T) {
	body := map[string]any{"state": "not_started", "job_id": "j1", "result_available": true, "not_started_reason": "cli_missing"}
	if got, want := egoRunHead("k1", body), "state=not_started exit_code=unknown request_id=k1 job_id=j1 not_started_reason=cli_missing"; got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	delete(body, "not_started_reason")
	if got, want := egoRunHead("k1", body), "state=not_started exit_code=unknown request_id=k1 job_id=j1"; got != want {
		t.Fatalf("without a reason: got %q", got)
	}
}
