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
	"reflect"
	"testing"
)

type recordedCall struct {
	args []string
	env  []string
}

func stubRunner(results ...cmdResult) (cmdRunner, *[]recordedCall) {
	var calls []recordedCall
	idx := 0
	run := func(args []string, env []string) cmdResult {
		argsCopy := append([]string(nil), args...)
		var envCopy []string
		if env != nil {
			envCopy = append([]string(nil), env...)
		}
		calls = append(calls, recordedCall{args: argsCopy, env: envCopy})
		if idx >= len(results) {
			return cmdResult{err: errors.New("unexpected extra command invocation")}
		}
		res := results[idx]
		idx++
		return res
	}
	return run, &calls
}

// --- macOS fixtures: osascript(1) + Apple StandardAdditions.sdef `clipboard info` + pbpaste(1) -Prefer ---

func TestClassifyDarwinClipboardInfo(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want clipboardKind
	}{
		{"empty_newline", "\n", clipboardEmpty},
		{"empty_braces", "{}\n", clipboardEmpty},
		{"plain_text", "«class utf8», 5, «class ut16», 12, string, 5, Unicode text, 10\n", clipboardText},
		{"empty_string_text", "«class utf8», 0, «class ut16», 2, string, 0, Unicode text, 0\n", clipboardText},
		{"image_only_png_tiff", "«class PNGf», 12345, TIFF picture, 67890\n", clipboardNonText},
		{"file_url_only", "«class furl», 42\n", clipboardNonText},
		{"rtf_only", "«class RTF », 200\n", clipboardNonText},
		{"text_and_image", "«class HTML», 120, «class PNGf», 4096, «class utf8», 5, Unicode text, 10\n", clipboardText},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyDarwinClipboardInfo(tc.out); got != tc.want {
				t.Fatalf("classifyDarwinClipboardInfo(%q) = %v, want %v", tc.out, got, tc.want)
			}
		})
	}
}

func TestReadDarwinText_TextPassesEnvAndExactArgv(t *testing.T) {
	env := []string{"LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8"}
	run, calls := stubRunner(
		cmdResult{stdout: []byte("«class HTML», 120, «class PNGf», 4096, «class utf8», 5, Unicode text, 10\n")},
		cmdResult{stdout: []byte("hello")},
	)
	got, err := readDarwinText(run, "pbpaste", env)
	if err != nil || got != "hello" {
		t.Fatalf("readDarwinText = (%q, %v), want (%q, nil)", got, err, "hello")
	}
	if len(*calls) != 2 {
		t.Fatalf("calls = %d, want 2: %+v", len(*calls), *calls)
	}
	wantProbe := []string{"osascript", "-e", "clipboard info"}
	wantPaste := []string{"pbpaste"}
	if !reflect.DeepEqual((*calls)[0].args, wantProbe) {
		t.Fatalf("probe args = %q, want %q", (*calls)[0].args, wantProbe)
	}
	if !reflect.DeepEqual((*calls)[0].env, env) {
		t.Fatalf("probe env = %q, want %q", (*calls)[0].env, env)
	}
	if !reflect.DeepEqual((*calls)[1].args, wantPaste) {
		t.Fatalf("paste args = %q, want %q", (*calls)[1].args, wantPaste)
	}
	if !reflect.DeepEqual((*calls)[1].env, env) {
		t.Fatalf("paste env = %q, want %q", (*calls)[1].env, env)
	}
}

