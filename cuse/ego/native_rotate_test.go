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
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"strings"
	"testing"
)

const (
	rotJournal = "native-jobs.jsonl"
	rotTemp    = "native-jobs.rotate.tmp"
)

var errRotCrash = errors.New("simulated crash")

// rotDir is an in-memory state directory. crash names the step that fails
// before it takes effect; tornTemp makes WriteTemp leave a partial file.
type rotDir struct {
	files    map[string]string
	locked   bool
	crash    string
	tornTemp bool
}

type rotLocked struct {
	io.Reader
	d *rotDir
}

func (d *rotDir) OpenJournal() (NativeLockedJournal, error) {
	if d.locked {
		return nil, errors.New("native-jobs.jsonl is in use; stop RobotGo first")
	}
	data, ok := d.files[rotJournal]
	if !ok {
		return nil, fmt.Errorf("open: %w", os.ErrNotExist)
	}
	return rotLocked{strings.NewReader(data), d}, nil
}

func (d *rotDir) ReadTemp() ([]byte, error) {
	data, ok := d.files[rotTemp]
	if !ok {
		return nil, fmt.Errorf("read: %w", os.ErrNotExist)
	}
	return []byte(data), nil
}

func (d *rotDir) WriteTemp(data []byte) error {
	if d.crash == "write" {
		if d.tornTemp {
			d.files[rotTemp] = string(data[:len(data)/2])
		}
		return errRotCrash
	}
	d.files[rotTemp] = string(data)
	return nil
}

func (d *rotDir) InstallTemp() error {
	if d.crash == "install" {
		return errRotCrash
	}
	return d.rename(rotTemp, rotJournal)
}

func (d *rotDir) rename(from, to string) error {
	if _, exists := d.files[to]; exists {
		return errors.New(to + " already exists")
	}
	d.files[to] = d.files[from]
	delete(d.files, from)
	return nil
}

func (l rotLocked) ArchiveAs(name string) error {
	if l.d.crash == "archive" {
		return errRotCrash
	}
	return l.d.rename(rotJournal, name)
}

func (rotLocked) Close() error { return nil }

// rotOld is a journal with two finished tasks; rotNext is its successor.
var rotOld = retiredDone("j1", "o", "r1") + retiredDone("j2", "o", "r2")

