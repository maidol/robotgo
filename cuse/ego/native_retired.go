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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

// nativeRetiredType marks a request key used in an archived journal. Such
// lines open a rotated journal, before any job, and never count toward
// nativeJobLimit. Older binaries reject the type and refuse to start.
const nativeRetiredType = "retired_key"

// ErrNativeRetired refuses a request key that a journal rotation retired: the
// earlier task under it can no longer be read, so it must not run again.
var ErrNativeRetired = errors.New("native script request ID was used before a journal rotation; nothing ran; check whether the earlier task took effect before using a new request ID")

type nativeRetiredRecord struct {
	Type      string
	Version   int
	KeySHA256 string
}

type nativeKey [sha256.Size]byte

// nativeKeyHash names an (owner, request ID) pair without storing either.
func nativeKeyHash(owner, requestID string) nativeKey {
	return sha256.Sum256([]byte(strconv.Itoa(len(owner)) + ":" + owner + requestID))
}

func parseNativeRetired(line []byte) (nativeKey, bool) {
	var r nativeRetiredRecord
	var k nativeKey
	if json.Unmarshal(line, &r) != nil || r.Type != nativeRetiredType || r.Version != 1 || len(r.KeySHA256) != 2*len(k) {
		return k, false
	}
	if _, err := hex.Decode(k[:], []byte(r.KeySHA256)); err != nil {
		return k, false
	}
	return k, true
}

// RotateNativeScriptJournal reads a whole journal and writes the opening of
// its successor to w: one retired_key line for every request key the old
// journal used or inherited, sorted. It refuses an invalid journal and any
// task that still fences the slot, before writing anything. The caller holds
// the journal exclusively and keeps the old file.
func RotateNativeScriptJournal(old io.Reader, w io.Writer) (int, error) {
	jobs, retired, err := readNativeJournal(old)
	if err != nil {
		return 0, err
	}
	var fenced []string
	for id, job := range jobs {
		if job.fencesSlot() {
			fenced = append(fenced, id)
		}
		retired[nativeKeyHash(job.Owner, job.RequestID)] = struct{}{}
	}
	if len(fenced) > 0 {
		slices.Sort(fenced)
		return 0, errors.New("native script journal rotation refused: still fencing the slot: " + strings.Join(fenced, ", ") + "; inspect and recover each job first")
	}
	lines := make([]string, 0, len(retired))
	for key := range retired {
		line, err := json.Marshal(nativeRetiredRecord{Type: nativeRetiredType, Version: 1, KeySHA256: hex.EncodeToString(key[:])})
		if err != nil {
			return 0, err
		}
		lines = append(lines, string(line))
	}
	slices.Sort(lines)
	var buf bytes.Buffer
	for _, line := range lines {
		buf.WriteString(line + "\n")
	}
	if _, err := w.Write(buf.Bytes()); err != nil {
		return 0, err
	}
	return len(lines), nil
}
