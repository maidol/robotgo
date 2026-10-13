package cuse

import (
	"errors"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"testing"
)

type checkDriver struct {
	*fakeDriver
	sizeErr  error
	scaleErr error
	capErr   error
}

func newCheckDriver() *checkDriver {
	d := &checkDriver{fakeDriver: newFakeDriver()}
	d.screenW, d.screenH, d.scale = 1920, 1080, 1
	d.captureImg = patternedImage(1920, 1080)
	return d
}

func (d *checkDriver) ScreenSize() (int, int) {
	_ = d.record(driverCall{name: "screen_size"})
	if d.sizeErr != nil {
		return 0, 0
	}
	return d.screenW, d.screenH
}
func (d *checkDriver) ScaleF() float64 {
	_ = d.record(driverCall{name: "scale_f"})
	if d.scaleErr != nil {
		return math.NaN()
	}
	return d.scale
}
func (d *checkDriver) Capture(x, y, w, h int) (image.Image, error) {
	_ = d.record(driverCall{name: "capture", x: x, y: y, w: w, h: h})
	return d.captureImg, d.capErr
}

func noInputs(t *testing.T, d *checkDriver) {
	t.Helper()
	for _, call := range d.calls {
		switch call.name {
		case "move", "click", "toggle", "key_toggle", "key_tap", "type", "scroll":
			t.Errorf("input method called during SelfCheck: %+v", call)
		}
	}
}

func TestSelfCheckPassesWithoutInput(t *testing.T) {
	d := newCheckDriver()
	if err := SelfCheck(d); err != nil {
		t.Fatalf("M2-S6: valid driver rejected: %v", err)
	}
	if len(d.calls) != 3 || d.calls[0].name != "screen_size" || d.calls[1].name != "scale_f" || d.calls[2].name != "capture" || d.calls[2].x != 0 || d.calls[2].y != 0 || d.calls[2].w != 1920 || d.calls[2].h != 1080 {
		t.Fatalf("M2-S6: calls=%v", d.calls)
	}
	noInputs(t, d)
}

type accessCheckDriver struct {
	*checkDriver
	accessErr   error
	accessCalls int
}

func (d *accessCheckDriver) Access() error { d.accessCalls++; return d.accessErr }

func TestSelfCheckAccessFailurePrecedesCapture(t *testing.T) {
	want := errors.New("permission denied")
	d := &accessCheckDriver{checkDriver: newCheckDriver(), accessErr: want}
	err := SelfCheck(d)
	if err == nil || !strings.Contains(err.Error(), "access") || !errors.Is(err, want) || d.accessCalls != 1 {
		t.Fatalf("M2-S1: SelfCheck err=%v access calls=%d", err, d.accessCalls)
	}
	for _, call := range d.calls {
		if call.name == "capture" {
			t.Fatalf("M2-S1: Capture called before access passed: %v", d.calls)
		}
	}
	noInputs(t, d.checkDriver)
}

func TestSelfCheckRejectsInvalidScreenSize(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
	}{{"zero width", 0, 1080}, {"zero height", 1920, 0}, {"negative width", -1, 1080}, {"negative height", 1920, -1}} {
		t.Run(tc.name, func(t *testing.T) {
			d := newCheckDriver()
			d.screenW, d.screenH = tc.w, tc.h
			err := SelfCheck(d)
			if err == nil || !strings.Contains(err.Error(), "screen size") {
				t.Fatalf("M2-SIZE: error=%v", err)
			}
			if len(d.calls) != 1 || d.calls[0].name != "screen_size" {
				t.Fatalf("M2-SIZE: calls=%v", d.calls)
			}
			noInputs(t, d)
		})
	}
}

func TestSelfCheckRejectsInvalidScale(t *testing.T) {
	for _, scale := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		t.Run(strconv.FormatFloat(scale, 'g', -1, 64), func(t *testing.T) {
			d := newCheckDriver()
			d.scale = scale
			err := SelfCheck(d)
			if err == nil || !strings.Contains(err.Error(), "scale") {
				t.Fatalf("M2-SCALE: error=%v", err)
			}
			if len(d.calls) != 2 || d.calls[1].name != "scale_f" {
				t.Fatalf("M2-SCALE: calls=%v", d.calls)
			}
			noInputs(t, d)
		})
	}
}

func TestSelfCheckRejectsCaptureError(t *testing.T) {
	want := errors.New("unsupported")
	d := newCheckDriver()
	d.capErr = want
	err := SelfCheck(d)
	if err == nil || !strings.Contains(err.Error(), "capture") || !errors.Is(err, want) {
		t.Fatalf("M2-S2: error=%v", err)
	}
	if len(d.calls) != 3 || d.calls[2].name != "capture" {
		t.Fatalf("M2-S2: calls=%v", d.calls)
	}
	noInputs(t, d)
}

func TestSelfCheckRejectsNilCapture(t *testing.T) {
	d := newCheckDriver()
	d.captureImg = nil
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("M2-S3: SelfCheck panicked on nil image: %v", r)
		}
	}()
	err := SelfCheck(d)
	if err == nil || !strings.Contains(err.Error(), "capture") {
		t.Fatalf("M2-S3: error=%v", err)
	}
	noInputs(t, d)
}

func TestSelfCheckRejectsDeviceSizeMismatch(t *testing.T) {
	d := newCheckDriver()
	d.scale = 2
	d.captureImg = patternedImage(1920, 1080)
	err := SelfCheck(d)
	const diagnostic = "logical=1920x1080 scale=2 expected device=3840x2160 actual=1920x1080"
	if err == nil || !strings.Contains(err.Error(), "size mismatch") || !strings.Contains(err.Error(), diagnostic) {
		t.Fatalf("M2-S4: error=%v", err)
	}
	noInputs(t, d)
}

func TestSelfCheckAcceptsOnePixelDimensionDifference(t *testing.T) {
	d := newCheckDriver()
	d.captureImg = patternedImage(1921, 1079)
	if err := SelfCheck(d); err != nil {
		t.Fatalf("M2-SIZE-TOLERANCE: one-pixel difference rejected: %v", err)
	}
	noInputs(t, d)
}

func TestSelfCheckRejectsUniformImage(t *testing.T) {
	d := newCheckDriver()
	d.captureImg = solidImage(1920, 1080, color.Black)
	err := SelfCheck(d)
	if err == nil || !strings.Contains(err.Error(), "blank") {
		t.Fatalf("M2-S5: error=%v", err)
	}
	noInputs(t, d)
}

func patternedImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(w-1, h-1, color.RGBA{G: 255, A: 255})
	return img
}
