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

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/go-vgo/robotgo/cuse/ego"
	"golang.org/x/sys/windows"
)

// rotateEgoScriptJournal archives native-jobs.jsonl in the Ego state
// directory and installs its successor. The service must be stopped.
func rotateEgoScriptJournal(deps Dependencies) (string, error) {
	state, err := openEgoRecoveryState(deps)
	if err != nil {
		return "", err
	}
	defer state.Close()
	archive := "native-jobs." + time.Now().UTC().Format("20060102T150405Z") + ".jsonl"
	return ego.RotateNativeJournalDir(egoJournalDir{state.Name()}, archive)
}

type egoJournalDir struct{ dir string }

type egoLockedJournal struct {
	*os.File
	dir string
}

func (d egoJournalDir) journal() string { return filepath.Join(d.dir, "native-jobs.jsonl") }
func (d egoJournalDir) temp() string    { return filepath.Join(d.dir, egoJournalTemp) }

// OpenJournal reads without sharing writes, which keeps the service out.
func (d egoJournalDir) OpenJournal() (ego.NativeLockedJournal, error) {
	f, err := openEgoScriptJournalHandle(d.journal(), false, windows.GENERIC_READ)
	if err != nil {
		if _, statErr := os.Lstat(d.journal()); errors.Is(statErr, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	return egoLockedJournal{f, d.dir}, nil
}

func (d egoJournalDir) ReadTemp() ([]byte, error) { return os.ReadFile(d.temp()) }

func (d egoJournalDir) WriteTemp(data []byte) error {
	f, err := os.OpenFile(d.temp(), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func (d egoJournalDir) InstallTemp() error { return egoMoveNoReplace(d.temp(), d.journal()) }

// ArchiveAs closes the handle first: Windows cannot rename a file this
// process holds open without delete sharing.
func (j egoLockedJournal) ArchiveAs(name string) error {
	if err := j.File.Close(); err != nil {
		return err
	}
	return egoMoveNoReplace(filepath.Join(j.dir, "native-jobs.jsonl"), filepath.Join(j.dir, name))
}

// Close tolerates the handle ArchiveAs already closed.
func (j egoLockedJournal) Close() error {
	if err := j.File.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		return err
	}
	return nil
}

func egoMoveNoReplace(from, to string) error {
	src, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(src, dst, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}
