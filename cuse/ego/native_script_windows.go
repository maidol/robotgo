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
	"net/url"
	"path/filepath"
	"strconv"
)

// runWindowsNativeScript invokes Ego directly, never through a shell. Only
// the local path of the staged wrapper goes in the expression, not user code.
func runWindowsNativeScript(ctx context.Context, cli, dir string) nativeExecution {
	volume := filepath.VolumeName(dir)
	if len(volume) != 2 || volume[1] != ':' || !filepath.IsAbs(dir) {
		return nativeExecution{Status: "not_started", NotStartedReason: "invalid_path"}
	}
	module := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(filepath.Join(dir, "run.mjs"))}
	return launchNativeScript(ctx, cli, []string{"nodejs", "-e", "await import(" + strconv.Quote(module.String()) + ");"}, dir)
}
