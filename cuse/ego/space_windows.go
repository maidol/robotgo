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
	"context"
	_ "embed"
	"encoding/hex"
	"errors"
	"image/jpeg"
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed space.mjs
var dedicatedBridge []byte

func bootIdentity() (string, error) {
	// SYSTEM_BOOT_ENVIRONMENT_INFORMATION starts with the current boot GUID.
	const systemBootEnvironmentInformation = 90
	proc := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQuerySystemInformation")
	if proc.Find() != nil {
		return "", errors.New("ego: Windows boot identity unavailable")
	}
	var buf [64]byte
	var size uint32
	status, _, _ := proc.Call(systemBootEnvironmentInformation, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&size)))
	if status != 0 || size < 16 || bytes.Equal(buf[:16], make([]byte, 16)) {
		return "", errors.New("ego: Windows boot identity unavailable")
	}
	return hex.EncodeToString(buf[:16]), nil
}

// Dedicated prepares a Space without invoking Ego until a tool call needs it.
func (r WindowsRunner) Dedicated(guard Guard) (*DedicatedSpace, error) {
	boot, err := bootIdentity()
	if err != nil {
		return nil, err
	}
	return newDedicatedSpace(r.StateDir, boot, guard, r.runSpace), nil
}

// OpenDedicated immediately creates or verifies a dedicated Space.
func (r WindowsRunner) OpenDedicated(ctx context.Context, guard Guard) (*DedicatedSpace, error) {
	boot, err := bootIdentity()
	if err != nil {
		return nil, err
	}
	return openDedicatedSpace(ctx, r.StateDir, boot, guard, r.runSpace)
}

func (r WindowsRunner) runSpace(ctx context.Context, p spacePacket) (SpaceResult, error) {
	p.StopPath = r.StopPath
	// A boot identity is local state and never needed by the bridge.
	p.Boot = ""
	var image []byte
	batchWrite := false
	for _, a := range p.Actions {
		if p.Op == "batch" && a.Action != "read" {
			batchWrite = true
			break
		}
	}
	rec, err := runFixedBridgeWithOutput(ctx, r.CLI, r.StateDir, batchWrite, func(dir string) error {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		if err := writeSpaceFile(root, "space.mjs", dedicatedBridge); err != nil {
			return err
		}
		return stageBridgePacket(dir, struct {
			Mode string `json:"mode"`
			spacePacket
		}{"dedicated", p})
	}, func(dir string, rec bridgeRecord) error {
		if p.Op != "screenshot" || rec.Status != "ok" {
			return nil
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return errBridgeRecord
		}
		defer root.Close()
		f, err := root.Open("screenshot.jpg")
		if err != nil {
			return errBridgeRecord
		}
		defer f.Close()
		const limit = 2 << 20
		image, err = io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil || len(image) > limit {
			return errBridgeRecord
		}
		config, err := jpeg.DecodeConfig(bytes.NewReader(image))
		if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 {
			return errBridgeRecord
		}
		return nil
	})
	if err != nil {
		return SpaceResult{}, err
	}
	out := SpaceResult{Status: rec.Status, Values: rec.Values, Image: image}
	if rec.Status == "denied" {
		out.Reason = denialReason(rec.Reason)
	}
	return out, nil
}
