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

package cuse

import (
	"errors"
	"image"
	"time"
)

// ErrClipboardNotText is returned by Driver.ReadClipboard when the clipboard
// contains non-text data (such as an image or copied files) without a text format.
var ErrClipboardNotText = errors.New("cuse: clipboard does not contain text")

// Driver is the desktop surface used by the computer-use executor.
type Driver interface {
	ScreenSize() (w, h int)
	ScaleF() float64
	Capture(x, y, w, h int) (image.Image, error)
	Move(x, y int) error
	Location() (x, y int)
	Click(button string, double bool) error
	Toggle(button string, down bool) error
	KeyToggle(key string, down bool) error
	KeyTap(key string, mods ...string) error
	Type(text string) error
	ReadClipboard() (string, error)
	WriteClipboard(text string) error
	PasteKeys() error
	Scroll(amount int, direction string) error
	ForegroundTitle() string
}

// DefaultProtectedWindows lists window title substrings that block keyboard actions.
var DefaultProtectedWindows = []string{
	"Visual Studio Code",
	"PowerShell",
	"Command Prompt",
	"命令提示符",
	"cmd.exe",
	"Windows Terminal",
	"Remote Desktop",
	"远程桌面连接",
	"PuTTY",
	"MobaXterm",
	"WindTerm",
}

// Gate centralizes the stop and audit checks used before each action.
type Gate interface {
	Stopped() bool
	Record(kind string, fields map[string]any) error
}

// Point is a coordinate in model screenshot space.
type Point struct {
	X int
	Y int
}

// Region is a half-open rectangle in model screenshot space.
type Region struct {
	X0 int
	Y0 int
	X1 int
	Y1 int
}

// ScaleConfig controls the maximum dimensions of model screenshots.
type ScaleConfig struct {
	MaxLongEdge int
	MaxPixels   int64
}

// Action is one computer-use action.
type Action struct {
	Name       string
	Coordinate *Point
	Region     *Region
	Start      *Point
	End        *Point
	Text       string
	Cell       string
	Key        string
	Repeat     int
	Duration   time.Duration
	Amount     int
	Direction  string
	Modifiers  []string
}

// Result is the outcome of one computer-use action.
type Result struct {
	Text string
	PNG  []byte
	Err  error
}
