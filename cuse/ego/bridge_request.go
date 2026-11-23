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
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

//go:embed bridge.mjs
var fixedBridgeScript []byte

var (
	errBridgeRequest = errors.New("ego: cannot stage fixed bridge request")
	bridgeIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
)

// stageBridgeRead requires a new private directory. The exclusive script file
// also forbids restaging after the original request has been consumed.
func stageBridgeRead(dir string, binding Binding) error {
	type readControl struct {
		ID   string `json:"id"`
		Read bool   `json:"read"`
	}
	controls := make(map[string]readControl)
	for name, control := range binding.Controls {
		if !bridgeIdentifier.MatchString(name) || !bridgeIdentifier.MatchString(control.ID) || len(controls) == 32 {
			return errBridgeRequest
		}
		controls[name] = readControl{control.ID, slices.Contains(control.Operations, "read")}
	}
	return stageBridgePacket(dir, struct {
		Op       string                 `json:"op"`
		SpaceID  uint64                 `json:"spaceId"`
		Label    string                 `json:"label"`
		TargetID string                 `json:"targetId"`
		URL      string                 `json:"url"`
		Controls map[string]readControl `json:"controls"`
	}{"read", binding.SpaceID, binding.Label, binding.TargetID, binding.URL, controls})
}

func stageBridgeWrite(dir, stopPath string, page Page, control Control, req Request) error {
	if page.Owner != "agent" || page.SpaceID == 0 || page.SpaceID >= 1<<53 ||
		!bridgeIdentifier.MatchString(page.Label) || !bridgeIdentifier.MatchString(page.TargetID) || page.URL == "" ||
		!filepath.IsAbs(stopPath) || !bridgeIdentifier.MatchString(control.ID) ||
		(req.Operation != "click" && req.Operation != "fill") || !slices.Contains(control.Operations, req.Operation) ||
		(req.Operation == "click" && req.Text != "") || len(req.Text) > 256 || !utf8.ValidString(req.Text) {
		return errBridgeRequest
	}
	for _, op := range control.Operations {
		if op != "read" && op != "click" && op != "fill" {
			return errBridgeRequest
		}
	}
	if !validDocumentID(page.DocumentID) {
		return errBridgeRequest
	}
	return stageBridgePacket(dir, struct {
		Op         string `json:"op"`
		SpaceID    uint64 `json:"spaceId"`
		Label      string `json:"label"`
		TargetID   string `json:"targetId"`
		URL        string `json:"url"`
		DocumentID string `json:"documentId"`
		StopPath   string `json:"stopPath"`
		Text       string `json:"text"`
		Control    struct {
			ID         string   `json:"id"`
			Operations []string `json:"operations"`
		} `json:"control"`
	}{Op: req.Operation, SpaceID: page.SpaceID, Label: page.Label, TargetID: page.TargetID,
		URL: page.URL, DocumentID: page.DocumentID, StopPath: stopPath, Text: req.Text,
		Control: struct {
			ID         string   `json:"id"`
			Operations []string `json:"operations"`
		}{control.ID, control.Operations}})
}

// Match the browser-generated frame/loader pair, never a page timestamp.
func validDocumentID(id string) bool {
	var document []string
	return len(id) <= 263 && json.Unmarshal([]byte(id), &document) == nil && len(document) == 2 &&
		bridgeIdentifier.MatchString(document[0]) && bridgeIdentifier.MatchString(document[1]) &&
		id == "["+strings.Join([]string{strconv.Quote(document[0]), strconv.Quote(document[1])}, ",")+"]"
}

func stageBridgePacket(dir string, packet any) error {
	data, err := json.Marshal(packet)
	if err != nil || len(data) > 16<<10 {
		return errBridgeRequest
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errBridgeRequest
	}
	defer root.Close()
	write := func(name string, body []byte) error {
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(body)
		return errors.Join(writeErr, f.Close())
	}
	if write("bridge.mjs", fixedBridgeScript) != nil || write("request.json", data) != nil {
		return errBridgeRequest
	}
	return nil
}
