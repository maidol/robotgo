package rgdriver

import (
	"errors"
	"fmt"
	"image"
	"testing"

	"github.com/go-vgo/robotgo/clipboard"
	"github.com/go-vgo/robotgo/cuse"
)

func TestAccessPassesFalseAndMapsResult(t *testing.T) {
	var args []bool
	granted := true
	d := newWithBackend(backend{checkAccess: func(showPrompt bool) bool { args = append(args, showPrompt); return granted }})
	if err := d.Access(); err != nil {
		t.Fatalf("M2-RG-ACCESS: Access() with permission returned %v", err)
	}
	if len(args) != 1 || args[0] {
		t.Fatalf("M2-RG-ACCESS: CheckAccess args=%v, want exactly [false]", args)
	}
	granted = false
	args = nil
	err := d.Access()
	if err == nil || err.Error() != "rgdriver: screen and input access not granted" {
		t.Fatalf("M2-RG-ACCESS: denied access error=%v", err)
	}
	if len(args) != 1 || args[0] {
		t.Fatalf("M2-RG-ACCESS: denied CheckAccess args=%v, want exactly [false]", args)
	}
}

func TestScreenSizeAndScaleForwardUnchanged(t *testing.T) {
	scaleArgs := -1
	d := newWithBackend(backend{
		getScreenSize: func() (int, int) { return 1920, 1080 },
		scaleF:        func(args ...int) float64 { scaleArgs = len(args); return 1.5 },
	})
	if w, h := d.ScreenSize(); w != 1920 || h != 1080 {
		t.Fatalf("M2-RG-SIZE: ScreenSize()=(%d,%d)", w, h)
	}
	if scale := d.ScaleF(); scale != 1.5 || scaleArgs != 0 {
		t.Fatalf("M2-RG-SIZE: ScaleF()=%v args=%d", scale, scaleArgs)
	}
}

func TestCapturePassesFourCoordinatesInOrder(t *testing.T) {
	var got []int
	want := image.NewRGBA(image.Rect(0, 0, 3, 4))
	d := newWithBackend(backend{captureImg: func(args ...int) (image.Image, error) { got = append([]int(nil), args...); return want, nil }})
	img, err := d.Capture(11, 22, 333, 444)
	if err != nil || img != want {
		t.Fatalf("M2-RG-CAPTURE: Capture result image=%v err=%v", img, err)
	}
	if len(got) != 4 || got[0] != 11 || got[1] != 22 || got[2] != 333 || got[3] != 444 {
		t.Fatalf("M2-RG-CAPTURE: CaptureImg args=%v, want [11 22 333 444]", got)
	}
}

func TestCaptureReturnsBackendErrorUnchanged(t *testing.T) {
	wantErr := errors.New("capture failed")
	d := newWithBackend(backend{captureImg: func(...int) (image.Image, error) { return nil, wantErr }})
	_, err := d.Capture(1, 2, 3, 4)
	if err != wantErr {
		t.Fatalf("M2-RG-CAPTURE-ERR: error=%v, want identical error %v", err, wantErr)
	}
}

func TestCaptureNilImageWithoutErrorFails(t *testing.T) {
	d := newWithBackend(backend{captureImg: func(...int) (image.Image, error) { return nil, nil }})
	_, err := d.Capture(0, 0, 1, 1)
	if err == nil || err.Error() != "rgdriver: CaptureImg returned a nil image without error" {
		t.Fatalf("M2-RG-NIL: Capture error=%v", err)
	}
}

func TestMoveAndLocationForwardUnchanged(t *testing.T) {
	wantErr := errors.New("move failed")
	var gotX, gotY int
	d := newWithBackend(backend{
		move:        func(x, y int, _ ...int) error { gotX, gotY = x, y; return wantErr },
		location:    func() (int, int) { return 301, 402 },
		locationErr: func() error { return wantErr },
	})
	if err := d.Move(101, 202); err != wantErr || gotX != 101 || gotY != 202 {
		t.Fatalf("M2-RG-MOUSE: Move args=(%d,%d) err=%v", gotX, gotY, err)
	}
	if x, y := d.Location(); x != 301 || y != 402 {
		t.Fatalf("M2-RG-MOUSE: Location()=(%d,%d)", x, y)
	}
	if err := d.LocationErr(); err != wantErr {
		t.Fatalf("M2-RG-MOUSE: LocationErr()=%v", err)
	}
	if New().b.locationErr == nil {
		t.Fatal("M2-RG-MOUSE: New leaves locationErr unset")
	}
}

