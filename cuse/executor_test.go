package cuse

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"
)

func runOne(t *testing.T, d *fakeDriver, g *fakeGate, action Action) Result {
	t.Helper()
	e := newTestExecutor(t, d, g)
	return e.Execute(context.Background(), []Action{action})[0]
}

func point(x, y int) *Point { return &Point{X: x, Y: y} }

func TestExecuteAll17ActionNames(t *testing.T) {
	d := newFakeDriver()
	d.screenW, d.screenH, d.scale = 4, 4, 1
	d.captureImg = ditheredImage(4, 4)
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)
	actions := []Action{
		{Name: "screenshot"},
		{Name: "zoom", Region: &Region{0, 0, 4, 4}},
		{Name: "left_click", Coordinate: point(1, 1)},
		{Name: "right_click", Coordinate: point(1, 1)},
		{Name: "middle_click", Coordinate: point(1, 1)},
		{Name: "double_click", Coordinate: point(1, 1)},
		{Name: "triple_click", Coordinate: point(1, 1)},
		{Name: "left_click_drag", Start: point(0, 0), End: point(2, 2)},
		{Name: "mouse_move", Coordinate: point(1, 1)},
		{Name: "left_mouse_down"},
		{Name: "left_mouse_up"},
		{Name: "cursor_position"},
		{Name: "scroll", Amount: 1, Direction: "up"},
		{Name: "type", Text: "hello"},
		{Name: "key", Key: "ctrl+s"},
		{Name: "hold_key", Key: "alt", Duration: time.Millisecond},
		{Name: "wait", Duration: time.Millisecond},
	}
	results := e.Execute(context.Background(), actions)
	if len(results) != len(actions) {
		t.Fatalf("got %d results for %d actions", len(results), len(actions))
	}
	for i, result := range results {
		if result.Err != nil {
			t.Errorf("action %q failed: %v", actions[i].Name, result.Err)
		}
	}
}

func TestGateStoppedPreventsDriverCall(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{stopped: true}
	result := runOne(t, d, g, Action{Name: "mouse_move", Coordinate: point(10, 10)})
	if result.Err == nil || len(d.calls) != 0 || strings.Join(g.calls, ",") != "stopped" {
		t.Fatalf("M1-STOP: stopped action result=%+v Driver calls=%v Gate calls=%v", result, d.calls, g.calls)
	}
}

func TestGateRecordErrorPreventsDriverCall(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{recordErr: errors.New("audit unavailable")}
	result := runOne(t, d, g, Action{Name: "mouse_move", Coordinate: point(10, 10)})
	if result.Err == nil || len(d.calls) != 0 || strings.Join(g.calls, ",") != "stopped,record:action" {
		t.Fatalf("M1-REC: audit failure result=%+v Driver calls=%v Gate calls=%v", result, d.calls, g.calls)
	}
}

func TestGateRunsStoppedThenRecordBeforeFailsafe(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{}
	result := runOne(t, d, g, Action{Name: "mouse_move", Coordinate: point(10, 10)})
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if strings.Join(g.calls, ",") != "stopped,record:action" {
		t.Fatalf("Gate order = %v", g.calls)
	}
	if len(d.calls) != 2 || d.calls[0].name != "location" || d.calls[1].name != "move" {
		t.Fatalf("Driver calls = %v, want Location then Move", d.calls)
	}
}

func TestAuditFieldsOmitTextAndKeyContent(t *testing.T) {
	d := newFakeDriver()
	g := &fakeGate{}
	e := newTestExecutor(t, d, g)
	results := e.Execute(context.Background(), []Action{
		{Name: "type", Text: "SECRET-TEXT"},
		{Name: "key", Key: "ctrl+SECRETKEY"},
	})
	if len(results) != 2 || results[0].Err != nil || results[1].Err == nil {
		t.Fatalf("unexpected results: %+v", results)
	}
	encoded, err := json.Marshal(g.fields)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatalf("audit leaked input content: %s", encoded)
	}
	if len(g.fields) != 2 || g.fields[0]["name"] != "type" || g.fields[1]["name"] != "key" {
		t.Fatalf("audit fields = %#v", g.fields)
	}
}

