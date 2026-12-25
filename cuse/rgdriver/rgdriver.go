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

package rgdriver

import (
	"errors"
	"image"
	"runtime"

	"github.com/go-vgo/robotgo"
	"github.com/go-vgo/robotgo/clipboard"
	"github.com/go-vgo/robotgo/cuse"
)

var errNilCapture = errors.New("rgdriver: CaptureImg returned a nil image without error")
var errAccessDenied = errors.New("rgdriver: screen and input access not granted")

type backend struct {
	getScreenSize func() (int, int)
	scaleF        func(...int) float64
	captureImg    func(...int) (image.Image, error)
	move          func(int, int, ...int) error
	location      func() (int, int)
	locationErr   func() error
	click         func(...any) error
	toggle        func(...any) error
	keyToggle     func(string, ...any) error
	keyTap        func(string, ...any) error
	typeStr       func(string, ...int) error
	scrollDir     func(int, ...any) error
	getTitle      func(...int) string
	checkAccess   func(bool) bool
	readAll       func() (string, error)
	writeAll      func(string) error
	cmdV          func(...int) error
}

type Driver struct{ b backend }

var _ cuse.Driver = (*Driver)(nil)
var _ interface{ Access() error } = (*Driver)(nil)
var _ interface{ LocationErr() error } = (*Driver)(nil)

func New() *Driver {
	return newWithBackend(backend{
		getScreenSize: robotgo.GetScreenSize,
		scaleF:        platformScale(runtime.GOOS, robotgo.ScaleF),
		captureImg:    robotgo.CaptureImg,
		move:          robotgo.Move,
		location:      robotgo.Location,
		locationErr:   cursorReadable,
		click:         robotgo.Click,
		toggle:        robotgo.Toggle,
		keyToggle:     robotgo.KeyToggle,
		keyTap:        robotgo.KeyTap,
		typeStr:       robotgo.TypeStr,
		scrollDir:     robotgo.ScrollDir,
		getTitle:      robotgo.GetTitle,
		checkAccess:   robotgo.CheckAccess,
		readAll:       clipboard.ReadText,
		writeAll:      robotgo.WriteAll,
		cmdV:          robotgo.CmdV,
	})
}

// platformScale picks the driver's scale source. On Windows the screen size,
// capture and cursor APIs of one process share a coordinate space, so no
// factor applies; robotgo.ScaleF reports the foreground window's DPI there.
func platformScale(goos string, system func(...int) float64) func(...int) float64 {
	if goos == "windows" {
		return func(...int) float64 { return 1 }
	}
	return system
}

func newWithBackend(b backend) *Driver { return &Driver{b: b} }

func (d *Driver) Access() error {
	if d.b.checkAccess(false) {
		return nil
	}
	return errAccessDenied
}

func (d *Driver) ScreenSize() (int, int) { return d.b.getScreenSize() }

func (d *Driver) ScaleF() float64 { return d.b.scaleF() }

func (d *Driver) Capture(x, y, w, h int) (image.Image, error) {
	img, err := d.b.captureImg(x, y, w, h)
	if err != nil {
		return img, err
	}
	if img == nil {
		return nil, errNilCapture
	}
	return img, nil
}

func (d *Driver) Move(x, y int) error { return d.b.move(x, y) }

func (d *Driver) Location() (int, int) { return d.b.location() }

// LocationErr reports whether the pointer position can be read at all.
func (d *Driver) LocationErr() error { return d.b.locationErr() }

func (d *Driver) Click(button string, double bool) error { return d.b.click(button, double) }

func (d *Driver) Toggle(button string, down bool) error {
	state := "up"
	if down {
		state = "down"
	}
	return d.b.toggle(button, state)
}

func (d *Driver) KeyToggle(key string, down bool) error {
	state := "up"
	if down {
		state = "down"
	}
	return d.b.keyToggle(key, state)
}

func (d *Driver) KeyTap(key string, mods ...string) error {
	args := make([]any, len(mods))
	for i, mod := range mods {
		args[i] = mod
	}
	return d.b.keyTap(key, args...)
}

func (d *Driver) Type(text string) error { return d.b.typeStr(text) }

func (d *Driver) ReadClipboard() (string, error) {
	text, err := d.b.readAll()
	if errors.Is(err, clipboard.ErrNotText) {
		return "", cuse.ErrClipboardNotText
	}
	return text, err
}

func (d *Driver) WriteClipboard(text string) error { return d.b.writeAll(text) }

func (d *Driver) PasteKeys() error { return d.b.cmdV() }

func (d *Driver) Scroll(amount int, direction string) error {
	return d.b.scrollDir(amount, direction)
}

func (d *Driver) ForegroundTitle() string {
	if d.b.getTitle != nil {
		return d.b.getTitle()
	}
	return ""
}
