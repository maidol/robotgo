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
	"fmt"
	"image"
	"image/color"
	"math"
)

const (
	defaultMaxLongEdge = 1920
	defaultMaxPixels   = 1920 * 1080
	hardMaxLongEdge    = 2576
	hardMaxPixels      = 3_750_000
)

// Scaler converts between model, device-pixel, and logical coordinate spaces.
type Scaler struct {
	logicalW    int
	logicalH    int
	deviceW     int
	deviceH     int
	modelW      int
	modelH      int
	deviceScale float64
	scaleX      float64
	scaleY      float64
}

// NewScaler creates a scaler from the logical screen size and device scale.
func NewScaler(logicalW, logicalH int, deviceScale float64, cfg ScaleConfig) (*Scaler, error) {
	if logicalW <= 0 || logicalH <= 0 || deviceScale <= 0 || math.IsInf(deviceScale, 0) || math.IsNaN(deviceScale) {
		return nil, errors.New("cuse: invalid screen dimensions or scale")
	}
	if float64(logicalW)*deviceScale > float64(math.MaxInt) || float64(logicalH)*deviceScale > float64(math.MaxInt) {
		return nil, errors.New("cuse: device dimensions overflow")
	}
	deviceW := int(math.Round(float64(logicalW) * deviceScale))
	deviceH := int(math.Round(float64(logicalH) * deviceScale))
	if deviceW <= 0 || deviceH <= 0 {
		return nil, errors.New("cuse: invalid device dimensions")
	}

	if cfg.MaxLongEdge == 0 {
		cfg.MaxLongEdge = defaultMaxLongEdge
	}
	if cfg.MaxPixels == 0 {
		cfg.MaxPixels = defaultMaxPixels
	}
	if cfg.MaxLongEdge < 0 || cfg.MaxPixels < 0 {
		return nil, errors.New("cuse: scale limits must be positive")
	}
	if cfg.MaxLongEdge > hardMaxLongEdge || cfg.MaxPixels > hardMaxPixels {
		return nil, fmt.Errorf("cuse: scale limits exceed hard caps (%d pixels long edge, %d pixels total)", hardMaxLongEdge, hardMaxPixels)
	}
	longEdge := max(deviceW, deviceH)
	area := float64(deviceW) * float64(deviceH)
	scale := min(1, float64(cfg.MaxLongEdge)/float64(longEdge), math.Sqrt(float64(cfg.MaxPixels)/area))
	modelW := max(1, int(math.Round(float64(deviceW)*scale)))
	modelH := max(1, int(math.Round(float64(deviceH)*scale)))
	return &Scaler{
		logicalW:    logicalW,
		logicalH:    logicalH,
		deviceW:     deviceW,
		deviceH:     deviceH,
		modelW:      modelW,
		modelH:      modelH,
		deviceScale: deviceScale,
		scaleX:      float64(modelW) / float64(deviceW),
		scaleY:      float64(modelH) / float64(deviceH),
	}, nil
}

// ModelSize returns the model screenshot dimensions.
func (s *Scaler) ModelSize() (w, h int) { return s.modelW, s.modelH }

// ModelToLogical converts a model coordinate to logical screen coordinates.
func (s *Scaler) ModelToLogical(x, y int) (int, int) {
	return round(float64(x) / s.scaleX / s.deviceScale), round(float64(y) / s.scaleY / s.deviceScale)
}

// LogicalToModel converts logical screen coordinates to model coordinates.
func (s *Scaler) LogicalToModel(x, y int) (int, int) {
	return round(float64(x) * s.deviceScale * s.scaleX), round(float64(y) * s.deviceScale * s.scaleY)
}

// ModelToDevice converts a model coordinate to device pixels.
func (s *Scaler) ModelToDevice(x, y int) (int, int) {
	return round(float64(x) / s.scaleX), round(float64(y) / s.scaleY)
}

// DeviceToModel converts a device-pixel coordinate to model coordinates.
func (s *Scaler) DeviceToModel(x, y int) (int, int) {
	return round(float64(x) * s.scaleX), round(float64(y) * s.scaleY)
}

func (s *Scaler) validPoint(p Point) bool {
	return p.X >= 0 && p.X < s.modelW && p.Y >= 0 && p.Y < s.modelH
}

func (s *Scaler) validRegion(r Region) bool {
	return r.X0 >= 0 && r.X0 < r.X1 && r.X1 <= s.modelW &&
		r.Y0 >= 0 && r.Y0 < r.Y1 && r.Y1 <= s.modelH
}

func (s *Scaler) deviceRect(r Region) image.Rectangle {
	return image.Rect(
		int(math.Floor(float64(r.X0)/s.scaleX)),
		int(math.Floor(float64(r.Y0)/s.scaleY)),
		int(math.Ceil(float64(r.X1)/s.scaleX)),
		int(math.Ceil(float64(r.Y1)/s.scaleY)),
	)
}

func (s *Scaler) resize(src image.Image) image.Image {
	if src == nil {
		return nil
	}
	bounds := src.Bounds()
	width := max(1, round(float64(bounds.Dx())*s.scaleX))
	height := max(1, round(float64(bounds.Dy())*s.scaleY))
	if width == bounds.Dx() && height == bounds.Dy() && bounds.Min == (image.Point{}) {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		sy := bounds.Min.Y + y*bounds.Dy()/height
		for x := 0; x < width; x++ {
			sx := bounds.Min.X + x*bounds.Dx()/width
			dst.Set(x, y, color.RGBAModel.Convert(src.At(sx, sy)))
		}
	}
	return dst
}

func isBlank(img image.Image) bool {
	if img == nil || img.Bounds().Empty() {
		return true
	}
	bounds := img.Bounds()
	first := color.RGBAModel.Convert(img.At(bounds.Min.X, bounds.Min.Y))
	fr, fg, fb, fa := first.RGBA()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := color.RGBAModel.Convert(img.At(x, y)).RGBA()
			if r != fr || g != fg || b != fb || a != fa {
				return false
			}
		}
	}
	return true
}

func round(value float64) int { return int(math.Round(value)) }