func TestReadDarwinText_NonTextSkipsPbpaste(t *testing.T) {
	env := []string{"LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8"}
	run, calls := stubRunner(
		cmdResult{stdout: []byte("«class PNGf», 12345, TIFF picture, 67890\n")},
	)
	got, err := readDarwinText(run, "pbpaste", env)
	if !errors.Is(err, ErrNotText) || got != "" {
		t.Fatalf("readDarwinText = (%q, %v), want (\"\", ErrNotText)", got, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d, want 1: %+v", len(*calls), *calls)
	}
	wantProbe := []string{"osascript", "-e", "clipboard info"}
	if !reflect.DeepEqual((*calls)[0].args, wantProbe) {
		t.Fatalf("probe args = %q, want %q", (*calls)[0].args, wantProbe)
	}
}

func TestReadDarwinText_EmptySkipsPbpaste(t *testing.T) {
	run, calls := stubRunner(cmdResult{stdout: []byte("\n")})
	got, err := readDarwinText(run, "pbpaste", nil)
	if err != nil || got != "" {
		t.Fatalf("readDarwinText = (%q, %v), want (\"\", nil)", got, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d, want 1: %+v", len(*calls), *calls)
	}
}

func TestReadDarwinText_ProbeErrorPropagated(t *testing.T) {
	probeErr := errors.New("osascript failed")
	run, calls := stubRunner(cmdResult{err: probeErr})
	got, err := readDarwinText(run, "pbpaste", nil)
	if !errors.Is(err, probeErr) || errors.Is(err, ErrNotText) || got != "" {
		t.Fatalf("readDarwinText = (%q, %v), want (\"\", %v)", got, err, probeErr)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(*calls))
	}
}

// --- Wayland fixtures: bugaevc/wl-clipboard src/wl-paste.c:144-156,230-235,272-275,287-292,401-472 ---

func TestClassifyWaylandTypes(t *testing.T) {
	cases := []struct {
		name     string
		out      string
		wantKind clipboardKind
		wantType string
	}{
		{"empty", "", clipboardEmpty, ""},
		{"utf8_preferred", "text/plain\ntext/plain;charset=utf-8\nUTF8_STRING\nSTRING\nTEXT\n", clipboardText, "text/plain;charset=utf-8"},
		{"plain_only", "text/plain\nUTF8_STRING\n", clipboardText, "text/plain"},
		{"utf8_string_only", "UTF8_STRING\n", clipboardText, "UTF8_STRING"},
		{"text_and_image", "image/png\ntext/html\ntext/plain;charset=utf-8\n", clipboardText, "text/plain;charset=utf-8"},
		{"image_only", "image/png\n", clipboardNonText, ""},
		{"uri_list_only", "text/uri-list\n", clipboardNonText, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotKind, gotType := classifyWaylandTypes(tc.out)
			if gotKind != tc.wantKind || gotType != tc.wantType {
				t.Fatalf("classifyWaylandTypes(%q) = (%v, %q), want (%v, %q)", tc.out, gotKind, gotType, tc.wantKind, tc.wantType)
			}
		})
	}
}

func TestReadWaylandText_TextUsesExactChosenTypeArgv(t *testing.T) {
	cases := []struct {
		name      string
		primary   bool
		listOut   string
		wantProbe []string
		wantRead  []string
	}{
		{
			name:      "clipboard_utf8",
			primary:   false,
			listOut:   "image/png\ntext/html\ntext/plain;charset=utf-8\n",
			wantProbe: []string{"wl-paste", "--list-types"},
			wantRead:  []string{"wl-paste", "--no-newline", "--type", "text/plain;charset=utf-8"},
		},
		{
			name:      "primary_utf8_string",
			primary:   true,
			listOut:   "UTF8_STRING\n",
			wantProbe: []string{"wl-paste", "--list-types", "--primary"},
			wantRead:  []string{"wl-paste", "--no-newline", "--primary", "--type", "UTF8_STRING"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run, calls := stubRunner(
				cmdResult{stdout: []byte(tc.listOut)},
				cmdResult{stdout: []byte("ok")},
			)
			got, err := readWaylandText(run, tc.primary)
			if err != nil || got != "ok" {
				t.Fatalf("readWaylandText = (%q, %v), want (%q, nil)", got, err, "ok")
			}
			if len(*calls) != 2 {
				t.Fatalf("calls = %d, want 2: %+v", len(*calls), *calls)
			}
			if !reflect.DeepEqual((*calls)[0].args, tc.wantProbe) {
				t.Fatalf("probe args = %q, want %q", (*calls)[0].args, tc.wantProbe)
			}
			if !reflect.DeepEqual((*calls)[1].args, tc.wantRead) {
				t.Fatalf("read args = %q, want %q", (*calls)[1].args, tc.wantRead)
			}
		})
	}
}

func TestReadWaylandText_NonTextAndReadAllFolded(t *testing.T) {
	run, calls := stubRunner(cmdResult{stdout: []byte("image/png\n")})
	got, err := readWaylandText(run, false)
	if !errors.Is(err, ErrNotText) || got != "" {
		t.Fatalf("readWaylandText = (%q, %v), want (\"\", ErrNotText)", got, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(*calls))
	}

	run2, calls2 := stubRunner(cmdResult{stdout: []byte("image/png\n")})
	gotAll, errAll := readAllFrom(func() (string, error) { return readWaylandText(run2, false) })
	if errAll != nil || gotAll != "" {
		t.Fatalf("readAllFrom(wayland non-text) = (%q, %v), want (\"\", nil)", gotAll, errAll)
	}
	if len(*calls2) != 1 {
		t.Fatalf("readAll calls = %d, want 1", len(*calls2))
	}
}

