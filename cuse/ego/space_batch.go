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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const maxSpaceActions = 12

type spaceAction struct {
	Action  string  `json:"action"`
	Element string  `json:"element,omitempty"`
	Text    *string `json:"text,omitempty"`
}

func parseSpaceActions(raw string) ([]spaceAction, bool) {
	if len(raw) > 8192 || !utf8.ValidString(raw) {
		return nil, false
	}
	d := json.NewDecoder(strings.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('[') {
		return nil, false
	}
	var actions []spaceAction
	write := false
	for d.More() {
		if tok, err := d.Token(); err != nil || tok != json.Delim('{') || len(actions) == maxSpaceActions {
			return nil, false
		}
		fields := make(map[string]string, 3)
		for d.More() {
			tok, err := d.Token()
			key, _ := tok.(string)
			if err != nil || (key != "action" && key != "element" && key != "text") {
				return nil, false
			}
			if _, exists := fields[key]; exists {
				return nil, false
			}
			tok, err = d.Token()
			value, ok := tok.(string)
			if err != nil || !ok {
				return nil, false
			}
			fields[key] = value
		}
		if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
			return nil, false
		}
		a := spaceAction{Action: fields["action"], Element: fields["element"]}
		text, hasText := fields["text"]
		switch a.Action {
		case "read":
			if len(fields) != 1 {
				return nil, false
			}
		case "fill", "click":
			if hasText != (a.Action == "fill") {
				return nil, false
			}
			if _, valid := validSpaceRequest(SpaceRequest{Op: a.Action, Tab: "p1", ID: a.Element, Text: text}); !valid {
				return nil, false
			}
			if hasText {
				a.Text = &text
			}
			write = true
		default:
			return nil, false
		}
		actions = append(actions, a)
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim(']') {
		return nil, false
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, false
	}
	// Leave room for the identity and STOP path in the 16 KiB staged packet.
	if b, err := json.Marshal(actions); err != nil || len(b) > 12<<10 {
		return nil, false
	}
	return actions, write
}

// "ok" on the bridge envelope means it delivered a complete receipt, not
// that all actions succeeded. The receipt is accepted only for a batch call.
// The reason is set only for a denial that stop_reason does not explain.
func spaceBatchStatus(values map[string]string, actions []spaceAction) (status, reason string, err error) {
	var data strings.Builder
	for i := range len(values) {
		part, ok := values[fmt.Sprintf("part_%02d", i)]
		if !ok || part == "" {
			return "", "", errBridgeRecord
		}
		data.WriteString(part)
	}
	var r struct {
		Status     string          `json:"status"`
		Completed  *int            `json:"completed"`
		StepState  string          `json:"step_state"`
		StopReason json.RawMessage `json:"stop_reason"`
		Reason     json.RawMessage `json:"reason"`
		Reads      []struct {
			Step int             `json:"step"`
			Data json.RawMessage `json:"data"`
		} `json:"reads"`
	}
	d := json.NewDecoder(strings.NewReader(data.String()))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || r.Completed == nil || *r.Completed < 0 || *r.Completed > len(actions) || r.Reads == nil {
		return "", "", errBridgeRecord
	}
	if _, err := d.Token(); err != io.EOF {
		return "", "", errBridgeRecord
	}
	n := *r.Completed
	switch {
	case r.Status == "ok" && n == len(actions) && r.StepState == "":
	case r.Status == "denied" && n < len(actions) && (r.StepState == "not_started" || r.StepState == "denied"):
	case r.Status == "outcome_unknown" && n < len(actions) && r.StepState == "unknown" && actions[n].Action != "read":
	default:
		return "", "", errBridgeRecord
	}
	if len(r.StopReason) != 0 {
		var reason string
		if json.Unmarshal(r.StopReason, &reason) != nil || reason != "route_changed" ||
			n == 0 || actions[n-1].Action != "click" ||
			!(r.Status == "ok" || (r.Status == "denied" && r.StepState == "not_started")) {
			return "", "", errBridgeRecord
		}
	}
	next := 0
	for i, a := range actions[:n] {
		if a.Action != "read" {
			continue
		}
		if next == len(r.Reads) || r.Reads[next].Step != i+1 {
			return "", "", errBridgeRecord
		}
		value := r.Reads[next].Data
		if len(value) == 0 || (value[0] != '{' && !bytes.Equal(value, []byte("null"))) {
			return "", "", errBridgeRecord
		}
		next++
	}
	if next != len(r.Reads) {
		return "", "", errBridgeRecord
	}
	if len(r.Reason) != 0 {
		var code string
		if json.Unmarshal(r.Reason, &code) != nil || !bridgeReason.MatchString(code) ||
			r.Status != "denied" || len(r.StopReason) != 0 {
			return "", "", errBridgeRecord
		}
		return r.Status, denialReason(code), nil
	}
	if r.Status == "denied" && len(r.StopReason) == 0 {
		return r.Status, "browser_or_guard", nil
	}
	return r.Status, "", nil
}
