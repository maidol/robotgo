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
	"fmt"
	"math"
)

// SelfCheck verifies that the driver can capture the display without injecting input.
func SelfCheck(d Driver) error {
	if access, ok := d.(interface{ Access() error }); ok {
		if err := access.Access(); err != nil {
			return fmt.Errorf("cuse: access check failed; grant screen-recording permission: %w", err)
		}
	}

	logicalW, logicalH := d.ScreenSize()
	if logicalW <= 0 || logicalH <= 0 {
		return fmt.Errorf("cuse: invalid screen size %dx%d", logicalW, logicalH)
	}

	scale := d.ScaleF()
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return fmt.Errorf("cuse: invalid scale %v", scale)
	}

	deviceW, okW := deviceDimension(logicalW, scale)
	deviceH, okH := deviceDimension(logicalH, scale)
	if !okW || !okH {
		return fmt.Errorf("cuse: invalid scale %v", scale)
	}

	img, err := d.Capture(0, 0, deviceW, deviceH)
	if err != nil {
		return fmt.Errorf("cuse: capture failed: %w", err)
	}
	if img == nil {
		return fmt.Errorf("cuse: capture failed: returned nil image")
	}

	actualW, actualH := img.Bounds().Dx(), img.Bounds().Dy()
	if !withinOnePixel(actualW, deviceW) || !withinOnePixel(actualH, deviceH) {
		return fmt.Errorf("cuse: size mismatch: logical=%dx%d scale=%g expected device=%dx%d actual=%dx%d", logicalW, logicalH, scale, deviceW, deviceH, actualW, actualH)
	}
	if isBlank(img) {
		return fmt.Errorf("cuse: blank screenshot; verify screen-capture access and active desktop")
	}
	return nil
}

func deviceDimension(logical int, scale float64) (int, bool) {
	dimension := math.Round(float64(logical) * scale)
	maxInt := float64(int(^uint(0) >> 1))
	if dimension <= 0 || math.IsInf(dimension, 0) || dimension >= maxInt {
		return 0, false
	}
	return int(dimension), true
}

func withinOnePixel(a, b int) bool {
	if a < b {
		return uint(b)-uint(a) <= 1
	}
	return uint(a)-uint(b) <= 1
}