func TestReadWaylandText_NothingIsCopiedReturnsEmpty(t *testing.T) {
	run, calls := stubRunner(cmdResult{
		stderr: []byte("Nothing is copied\n"),
		err:    errors.New("exit status 1"),
	})
	got, err := readWaylandText(run, false)
	if err != nil || got != "" {
		t.Fatalf("readWaylandText(Nothing is copied) = (%q, %v), want (\"\", nil)", got, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(*calls))
	}
}

func TestReadWaylandText_OtherErrorPropagated(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stderr string
	}{
		{"connect_failed", "Failed to connect to a Wayland server\n"},
		{"other_empty_wording", "No selection\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probeErr := errors.New("exit status 1")
			run, calls := stubRunner(cmdResult{
				stderr: []byte(tc.stderr),
				err:    probeErr,
			})
			got, err := readWaylandText(run, false)
			if !errors.Is(err, probeErr) || errors.Is(err, ErrNotText) || got != "" {
				t.Fatalf("readWaylandText(%q) = (%q, %v), want (\"\", %v)", tc.stderr, got, err, probeErr)
			}
			if len(*calls) != 1 {
				t.Fatalf("calls = %d, want 1", len(*calls))
			}
		})
	}
}

// --- X11 xclip fixtures: astrand/xclip xclib.c:177-189, xclip.c:692-702,762-781,794-798,815, xcprint.c:144-168 ---

func TestClassifyX11Targets(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want clipboardKind
	}{
		{"empty", "", clipboardEmpty},
		{"meta_only", "TIMESTAMP\nTARGETS\nMULTIPLE\nSAVE_TARGETS\n", clipboardEmpty},
		{"plain_text", "TIMESTAMP\nTARGETS\nUTF8_STRING\nSTRING\ntext/plain;charset=utf-8\n", clipboardText},
		{"image_only", "TIMESTAMP\nTARGETS\nimage/png\nimage/bmp\n", clipboardNonText},
		{"files_only", "TARGETS\nx-special/gnome-copied-files\ntext/uri-list\n", clipboardNonText},
		{"text_and_image", "TARGETS\nimage/png\nUTF8_STRING\nSTRING\n", clipboardText},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyX11Targets(tc.out); got != tc.want {
				t.Fatalf("classifyX11Targets(%q) = %v, want %v", tc.out, got, tc.want)
			}
		})
	}
}

func TestReadXclipText_TextExactArgv(t *testing.T) {
	cases := []struct {
		name      string
		primary   bool
		pasteArgs []string
		wantProbe []string
	}{
		{
			name:      "clipboard",
			primary:   false,
			pasteArgs: []string{"xclip", "-out", "-selection", "clipboard"},
			wantProbe: []string{"xclip", "-out", "-selection", "clipboard", "-t", "TARGETS"},
		},
		{
			name:      "primary",
			primary:   true,
			pasteArgs: []string{"xclip", "-out", "-selection", "primary"},
			wantProbe: []string{"xclip", "-out", "-selection", "primary", "-t", "TARGETS"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run, calls := stubRunner(
				cmdResult{stdout: []byte("TARGETS\nUTF8_STRING\nSTRING\n")},
				cmdResult{stdout: []byte("hello")},
			)
			got, err := readXclipText(run, tc.pasteArgs, tc.primary)
			if err != nil || got != "hello" {
				t.Fatalf("readXclipText = (%q, %v), want (%q, nil)", got, err, "hello")
			}
			if len(*calls) != 2 {
				t.Fatalf("calls = %d, want 2", len(*calls))
			}
			if !reflect.DeepEqual((*calls)[0].args, tc.wantProbe) {
				t.Fatalf("probe args = %q, want %q", (*calls)[0].args, tc.wantProbe)
			}
			if !reflect.DeepEqual((*calls)[1].args, tc.pasteArgs) {
				t.Fatalf("paste args = %q, want %q", (*calls)[1].args, tc.pasteArgs)
			}
		})
	}
}

