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
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

type cmdResult struct {
	stdout []byte
	stderr []byte
	err    error
}

// cmdRunner executes args[0] with args[1:] and optional env (nil inherits the
// parent environment). Production uses execCmdRunner; unit tests substitute a
// stub to assert exact argv slices and simulate backend outputs.
type cmdRunner func(args []string, env []string) cmdResult

func execCmdRunner(args []string, env []string) cmdResult {
	cmd := exec.Command(args[0], args[1:]...)
	if len(env) > 0 {
		cmd.Env = env
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return cmdResult{
		stdout: stdout.Bytes(),
		stderr: stderr.Bytes(),
		err:    err,
	}
}

// --- macOS (osascript + pbpaste, pure Go without Cgo) ---

func darwinProbeArgs() []string {
	return []string{"osascript", "-e", "clipboard info"}
}

// classifyDarwinClipboardInfo parses stdout from `osascript -e 'clipboard info'`.
// StandardAdditions returns flat comma-separated (class, byteCount) pairs; an
// empty pasteboard prints an empty line (or "{}").
func classifyDarwinClipboardInfo(out string) clipboardKind {
	s := strings.TrimSpace(out)
	if s == "" || s == "{}" {
		return clipboardEmpty
	}
	parts := strings.Split(s, ",")
	for i := 0; i < len(parts); i += 2 {
		switch strings.TrimSpace(parts[i]) {
		case "«class utf8»", "Unicode text", "string", "«class ut16»":
			return clipboardText
		}
	}
	return clipboardNonText
}

func readDarwinText(run cmdRunner, pasteBin string, env []string) (string, error) {
	probe := run(darwinProbeArgs(), env)
	if probe.err != nil {
		return "", probe.err
	}
	switch classifyDarwinClipboardInfo(string(probe.stdout)) {
	case clipboardEmpty:
		return "", nil
	case clipboardNonText:
		return "", ErrNotText
	}
	paste := run([]string{pasteBin}, env)
	if paste.err != nil {
		return "", paste.err
	}
	return string(paste.stdout), nil
}

// --- Wayland (wl-paste) ---

func waylandProbeArgs(primary bool) []string {
	if primary {
		return []string{"wl-paste", "--list-types", "--primary"}
	}
	return []string{"wl-paste", "--list-types"}
}

func waylandReadArgs(primary bool, mimeType string) []string {
	args := []string{"wl-paste", "--no-newline"}
	if primary {
		args = append(args, "--primary")
	}
	return append(args, "--type", mimeType)
}

// classifyWaylandTypes inspects newline-separated MIME types from
// `wl-paste --list-types` and selects the best offered plain-text type verbatim.
func classifyWaylandTypes(out string) (clipboardKind, string) {
	var offered []string
	for _, line := range strings.Split(out, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			offered = append(offered, t)
		}
	}
	if len(offered) == 0 {
		return clipboardEmpty, ""
	}
	for _, t := range offered {
		if strings.EqualFold(t, "text/plain;charset=utf-8") {
			return clipboardText, t
		}
	}
	for _, t := range offered {
		if strings.EqualFold(t, "text/plain") {
			return clipboardText, t
		}
	}
	for _, t := range offered {
		if strings.HasPrefix(strings.ToLower(t), "text/plain;") {
			return clipboardText, t
		}
	}
	for _, want := range []string{"UTF8_STRING", "STRING", "TEXT"} {
		for _, t := range offered {
			if t == want {
				return clipboardText, t
			}
		}
	}
	return clipboardNonText, ""
}

func isWaylandEmptyErr(stderr []byte) bool {
	return strings.Contains(strings.ToLower(string(stderr)), "nothing is copied")
}

func readWaylandText(run cmdRunner, primary bool) (string, error) {
	probe := run(waylandProbeArgs(primary), nil)
	if probe.err != nil {
		if isWaylandEmptyErr(probe.stderr) {
			return "", nil
		}
		return "", probe.err
	}
	kind, chosen := classifyWaylandTypes(string(probe.stdout))
	switch kind {
	case clipboardEmpty:
		return "", nil
	case clipboardNonText:
		return "", ErrNotText
	}
	paste := run(waylandReadArgs(primary, chosen), nil)
	if paste.err != nil {
		if isWaylandEmptyErr(paste.stderr) {
			return "", nil
		}
		return "", paste.err
	}
	return string(paste.stdout), nil
}

// --- X11 xclip ---

