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
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	notExecutedText = "Not executed: an earlier computer action in this turn failed."
	maxActionWait   = 300 * time.Second
	tripleClickGap  = 50 * time.Millisecond
)

var errExecutorClosed = errors.New("cuse: executor is closed")

// Executor translates computer-use actions into Driver calls.
type Executor struct {
	mu                sync.Mutex
	driver            Driver
	gate              Gate
	scaler            *Scaler
	heldButtons       map[string]struct{}
	protectedWindows  []string
	pasteThreshold    int
	typeSettle        time.Duration
	lastFocusActionAt time.Time // guarded by e.mu
	screenshotSettle  time.Duration
	lastInputAt       time.Time // guarded by e.mu
	clickSettle       time.Duration
	lastClickAt       time.Time // guarded by e.mu
	now               func() time.Time
	wait              func(context.Context, time.Duration) error
	closed            bool
}

// DefaultPasteThreshold is the rune count above which type pastes instead of typing.
const DefaultPasteThreshold = 20

// DefaultTypeSettle is the minimum settle window between a focus-changing action
// (click, drag, key press) and a subsequent type action.
const DefaultTypeSettle = 80 * time.Millisecond

// DefaultScreenshotSettle is the minimum settle window between an input action
// and a subsequent screenshot or zoom, so a window switch shows in the image.
const DefaultScreenshotSettle = 500 * time.Millisecond

// DefaultClickSettle is the minimum settle window between a click and the next
// click or drag. A click sent while a dropdown is still closing is lost.
const DefaultClickSettle = 300 * time.Millisecond

// pasteSettle is how long the pasted text stays on the clipboard before it is restored.
const pasteSettle = 150 * time.Millisecond

// pasteBlockSettle is how long paste_block keeps its text on the clipboard before
// restoring the previous text. It is separate from pasteSettle so the block paste
// wait can be tuned on its own.
const pasteBlockSettle = pasteSettle

// Option configures optional Executor behavior.
type Option func(*Executor)

// WithPasteThreshold sets the rune count above which type pastes the text.
// Zero disables pasting; every type action is typed key by key.
func WithPasteThreshold(threshold int) Option {
	return func(e *Executor) {
		e.pasteThreshold = threshold
	}
}

// WithTypeSettle sets the minimum settle window between a focus-changing action
// and a subsequent type action. Zero disables the settle wait; negative values
// are rejected by NewExecutor.
func WithTypeSettle(d time.Duration) Option {
	return func(e *Executor) {
		e.typeSettle = d
	}
}

// WithScreenshotSettle sets the minimum settle window between an input action
// and a subsequent screenshot or zoom. Zero disables the settle wait; negative
// values are rejected by NewExecutor.
func WithScreenshotSettle(d time.Duration) Option {
	return func(e *Executor) {
		e.screenshotSettle = d
	}
}

// WithClickSettle sets the minimum settle window between a click and the next
// click or drag. Zero disables the settle wait; negative values are rejected by
// NewExecutor.
func WithClickSettle(d time.Duration) Option {
	return func(e *Executor) {
		e.clickSettle = d
	}
}

// WithProtectedWindows configures the window title substrings that block keyboard actions.
// If windows is empty (non-nil empty slice), the protected window guard is disabled.
func WithProtectedWindows(windows []string) Option {
	return func(e *Executor) {
		if windows == nil {
			e.protectedWindows = append([]string(nil), DefaultProtectedWindows...)
			return
		}
		e.protectedWindows = append([]string(nil), windows...)
	}
}

