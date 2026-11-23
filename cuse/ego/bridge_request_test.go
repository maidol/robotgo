// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package ego

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeRequestFixture() (Page, Control, Request) {
	return Page{Owner: "agent", SpaceID: 5, Label: "p1", TargetID: "target-1", URL: writeFixtureURL,
			DocumentID: `["frame-1","old-loader"]`, Values: map[string]string{"private": "must-not-cross"}},
		Control{ID: "fixture", Operations: []string{"read", "fill"}},
		Request{Operation: "fill", Control: "public-alias", Observation: "must-not-cross", Text: writeFixtureText}
}

func TestEgoBridgeWriteRequestStagesOnlyBoundData(t *testing.T) {
	dir := t.TempDir()
	stopPath := filepath.Join(dir, "STOP")
	page, control, req := writeRequestFixture()
	if err := stageBridgeWrite(dir, stopPath, page, control, req); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "request.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"op": "fill", "spaceId": float64(5), "label": "p1", "targetId": "target-1", "url": writeFixtureURL,
		"documentId": page.DocumentID, "stopPath": stopPath, "text": writeFixtureText,
		"control": map[string]any{"id": "fixture", "operations": []any{"read", "fill"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("staged request differs from the fixed schema or contains unrelated data")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := stageBridgeWrite(dir, stopPath, page, control, req); err == nil {
		t.Fatal("consumed directory accepted a second write request")
	}
}

func TestEgoBridgeWriteRequestRejectsBeforeStaging(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Page, *Control, *Request, *string)
	}{
		{"wrong owner", func(p *Page, _ *Control, _ *Request, _ *string) { p.Owner = "user" }},
		{"missing document", func(p *Page, _ *Control, _ *Request, _ *string) { p.DocumentID = "" }},
		{"page-supplied timestamp", func(p *Page, _ *Control, _ *Request, _ *string) { p.DocumentID = "42" }},
		{"selector syntax", func(_ *Page, c *Control, _ *Request, _ *string) { c.ID = "#fixture" }},
		{"unapproved write", func(_ *Page, c *Control, _ *Request, _ *string) { c.Operations = []string{"read"} }},
		{"unsupported operation", func(_ *Page, c *Control, r *Request, _ *string) {
			r.Operation = "submit"
			c.Operations = []string{"submit"}
		}},
		{"click with text", func(_ *Page, c *Control, r *Request, _ *string) {
			r.Operation = "click"
			c.Operations = []string{"click"}
		}},
		{"oversized text", func(_ *Page, _ *Control, r *Request, _ *string) { r.Text = strings.Repeat("中", 86) }},
		{"relative stop", func(_ *Page, _ *Control, _ *Request, stop *string) { *stop = "STOP" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			stopPath := filepath.Join(dir, "STOP")
			page, control, req := writeRequestFixture()
			tc.change(&page, &control, &req, &stopPath)
			if err := stageBridgeWrite(dir, stopPath, page, control, req); err == nil {
				t.Fatal("invalid write accepted")
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("invalid write reached file staging: files=%d err=%v", len(entries), err)
			}
		})
	}
}