func TestReadXclipText_NonTextSkipsPaste(t *testing.T) {
	pasteArgs := []string{"xclip", "-out", "-selection", "clipboard"}
	run, calls := stubRunner(
		cmdResult{stdout: []byte("TIMESTAMP\nTARGETS\nimage/png\n")},
	)
	got, err := readXclipText(run, pasteArgs, false)
	if !errors.Is(err, ErrNotText) || got != "" {
		t.Fatalf("readXclipText = (%q, %v), want (\"\", ErrNotText)", got, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d, want 1: %+v", len(*calls), *calls)
	}
	wantProbe := []string{"xclip", "-out", "-selection", "clipboard", "-t", "TARGETS"}
	if !reflect.DeepEqual((*calls)[0].args, wantProbe) {
		t.Fatalf("probe args = %q, want %q", (*calls)[0].args, wantProbe)
	}
}

func TestReadXclipText_EmptyExitZero(t *testing.T) {
	pasteArgs := []string{"xclip", "-out", "-selection", "clipboard"}
	run, calls := stubRunner(cmdResult{stdout: nil, err: nil})
	got, err := readXclipText(run, pasteArgs, false)
	if err != nil || got != "" {
		t.Fatalf("readXclipText(empty exit 0) = (%q, %v), want (\"\", nil)", got, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(*calls))
	}
}

func TestReadXclipText_ProbeErrorPropagated(t *testing.T) {
	pasteArgs := []string{"xclip", "-out", "-selection", "clipboard"}
	cases := []struct {
		name   string
		stderr string
	}{
		{"no_owner_master", "xclip: Error: There is no owner for the CLIPBOARD selection\n"},
		{"target_unavailable_013", "Error: target TARGETS not available\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			probeErr := errors.New("exit status 1")
			run, calls := stubRunner(cmdResult{
				stderr: []byte(tc.stderr),
				err:    probeErr,
			})
			got, err := readXclipText(run, pasteArgs, false)
			if !errors.Is(err, probeErr) || errors.Is(err, ErrNotText) || got != "" {
				t.Fatalf("readXclipText(%s) = (%q, %v), want (\"\", %v)", tc.name, got, err, probeErr)
			}
			if len(*calls) != 1 {
				t.Fatalf("calls = %d, want 1", len(*calls))
			}
		})
	}
}

// --- X11 xsel fixtures: kfish/xsel xsel.c:710-716,736-744,826-835,2078-2144,2309-2355 ---

func TestReadXselText_TextExactArgv(t *testing.T) {
	pasteArgs := []string{"xsel", "--output", "--clipboard"}
	run, calls := stubRunner(cmdResult{stdout: []byte("hello")})
	got, err := readXselText(run, pasteArgs)
	if err != nil || got != "hello" {
		t.Fatalf("readXselText = (%q, %v), want (%q, nil)", got, err, "hello")
	}
	if len(*calls) != 1 || !reflect.DeepEqual((*calls)[0].args, pasteArgs) {
		t.Fatalf("calls = %+v, want single %q", *calls, pasteArgs)
	}
}

func TestReadXselText_EmptyOrNonTextReturnsErrNotText(t *testing.T) {
	pasteArgs := []string{"xsel", "--output", "--clipboard"}
	run, calls := stubRunner(cmdResult{stdout: nil, err: nil})
	got, err := readXselText(run, pasteArgs)
	if !errors.Is(err, ErrNotText) || got != "" {
		t.Fatalf("readXselText(empty stdout) = (%q, %v), want (\"\", ErrNotText)", got, err)
	}
	if len(*calls) != 1 || !reflect.DeepEqual((*calls)[0].args, pasteArgs) {
		t.Fatalf("calls = %+v, want single %q", *calls, pasteArgs)
	}

	run2, _ := stubRunner(cmdResult{stdout: nil, err: nil})
	gotAll, errAll := readAllFrom(func() (string, error) { return readXselText(run2, pasteArgs) })
	if errAll != nil || gotAll != "" {
		t.Fatalf("readAllFrom(xsel empty) = (%q, %v), want (\"\", nil)", gotAll, errAll)
	}
}

func TestReadXselText_ErrorPropagated(t *testing.T) {
	pasteArgs := []string{"xsel", "--output", "--clipboard"}
	runErr := errors.New("xsel failed")
	run, _ := stubRunner(cmdResult{err: runErr})
	got, err := readXselText(run, pasteArgs)
	if !errors.Is(err, runErr) || errors.Is(err, ErrNotText) || got != "" {
		t.Fatalf("readXselText(err) = (%q, %v), want (\"\", %v)", got, err, runErr)
	}
}

// --- WSL fixtures: Microsoft Learn Get-Clipboard (-Format {Text|FileDropList|Image|Audio} -Raw) ---