// NewExecutor constructs an executor with a mandatory safety gate.
func NewExecutor(driver Driver, gate Gate, cfg ScaleConfig, opts ...Option) (*Executor, error) {
	if driver == nil || gate == nil {
		return nil, errors.New("cuse: driver and gate are required")
	}
	w, h := driver.ScreenSize()
	scaler, err := NewScaler(w, h, driver.ScaleF(), cfg)
	if err != nil {
		return nil, err
	}
	e := &Executor{
		driver:           driver,
		gate:             gate,
		scaler:           scaler,
		heldButtons:      make(map[string]struct{}),
		protectedWindows: append([]string(nil), DefaultProtectedWindows...),
		pasteThreshold:   DefaultPasteThreshold,
		typeSettle:       DefaultTypeSettle,
		screenshotSettle: DefaultScreenshotSettle,
		clickSettle:      DefaultClickSettle,
		now:              time.Now,
		wait:             waitContext,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	if e.typeSettle < 0 {
		return nil, errors.New("cuse: type settle must not be negative")
	}
	if e.screenshotSettle < 0 {
		return nil, errors.New("cuse: screenshot settle must not be negative")
	}
	if e.clickSettle < 0 {
		return nil, errors.New("cuse: click settle must not be negative")
	}
	return e, nil
}

// Execute executes each action in order and returns one result per action.
func (e *Executor) Execute(ctx context.Context, actions []Action) []Result {
	results := make([]Result, len(actions))
	if ctx == nil {
		ctx = context.Background()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, action := range actions {
		result := e.executeOne(ctx, action)
		results[i] = result
		if result.Err == nil {
			continue
		}
		for j := i + 1; j < len(results); j++ {
			results[j] = Result{Text: notExecutedText, Err: errors.New(notExecutedText)}
		}
		break
	}
	return results
}

func (e *Executor) executeOne(ctx context.Context, action Action) Result {
	if action.Name == "goto_cell" {
		if parsed, err := ParseCell(action.Cell); err == nil {
			action.Cell = parsed.Name
		}
	}
	fields := auditFields(action)
	if action.Name == "type" {
		fields["mode"] = "type"
		if e.usesPaste(action.Text) {
			fields["mode"] = "paste"
		}
	}
	if action.Name == "paste_block" {
		fields["mode"] = "paste"
	}
	if e.gate.Stopped() {
		return failure(errors.New("cuse: execution stopped by gate"))
	}
	var settle time.Duration
	var since time.Time
	switch action.Name {
	case "type", "paste_block":
		settle, since = e.typeSettle, e.lastFocusActionAt
	case "screenshot", "zoom":
		settle, since = e.screenshotSettle, e.lastInputAt
	case "left_click", "right_click", "middle_click", "double_click", "triple_click", "left_click_drag":
		settle, since = e.clickSettle, e.lastClickAt
	}
	if settle > 0 && !since.IsZero() {
		if remain := settle - e.now().Sub(since); remain > 0 {
			if err := e.wait(ctx, remain); err != nil {
				return failure(err)
			}
			if e.gate.Stopped() {
				return failure(errors.New("cuse: execution stopped by gate"))
			}
		}
	}
	var matchedItem string
	if isKeyboardAction(action.Name) && len(e.protectedWindows) > 0 {
		title := e.driver.ForegroundTitle()
		if title == "" {
			fields["focus"] = "unknown"
		} else if matched, protected := e.isProtectedTitle(title); protected {
			fields["refused"] = "protected_window"
			fields["matched"] = matched
			matchedItem = matched
		}
	}
	if err := e.gate.Record("action", fields); err != nil {
		return failure(fmt.Errorf("cuse: audit action: %w", err))
	}
	if matchedItem != "" {
		return failure(fmt.Errorf("cuse: keyboard input refused: the focused window is protected (matched %q); click the target window first, then retry", matchedItem))
	}
	x, y := e.driver.Location()
	if x == 0 && y == 0 {
		// A driver may also report the origin when the position cannot be read.
		if d, ok := e.driver.(interface{ LocationErr() error }); ok {
			if err := d.LocationErr(); err != nil {
				return failure(fmt.Errorf("cuse: cannot read the mouse position, so nothing was done; the screen may be locked or showing a permission prompt. Ask the user to check it, then retry: %w", err))
			}
		}
		return failure(errors.New("cuse: failsafe stopped execution at origin: the mouse pointer is in the top-left corner of the screen, which is the user's emergency stop. Ask the user to move it away before retrying"))
	}
	if e.closed {
		return failure(errExecutorClosed)
	}
	if err := ctx.Err(); err != nil {
		return failure(err)
	}
	if err := e.validateAction(action); err != nil {
		return failure(err)
	}
	result, err := e.runAction(ctx, action)
	if isFocusChangingAction(action.Name) || isOtherInputAction(action.Name) {
		e.lastInputAt = e.now() // also after an error: part of the input may have been sent
	}
	if isClickAction(action.Name) {
		e.lastClickAt = e.now() // also after an error, as above
	}
	if err != nil {
		return failure(err)
	}
	if isFocusChangingAction(action.Name) {
		e.lastFocusActionAt = e.now()
	}
	if result.Text == "" {
		result.Text = "OK"
	}
	return result
}

func isFocusChangingAction(name string) bool {
	switch name {
	case "left_click", "right_click", "middle_click", "double_click", "triple_click",
		"left_click_drag", "left_mouse_up", "key", "hold_key", "goto_cell":
		return true
	default:
		return false
	}
}

func isClickAction(name string) bool {
	switch name {
	case "left_click", "right_click", "middle_click", "double_click", "triple_click":
		return true
	default:
		return false
	}
}

// isOtherInputAction reports input that isFocusChangingAction leaves out but that
// can still change what a screenshot shows. Moving the mouse is not counted.
func isOtherInputAction(name string) bool {
	switch name {
	case "left_mouse_down", "scroll", "type", "paste_block":
		return true
	default:
		return false
	}
}

func (e *Executor) validateAction(action Action) error {
	checkPoint := func(name string, p *Point) error {
		if p != nil && !e.scaler.validPoint(*p) {
			return fmt.Errorf("cuse: coordinate %s (%d,%d) is outside model bounds", name, p.X, p.Y)
		}
		return nil
	}
	checkDuration := func() error {
		if action.Duration < 0 || action.Duration > maxActionWait {
			return fmt.Errorf("cuse: duration must be between 0 and %s", maxActionWait)
		}
		return nil
	}

	switch action.Name {
	case "screenshot", "cursor_position", "left_mouse_down", "left_mouse_up":
		return nil
	case "zoom":
		if action.Region == nil || !e.scaler.validRegion(*action.Region) {
			return errors.New("cuse: invalid zoom region")
		}
	case "left_click", "right_click", "middle_click", "double_click", "triple_click":
		if err := checkPoint("coordinate", action.Coordinate); err != nil {
			return err
		}
		for _, modifier := range action.Modifiers {
			if _, err := mapModifier(modifier); err != nil {
				return err
			}
		}
	case "left_click_drag":
		if action.Start == nil || action.End == nil {
			return errors.New("cuse: drag requires start and end coordinates")
		}
		if err := checkPoint("start", action.Start); err != nil {
			return err
		}
		if err := checkPoint("end", action.End); err != nil {
			return err
		}
	case "mouse_move":
		if action.Coordinate == nil {
			return errors.New("cuse: mouse_move requires a coordinate")
		}
		return checkPoint("coordinate", action.Coordinate)
	case "scroll":
		if action.Amount <= 0 {
			return errors.New("cuse: scroll amount must be positive")
		}
		if action.Direction != "up" && action.Direction != "down" && action.Direction != "left" && action.Direction != "right" {
			return fmt.Errorf("cuse: invalid scroll direction %q", action.Direction)
		}
		if err := checkPoint("coordinate", action.Coordinate); err != nil {
			return err
		}
		for _, modifier := range action.Modifiers {
			if _, err := mapModifier(modifier); err != nil {
				return err
			}
		}
	case "type":
		return nil
	case "goto_cell":
		if _, err := ParseCell(action.Cell); err != nil {
			return err
		}
	case "paste_block":
		return ValidatePasteBlockText(action.Text)
	case "key":
		if action.Repeat < 0 {
			return errors.New("cuse: key repeat cannot be negative")
		}
		if action.Key == "" {
			return errors.New("cuse: key is required")
		}
		if _, _, err := ParseChord(action.Key); err != nil {
			return err
		}
		for _, modifier := range action.Modifiers {
			if _, err := mapModifier(modifier); err != nil {
				return err
			}
		}
	case "hold_key":
		if action.Key == "" {
			return errors.New("cuse: key is required")
		}
		if _, err := MapKey(action.Key); err != nil {
			return err
		}
		return checkDuration()
	case "wait":
		return checkDuration()
	default:
		return fmt.Errorf("cuse: unknown action %q", action.Name)
	}
	return nil
}

func (e *Executor) runAction(ctx context.Context, action Action) (Result, error) {
	switch action.Name {
	case "screenshot":
		return e.screenshot(0, 0, e.scaler.deviceW, e.scaler.deviceH)
	case "zoom":
		r := e.scaler.deviceRect(*action.Region)
		return e.screenshot(r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	case "left_click", "right_click", "middle_click", "double_click", "triple_click":
		button := map[string]string{
			"left_click": "left", "right_click": "right", "middle_click": "middle",
			"double_click": "left", "triple_click": "left",
		}[action.Name]
		if action.Coordinate != nil {
			x, y := e.scaler.ModelToLogical(action.Coordinate.X, action.Coordinate.Y)
			if err := e.driver.Move(x, y); err != nil {
				return Result{}, err
			}
		}
		return Result{}, e.withModifiers(ctx, action.Modifiers, func() error {
			switch action.Name {
			case "double_click":
				return e.driver.Click(button, true)
			case "triple_click":
				for i := 0; i < 3; i++ {
					if i > 0 {
						if err := waitContext(ctx, tripleClickGap); err != nil {
							return err
						}
					}
					if err := e.driver.Click(button, false); err != nil {
						return err
					}
				}
				return nil
			default:
				return e.driver.Click(button, false)
			}
		})
	case "left_click_drag":
		startX, startY := e.scaler.ModelToLogical(action.Start.X, action.Start.Y)
		endX, endY := e.scaler.ModelToLogical(action.End.X, action.End.Y)
		if err := e.driver.Move(startX, startY); err != nil {
			return Result{}, err
		}
		if err := e.driver.Toggle("left", true); err != nil {
			return Result{}, errors.Join(err, e.driver.Toggle("left", false))
		}
		moveErr := e.driver.Move(endX, endY)
		return Result{}, errors.Join(moveErr, e.driver.Toggle("left", false))
	case "mouse_move":
		x, y := e.scaler.ModelToLogical(action.Coordinate.X, action.Coordinate.Y)
		return Result{}, e.driver.Move(x, y)
	case "left_mouse_down":
		if _, held := e.heldButtons["left"]; held {
			return Result{}, nil
		}
		if err := e.driver.Toggle("left", true); err != nil {
			return Result{}, errors.Join(err, e.driver.Toggle("left", false))
		}
		e.heldButtons["left"] = struct{}{}
		return Result{}, nil
	case "left_mouse_up":
		err := e.driver.Toggle("left", false)
		if err == nil {
			delete(e.heldButtons, "left")
		}
		return Result{}, err
	case "cursor_position":
		lx, ly := e.driver.Location()
		x, y := e.scaler.LogicalToModel(lx, ly)
		return Result{Text: fmt.Sprintf("X=%d, Y=%d", x, y)}, nil
	case "scroll":
		if action.Coordinate != nil {
			x, y := e.scaler.ModelToLogical(action.Coordinate.X, action.Coordinate.Y)
			if err := e.driver.Move(x, y); err != nil {
				return Result{}, err
			}
		}
		return Result{}, e.withModifiers(ctx, action.Modifiers, func() error {
			return e.driver.Scroll(action.Amount, action.Direction)
		})
	case "type":
		if e.usesPaste(action.Text) {
			return Result{}, e.pasteText(action.Text)
		}
		return Result{}, e.driver.Type(action.Text)
	case "goto_cell":
		return Result{}, e.gotoCell(ctx, action.Cell)
	case "paste_block":
		return Result{}, e.pasteBlock(action.Text)
	case "key":
		key, mods, err := ParseChord(action.Key)
		if err != nil {
			return Result{}, err
		}
		for _, modifier := range action.Modifiers {
			mapped, err := mapModifier(modifier)
			if err != nil {
				return Result{}, err
			}
			mods = append(mods, mapped)
		}
		repeat := action.Repeat
		if repeat == 0 {
			repeat = 1
		}
		for range repeat {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
			if err := e.driver.KeyTap(key, mods...); err != nil {
				return Result{}, err
			}
		}
		return Result{}, nil
	case "hold_key":
		key, err := MapKey(action.Key)
		if err != nil {
			return Result{}, err
		}
		if err := e.driver.KeyToggle(key, true); err != nil {
			return Result{}, errors.Join(err, e.driver.KeyToggle(key, false))
		}
		waitErr := waitContext(ctx, action.Duration)
		return Result{}, errors.Join(waitErr, e.driver.KeyToggle(key, false))
	case "wait":
		return Result{}, waitContext(ctx, action.Duration)
	default:
		return Result{}, fmt.Errorf("cuse: unknown action %q", action.Name)
	}
}

func (e *Executor) screenshot(x, y, width, height int) (Result, error) {
	img, err := e.driver.Capture(x, y, width, height)
	if err != nil {
		return Result{}, err
	}
	if isBlank(img) {
		return Result{}, errors.New("cuse: blank screenshot")
	}
	var output bytes.Buffer
	if err := png.Encode(&output, e.scaler.resize(img)); err != nil {
		return Result{}, fmt.Errorf("cuse: encode screenshot: %w", err)
	}
	return Result{PNG: output.Bytes()}, nil
}

func (e *Executor) withModifiers(ctx context.Context, modifiers []string, action func() error) (err error) {
	pressed := make([]string, 0, len(modifiers))
	defer func() {
		for i := len(pressed) - 1; i >= 0; i-- {
			err = errors.Join(err, e.driver.KeyToggle(pressed[i], false))
		}
	}()
	for _, modifier := range modifiers {
		mapped, mapErr := mapModifier(modifier)
		if mapErr != nil {
			return mapErr
		}
		pressed = append(pressed, mapped)
		if err := e.driver.KeyToggle(mapped, true); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return action()
}

func mapModifier(name string) (string, error) {
	mapped, ok := lookupModifier(name)
	if !ok {
		return "", fmt.Errorf("cuse: unknown modifier %q", name)
	}
	return mapped, nil
}

func auditFields(action Action) map[string]any {
	fields := map[string]any{"name": action.Name}
	if action.Coordinate != nil {
		fields["x"], fields["y"] = action.Coordinate.X, action.Coordinate.Y
	}
	if action.Start != nil {
		fields["start_x"], fields["start_y"] = action.Start.X, action.Start.Y
	}
	if action.End != nil {
		fields["end_x"], fields["end_y"] = action.End.X, action.End.Y
	}
	if action.Region != nil {
		fields["x0"], fields["y0"] = action.Region.X0, action.Region.Y0
		fields["x1"], fields["y1"] = action.Region.X1, action.Region.Y1
	}
	if action.Name == "goto_cell" {
		if parsed, err := ParseCell(action.Cell); err == nil {
			fields["cell"] = parsed.Name
		}
	}
	return fields
}

func failure(err error) Result {
	if err == nil {
		return Result{Text: "OK"}
	}
	return Result{Text: err.Error(), Err: err}
}

func isKeyboardAction(name string) bool {
	return name == "key" || name == "type" || name == "hold_key" || name == "goto_cell" || name == "paste_block"
}

func (e *Executor) isProtectedTitle(title string) (string, bool) {
	if len(e.protectedWindows) == 0 {
		return "", false
	}
	lower := strings.ToLower(title)
	for _, item := range e.protectedWindows {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if strings.Contains(lower, strings.ToLower(trimmed)) {
			return trimmed, true
		}
	}
	return "", false
}

func (e *Executor) usesPaste(text string) bool {
	return e.pasteThreshold > 0 && utf8.RuneCountInString(text) > e.pasteThreshold
}

// pasteText puts text on the clipboard, sends the paste chord and restores the
// previous clipboard text. If the clipboard holds non-text data
// (ErrClipboardNotText), it leaves the clipboard untouched, records the
// fallback in the audit log, and falls back to typing character by character.
// Once WriteClipboard or PasteKeys is attempted, it never falls back to typing:
// a failed paste may already have inserted the text, and typing it again would
// duplicate it.
func (e *Executor) pasteText(text string) error {
	old, readErr := e.driver.ReadClipboard()
	if errors.Is(readErr, ErrClipboardNotText) {
		if err := e.gate.Record("clipboard", map[string]any{
			"name":      "type",
			"clipboard": "preserved",
			"fallback":  "type",
			"reason":    "non_text",
		}); err != nil {
			return fmt.Errorf("cuse: audit clipboard: %w", err)
		}
		return e.driver.Type(text)
	}
	if err := e.driver.WriteClipboard(text); err != nil {
		return fmt.Errorf("cuse: paste: write clipboard: %w", err)
	}
	if err := e.verifyClipboardText("type", text); err != nil {
		return fmt.Errorf("cuse: paste: %w", err)
	}
	pasteErr := e.driver.PasteKeys()
	if pasteErr == nil {
		time.Sleep(pasteSettle)
	}
	if readErr != nil {
		// The text is already sent; an audit failure here must not report the
		// action as failed, or the model would type it a second time.
		_ = e.gate.Record("clipboard", map[string]any{
			"name":      "type",
			"clipboard": "not restored",
			"reason":    "read_failed",
		})
	} else if e.driver.WriteClipboard(old) != nil {
		_ = e.gate.Record("clipboard", map[string]any{
			"name":      "type",
			"clipboard": "not restored",
			"reason":    "restore_failed",
		})
	}
	if pasteErr != nil {
		return fmt.Errorf("cuse: paste: send paste keys: %w", pasteErr)
	}
	return nil
}

// gotoCell selects a spreadsheet cell using the keyboard only: Esc cancels any
// cell edit, Ctrl+Home moves to A1, then Right and Down move by column and row.
// It does not open a dialog and never types the address.
func (e *Executor) gotoCell(ctx context.Context, addr string) error {
	cell, err := ParseCell(addr)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := e.driver.KeyTap("esc"); err != nil {
		return fmt.Errorf("cuse: goto_cell: press esc: %w", err)
	}
	if err := e.wait(ctx, gotoCellEscSettle); err != nil {
		return err
	}
	if err := e.pressCtrlHome(ctx); err != nil {
		return err
	}
	for range cell.Col - 1 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e.gate.Stopped() {
			return errors.New("cuse: execution stopped by gate")
		}
		if err := e.driver.KeyTap("right"); err != nil {
			return fmt.Errorf("cuse: goto_cell: press right: %w", err)
		}
	}
	for range cell.Row - 1 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if e.gate.Stopped() {
			return errors.New("cuse: execution stopped by gate")
		}
		if err := e.driver.KeyTap("down"); err != nil {
			return fmt.Errorf("cuse: goto_cell: press down: %w", err)
		}
	}
	return nil
}

// gotoCellEscSettle lets the spreadsheet finish cancelling a cell edit before
// Ctrl+Home is sent; 60ms was not enough on WPS (Ctrl+Home acted as Home).
const gotoCellEscSettle = 150 * time.Millisecond

// gotoCellModSettle separates holding Ctrl from pressing Home so the
// spreadsheet sees Ctrl as down when Home arrives.
const gotoCellModSettle = 30 * time.Millisecond

// pressCtrlHome holds Ctrl, taps Home, and always releases Ctrl again.
func (e *Executor) pressCtrlHome(ctx context.Context) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := e.driver.KeyToggle("ctrl", true); err != nil {
		return fmt.Errorf("cuse: goto_cell: hold ctrl: %w", err)
	}
	defer func() {
		if upErr := e.driver.KeyToggle("ctrl", false); upErr != nil && err == nil {
			err = fmt.Errorf("cuse: goto_cell: release ctrl: %w", upErr)
		}
	}()
	if err := e.wait(ctx, gotoCellModSettle); err != nil {
		return err
	}
	if err := e.driver.KeyTap("home"); err != nil {
		return fmt.Errorf("cuse: goto_cell: press home+ctrl: %w", err)
	}
	return e.wait(ctx, gotoCellModSettle)
}

var (
	errClipboardReadbackMismatch = errors.New("clipboard content changed after write; another program may have taken over the clipboard; no paste keys were sent; retry once")
	errClipboardReadbackNotText  = errors.New("clipboard holds non-text data after write (for example an image); another program may have taken over the clipboard; no paste keys were sent; retry once")
)

// verifyClipboardText reads the clipboard back after WriteClipboard(text) and
// requires the exact same string. On failure it records a clipboard audit entry
// (best effort) and returns an error; the caller must not send paste keys.
func (e *Executor) verifyClipboardText(name, text string) error {
	got, err := e.driver.ReadClipboard()
	if errors.Is(err, ErrClipboardNotText) {
		_ = e.gate.Record("clipboard", map[string]any{
			"name":      name,
			"clipboard": "not restored",
			"reason":    "readback_non_text",
		})
		return errClipboardReadbackNotText
	}
	if err != nil {
		_ = e.gate.Record("clipboard", map[string]any{
			"name":      name,
			"clipboard": "not restored",
			"reason":    "readback_failed",
		})
		return fmt.Errorf("read clipboard after write: %w; another program may have taken over the clipboard; no paste keys were sent; retry once", err)
	}
	if got != text {
		_ = e.gate.Record("clipboard", map[string]any{
			"name":      name,
			"clipboard": "not restored",
			"reason":    "readback_mismatch",
		})
		return errClipboardReadbackMismatch
	}
	return nil
}

// pasteBlock always pastes text through the clipboard regardless of length and
// restores the previous clipboard text. If the clipboard cannot be read as text
// (including non-text data such as an image), it fails without writing the
// clipboard or sending any keys. It never falls back to typing key by key.
func (e *Executor) pasteBlock(text string) error {
	old, readErr := e.driver.ReadClipboard()
	if errors.Is(readErr, ErrClipboardNotText) {
		if err := e.gate.Record("clipboard", map[string]any{
			"name":      "paste_block",
			"clipboard": "preserved",
			"reason":    "non_text",
		}); err != nil {
			return fmt.Errorf("cuse: paste_block: audit clipboard: %w", err)
		}
		return errors.New("cuse: paste_block: clipboard holds non-text data (for example an image); clear the clipboard or copy plain text first, then retry")
	}
	if readErr != nil {
		_ = e.gate.Record("clipboard", map[string]any{
			"name":      "paste_block",
			"clipboard": "preserved",
			"reason":    "read_failed",
		})
		return fmt.Errorf("cuse: paste_block: read clipboard: %w", readErr)
	}
	if err := e.driver.WriteClipboard(text); err != nil {
		return fmt.Errorf("cuse: paste_block: write clipboard: %w", err)
	}
	if err := e.verifyClipboardText("paste_block", text); err != nil {
		return fmt.Errorf("cuse: paste_block: %w", err)
	}
	if err := e.driver.PasteKeys(); err != nil {
		return fmt.Errorf("cuse: paste_block: send paste keys: %w", err)
	}
	time.Sleep(pasteBlockSettle)
	if e.driver.WriteClipboard(old) != nil {
		_ = e.gate.Record("clipboard", map[string]any{
			"name":      "paste_block",
			"clipboard": "not restored",
			"reason":    "restore_failed",
		})
	}
	return nil
}

func waitContext(ctx context.Context, duration time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if duration == 0 {
		return nil
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Close releases any inputs held across action calls.
func (e *Executor) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	var err error
	for button := range e.heldButtons {
		if releaseErr := e.driver.Toggle(button, false); releaseErr != nil {
			err = errors.Join(err, releaseErr)
			continue
		}
		delete(e.heldButtons, button)
	}
	return err
}
