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
)

// stageFile is the file in a bridge run's private directory that the script
// appends its stage marks to.
const stageFile = "stages.log"

// readStageLog returns the valid marks of dir's stage file. A missing,
// unreadable or non-regular file is the same as no marks: timing is evidence
// about a run and must never decide its outcome.
func readStageLog(dir string) []stageMark {
	path := filepath.Join(dir, stageFile)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxStageBytes))
	if err != nil {
		return nil
	}
	return parseStageLog(b)
}

// stageRuns collects one sink per bridge run of a call, in the order the runs
// started, so the call can audit them together after its own final row.
type stageRuns struct{ sinks []*stageSink }

// next returns a context for the next bridge run of the call.
func (r *stageRuns) next(ctx context.Context) context.Context {
	s := &stageSink{}
	r.sinks = append(r.sinks, s)
	return withStageSink(ctx, s)
}

// record audits the runs that finished, numbered from 1.
func (r *stageRuns) record(g Guard, operation string) {
	for i, s := range r.sinks {
		recordStages(g, operation, i+1, s)
	}
}
