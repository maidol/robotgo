// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package ego

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func runFixedBridgeRead(ctx context.Context, exe, parent string, binding Binding) (bridgeRecord, error) {
	record, err := runFixedBridge(ctx, exe, parent, func(dir string) error {
		return stageBridgeRead(dir, binding)
	})
	if err == nil && record.Status == "ok" {
		_, err = observedPage(binding, record)
	}
	if err != nil {
		return bridgeRecord{}, err
	}
	return record, nil
}

// WindowsRunner speaks only the fixed bridge protocol. Its paths are chosen by
// local startup configuration, never by an MCP request.
type WindowsRunner struct {
	CLI, StateDir, StopPath string
}

var _ Runner = WindowsRunner{}

func (r WindowsRunner) Inspect(ctx context.Context, binding Binding) (Page, error) {
	record, err := runFixedBridgeRead(ctx, r.CLI, r.StateDir, binding)
	if err != nil {
		return Page{}, err
	}
	return observedPage(binding, record)
}

func (r WindowsRunner) Dispatch(ctx context.Context, page Page, control Control, req Request) error {
	record, err := runFixedBridgeWrite(ctx, r.CLI, r.StateDir, r.StopPath, page, control, req)
	if err != nil {
		return err
	}
	if record.Status != "ok" {
		return errBridgeRecord // The controller conservatively keeps the pending marker.
	}
	return nil
}

func (WindowsRunner) ConfirmIdle(context.Context, Binding) (bool, error) {
	// Ego does not provide a browser-level completion fence for an abandoned call.
	return false, nil
}

// runFixedBridgeWrite stages data from the verified page, locally selected
// control, and configured STOP path. Only an exact status-only record may be
// accepted; the caller must treat process and protocol failures as uncertain.
func runFixedBridgeWrite(ctx context.Context, exe, parent, stopPath string, page Page, control Control, req Request) (bridgeRecord, error) {
	record, err := runFixedBridge(ctx, exe, parent, func(dir string) error {
		return stageBridgeWrite(dir, stopPath, page, control, req)
	})
	if err != nil {
		return bridgeRecord{}, err
	}
	if record.Values != nil {
		return bridgeRecord{}, errBridgeRecord
	}
	return record, nil
}

func runFixedBridge(ctx context.Context, exe, parent string, stage func(string) error) (record bridgeRecord, err error) {
	return runFixedBridgeWithOutput(ctx, exe, parent, false, stage, nil)
}

func runFixedBridgeWithOutput(ctx context.Context, exe, parent string, batchWrite bool, stage func(string) error, output func(string, bridgeRecord) error) (record bridgeRecord, err error) {
	stageSinkFrom(ctx).begin(time.Now())
	dir, err := newPrivateBridgeDir(parent)
	if err != nil {
		return bridgeRecord{}, err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(dir); cleanupErr != nil && (err == nil || err == errBatchRevoked) {
			record, err = bridgeRecord{}, errBridgeRequest
		}
	}()
	if err := stage(dir); err != nil {
		return bridgeRecord{}, err
	}
	args, err := fixedBridgeArgs(dir)
	if err != nil {
		return bridgeRecord{}, err
	}
	run := func() (bridgeRecord, error) { return runBridgeProcess(ctx, exe, args, dir) }
	if batchWrite {
		record, err = withBatchPermit(ctx, dir, run)
	} else {
		record, err = run()
	}
	if err != nil {
		return bridgeRecord{}, err
	}
	for _, name := range []string{"request.json", "inflight.json"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			return bridgeRecord{}, errBridgeRequest
		}
	}
	if output != nil {
		if err := output(dir, record); err != nil {
			return bridgeRecord{}, err
		}
	}
	return record, nil
}

// Ego's Node runtime can resolve a local file URI independently of its working
// directory. Only the path of our embedded script enters this expression.
func fixedBridgeArgs(dir string) ([]string, error) {
	volume := filepath.VolumeName(dir)
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(dir) {
		return nil, errBridgeRequest
	}
	module := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(filepath.Join(dir, "bridge.mjs"))}
	return []string{"nodejs", "-e", "await import(" + strconv.Quote(module.String()) + ");"}, nil
}

func newPrivateBridgeDir(parent string) (string, error) {
	if !filepath.IsAbs(parent) {
		return "", errBridgeRequest
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", errBridgeRequest
	}
	sid := user.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		return "", errBridgeRequest
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", errBridgeRequest
	}
	dir := filepath.Join(parent, "ego-"+hex.EncodeToString(nonce[:]))
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "", errBridgeRequest
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if err := windows.CreateDirectory(path, &sa); err != nil {
		return "", errBridgeRequest
	}
	return dir, nil
}