func TestParseWSLReadText(t *testing.T) {
	cases := []struct {
		name     string
		out      []byte
		wantKind clipboardKind
		wantText string
		wantErr  bool
	}{
		{"plain_text", []byte("T\r\nhello\r\n"), clipboardText, "hello", false},
		{"empty_text", []byte("T\r\n\r\n"), clipboardText, "", false},
		{"trailing_crlf_preserved", []byte("T\r\na\r\n\r\n"), clipboardText, "a\r\n", false},
		{"multiline_lf", []byte("T\r\nline1\nline2\r\n"), clipboardText, "line1\nline2", false},
		{"non_text", []byte("N\r\n"), clipboardNonText, "", false},
		{"empty", []byte("E\r\n"), clipboardEmpty, "", false},
		{"malformed", []byte("?\r\n"), clipboardEmpty, "", true},
		{"zero_bytes", nil, clipboardEmpty, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotKind, gotText, err := parseWSLReadText(tc.out)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseWSLReadText(%q) err = nil, want non-nil", tc.out)
				}
				return
			}
			if err != nil || gotKind != tc.wantKind || gotText != tc.wantText {
				t.Fatalf("parseWSLReadText(%q) = (%v, %q, %v), want (%v, %q, nil)", tc.out, gotKind, gotText, err, tc.wantKind, tc.wantText)
			}
		})
	}
}

func TestReadWSLText_SingleCallExactArgv(t *testing.T) {
	wantArgs := []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", wslReadTextScript}

	t.Run("text", func(t *testing.T) {
		run, calls := stubRunner(cmdResult{stdout: []byte("T\r\n日本語\r\n")})
		got, err := readWSLText(run)
		if err != nil || got != "日本語" {
			t.Fatalf("readWSLText = (%q, %v), want (%q, nil)", got, err, "日本語")
		}
		if len(*calls) != 1 || !reflect.DeepEqual((*calls)[0].args, wantArgs) {
			t.Fatalf("calls = %+v, want single %q", *calls, wantArgs)
		}
	})

	t.Run("non_text", func(t *testing.T) {
		run, calls := stubRunner(cmdResult{stdout: []byte("N\r\n")})
		got, err := readWSLText(run)
		if !errors.Is(err, ErrNotText) || got != "" {
			t.Fatalf("readWSLText = (%q, %v), want (\"\", ErrNotText)", got, err)
		}
		if len(*calls) != 1 || !reflect.DeepEqual((*calls)[0].args, wantArgs) {
			t.Fatalf("calls = %+v, want single %q", *calls, wantArgs)
		}
	})

	t.Run("empty", func(t *testing.T) {
		run, calls := stubRunner(cmdResult{stdout: []byte("E\r\n")})
		got, err := readWSLText(run)
		if err != nil || got != "" {
			t.Fatalf("readWSLText = (%q, %v), want (\"\", nil)", got, err)
		}
		if len(*calls) != 1 {
			t.Fatalf("calls = %d, want 1", len(*calls))
		}
	})

	t.Run("probe_error", func(t *testing.T) {
		runErr := errors.New("powershell failed")
		run, _ := stubRunner(cmdResult{err: runErr})
		got, err := readWSLText(run)
		if !errors.Is(err, runErr) || errors.Is(err, ErrNotText) || got != "" {
			t.Fatalf("readWSLText = (%q, %v), want (\"\", %v)", got, err, runErr)
		}
	})
}

// --- Text-only unix buffers: tmux(1) save-buffer / Termux:API termux-clipboard-get ---

func TestReadTextOnly_TmuxAndTermux(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		out  []byte
		want string
	}{
		{"tmux_text", []string{"tmux", "save-buffer", "-"}, []byte("buf"), "buf"},
		{"tmux_empty", []string{"tmux", "save-buffer", "-"}, nil, ""},
		{"termux_text", []string{"termux-clipboard-get"}, []byte("clip"), "clip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run, calls := stubRunner(cmdResult{stdout: tc.out})
			got, err := readTextOnly(run, tc.args, nil)
			if err != nil || got != tc.want {
				t.Fatalf("readTextOnly = (%q, %v), want (%q, nil)", got, err, tc.want)
			}
			if len(*calls) != 1 || !reflect.DeepEqual((*calls)[0].args, tc.args) {
				t.Fatalf("calls = %+v, want single %q", *calls, tc.args)
			}
		})
	}
}