func rotNext(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if _, err := RotateNativeScriptJournal(strings.NewReader(rotOld), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func rotWant(t *testing.T, archive string) map[string]string {
	return map[string]string{rotJournal: rotNext(t), archive: rotOld}
}

func rotCheck(t *testing.T, d *rotDir, want map[string]string) {
	t.Helper()
	if !maps.Equal(d.files, want) {
		t.Fatalf("files=%q, want %q", d.files, want)
	}
}

func TestRotateNativeJournalDir(t *testing.T) {
	d := &rotDir{files: map[string]string{rotJournal: rotOld}}
	got, err := RotateNativeJournalDir(d, "native-jobs.A.jsonl")
	if err != nil || got != "archived native-jobs.A.jsonl, retired 2 request keys" {
		t.Fatalf("got %q err=%v", got, err)
	}
	rotCheck(t, d, rotWant(t, "native-jobs.A.jsonl"))
}

func TestRotateNativeJournalDirRefusesWithoutChange(t *testing.T) {
	fenced := retiredDone("j1", "o", "r1") + `{"ID":"j2","Owner":"o","RequestID":"r2","Status":"starting"}` + "\n"
	for _, tc := range []struct {
		name, want string
		d          *rotDir
	}{
		{"fenced", "native script journal rotation refused: still fencing the slot: j2; inspect and recover each job first",
			&rotDir{files: map[string]string{rotJournal: fenced}}},
		{"in use", "native-jobs.jsonl is in use; stop RobotGo first",
			&rotDir{files: map[string]string{rotJournal: rotOld}, locked: true}},
		{"no journal", "native-jobs.jsonl is missing and no rotation is pending",
			&rotDir{files: map[string]string{}}},
		{"foreign pending keys", "native script journal rotation refused: native-jobs.rotate.tmp holds request keys that native-jobs.jsonl does not; keep both files and ask for help",
			// A fresh journal made with --init after an interrupted rotation.
			&rotDir{files: map[string]string{rotJournal: "", rotTemp: retiredLine(t, "o", "r9")}}},
		{"pending is not a successor", "native-jobs.jsonl is missing and native-jobs.rotate.tmp is not a complete successor; keep both and the archives, and ask for help",
			&rotDir{files: map[string]string{rotTemp: retiredDone("j1", "o", "r1")}}},
		{"pending is torn", "native-jobs.jsonl is missing and native-jobs.rotate.tmp is not a complete successor; keep both and the archives, and ask for help",
			&rotDir{files: map[string]string{rotTemp: strings.TrimSuffix(retiredLine(t, "o", "r1"), "\n")}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := maps.Clone(tc.d.files)
			got, err := RotateNativeJournalDir(tc.d, "native-jobs.A.jsonl")
			if err == nil || err.Error() != tc.want || got != "" {
				t.Fatalf("got %q err=%v, want refusal %q", got, err, tc.want)
			}
			rotCheck(t, tc.d, before)
		})
	}
}

// retiredLine is the successor line that retires one key.
func retiredLine(t *testing.T, owner, request string) string {
	t.Helper()
	var b bytes.Buffer
	if _, err := RotateNativeScriptJournal(strings.NewReader(retiredDone("x", owner, request)), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestRotateNativeJournalDirResumes(t *testing.T) {
	for _, tc := range []struct {
		crash, summary string
		torn           bool
	}{
		{"write", "archived native-jobs.B.jsonl, retired 2 request keys", false},
		{"write", "archived native-jobs.B.jsonl, retired 2 request keys", true},
		{"archive", "archived native-jobs.B.jsonl, retired 2 request keys", false},
		{"install", "resumed: retired 2 request keys", false},
	} {
		t.Run(fmt.Sprintf("%s torn=%t", tc.crash, tc.torn), func(t *testing.T) {
			d := &rotDir{files: map[string]string{rotJournal: rotOld}, crash: tc.crash, tornTemp: tc.torn}
			if _, err := RotateNativeJournalDir(d, "native-jobs.A.jsonl"); !errors.Is(err, errRotCrash) {
				t.Fatalf("first run: err=%v, want the simulated crash", err)
			}
			if _, ok := d.files[rotJournal]; !ok && tc.crash != "install" {
				t.Fatal("journal gone before the successor was complete")
			}
			d.crash = ""
			got, err := RotateNativeJournalDir(d, "native-jobs.B.jsonl")
			if err != nil || got != tc.summary {
				t.Fatalf("second run: got %q err=%v, want %q", got, err, tc.summary)
			}
			archive := "native-jobs.B.jsonl"
			if tc.crash == "install" {
				archive = "native-jobs.A.jsonl"
			}
			rotCheck(t, d, rotWant(t, archive))
		})
	}
}

func TestRotateNativeJournalDirArchiveNameTaken(t *testing.T) {
	d := &rotDir{files: map[string]string{rotJournal: rotOld, "native-jobs.A.jsonl": "older"}}
	if _, err := RotateNativeJournalDir(d, "native-jobs.A.jsonl"); err == nil || err.Error() != "native-jobs.A.jsonl already exists" {
		t.Fatalf("err=%v", err)
	}
	if d.files[rotJournal] != rotOld || d.files["native-jobs.A.jsonl"] != "older" {
		t.Fatalf("files=%q", d.files)
	}
	if _, err := RotateNativeJournalDir(d, "native-jobs.C.jsonl"); err != nil {
		t.Fatalf("retry under a new name: %v", err)
	}
	want := rotWant(t, "native-jobs.C.jsonl")
	want["native-jobs.A.jsonl"] = "older"
	rotCheck(t, d, want)
}
