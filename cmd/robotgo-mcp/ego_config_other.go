// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

//go:build !windows
// +build !windows

package main

import (
	"os"

	"github.com/go-vgo/robotgo/cuse/ego"
)

func prepareEgo(*config, Dependencies) (ego.Runner, *os.File, error) {
	return nil, nil, errEgoBinding
}

func readEgoBinding(string) (egoBinding, error) { return egoBinding{}, errEgoBinding }
func isEgoCLI(string) bool                      { return false }