func TestFailsafeRejectsOriginBeforeActionDriverCall(t *testing.T) {
	d := newFakeDriver()
	d.locationX, d.locationY = 0, 0
	result := runOne(t, d, &fakeGate{}, Action{Name: "mouse_move", Coordinate: point(10, 10)})
	if result.Err == nil {
		t.Fatal("M1-G4: origin position was not rejected")
	}
	if len(d.calls) != 1 || d.calls[0].name != "location" {
		t.Fatalf("M1-G4: Driver calls = %v, want Location only", d.calls)
	}
}

func TestOutOfBoundsCoordinateRejectsWithoutMove(t *testing.T) {
	d := newFakeDriver()
	e := newTestExecutor(t, d, &fakeGate{})
	w, _ := e.scaler.ModelSize()
	result := e.Execute(context.Background(), []Action{{Name: "mouse_move", Coordinate: point(w, 10)}})[0]
	if result.Err == nil || !strings.Contains(result.Err.Error(), "coordinate") {
		t.Fatalf("M1-G6: out-of-bounds error=%v, want coordinate error", result.Err)
	}
	for _, call := range d.calls {
		if call.name == "move" {
			t.Fatalf("M1-G6: Driver.Move called with invalid coordinate: %+v", call)
		}
	}
}

func TestClickAtScale2MovesToLogicalCoordinates(t *testing.T) {
	d := newFakeDriver()
	d.screenW, d.screenH, d.scale = 960, 540, 2
	e := newTestExecutor(t, d, &fakeGate{})
	e.Execute(context.Background(), []Action{{Name: "left_click", Coordinate: point(1000, 600)}})
	for _, call := range d.calls {
		if call.name == "move" {
			if call.x != 500 || call.y != 300 {
				t.Fatalf("M1-SCALE: Move(%d,%d), want (500,300)", call.x, call.y)
			}
			return
		}
	}
	t.Fatal("M1-SCALE: Driver.Move was not called")
}

func TestClickReleasesModifierWhenClickFails(t *testing.T) {
	d := newFakeDriver()
	d.errByCall["click"] = errors.New("click failed")
	result := runOne(t, d, &fakeGate{}, Action{Name: "left_click", Coordinate: point(10, 10), Modifiers: []string{"ctrl"}})
	if result.Err == nil {
		t.Fatal("M1-G1: failed click returned no error")
	}
	var down, up bool
	for _, call := range d.calls {
		if call.name == "key_toggle" && call.key == "ctrl" {
			down = down || call.down
			up = up || !call.down
		}
	}
	if !down || !up {
		t.Fatalf("M1-G1: ctrl down/up not paired: calls=%v", d.calls)
	}
}

func TestDragReleasesButtonWhenEndMoveFails(t *testing.T) {
	d := newFakeDriver()
	d.moveErrAt = 2
	result := runOne(t, d, &fakeGate{}, Action{Name: "left_click_drag", Start: point(1, 1), End: point(2, 2)})
	if result.Err == nil {
		t.Fatal("drag with a failed end move returned no error")
	}
	var down, up bool
	for _, call := range d.calls {
		if call.name == "toggle" && call.button == "left" {
			down = down || call.down
			up = up || !call.down
		}
	}
	if !down || !up {
		t.Fatalf("left button down/up not paired: calls=%v", d.calls)
	}
}

