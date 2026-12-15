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
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

var runDirName = regexp.MustCompile(`^ego-[0-9a-f]{32}$`)

// scanWalkLimit bounds how many entries the startup scan counts per kept
// directory, so a large leftover cannot slow startup.
const scanWalkLimit = 1000

// workspaceScan is what the startup scan found. Only directories this service
// named (ego-<32 hex>) are ever counted; everything else is ignored.
type workspaceScan struct {
	Removed, Failed, Kept int
	KeptBytes             int64
}

// Line is the one startup line for the scan.
func (s workspaceScan) Line() string {
	return fmt.Sprintf("robotgo-mcp: ego_script_workspace_scan removed=%d kept_unfinished=%d kept_unfinished_bytes=%d failed=%d",
		s.Removed, s.Kept, s.KeptBytes, s.Failed)
}

// scanWorkspace removes run directories that carry the cleanup marker: a
// finished run whose removal failed earlier. A directory without the marker
// (an outcome_unknown run, an interrupted run, anything older) is kept and
// counted. Names that do not match, files, links and reparse points are not
// touched. It must run before any script starts.
func scanWorkspace(root string, c runCleaner) workspaceScan {
	var s workspaceScan
	entries, err := os.ReadDir(root)
	if err != nil {
		return s
	}
	for _, e := range entries {
		if !runDirName.MatchString(e.Name()) {
			continue
		}
		dir := filepath.Join(root, e.Name())
		info, err := os.Lstat(dir)
		if err != nil || info.Mode()&fs.ModeType != fs.ModeDir {
			continue
		}
		if m, err := os.Lstat(filepath.Join(dir, cleanupMarker)); err == nil && m.Mode().IsRegular() {
			if err := c.remove(dir); err != nil {
				s.Failed++
				if c.logf != nil {
					c.logf(e.Name(), cleanupReason(err))
				}
				continue
			}
			s.Removed++
			continue
		}
		s.Kept++
		s.KeptBytes += dirBytes(dir)
	}
	return s
}

// dirBytes sums file sizes under dir, looking at no more than scanWalkLimit entries.
func dirBytes(dir string) int64 {
	var total int64
	seen := 0
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if seen++; seen > scanWalkLimit {
			return fs.SkipAll
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
