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
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-vgo/robotgo/cuse/ego"
	"golang.org/x/sys/windows"
)

func prepareEgoScript(ctx context.Context, cfg config, deps Dependencies, runner egoSpaceRunner, stderr io.Writer) (http.Handler, func(), error) {
	r, ok := runner.(ego.WindowsRunner)
	if !ok {
		return nil, nil, errEgoState
	}
	raw := filepath.FromSlash(deps.Getenv("ROBOTGO_EGO_SCRIPT_WORKSPACE"))
	workspace, err := openEgoScriptWorkspace(raw, r.StateDir)
	if err != nil {
		return nil, nil, err
	}
	journal, err := openEgoScriptJournal(filepath.Join(r.StateDir, "native-jobs.jsonl"), cfg.initScriptJournal)
	if err != nil {
		workspace.Close()
		return nil, nil, err
	}
	stop := egoActionGuard{stopPath: cfg.stopFile}
	check := ego.NewWorkspaceCheck(stop.Stopped, func() (uint64, error) {
		free, _, err := workspaceSpace(raw)
		return free, err
	})
	ready := func() bool { return check() == nil }
	tasks, wait, err := ego.OpenWindowsNativeService(ctx, r.CLI, journal, workspace.Name(), cfg.egoScriptResultTTL, ready, check, func(jobID, decision, reason string) {
		fmt.Fprintf(stderr, "robotgo-mcp: ego_script_startup_recovery job_id=%q decision=%s reason=%s\n", jobID, decision, reason)
	}, func(dir, reason string) {
		fmt.Fprintln(stderr, ego.CleanupFailedLine(dir, reason))
	}, func(line string) {
		fmt.Fprintln(stderr, line)
	})
	if err != nil {
		journal.Close()
		workspace.Close()
		return nil, nil, err
	}
	return newEgoScriptHandler(tasks), func() { wait(); journal.Close(); workspace.Close() }, nil
}

func openEgoScriptWorkspace(path, state string) (*os.File, error) {
	const setting = "robotgo-mcp: ROBOTGO_EGO_SCRIPT_WORKSPACE"
	if path == "" {
		return nil, errors.New(setting + " is not set")
	}
	if !localEgoPath(path) {
		return nil, errors.New(setting + " must be an absolute path on a local fixed drive")
	}
	if filepath.Dir(path) == path {
		return nil, errors.New(setting + " must be a subdirectory, not the drive root")
	}
	const sameVolume = setting + " must be on a different volume from the Ego state directory"
	if strings.EqualFold(filepath.VolumeName(path), filepath.VolumeName(state)) {
		return nil, errors.New(sameVolume)
	}
	stateVolume, err := scriptVolumeID(state)
	if err != nil {
		return nil, errors.New(setting + ": cannot identify the Ego state volume")
	}
	workspaceVolume, err := scriptVolumeID(path)
	if err != nil {
		return nil, errors.New(setting + ": cannot identify the workspace volume")
	}
	if strings.EqualFold(stateVolume, workspaceVolume) {
		return nil, errors.New(sameVolume)
	}
	_, size, err := workspaceSpace(path)
	if err != nil {
		return nil, errors.New(setting + ": cannot read the workspace volume capacity")
	}
	if err := validateEgoScriptWorkspaceCapacity(size); err != nil {
		return nil, err
	}
	workspace, err := openEgoState(path)
	if err != nil {
		return nil, errors.New(setting + ": cannot open or create a private workspace directory; check the parent directory, ACL, and reparse points")
	}
	return workspace, nil
}

const (
	egoScriptWorkspaceMinBytes uint64 = 64 << 20
	egoScriptWorkspaceMaxBytes uint64 = 10 << 30
)

func validateEgoScriptWorkspaceCapacity(size uint64) error {
	const setting = "robotgo-mcp: ROBOTGO_EGO_SCRIPT_WORKSPACE"
	if size < egoScriptWorkspaceMinBytes || size > egoScriptWorkspaceMaxBytes {
		return fmt.Errorf("%s volume capacity must be 64 MiB–10 GiB; measured %.2f MiB", setting, float64(size)/(1<<20))
	}
	return nil
}

func scriptVolumeID(path string) (string, error) {
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	if err != nil {
		return "", err
	}
	var name [128]uint16
	err = windows.GetVolumeNameForVolumeMountPoint(root, &name[0], uint32(len(name)))
	return windows.UTF16ToString(name[:]), err
}

func workspaceSpace(path string) (free, total uint64, err error) {
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	if err != nil {
		return 0, 0, err
	}
	err = windows.GetDiskFreeSpaceEx(root, &free, &total, nil)
	return
}

