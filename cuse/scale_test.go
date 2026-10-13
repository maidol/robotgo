package cuse

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

func TestNewScalerDefaults(t *testing.T) {
	s, err := NewScaler(1920, 1080, 1, ScaleConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if w, h := s.ModelSize(); w != 1920 || h != 1080 {
		t.Fatalf("ModelSize() = %dx%d, want 1920x1080", w, h)
	}
}

func TestNewScalerRejectsInvalidDimensionsAndScale(t *testing.T) {
	cases := []struct {
		name  string
		w, h  int
		scale float64
	}{
		{name: "zero width", w: 0, h: 10, scale: 1},
		{name: "negative height", w: 10, h: -1, scale: 1},
		{name: "zero scale", w: 10, h: 10, scale: 0},
		{name: "negative scale", w: 10, h: 10, scale: -1},
		{name: "infinite scale", w: 10, h: 10, scale: math.Inf(1)},
		{name: "NaN scale", w: 10, h: 10, scale: math.NaN()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewScaler(tc.w, tc.h, tc.scale, ScaleConfig{}); err == nil {
				t.Fatal("NewScaler accepted invalid input")
			}
		})
	}
}

func TestNewScalerRejectsHardLimits(t *testing.T) {
	for _, cfg := range []ScaleConfig{
		{MaxLongEdge: 2577},
		{MaxPixels: 3_750_001},
		{MaxLongEdge: -1},
		{MaxPixels: -1},
	} {
		if _, err := NewScaler(1920, 1080, 1, cfg); err == nil {
			t.Fatalf("NewScaler accepted config %+v", cfg)
		}
	}
}

func TestCoordinateRoundTripAtScaleFactors(t *testing.T) {
	for _, deviceScale := range []float64{1, 1.5, 2} {
		t.Run(map[float64]string{1: "1x", 1.5: "1_5x", 2: "2x"}[deviceScale], func(t *testing.T) {
			s, err := NewScaler(1000, 700, deviceScale, ScaleConfig{})
			if err != nil {
				t.Fatal(err)
			}
			for _, point := range []Point{{0, 0}, {17, 33}, {500, 350}, {999, 699}} {
				lx, ly := s.ModelToLogical(point.X, point.Y)
				x, y := s.LogicalToModel(lx, ly)
				if abs(x-point.X) > 1 || abs(y-point.Y) > 1 {
					t.Errorf("round trip %v -> (%d,%d) -> (%d,%d)", point, lx, ly, x, y)
				}
			}
		})
	}
}

func TestLargeDisplayShrinksBeforeMapping(t *testing.T) {
	s, err := NewScaler(2000, 1500, 2, ScaleConfig{})
	if err != nil {
		t.Fatal(err)
	}
	w, h := s.ModelSize()
	if w >= 4000 || h >= 3000 || w > 1920 || h > 1920 {
		t.Fatalf("large display was not reduced: %dx%d", w, h)
	}
}

func TestCoordinateConversionRoundsToNearestPixel(t *testing.T) {
	s, err := NewScaler(1000, 500, 1.5, ScaleConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if x, y := s.ModelToLogical(3, 3); x != 2 || y != 2 {
		t.Fatalf("ModelToLogical(3,3) = (%d,%d), want (2,2)", x, y)
	}
}

func TestRegionBoundsAndDeviceRect(t *testing.T) {
	s, err := NewScaler(1920, 1080, 1, ScaleConfig{})
	if err != nil {
		t.Fatal(err)
	}
	w, h := s.ModelSize()
	if !s.validRegion(Region{0, 0, w, h}) {
		t.Fatalf("full-screen half-open region should be valid: %dx%d", w, h)
	}
	if s.validRegion(Region{0, 0, w + 1, h}) {
		t.Fatal("region extending beyond the right edge was accepted")
	}
	if s.validRegion(Region{0, 0, 0, h}) {
		t.Fatal("zero-width region was accepted")
	}
	if got := s.deviceRect(Region{10, 20, 30, 40}); got != image.Rect(10, 20, 30, 40) {
		t.Fatalf("deviceRect = %v, want %v", got, image.Rect(10, 20, 30, 40))
	}
}

func TestUniformColorImageIsBlank(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			img.Set(x, y, color.RGBA{R: 30, G: 40, B: 50, A: 255})
		}
	}
	if !isBlank(img) {
		t.Fatal("uniform-color image was not considered blank")
	}
}

func TestResizeAndPNGDimensions(t *testing.T) {
	s, err := NewScaler(4, 2, 1, ScaleConfig{})
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	img.Set(1, 0, color.RGBA{G: 255, A: 255})
	resized := s.resize(img)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, resized); err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Bounds().Size(); got != image.Pt(4, 2) {
		t.Fatalf("PNG dimensions = %v, want (4,2)", got)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
