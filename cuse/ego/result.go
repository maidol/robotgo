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
	"errors"
	"io"
	"regexp"
	"slices"
	"unicode/utf8"
)

const (
	bridgeRecordPrefix = "EGO_BRIDGE_RECORD="
	maxBridgeOutput    = 16 << 10
)

var bridgeReason = regexp.MustCompile(`^[a-z_]{1,32}$`)

var (
	errBridgeOutput = errors.New("ego: bridge output exceeds limit")
	errBridgeRecord = errors.New("ego: invalid bridge result record")
	errBridgeExit   = errors.New("ego: bridge process did not exit successfully")
)

type bridgeRecord struct {
	Status     string
	Reason     string // only with status "denied"; see denialReason
	DocumentID string
	Matches    map[string]int
	Values     map[string]string
}

// observedPage accepts identity only from a complete fixed-bridge observation.
func observedPage(binding Binding, record bridgeRecord) (Page, error) {
	if record.Status != "ok" || !validDocumentID(record.DocumentID) || record.Values == nil ||
		len(record.Matches) != len(binding.Controls) {
		return Page{}, errBridgeRecord
	}
	reads := 0
	for name, control := range binding.Controls {
		count, known := record.Matches[name]
		read := slices.Contains(control.Operations, "read")
		_, present := record.Values[name]
		if !known || present != read || (read && count != 1) {
			return Page{}, errBridgeRecord
		}
		if read {
			reads++
		}
	}
	if reads != len(record.Values) {
		return Page{}, errBridgeRecord
	}
	return Page{Owner: "agent", SpaceID: binding.SpaceID, Label: binding.Label,
		TargetID: binding.TargetID, URL: binding.URL, DocumentID: record.DocumentID,
		Matches: record.Matches, Values: record.Values}, nil
}

func parseBridgeResult(exitCode int, stdout, stderr []byte) (bridgeRecord, error) {
	if exitCode != 0 {
		return bridgeRecord{}, errBridgeExit
	}
	if len(stdout) > maxBridgeOutput || len(stderr) > maxBridgeOutput-len(stdout) {
		return bridgeRecord{}, errBridgeOutput
	}
	var payload []byte
	prefix := []byte(bridgeRecordPrefix)
	for _, stream := range [][]byte{stdout, stderr} {
		if !utf8.Valid(stream) {
			return bridgeRecord{}, errBridgeRecord
		}
		for line := range bytes.SplitSeq(stream, []byte{'\n'}) {
			line = bytes.TrimSuffix(line, []byte{'\r'})
			body, ok := bytes.CutPrefix(line, prefix)
			if !ok {
				continue
			}
			if payload != nil || len(body) == 0 {
				return bridgeRecord{}, errBridgeRecord
			}
			payload = body
		}
	}
	// Token checks reject duplicate keys and case aliases, which ordinary
	// struct and map decoding would accept.
	d := json.NewDecoder(bytes.NewReader(payload))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return bridgeRecord{}, errBridgeRecord
	}
	if tok, err := d.Token(); err != nil || tok != "status" {
		return bridgeRecord{}, errBridgeRecord
	}
	var status string
	if err := d.Decode(&status); err != nil || (status != "ok" && status != "denied" && status != "outcome_unknown") {
		return bridgeRecord{}, errBridgeRecord
	}
	record := bridgeRecord{Status: status}
	if d.More() {
		key, err := d.Token()
		if err == nil && key == "reason" && status == "denied" {
			if d.Decode(&record.Reason) != nil || !bridgeReason.MatchString(record.Reason) {
				return bridgeRecord{}, errBridgeRecord
			}
		} else if err != nil || status != "ok" {
			return bridgeRecord{}, errBridgeRecord
		} else {
			if key == "documentId" {
				if d.Decode(&record.DocumentID) != nil || !validDocumentID(record.DocumentID) {
					return bridgeRecord{}, errBridgeRecord
				}
				if tok, err := d.Token(); err != nil || tok != "matches" {
					return bridgeRecord{}, errBridgeRecord
				}
				record.Matches, err = decodeBridgeMatches(d)
				if err != nil {
					return bridgeRecord{}, err
				}
				key, err = d.Token()
			}
			if err != nil || key != "values" {
				return bridgeRecord{}, errBridgeRecord
			}
			record.Values, err = decodeBridgeValues(d)
			if err != nil {
				return bridgeRecord{}, err
			}
		}
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return bridgeRecord{}, errBridgeRecord
	}
	if _, err := d.Token(); err != io.EOF {
		return bridgeRecord{}, errBridgeRecord
	}
	return record, nil
}

func decodeBridgeMatches(d *json.Decoder) (map[string]int, error) {
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, errBridgeRecord
	}
	matches := make(map[string]int)
	for d.More() {
		tok, err := d.Token()
		key, ok := tok.(string)
		if err != nil || !ok || !bridgeIdentifier.MatchString(key) || len(matches) == 32 {
			return nil, errBridgeRecord
		}
		if _, exists := matches[key]; exists {
			return nil, errBridgeRecord
		}
		tok, err = d.Token()
		count, ok := tok.(float64)
		if err != nil || !ok || (count != 0 && count != 1 && count != 2) {
			return nil, errBridgeRecord
		}
		matches[key] = int(count)
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return nil, errBridgeRecord
	}
	return matches, nil
}

func decodeBridgeValues(d *json.Decoder) (map[string]string, error) {
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, errBridgeRecord
	}
	values := make(map[string]string)
	for d.More() {
		tok, err := d.Token()
		key, ok := tok.(string)
		if err != nil || !ok || !bridgeIdentifier.MatchString(key) || len(values) == 32 {
			return nil, errBridgeRecord
		}
		if _, exists := values[key]; exists {
			return nil, errBridgeRecord
		}
		tok, err = d.Token()
		value, ok := tok.(string)
		if err != nil || !ok || len(value) > 256 {
			return nil, errBridgeRecord
		}
		values[key] = value
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return nil, errBridgeRecord
	}
	return values, nil
}
