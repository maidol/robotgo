//go:build windows
// +build windows

// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/COPYRIGHT
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	observedEgoHost = "6bfda2d257a5c240198ae334eb74c7c9d5176494835243f7f10d04efd092f2a8"
	observedEgoCLI  = "7bd90e2678f3deb96b926d48da190e070dc7ed69026911aeca1f515a8ccdbc0c"
)

type egoHostInventory struct {
	hosts, launchers, unverified int
	scanFailed                   bool
}

func (i egoHostInventory) observation() string {
	switch {
	case i.scanFailed || i.unverified != 0:
		return "inconclusive"
	case i.hosts != 0 || i.launchers != 0:
		return "candidates_present"
	default:
		return "no_candidates_observed"
	}
}

func egoHostCandidate(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	return name == "ego" || strings.HasPrefix(name, "ego-") || strings.HasPrefix(name, "ego_") || strings.HasPrefix(name, "ego.")
}

// This is a diagnostic snapshot, not proof of quiescence. In particular,
// enumeration by observed image names cannot rule out other runtime images.
func inspectEgoHosts() string {
	i := scanEgoHosts()
	return fmt.Sprintf("ego_hosts=%s matching_hosts=%d matching_launchers=%d unverified_candidates=%d", i.observation(), i.hosts, i.launchers, i.unverified)
}

func scanEgoHosts() egoHostInventory {
	var i egoHostInventory
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		i.scanFailed = true
		return i
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	hashes := make(map[string]string)
	for err := windows.Process32First(snapshot, &entry); ; err = windows.Process32Next(snapshot, &entry) {
		if err != nil {
			i.scanFailed = !errors.Is(err, windows.ERROR_NO_MORE_FILES)
			return i
		}
		name := windows.UTF16ToString(entry.ExeFile[:])
		if !egoHostCandidate(name) {
			continue
		}
		switch identifyEgoCandidate(entry.ProcessID, name, hashes) {
		case observedEgoHost:
			i.hosts++
		case observedEgoCLI:
			i.launchers++
		default:
			i.unverified++
		}
	}
}

func identifyEgoCandidate(pid uint32, name string, hashes map[string]string) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	var session uint32
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil || created.Nanoseconds() <= 0 ||
		windows.ProcessIdToSessionId(pid, &session) != nil {
		return ""
	}
	var image [32768]uint16
	n := uint32(len(image))
	if windows.QueryFullProcessImageName(h, 0, &image[0], &n) != nil || n == 0 || n >= uint32(len(image)) {
		return ""
	}
	path := windows.UTF16ToString(image[:n])
	if !strings.EqualFold(filepath.Base(path), name) || !localEgoPath(path) {
		return ""
	}
	digest, ok := hashes[path]
	if !ok {
		digest = egoImageHash(path)
		hashes[path] = digest
	}
	if state, err := windows.WaitForSingleObject(h, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		return ""
	}
	return digest
}

func egoImageHash(path string) string {
	const limit = 512 << 20
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return ""
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, limit+1))
	if err != nil || n != info.Size() {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
