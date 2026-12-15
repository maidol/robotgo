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

import "fmt"

// RefusalPrefix starts the text of every start refusal that names its cause.
// A refusal means no job was recorded and nothing ran.
const RefusalPrefix = "native script refused: "

// nativeMinFree is the free space the workspace volume must keep (free >= it).
const nativeMinFree = 8 << 20

// startRefusal is a start refusal whose text names its cause. It carries no path,
// user name or underlying error text.
type startRefusal string

func (r startRefusal) Error() string { return string(r) }

var (
	errRefuseSpaceUnreadable = startRefusal(RefusalPrefix + "cannot read workspace free space")
	errRefuseStopped         = startRefusal(RefusalPrefix + "stop file present")
	errRefuseStopUnreadable  = startRefusal(RefusalPrefix + "stop file state unreadable")
	errRefuseJobLogFull      = startRefusal(fmt.Sprintf("%sjob log full (%d entries); stop the service, then run: robotgo-mcp.exe ego-script-journal rotate", RefusalPrefix, nativeJobLimit))
)

func refuseLowSpace(free uint64) error {
	return startRefusal(fmt.Sprintf("%sworkspace free space too low (free %.1f MiB, required %d MiB)", RefusalPrefix, float64(free)/(1<<20), nativeMinFree>>20))
}

// NewWorkspaceCheck reports why a native script may not start or keep running:
// nil when it may. It admits exactly what the earlier boolean test admitted: no
// stop file, a readable free-space figure, and free >= 8 MiB.
func NewWorkspaceCheck(stopped func() (bool, error), space func() (free uint64, err error)) func() error {
	return func() error {
		stop, err := stopped()
		if err != nil {
			return errRefuseStopUnreadable
		}
		if stop {
			return errRefuseStopped
		}
		free, err := space()
		if err != nil {
			return errRefuseSpaceUnreadable
		}
		if free < nativeMinFree {
			return refuseLowSpace(free)
		}
		return nil
	}
}
