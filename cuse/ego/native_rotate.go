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
	"os"
	"strings"
)

// NativeJournalDir is the state directory as a journal rotation sees it. The
// journal is native-jobs.jsonl and the pending successor native-jobs.rotate.tmp;
// both renames refuse to replace an existing file and are durable on return.
type NativeJournalDir interface {
	// OpenJournal opens the journal so that the service cannot open it;
	// it returns an error wrapping os.ErrNotExist when there is none.
	OpenJournal() (NativeLockedJournal, error)
	// ReadTemp returns the successor; an error wrapping os.ErrNotExist when there is none.
	ReadTemp() ([]byte, error)
	// WriteTemp creates or truncates the successor, writes data and syncs it.
	WriteTemp(data []byte) error
	// InstallTemp renames the successor to the journal name.
	InstallTemp() error
}

// NativeLockedJournal is the open journal. ArchiveAs renames it to name in
// the same directory; the journal must not be read after that.
type NativeLockedJournal interface {
	io.Reader
	ArchiveAs(name string) error
	Close() error
}

// RotateNativeJournalDir archives the journal under archive and installs a
// successor holding every request key it retired. Run again after any
// interruption, it finishes the rotation or refuses without losing a key.
// It returns a one-line summary of what it did.
func RotateNativeJournalDir(dir NativeJournalDir, archive string) (string, error) {
	pending, err := dir.ReadTemp()
	hasPending := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	journal, err := dir.OpenJournal()
	if errors.Is(err, os.ErrNotExist) {
		if !hasPending {
			return "", errors.New("native-jobs.jsonl is missing and no rotation is pending")
		}
		// The journal was archived; the successor was complete before that.
		jobs, retired, err := readNativeJournal(bytes.NewReader(pending))
		if err != nil || len(jobs) > 0 {
			return "", errors.New("native-jobs.jsonl is missing and native-jobs.rotate.tmp is not a complete successor; keep both and the archives, and ask for help")
		}
		if err := dir.InstallTemp(); err != nil {
			return "", err
		}
		return fmt.Sprintf("resumed: retired %d request keys", len(retired)), nil
	}
	if err != nil {
		return "", err
	}
	defer journal.Close()
	var next bytes.Buffer
	n, err := RotateNativeScriptJournal(journal, &next)
	if err != nil {
		return "", err
	}
	if hasPending && !nativeLinesWithin(pending, next.String()) {
		return "", errors.New("native script journal rotation refused: native-jobs.rotate.tmp holds request keys that native-jobs.jsonl does not; keep both files and ask for help")
	}
	if err := dir.WriteTemp(next.Bytes()); err != nil {
		return "", err
	}
	if err := journal.ArchiveAs(archive); err != nil {
		return "", err
	}
	if err := dir.InstallTemp(); err != nil {
		return "", err
	}
	return fmt.Sprintf("archived %s, retired %d request keys", archive, n), nil
}

// nativeLinesWithin reports whether every complete line of pending is a
// retired_key line of next. A trailing partial line is what an interrupted
// write leaves and carries nothing.
func nativeLinesWithin(pending []byte, next string) bool {
	lines := strings.Split(string(pending), "\n")
	have := make(map[string]bool)
	for _, line := range strings.Split(next, "\n") {
		have[line] = true
	}
	for _, line := range lines[:len(lines)-1] {
		if _, ok := parseNativeRetired([]byte(line)); !ok || !have[line] {
			return false
		}
	}
	return true
}
