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
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

// A bridge whose program is gone reports cli_missing and still counts as a
// bridge exit for the stage log.
func TestRunBridgeProcessMissingProgram(t *testing.T) {
	dir := t.TempDir()
	_, err := runBridgeProcess(t.Context(), filepath.Join(dir, "missing", "ego-browser.exe"), nil, dir)
	var launch launchError
	if !errors.As(err, &launch) || launch.reason != "cli_missing" || !errors.Is(err, errBridgeExit) {
		t.Fatalf("err = %v", err)
	}
}

// A task directory that is not a local absolute path is invalid_path.
func TestWindowsNativeScriptInvalidPath(t *testing.T) {
	got := runWindowsNativeScript(t.Context(), `C:\Ego\ego-browser.exe`, "relative")
	if want := (nativeExecution{Status: "not_started", NotStartedReason: "invalid_path"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}
