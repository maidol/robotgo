// Copyright 2013 @atotto. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

/*
Package clipboard read/write on clipboard
*/
package clipboard

import "errors"

// ErrNotText is returned by ReadText when the clipboard holds non-text data
// (such as an image or copied files) without a text representation.
var ErrNotText = errors.New("clipboard: content is not text")

// ReadAll read string from clipboard
func ReadAll() (string, error) {
	return readAll()
}

// ReadText reads text from the clipboard. Unlike ReadAll, on Windows, macOS,
// and Linux (Wayland wl-paste, X11 xclip, WSL, and conservatively X11 xsel),
// it returns ErrNotText when the clipboard holds non-text data without a text
// representation instead of "", nil.
func ReadText() (string, error) {
	return readText()
}

// WriteAll write string to clipboard
func WriteAll(text string) error {
	return writeAll(text)
}

// Unsupported might be set true during clipboard init,
// to help callers decide whether or not to
// offer clipboard options.
var Unsupported bool
