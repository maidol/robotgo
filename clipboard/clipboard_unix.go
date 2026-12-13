// Copyright 2013 @atotto. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build freebsd || linux || netbsd || openbsd || solaris || dragonfly
// +build freebsd linux netbsd openbsd solaris dragonfly

package clipboard

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"strings"
	"unicode/utf16"
)

type toolKind int

const (
	toolTextOnly toolKind = iota
	toolWayland
	toolXclip
	toolXsel
	toolWSL
)

// tool describes a clipboard command line utility
type tool struct {
	kind        toolKind
	paste, copy []string
	// pastePrimary and copyPrimary are nil when the tool has no
	// primary selection, the clipboard is used instead
	pastePrimary, copyPrimary []string

	// encode and decode convert the text when the tool does not speak UTF-8
	encode func(string) []byte
	decode func([]byte) string
}

var (
	// Primary choose primary mode on unix
	Primary bool

	current *tool

	// Wayland, wl-clipboard
	wlTool = &tool{
		kind:         toolWayland,
		paste:        []string{"wl-paste", "--no-newline", "--type", "text/plain"},
		copy:         []string{"wl-copy"},
		pastePrimary: []string{"wl-paste", "--no-newline", "--primary", "--type", "text/plain"},
		copyPrimary:  []string{"wl-copy", "--primary"},
	}
	// X11
	xclipTool = &tool{
		kind:         toolXclip,
		paste:        []string{"xclip", "-out", "-selection", "clipboard"},
		copy:         []string{"xclip", "-in", "-selection", "clipboard"},
		pastePrimary: []string{"xclip", "-out", "-selection", "primary"},
		copyPrimary:  []string{"xclip", "-in", "-selection", "primary"},
	}
	xselTool = &tool{
		kind:         toolXsel,
		paste:        []string{"xsel", "--output", "--clipboard"},
		copy:         []string{"xsel", "--input", "--clipboard"},
		pastePrimary: []string{"xsel", "--output", "--primary"},
		copyPrimary:  []string{"xsel", "--input", "--primary"},
	}
	// Android, Termux:API add-on
	termuxTool = &tool{
		kind:  toolTextOnly,
		paste: []string{"termux-clipboard-get"},
		copy:  []string{"termux-clipboard-set"},
	}
	// Windows Subsystem for Linux, uses the Windows clipboard
	wslTool = &tool{
		kind: toolWSL,
		paste: []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
			"[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false; Get-Clipboard -Raw"},
		copy:   []string{"clip.exe"},
		encode: encodeUTF16LE,
		decode: decodeWSL,
	}
	// tmux paste buffer, for terminal sessions without a display server
	tmuxTool = &tool{
		kind:  toolTextOnly,
		paste: []string{"tmux", "save-buffer", "-"},
		copy:  []string{"tmux", "load-buffer", "-"},
	}

	errMissingCommands = errors.New("no clipboard utilities available, please install " +
		"wl-clipboard, xclip, xsel, Termux:API (termux-clipboard-get/set) or run inside WSL or tmux")
)

func init() {
	current = detect(os.Getenv, exec.LookPath)
	Unsupported = current == nil
}

// detect returns the first available clipboard tool for the current session
func detect(getenv func(string) string, lookPath func(string) (string, error)) *tool {
	var candidates []*tool
	if getenv("WAYLAND_DISPLAY") != "" {
		candidates = append(candidates, wlTool)
	}
	x11 := getenv("DISPLAY") != ""
	if x11 {
		candidates = append(candidates, xclipTool, xselTool)
	}
	candidates = append(candidates, termuxTool, wslTool)
	if getenv("TMUX") != "" {
		candidates = append(candidates, tmuxTool)
	}
	if !x11 {
		// the display may still be reachable, e.g. DISPLAY set later
		candidates = append(candidates, xclipTool, xselTool)
	}

	for _, t := range candidates {
		if found(lookPath, t.paste[0]) && found(lookPath, t.copy[0]) {
			return t
		}
	}
	return nil
}

func found(lookPath func(string) (string, error), name string) bool {
	_, err := lookPath(name)
	return err == nil
}

// encodeUTF16LE encodes text as UTF-16LE with a BOM,
// so clip.exe stores it as unicode instead of the ANSI code page
func encodeUTF16LE(text string) []byte {
	u := utf16.Encode([]rune(text))
	buf := make([]byte, 2+2*len(u))
	buf[0], buf[1] = 0xff, 0xfe
	for i, c := range u {
		binary.LittleEndian.PutUint16(buf[2+2*i:], c)
	}
	return buf
}

// decodeWSL drops the line terminator powershell appends to its output
func decodeWSL(out []byte) string {
	return string(bytes.TrimSuffix(out, []byte("\r\n")))
}

func pasteArgsFor(t *tool, primary bool) []string {
	if primary && t.pastePrimary != nil {
		return t.pastePrimary
	}
	return t.paste
}

func getPasteCommand() *exec.Cmd {
	args := pasteArgsFor(current, Primary)
	return exec.Command(args[0], args[1:]...)
}

func getCopyCommand() *exec.Cmd {
	args := current.copy
	if Primary && current.copyPrimary != nil {
		args = current.copyPrimary
	}
	return exec.Command(args[0], args[1:]...)
}

func readUnixText(t *tool, run cmdRunner, primary bool) (string, error) {
	pasteArgs := pasteArgsFor(t, primary)
	switch t.kind {
	case toolWayland:
		return readWaylandText(run, primary)
	case toolXclip:
		return readXclipText(run, pasteArgs, primary)
	case toolXsel:
		return readXselText(run, pasteArgs)
	case toolWSL:
		return readWSLText(run)
	default:
		return readTextOnly(run, pasteArgs, t.decode)
	}
}

func readText() (string, error) {
	if Unsupported || current == nil {
		return "", errMissingCommands
	}
	return readUnixText(current, execCmdRunner, Primary)
}

func readAll() (string, error) {
	if Unsupported || current == nil {
		return "", errMissingCommands
	}
	switch current.kind {
	case toolWayland, toolXclip, toolXsel:
		return readAllFrom(readText)
	}

	out, err := getPasteCommand().Output()
	if err != nil {
		return "", err
	}
	if current.decode != nil {
		return current.decode(out), nil
	}
	return string(out), nil
}

func writeAll(text string) error {
	if Unsupported || current == nil {
		return errMissingCommands
	}

	copyCmd := getCopyCommand()
	if current.encode != nil {
		copyCmd.Stdin = bytes.NewReader(current.encode(text))
	} else {
		copyCmd.Stdin = strings.NewReader(text)
	}
	return copyCmd.Run()
}