func TestHoldKeyCancellationReleasesKey(t *testing.T) {
	d := newFakeDriver()
	e := newTestExecutor(t, d, &fakeGate{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.afterCall = func(call driverCall) {
		if call.name == "key_toggle" && call.down {
			cancel()
		}
	}
	result := e.Execute(ctx, []Action{{Name: "hold_key", Key: "alt", Duration: 50 * time.Millisecond}})[0]
	if result.Err == nil {
		t.Fatal("cancelled hold_key returned no error")
	}
	var down, up bool
	for _, call := range d.calls {
		if call.name == "key_toggle" && call.key == "alt" {
			down = down || call.down
			up = up || !call.down
		}
	}
	if !down || !up {
		t.Fatalf("cancelled hold did not release key: calls=%v", d.calls)
	}
}

func TestCloseReleasesPersistentMouseButton(t *testing.T) {
	d := newFakeDriver()
	e := newTestExecutor(t, d, &fakeGate{})
	result := e.Execute(context.Background(), []Action{{Name: "left_mouse_down"}})[0]
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	var down, up int
	for _, call := range d.calls {
		if call.name == "toggle" && call.button == "left" {
			if call.down {
				down++
			} else {
				up++
			}
		}
	}
	if down != 1 || up != 1 {
		t.Fatalf("left toggle counts down=%d up=%d; calls=%v", down, up, d.calls)
	}
}

func TestCloseReleasesAllOutstandingInputs(t *testing.T) {
	d := newFakeDriver()
	e := newTestExecutor(t, d, &fakeGate{})
	e.Execute(context.Background(), []Action{{Name: "left_mouse_down"}})
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if len(d.calls) == 0 {
		t.Fatal("Close did not call Driver to release outstanding mouse input")
	}
	if d.calls[len(d.calls)-1].name != "toggle" || d.calls[len(d.calls)-1].down {
		t.Fatalf("Close did not release outstanding mouse input: %v", d.calls)
	}
}

func TestUniformScreenshotReturnsBlankError(t *testing.T) {
	d := newFakeDriver()
	d.screenW, d.screenH = 4, 4
	d.captureImg = solidImage(8, 8, color.Black)
	result := runOne(t, d, &fakeGate{}, Action{Name: "screenshot"})
	if result.Err == nil || !strings.Contains(result.Err.Error(), "blank") {
		t.Fatalf("M1-G2: screenshot error = %v, want blank error", result.Err)
	}
}

func TestUniformZoomReturnsBlankError(t *testing.T) {
	d := newFakeDriver()
	d.screenW, d.screenH = 4, 4
	d.captureImg = solidImage(8, 8, color.Black)
	result := runOne(t, d, &fakeGate{}, Action{Name: "zoom", Region: &Region{0, 0, 4, 4}})
	if result.Err == nil || !strings.Contains(result.Err.Error(), "blank") {
		t.Fatalf("zoom error = %v, want blank error", result.Err)
	}
}

func TestScreenshotReturnsModelSizedPNG(t *testing.T) {
	d := newFakeDriver()
	d.screenW, d.screenH = 4, 2
	d.captureImg = ditheredImage(4, 2)
	result := runOne(t, d, &fakeGate{}, Action{Name: "screenshot"})
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	img, err := pngDecode(result.PNG)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(4, 2) {
		t.Fatalf("screenshot PNG size=%v, want (4,2)", got)
	}
}

func TestZoomCapturesDeviceRegionAndPreservesFullScreenCoordinates(t *testing.T) {
	d := newFakeDriver()
	d.screenW, d.screenH, d.scale = 20, 10, 2
	d.captureImg = ditheredImage(40, 20)
	e := newTestExecutor(t, d, &fakeGate{})
	results := e.Execute(context.Background(), []Action{
		{Name: "zoom", Region: &Region{10, 5, 20, 10}},
		{Name: "mouse_move", Coordinate: point(30, 15)},
	})
	if results[0].Err != nil || results[1].Err != nil {
		t.Fatalf("results=%+v", results)
	}
	var gotCapture, gotMove bool
	for _, call := range d.calls {
		switch call.name {
		case "capture":
			gotCapture = true
			if call.x != 10 || call.y != 5 || call.w != 10 || call.h != 5 {
				t.Errorf("zoom Capture rectangle=(%d,%d,%d,%d), want (10,5,10,5)", call.x, call.y, call.w, call.h)
			}
		case "move":
			gotMove = true
			if call.x != 15 || call.y != 8 {
				t.Errorf("post-zoom Move=(%d,%d), want (15,8)", call.x, call.y)
			}
		}
	}
	if !gotCapture || !gotMove {
		t.Fatalf("missing capture or move call: %v", d.calls)
	}
	img, err := pngDecode(results[0].PNG)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(10, 5) {
		t.Fatalf("zoom PNG dimensions=%v, want (10,5)", got)
	}
}

func TestBatchStopsAfterFirstFailureWithExactText(t *testing.T) {
	d := newFakeDriver()
	d.errByCall["click"] = errors.New("click failure")
	e := newTestExecutor(t, d, &fakeGate{})
	results := e.Execute(context.Background(), []Action{
		{Name: "mouse_move", Coordinate: point(10, 10)},
		{Name: "left_click", Coordinate: point(10, 10)},
		{Name: "type", Text: "must not run"},
	})
	if len(results) != 3 || results[1].Err == nil || results[2].Err == nil || results[2].Text != "Not executed: an earlier computer action in this turn failed." {
		t.Fatalf("M1-G5: results=%+v; later result text was not the required exact message", results)
	}
	for _, call := range d.calls {
		if call.name == "type" {
			t.Fatalf("M1-G5: later action executed: %v", d.calls)
		}
	}
}

func TestBatchResultLengthMatchesInput(t *testing.T) {
	results := newTestExecutor(t, newFakeDriver(), &fakeGate{}).Execute(context.Background(), []Action{{Name: "wait", Duration: time.Millisecond}, {Name: "wait", Duration: time.Millisecond}})
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
}

func TestWaitCancellationStopsBatch(t *testing.T) {
	d := newFakeDriver()
	e := newTestExecutor(t, d, &fakeGate{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	results := e.Execute(ctx, []Action{{Name: "wait", Duration: time.Millisecond}, {Name: "mouse_move", Coordinate: point(10, 10)}})
	if results[0].Err == nil || results[1].Text != notExecutedText {
		t.Fatalf("canceled batch results=%+v", results)
	}
	for _, call := range d.calls {
		if call.name == "move" {
			t.Fatalf("action after canceled wait executed: %v", d.calls)
		}
	}
}

func TestKeyChordRepeatAndScrollSequence(t *testing.T) {
	d := newFakeDriver()
	e := newTestExecutor(t, d, &fakeGate{})
	results := e.Execute(context.Background(), []Action{
		{Name: "key", Key: "ctrl+s", Repeat: 2},
		{Name: "scroll", Amount: 3, Direction: "down", Coordinate: point(20, 20)},
	})
	if results[0].Err != nil || results[1].Err != nil {
		t.Fatalf("results=%+v", results)
	}
	keyTaps, scrolls := 0, 0
	for _, call := range d.calls {
		if call.name == "key_tap" {
			keyTaps++
			if call.key != "s" || len(call.mods) != 1 || call.mods[0] != "ctrl" {
				t.Errorf("KeyTap call=%+v", call)
			}
		}
		if call.name == "scroll" {
			scrolls++
			if call.amount != 3 || call.direction != "down" {
				t.Errorf("Scroll call=%+v", call)
			}
		}
	}
	if keyTaps != 2 || scrolls != 1 {
		t.Fatalf("key taps=%d scroll calls=%d", keyTaps, scrolls)
	}
}

func TestTripleClickUsesThreeSingleClicks(t *testing.T) {
	d := newFakeDriver()
	result := runOne(t, d, &fakeGate{}, Action{Name: "triple_click", Coordinate: point(10, 10)})
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	clicks := 0
	for _, call := range d.calls {
		if call.name == "click" {
			clicks++
			if call.double {
				t.Fatal("triple click unexpectedly used native double click")
			}
		}
	}
	if clicks != 3 {
		t.Fatalf("got %d clicks, want 3", clicks)
	}
}

func solidImage(w, h int, c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func ditheredImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 31), G: uint8(y * 47), A: 255})
		}
	}
	return img
}

