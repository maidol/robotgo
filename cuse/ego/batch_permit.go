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
	"errors"
	"os"
	"path/filepath"
)

// This error is local proof, never decoded from a bridge record.
var errBatchRevoked = errors.New("ego: deadline revoked batch write permit")

func withBatchPermit(ctx context.Context, dir string, run func() (bridgeRecord, error)) (bridgeRecord, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return bridgeRecord{}, err
	}
	defer root.Close()
	if err := writeSpaceFile(root, "write.ready", nil); err != nil {
		return bridgeRecord{}, err
	}
	// Same-directory moves consume the same source, which is never recreated.
	// Absence (including directory cleanup) is not proof of revocation.
	revoke := func() bool {
		return errors.Is(ctx.Err(), context.DeadlineExceeded) && os.Rename(filepath.Join(dir, "write.ready"), filepath.Join(dir, "write.revoked")) == nil
	}
	done := make(chan bool, 1)
	stop := context.AfterFunc(ctx, func() { done <- revoke() })
	record, err := run()
	var revoked bool
	if stop() {
		revoked = revoke()
	} else {
		revoked = <-done
	}
	if revoked && (err == nil || errors.Is(err, context.DeadlineExceeded)) {
		return bridgeRecord{}, errBatchRevoked
	}
	return record, err
}