func xclipProbeArgs(primary bool) []string {
	sel := "clipboard"
	if primary {
		sel = "primary"
	}
	return []string{"xclip", "-out", "-selection", sel, "-t", "TARGETS"}
}

func isX11TextTarget(target string) bool {
	switch target {
	case "UTF8_STRING", "STRING", "TEXT", "COMPOUND_TEXT":
		return true
	}
	lower := strings.ToLower(target)
	return lower == "text/plain" || strings.HasPrefix(lower, "text/plain;")
}

func isX11MetaTarget(target string) bool {
	switch target {
	case "TARGETS", "TIMESTAMP", "MULTIPLE", "SAVE_TARGETS":
		return true
	}
	return false
}

// classifyX11Targets classifies newline-separated atom names printed by
// `xclip -out -selection <sel> -t TARGETS`.
func classifyX11Targets(out string) clipboardKind {
	hasContent := false
	for _, line := range strings.Split(out, "\n") {
		target := strings.TrimSpace(line)
		if target == "" {
			continue
		}
		if isX11TextTarget(target) {
			return clipboardText
		}
		if !isX11MetaTarget(target) {
			hasContent = true
		}
	}
	if hasContent {
		return clipboardNonText
	}
	return clipboardEmpty
}

func readXclipText(run cmdRunner, pasteArgs []string, primary bool) (string, error) {
	probe := run(xclipProbeArgs(primary), nil)
	if probe.err != nil {
		return "", probe.err
	}
	switch classifyX11Targets(string(probe.stdout)) {
	case clipboardEmpty:
		return "", nil
	case clipboardNonText:
		return "", ErrNotText
	}
	paste := run(pasteArgs, nil)
	if paste.err != nil {
		return "", paste.err
	}
	return string(paste.stdout), nil
}

// --- X11 xsel ---

// readXselText reads text via xsel. Because xsel has no target-listing flag and
// exits 0 with empty stdout for both an empty clipboard and non-text content,
// empty output conservatively returns ErrNotText so non-text content is never
// overwritten.
func readXselText(run cmdRunner, pasteArgs []string) (string, error) {
	res := run(pasteArgs, nil)
	if res.err != nil {
		return "", res.err
	}
	if len(res.stdout) == 0 {
		return "", ErrNotText
	}
	return string(res.stdout), nil
}

// --- WSL (single powershell.exe probe+read) ---

const wslReadTextScript = "[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false; " +
	"$t = Get-Clipboard -Format Text -Raw; " +
	"if ($null -ne $t) { 'T'; $t } " +
	"elseif ($null -ne (Get-Clipboard -Format Image) -or $null -ne (Get-Clipboard -Format FileDropList) -or $null -ne (Get-Clipboard -Format Audio)) { 'N' } " +
	"else { 'E' }"

func wslReadTextArgs() []string {
	return []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", wslReadTextScript}
}

func parseWSLReadText(out []byte) (clipboardKind, string, error) {
	var header, rest []byte
	if idx := bytes.IndexByte(out, '\n'); idx < 0 {
		header = bytes.TrimSuffix(out, []byte("\r"))
	} else {
		header = bytes.TrimSuffix(out[:idx], []byte("\r"))
		rest = out[idx+1:]
	}
	switch string(header) {
	case "E":
		return clipboardEmpty, "", nil
	case "N":
		return clipboardNonText, "", nil
	case "T":
		if bytes.HasSuffix(rest, []byte("\r\n")) {
			rest = rest[:len(rest)-2]
		} else if bytes.HasSuffix(rest, []byte("\n")) {
			rest = rest[:len(rest)-1]
		}
		return clipboardText, string(rest), nil
	default:
		return clipboardEmpty, "", fmt.Errorf("clipboard: unexpected WSL probe output %q", string(header))
	}
}

func readWSLText(run cmdRunner) (string, error) {
	res := run(wslReadTextArgs(), nil)
	if res.err != nil {
		return "", res.err
	}
	kind, text, err := parseWSLReadText(res.stdout)
	if err != nil {
		return "", err
	}
	if kind == clipboardNonText {
		return "", ErrNotText
	}
	return text, nil
}

// --- Text-only unix buffers (tmux, Termux) ---

func readTextOnly(run cmdRunner, pasteArgs []string, decode func([]byte) string) (string, error) {
	res := run(pasteArgs, nil)
	if res.err != nil {
		return "", res.err
	}
	if decode != nil {
		return decode(res.stdout), nil
	}
	return string(res.stdout), nil
}