func TestClickPassesButtonThenDoubleFlag(t *testing.T) {
	wantErr := errors.New("click failed")
	var got []any
	d := newWithBackend(backend{click: func(args ...any) error { got = append([]any(nil), args...); return wantErr }})
	err := d.Click("right", true)
	if err != wantErr || len(got) != 2 || got[0] != "right" || got[1] != true {
		t.Fatalf("M2-RG-CLICK: args=%#v err=%v", got, err)
	}
}

func TestTogglePassesExplicitDownAndUp(t *testing.T) {
	var calls [][]any
	d := newWithBackend(backend{toggle: func(args ...any) error { calls = append(calls, append([]any(nil), args...)); return nil }})
	if err := d.Toggle("left", true); err != nil {
		t.Fatalf("M2-RG-TOGGLE: down call failed: %v", err)
	}
	if err := d.Toggle("right", false); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || len(calls[0]) != 2 || calls[0][0] != "left" || calls[0][1] != "down" || len(calls[1]) != 2 || calls[1][0] != "right" || calls[1][1] != "up" {
		t.Fatalf("M2-RG-TOGGLE: args=%#v", calls)
	}
}

func TestKeyTogglePassesExplicitDownAndUp(t *testing.T) {
	var calls [][]any
	d := newWithBackend(backend{keyToggle: func(key string, args ...any) error { calls = append(calls, append([]any{key}, args...)); return nil }})
	if err := d.KeyToggle("ctrl", true); err != nil {
		t.Fatalf("M2-RG-KEYTOGGLE: down call failed: %v", err)
	}
	if err := d.KeyToggle("shift", false); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || len(calls[0]) != 2 || calls[0][0] != "ctrl" || calls[0][1] != "down" || len(calls[1]) != 2 || calls[1][0] != "shift" || calls[1][1] != "up" {
		t.Fatalf("M2-RG-KEYTOGGLE: args=%#v", calls)
	}
}

func TestKeyTapExpandsModifiers(t *testing.T) {
	var gotKey string
	var got []any
	d := newWithBackend(backend{keyTap: func(key string, args ...any) error { gotKey, got = key, append([]any(nil), args...); return nil }})
	if err := d.KeyTap("s", "ctrl", "shift"); err != nil {
		t.Fatalf("M2-RG-KEYTAP: call failed: %v", err)
	}
	if gotKey != "s" || len(got) != 2 || got[0] != "ctrl" || got[1] != "shift" {
		t.Fatalf("M2-RG-KEYTAP: key=%q args=%#v", gotKey, got)
	}
}

func TestTypeForwardsTextAndError(t *testing.T) {
	wantErr := errors.New("type failed")
	var got string
	d := newWithBackend(backend{typeStr: func(text string, _ ...int) error { got = text; return wantErr }})
	if err := d.Type("example text"); err != wantErr || got != "example text" {
		t.Fatalf("M2-RG-TYPE: text=%q err=%v", got, err)
	}
}

func TestScrollForwardsAmountAndDirection(t *testing.T) {
	wantErr := errors.New("scroll failed")
	var gotAmount int
	var gotArgs []any
	d := newWithBackend(backend{scrollDir: func(amount int, args ...any) error {
		gotAmount, gotArgs = amount, append([]any(nil), args...)
		return wantErr
	}})
	err := d.Scroll(7, "left")
	if err != wantErr || gotAmount != 7 || len(gotArgs) != 1 || gotArgs[0] != "left" {
		t.Fatalf("M2-RG-SCROLL: amount=%d args=%#v err=%v", gotAmount, gotArgs, err)
	}
}

func TestReadClipboardMapsNotTextAndPreservesOthers(t *testing.T) {
	otherErr := errors.New("clipboard locked")
	cases := []struct {
		name     string
		text     string
		err      error
		wantText string
		wantErr  error
	}{
		{"text", "hello", nil, "hello", nil},
		{"empty", "", nil, "", nil},
		{"non_text", "", clipboard.ErrNotText, "", cuse.ErrClipboardNotText},
		{"wrapped_non_text", "", fmt.Errorf("win: %w", clipboard.ErrNotText), "", cuse.ErrClipboardNotText},
		{"other_error", "", otherErr, "", otherErr},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newWithBackend(backend{
				readAll: func() (string, error) { return tc.text, tc.err },
			})
			got, err := d.ReadClipboard()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ReadClipboard err = %v, want %v", err, tc.wantErr)
			}
			if got != tc.wantText {
				t.Fatalf("ReadClipboard text = %q, want %q", got, tc.wantText)
			}
		})
	}
}