func openEgoRecoveryState(deps Dependencies) (*os.File, error) {
	base, err := deps.UserConfigDir()
	if err != nil || !localEgoPath(filepath.FromSlash(base)) {
		return nil, errEgoState
	}
	return openExistingEgoState(filepath.Join(base, "robotgo-mcp-ego-space"))
}

func applyEgoScriptRecovery(jobID, effect, reason string, deps Dependencies) error {
	token := windows.GetCurrentProcessToken()
	if !token.IsElevated() {
		return errors.New("robotgo-mcp: recovery apply requires an elevated Windows administrator")
	}
	user, err := token.GetTokenUser()
	if err != nil {
		return errors.New("robotgo-mcp: cannot identify the Windows operator")
	}
	state, err := openEgoRecoveryState(deps)
	if err != nil {
		return err
	}
	defer state.Close()
	journal, err := openEgoScriptJournal(filepath.Join(state.Name(), "native-jobs.jsonl"), false)
	if err != nil {
		return err
	}
	defer journal.Close()
	return ego.ApplyAdministratorNativeRecovery(journal, jobID, user.User.Sid.String(), effect, reason, func() (string, error) {
		observation := scanEgoHosts().observation()
		if observation != "no_candidates_observed" {
			return "", fmt.Errorf("robotgo-mcp: recovery refused: ego_hosts=%s", observation)
		}
		return observation, nil
	})
}

func inspectEgoScriptRecovery(jobID string, deps Dependencies) (string, bool, error) {
	state, err := openEgoRecoveryState(deps)
	if err != nil {
		return "", false, err
	}
	defer state.Close()
	// Windows checks sharing in both directions: a read-only handle that
	// does not share writes excludes the service's write handle.
	journal, err := openEgoScriptJournalHandle(filepath.Join(state.Name(), "native-jobs.jsonl"), false, windows.GENERIC_READ)
	if err != nil {
		return "", false, err
	}
	defer journal.Close()
	return ego.InspectNativeScriptJournal(journal, jobID)
}

// openEgoScriptJournal opens the journal for writing: for the service, with
// or without --init-ego-script-journal, and for recovery apply. None of them
// may run on top of an unfinished rotation; inspect and rotate itself may.
func openEgoScriptJournal(path string, initialize bool) (*os.File, error) {
	if _, err := os.Lstat(filepath.Join(filepath.Dir(path), egoJournalTemp)); err == nil {
		return nil, errors.New("robotgo-mcp: native-jobs.jsonl: a journal rotation was interrupted; stop RobotGo and run robotgo-mcp ego-script-journal rotate to finish it")
	}
	return openEgoScriptJournalHandle(path, initialize, windows.GENERIC_READ|windows.GENERIC_WRITE)
}

func openEgoScriptJournalHandle(path string, initialize bool, access uint32) (*os.File, error) {
	const journal = "robotgo-mcp: native-jobs.jsonl"
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, errors.New(journal + " has an invalid path")
	}
	mode := uint32(windows.OPEN_EXISTING)
	if initialize {
		mode = windows.CREATE_NEW // Do not truncate, replace, or reopen existing state.
	}
	h, err := windows.CreateFile(name, access, windows.FILE_SHARE_READ, nil,
		mode, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		switch {
		case initialize && (errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.ERROR_ALREADY_EXISTS)):
			return nil, errors.New(journal + " already exists; remove --init-ego-script-journal to use the existing journal")
		case !initialize && errors.Is(err, windows.ERROR_FILE_NOT_FOUND):
			return nil, errors.New(journal + " is missing; use --init-ego-script-journal only on first setup, never to replace lost state")
		case errors.Is(err, windows.ERROR_SHARING_VIOLATION):
			return nil, errors.New(journal + " is in use; stop the other instance or writer before starting")
		case errors.Is(err, windows.ERROR_ACCESS_DENIED):
			return nil, errors.New(journal + " access denied; check the startup account and file permissions")
		default:
			return nil, errors.New(journal + " could not be opened")
		}
	}
	var info windows.ByHandleFileInformation
	if !exactEgoPath(h, path, false) || windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 {
		windows.CloseHandle(h)
		return nil, errors.New(journal + " must be a regular local file without links or reparse redirection")
	}
	f := os.NewFile(uintptr(h), path)
	if initialize && f.Sync() != nil {
		f.Close()
		return nil, errors.New(journal + " was created but could not be flushed; check storage before restarting")
	}
	return f, nil
}