func pngDecode(data []byte) (image.Image, error) {
	return png.Decode(strings.NewReader(string(data)))
}

// unreadableDriver reports the origin because the position cannot be read.
type unreadableDriver struct {
	*fakeDriver
	err error
}

func (d unreadableDriver) LocationErr() error { return d.err }

// Both cases refuse the action; only the reason differs.
func TestOriginTellsFailsafeFromUnreadablePointer(t *testing.T) {
	unreadable := errors.New("GetCursorPos: Access is denied.")
	for _, tc := range []struct {
		err       error
		want, not string
	}{
		{nil, "failsafe stopped execution at origin", "cannot read the mouse position"},
		{unreadable, "cannot read the mouse position", "failsafe"},
	} {
		d := newFakeDriver()
		d.locationX, d.locationY = 0, 0
		e, err := NewExecutor(unreadableDriver{d, tc.err}, &fakeGate{}, ScaleConfig{})
		if err != nil {
			t.Fatal(err)
		}
		d.resetCalls()
		result := e.Execute(context.Background(), []Action{{Name: "mouse_move", Coordinate: point(10, 10)}})[0]
		if result.Err == nil || !strings.Contains(result.Err.Error(), tc.want) || strings.Contains(result.Err.Error(), tc.not) || tc.err != nil && !errors.Is(result.Err, tc.err) {
			t.Errorf("LocationErr %v: got %v", tc.err, result.Err)
		}
		if len(d.calls) != 1 || d.calls[0].name != "location" {
			t.Errorf("LocationErr %v: driver calls = %v, want Location only", tc.err, d.calls)
		}
	}
}
