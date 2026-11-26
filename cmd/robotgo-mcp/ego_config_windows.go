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
	"debug/pe"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/go-vgo/robotgo/cuse/ego"
	"golang.org/x/sys/windows"
)

var (
	errEgoCLI   = errors.New("robotgo-mcp: Ego CLI must be a local native ego-browser.exe")
	errEgoState = errors.New("robotgo-mcp: Ego state directory is unavailable or not private")
)

func prepareEgo(cfg *config, deps Dependencies) (egoSpaceRunner, *os.File, error) {
	base, err := deps.UserConfigDir()
	if err != nil || !localEgoPath(filepath.FromSlash(base)) {
		return nil, nil, errEgoState
	}
	stopPath, err := filepath.Abs(cfg.stopFile)
	if err != nil || !localEgoPath(stopPath) {
		return nil, nil, errors.New("robotgo-mcp: Ego requires a local STOP path")
	}
	cli := deps.Getenv("ROBOTGO_EGO_CLI")
	if cli == "" {
		cli, err = exec.LookPath("ego-browser.exe")
		if err != nil {
			return nil, nil, errEgoCLI
		}
		cli, err = canonicalDiscoveredEgoCLI(cli)
		if err != nil {
			return nil, nil, errEgoCLI
		}
	}
	if !isEgoCLI(cli) {
		return nil, nil, errEgoCLI
	}
	state, err := openEgoState(filepath.Join(base, "robotgo-mcp-ego-space"))
	if err != nil {
		return nil, nil, err
	}
	cfg.stopFile = stopPath
	return ego.WindowsRunner{CLI: filepath.FromSlash(cli), StateDir: state.Name(), StopPath: stopPath}, state, nil
}

// Open a stable, account-private directory and hold it without delete sharing
// while serving. Never repair the ACL or replace an existing directory.
func openEgoState(path string) (*os.File, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || !localEgoPath(path) {
		return nil, errEgoState
	}
	sid := user.User.Sid
	sd, err := windows.SecurityDescriptorFromString("O:" + sid.String() + "D:P(A;OICI;FA;;;" + sid.String() + ")")
	if err != nil {
		return nil, errEgoState
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, errEgoState
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if err := windows.CreateDirectory(name, &sa); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, errEgoState
	}
	return openExistingEgoState(path)
}

func openExistingEgoState(path string) (*os.File, error) {
	if !localEgoPath(path) {
		return nil, errEgoState
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, errEgoState
	}
	h, err := windows.CreateFile(name, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, errEgoState
	}
	if !exactEgoPath(h, path, true) || !privateEgoState(h) {
		windows.CloseHandle(h)
		return nil, errEgoState
	}
	return os.NewFile(uintptr(h), path), nil
}

// Resolve a regular PATH entry's ancestor path, but never an executable alias
// or reparse point. The resulting native executable is validated separately.
func canonicalDiscoveredEgoCLI(path string) (string, error) {
	path = filepath.FromSlash(path)
	if !localEgoPath(path) {
		return "", errEgoCLI
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", errEgoCLI
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", errEgoCLI
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		return "", errEgoCLI
	}
	var resolved [32768]uint16
	n, err := windows.GetFinalPathNameByHandle(h, &resolved[0], uint32(len(resolved)), 0)
	if err != nil || n >= uint32(len(resolved)) {
		return "", errEgoCLI
	}
	path, ok := strings.CutPrefix(windows.UTF16ToString(resolved[:n]), `\\?\`)
	if !ok || !localEgoPath(path) {
		return "", errEgoCLI
	}
	return path, nil
}

func isEgoCLI(path string) bool {
	if !strings.EqualFold(filepath.Base(path), "ego-browser.exe") {
		return false
	}
	f, err := openEgoLocalFile(path)
	if err != nil {
		return false
	}
	defer f.Close()
	p, err := pe.NewFile(f)
	return err == nil && p.OptionalHeader != nil && p.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE != 0 && p.Characteristics&pe.IMAGE_FILE_DLL == 0
}

func localEgoPath(path string) bool {
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(path) || strings.Contains(path[2:], ":") || filepath.Clean(path) != path {
		return false
	}
	root, err := windows.UTF16PtrFromString(volume + `\`)
	const driveFixed = 3 // DRIVE_FIXED
	return err == nil && windows.GetDriveType(root) == driveFixed
}

// Check the opened handle, not a separately resolved path. No UNC paths,
// alternate streams, reparse redirects, or write/delete sharing.
func openEgoLocalFile(path string) (*os.File, error) {
	path = filepath.FromSlash(path)
	if !localEgoPath(path) {
		return nil, errEgoCLI
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, errEgoCLI
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, errEgoCLI
	}
	if !exactEgoPath(h, path, false) {
		windows.CloseHandle(h)
		return nil, errEgoCLI
	}
	return os.NewFile(uintptr(h), path), nil
}

func exactEgoPath(h windows.Handle, path string, directory bool) bool {
	var info windows.ByHandleFileInformation
	var resolved [32768]uint16
	n, resolveErr := windows.GetFinalPathNameByHandle(h, &resolved[0], uint32(len(resolved)), 0)
	kind, kindErr := windows.GetFileType(h)
	return resolveErr == nil && n < uint32(len(resolved)) && strings.EqualFold(windows.UTF16ToString(resolved[:n]), `\\?\`+path) &&
		kindErr == nil && kind == windows.FILE_TYPE_DISK && windows.GetFileInformationByHandle(h, &info) == nil &&
		info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 &&
		(info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) == directory
}

func privateEgoState(h windows.Handle) bool {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, ownerErr := sd.Owner()
	dacl, _, aclErr := sd.DACL()
	control, _, controlErr := sd.Control()
	if ownerErr != nil || owner == nil || !owner.Equals(user.User.Sid) || aclErr != nil || dacl == nil || dacl.AceCount != 1 ||
		controlErr != nil || control&windows.SE_DACL_PROTECTED == 0 {
		return false
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if windows.GetAce(dacl, 0, &ace) != nil || ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
		return false
	}
	sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
	const fileAllAccess = 0x1f01ff // FILE_ALL_ACCESS, SDDL FA
	return sid.Equals(user.User.Sid) && ace.Header.AceFlags == windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE && ace.Mask == fileAllAccess
}
