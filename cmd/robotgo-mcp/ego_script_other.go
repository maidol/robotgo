//go:build !windows
// +build !windows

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
	"io"
	"net/http"
)

func applyEgoScriptRecovery(string, string, string, Dependencies) error {
	return errors.New("robotgo-mcp: Ego script recovery apply requires Windows")
}

func inspectEgoHosts() string { return "ego_hosts=inconclusive" }

func rotateEgoScriptJournal(Dependencies) (string, error) {
	return "", errors.New("requires Windows")
}

func inspectEgoScriptRecovery(string, Dependencies) (string, bool, error) {
	return "", false, errors.New("robotgo-mcp: Ego script recovery inspection requires Windows")
}

func prepareEgoScript(context.Context, config, Dependencies, egoSpaceRunner, io.Writer) (http.Handler, func(), error) {
	return nil, nil, errors.New("robotgo-mcp: Ego native scripts require Windows loopback HTTP")
}
