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
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// OpenWindowsNativeService loads a provisioned journal. The caller must hold
// the exclusive journal lock and supply an account-private bounded workspace.
// Close cancels the waiter and waits before the caller releases those handles.
// Results stay readable in memory for resultTTL after a task finishes.
func OpenWindowsNativeService(ctx context.Context, cli string, journal *os.File, workspace string, resultTTL time.Duration, ready func() bool, check func() error, logRecovery func(jobID, decision, reason string), logCleanup func(dir, reason string), logLine func(line string)) (*NativeService, func(), error) {
	records, retired, err := restoreNativeJournalState(journal, logRecovery)
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	cleaner := newRunCleaner(logCleanup)
	// No script runs yet and the journal lock is held, so nothing in the
	// workspace is in use by this service.
	if logLine != nil {
		logLine(scanWorkspace(workspace, cleaner).Line())
	} else {
		scanWorkspace(workspace, cleaner)
	}
	m := restoreNativeJobs(ctx, records, func(ctx context.Context, _, source string) nativeExecution {
		return runNativeWorkspace(ctx, cli, workspace, source, ready, cleaner)
	})
	m.ready, m.check, m.journal, m.resultTTL, m.retired = ready, check, journal, resultTTL, retired
	return &NativeService{jobs: m}, func() {
		cancel()
		m.mu.Lock()
		var done <-chan struct{}
		for _, j := range m.jobs {
			if j.stop != nil {
				done = j.done
				break
			}
		}
		m.mu.Unlock()
		if done != nil {
			<-done
		}
	}, nil
}

func runNativeWorkspace(ctx context.Context, cli, workspace, source string, ready func() bool, cleaner runCleaner) nativeExecution {
	notStarted := nativeExecution{Status: "not_started"}
	if ctx.Err() != nil || !ready() {
		return notStarted
	}
	dir, err := newPrivateBridgeDir(workspace)
	if err != nil {
		return notStarted
	}
	if stageNativeScript(dir, source) != nil || !ready() {
		cleaner.finish(dir, "not_started")
		return notStarted
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !ready() {
					cancel()
					return
				}
			}
		}
	}()
	out := runWindowsNativeScript(ctx, cli, dir)
	if out.Status == "succeeded" || out.Status == "failed" {
		out.artifacts, out.artifactsIncomplete = snapshotWindowsArtifacts(filepath.Join(dir, "artifacts"))
	}
	out.Status = settleNativeStatus(out.Status, ctx.Err() != nil || !ready())
	cleaner.finish(dir, out.Status)
	return out
}

func snapshotWindowsArtifacts(path string) ([]nativeArtifact, bool) {
	dir, err := openNativeSnapshot(path, true)
	if err != nil {
		return nil, true
	}
	defer dir.Close()
	entries, err := dir.ReadDir(17)
	if err != nil && err != io.EOF {
		return nil, true
	}
	incomplete := len(entries) > 16
	var artifacts []nativeArtifact
	remaining := nativeArtifactLimit
	for _, entry := range entries[:min(len(entries), 16)] {
		name := entry.Name()
		if !filepath.IsLocal(name) || strings.ContainsAny(name, `/\:`) {
			incomplete = true
			continue
		}
		data, ok := readNativeSnapshot(filepath.Join(path, name), remaining)
		if !ok {
			incomplete = true
			continue
		}
		artifacts = append(artifacts, newNativeArtifact(name, data))
		remaining -= len(data)
	}
	return artifacts, incomplete
}

func readNativeSnapshot(path string, remaining int) ([]byte, bool) {
	f, err := openNativeSnapshot(path, false)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > int64(remaining) {
		return nil, false
	}
	data := make([]byte, int(info.Size()))
	_, err = io.ReadFull(f, data)
	if err != nil {
		return nil, false
	}
	var extra [1]byte
	n, err := f.Read(extra[:])
	return data, n == 0 && err == io.EOF
}

// Deny competing writers and replacement while copying. Verify the opened
// object's path and attributes, including ancestor redirection and hard links.
func openNativeSnapshot(path string, directory bool) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	var resolved [32768]uint16
	n, err := windows.GetFinalPathNameByHandle(h, &resolved[0], uint32(len(resolved)), 0)
	kind, kindErr := windows.GetFileType(h)
	if err != nil || n >= uint32(len(resolved)) || !strings.EqualFold(windows.UTF16ToString(resolved[:n]), `\\?\`+path) ||
		kindErr != nil || kind != windows.FILE_TYPE_DISK || windows.GetFileInformationByHandle(h, &info) != nil ||
		info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory || (!directory && info.NumberOfLinks != 1) {
		windows.CloseHandle(h)
		return nil, os.ErrInvalid
	}
	return os.NewFile(uintptr(h), path), nil
}
