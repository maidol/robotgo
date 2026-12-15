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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// cleanupMarker is written by the service into a run directory once the run
// has a final status other than outcome_unknown and the directory is about to
// be removed. A directory that carries it is finished and safe to delete.
const cleanupMarker = "cleanup-ok"

// settleNativeStatus turns a finished run into outcome_unknown when it was
// interrupted or the workspace stopped being ready, even if the script itself
// returned. Such a run keeps its directory.
func settleNativeStatus(status string, interrupted bool) string {
	if status != "not_started" && interrupted {
		return "outcome_unknown"
	}
	return status
}

// CleanupFailedLine is the log line for a run directory that could not be
// removed. dir is the directory name only; reason holds no path.
func CleanupFailedLine(dir, reason string) string {
	return fmt.Sprintf("robotgo-mcp: ego_script_cleanup_failed dir=%q reason=%s", dir, reason)
}

// runCleaner removes finished run directories and reports failures.
type runCleaner struct {
	remove      func(dir string) error
	writeMarker func(dir string) error
	logf        func(dir, reason string)
}

func newRunCleaner(logf func(dir, reason string)) runCleaner {
	return runCleaner{
		remove: os.RemoveAll,
		writeMarker: func(dir string) error {
			return os.WriteFile(filepath.Join(dir, cleanupMarker), nil, 0600)
		},
		logf: logf,
	}
}

// finish handles a run directory once its final status is known. An
// outcome_unknown run is left alone: no marker, no removal. Otherwise the
// marker goes in first (best effort), then the directory is removed; a failed
// removal is logged and never changes the run's result.
func (c runCleaner) finish(dir, status string) {
	if status == "outcome_unknown" {
		return
	}
	_ = c.writeMarker(dir)
	if err := c.remove(dir); err != nil && c.logf != nil {
		c.logf(filepath.Base(dir), cleanupReason(err))
	}
}

// cleanupReason is the operating-system cause of a failed removal, without the
// path the error carries (a path can hold the Windows user name).
func cleanupReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Err != nil {
		return pe.Err.Error()
	}
	return "unknown"
}
