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
	"fmt"
	"testing"
	"time"
)

func TestClassifyClipboard(t *testing.T) {
	errNotOpen := errors.New("clipboard not open")

	cases := []struct {
		name           string
		hasUnicodeText bool
		firstFormat    uintptr
		enumErr        error
		wantKind       clipboardKind
		wantErr        error
	}{
		{
			name:           "text_only",
			hasUnicodeText: true,
			firstFormat:    0,
			enumErr:        nil,
			wantKind:       clipboardText,
		},
		{
			name:           "text_and_image",
			hasUnicodeText: true,
			firstFormat:    8, // CF_DIB alongside CF_UNICODETEXT
			enumErr:        nil,
			wantKind:       clipboardText,
		},
		{
			name:           "empty",
			hasUnicodeText: false,
			firstFormat:    0,
			enumErr:        nil,
			wantKind:       clipboardEmpty,
		},
		{
			name:           "non_text",
			hasUnicodeText: false,
			firstFormat:    8, // CF_DIB without CF_UNICODETEXT
			enumErr:        nil,
			wantKind:       clipboardNonText,
		},
		{
			name:           "enum_error",
			hasUnicodeText: false,
			firstFormat:    0,
			enumErr:        errNotOpen,
			wantKind:       clipboardEmpty,
			wantErr:        errNotOpen,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotKind, err := classifyClipboard(tc.hasUnicodeText, tc.firstFormat, tc.enumErr)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("classifyClipboard err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("classifyClipboard unexpected err = %v", err)
			}
			if gotKind != tc.wantKind {
				t.Fatalf("classifyClipboard kind = %v, want %v", gotKind, tc.wantKind)
			}
		})
	}
}

func TestRetryReadStopsImmediatelyOnErrNotText(t *testing.T) {
	old := readTimeout
	readTimeout = 200 * time.Millisecond
	defer func() { readTimeout = old }()

	for _, tc := range []struct {
		name string
		err  error
	}{
		{"direct", ErrNotText},
		{"wrapped", fmt.Errorf("readOnce: %w", ErrNotText)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			start := time.Now()
			text, err := retryRead(func() (string, error) {
				calls++
				return "", tc.err
			})
			elapsed := time.Since(start)
			if !errors.Is(err, ErrNotText) || text != "" {
				t.Fatalf("retryRead = (%q, %v), want (\"\", ErrNotText)", text, err)
			}
			if calls != 1 {
				t.Fatalf("retryRead called %d times on ErrNotText, want 1", calls)
			}
			if elapsed >= 100*time.Millisecond {
				t.Fatalf("retryRead waited %v on ErrNotText, want immediate return", elapsed)
			}
		})
	}
}

func TestRetryReadTransientPolicy(t *testing.T) {
	transient := errors.New("temporary clipboard lock")
	calls := 0
	text, err := retryRead(func() (string, error) {
		calls++
		if calls < 3 {
			return "", transient
		}
		return "ok", nil
	})
	if err != nil || text != "ok" || calls != 3 {
		t.Fatalf("retryRead = (%q, %v) after %d calls, want (\"ok\", nil) after 3", text, err, calls)
	}
}

func TestRetryReadTimeoutPolicy(t *testing.T) {
	old := readTimeout
	readTimeout = 30 * time.Millisecond
	defer func() { readTimeout = old }()

	transient := errors.New("persistent clipboard lock")
	calls := 0
	_, err := retryRead(func() (string, error) {
		calls++
		return "", transient
	})
	if !errors.Is(err, transient) || calls < 2 {
		t.Fatalf("retryRead = %v after %d calls, want %v after >=2 calls", err, calls, transient)
	}
}

func TestReadAllFrom(t *testing.T) {
	otherErr := errors.New("open failed")

	cases := []struct {
		name     string
		readText string
		readErr  error
		wantText string
		wantErr  error
	}{
		{"text", "hello", nil, "hello", nil},
		{"empty", "", nil, "", nil},
		{"non_text", "", ErrNotText, "", nil},
		{"wrapped_non_text", "", fmt.Errorf("win: %w", ErrNotText), "", nil},
		{"other_error", "", otherErr, "", otherErr},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readAllFrom(func() (string, error) {
				return tc.readText, tc.readErr
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("readAllFrom err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.wantText {
				t.Fatalf("readAllFrom text = %q, want %q", got, tc.wantText)
			}
		})
	}
}
