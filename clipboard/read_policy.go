// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package clipboard

import (
	"errors"
	"time"
)

type clipboardKind int

const (
	clipboardText clipboardKind = iota
	clipboardEmpty
	clipboardNonText
)

// classifyClipboard decides whether an opened Windows clipboard snapshot holds
// Unicode text, is empty (zero formats), holds only non-text formats, or
// failed to enumerate. enumErr must already normalize ERROR_SUCCESS to nil.
func classifyClipboard(hasUnicodeText bool, firstFormat uintptr, enumErr error) (clipboardKind, error) {
	if hasUnicodeText {
		return clipboardText, nil
	}
	if firstFormat != 0 {
		return clipboardNonText, nil
	}
	if enumErr != nil {
		return clipboardEmpty, enumErr
	}
	return clipboardEmpty, nil
}

// readTimeout bounds how long retryRead retries a failed read.
var readTimeout = time.Second

// retryRead retries a clipboard read until it succeeds, reports ErrNotText, or
// readTimeout elapses. Non-text content is not transient and stops immediately.
func retryRead(read func() (string, error)) (string, error) {
	limit := time.Now().Add(readTimeout)
	for {
		text, err := read()
		if err == nil || errors.Is(err, ErrNotText) || time.Now().After(limit) {
			return text, err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// readAllFrom preserves ReadAll's legacy contract by folding ErrNotText into
// "", nil while forwarding empty, text, and non-ErrNotText errors unchanged.
func readAllFrom(read func() (string, error)) (string, error) {
	text, err := read()
	if errors.Is(err, ErrNotText) {
		return "", nil
	}
	return text, err
}
