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
	"strings"
	"testing"
)

const testBridgeRecord = `EGO_BRIDGE_RECORD={"status":"ok"}`
const testRawCLILog = "synthetic-cli-log-do-not-return"

func TestEgoCLIResultRequiresOneExactRecord(t *testing.T) {
	for _, tc := range []struct {
		name, stdout, stderr string
	}{
		{"stdout", testBridgeRecord + "\n", testRawCLILog},
		{"stderr CRLF", testRawCLILog, "diagnostic\r\n" + testBridgeRecord + "\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := parseBridgeResult(0, []byte(tc.stdout), []byte(tc.stderr))
			if err != nil || r.Status != "ok" {
				t.Fatalf("valid bridge record: status=%q err=%v", r.Status, err)
			}
		})
	}
	for _, tc := range []struct {
		name, stdout, stderr string
	}{
		{"missing", testRawCLILog, ""},
		{"duplicate across streams", testBridgeRecord, testBridgeRecord},
		{"duplicate within stream", testBridgeRecord + "\n" + testBridgeRecord, ""},
		{"embedded marker", "diagnostic " + testBridgeRecord, ""},
		{"indented marker", " " + testBridgeRecord, ""},
		{"malformed JSON", `EGO_BRIDGE_RECORD={"status":`, ""},
		{"valid plus malformed", testBridgeRecord, `EGO_BRIDGE_RECORD={[`},
		{"invalid UTF-8 despite valid record", testBridgeRecord, "corrupt diagnostic \xff"},
		{"extra field", `EGO_BRIDGE_RECORD={"status":"ok","extra":true}`, ""},
		{"case alias", `EGO_BRIDGE_RECORD={"Status":"ok"}`, ""},
		{"duplicate key", `EGO_BRIDGE_RECORD={"status":"denied","status":"ok"}`, ""},
		{"trailing JSON", testBridgeRecord + ` {}`, ""},
		{"null result", `EGO_BRIDGE_RECORD=null`, ""},
		{"null status", `EGO_BRIDGE_RECORD={"status":null}`, ""},
		{"missing status", `EGO_BRIDGE_RECORD={}`, ""},
		{"unknown status", `EGO_BRIDGE_RECORD={"status":"success"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := parseBridgeResult(0, []byte(tc.stdout), []byte(tc.stderr))
			if err == nil || r.Status != "" {
				t.Fatalf("invalid record accepted or produced a status: %q, err=%v", r.Status, err)
			}
		})
	}
}

func TestEgoCLIRejectsMalformedObservation(t *testing.T) {
	for _, payload := range []string{
		`{"status":"ok","documentId":"42","matches":{},"values":{}}`,
		`{"status":"ok","documentId":"[\"f\",\"l\"]","matches":null,"values":{}}`,
		`{"status":"ok","documentId":"[\"f\",\"l\"]","matches":{"a":1,"a":2},"values":{}}`,
		`{"status":"ok","documentId":"[\"f\",\"l\"]","matches":{"a":null},"values":{}}`,
		`{"status":"ok","documentId":"[\"f\",\"l\"]","matches":{"a":3},"values":{}}`,
		`{"status":"ok","documentId":"[\"f\",\"l\"]","matches":{"a":1}}`,
		`{"status":"denied","documentId":"[\"f\",\"l\"]","matches":{},"values":{}}`,
	} {
		if _, err := parseBridgeResult(0, []byte(bridgeRecordPrefix+payload), nil); err == nil {
			t.Errorf("accepted malformed observation: %s", payload)
		}
	}
}

func TestEgoCLIRejectsOversizeAndNonzeroExit(t *testing.T) {
	const limit = 16 << 10 // Combined captured stdout + stderr budget.
	pad := func(n int) string { return strings.Repeat("x", n-len(testRawCLILog)) + testRawCLILog }
	for _, tc := range []struct {
		name, stdout, stderr string
		exit                 int
		valid                bool
	}{
		{"at limit", testBridgeRecord, pad(limit - len(testBridgeRecord)), 0, true},
		{"one over combined limit", testBridgeRecord, pad(limit - len(testBridgeRecord) + 1), 0, false},
		{"large stream", testBridgeRecord, pad(limit + 1), 0, false},
		{"exit failure despite valid record", testBridgeRecord, testRawCLILog, 7, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := parseBridgeResult(tc.exit, []byte(tc.stdout), []byte(tc.stderr))
			if tc.valid {
				if err != nil || r.Status != "ok" {
					t.Fatalf("record at budget: status=%q err=%v", r.Status, err)
				}
				return
			}
			if err == nil || r.Status != "" {
				t.Fatalf("expected rejection without status: status=%q err=%v", r.Status, err)
			}
			if strings.Contains(err.Error(), testRawCLILog) || strings.Contains(err.Error(), testBridgeRecord) {
				t.Fatal("error exposed raw CLI output")
			}
		})
	}
}
