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
	"strings"
	"testing"
)

func TestParseCellValid(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Cell
	}{
		{"A1", Cell{1, 1, "A1"}},
		{"H2", Cell{8, 2, "H2"}},
		{"h2", Cell{8, 2, "H2"}},
		{"$H$2", Cell{8, 2, "H2"}},
		{"$H2", Cell{8, 2, "H2"}},
		{"H$2", Cell{8, 2, "H2"}},
		{"AZ200", Cell{52, 200, "AZ200"}},
		{"az200", Cell{52, 200, "AZ200"}},
	} {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseCell(tc.in)
			if err != nil {
				t.Fatalf("ParseCell(%q) error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("ParseCell(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestParseCellRejectsInvalidAddresses(t *testing.T) {
	for _, in := range []string{
		"", "0A", "A0", "A01", "AAA1", "BA1", "A201",
		" H2", "H2 ", "Sheet1!H2", "H2:H3", "H", "1",
		"$H$", "$$H2", "H2$",
	} {
		t.Run(fmt.Sprintf("%q", in), func(t *testing.T) {
			_, err := ParseCell(in)
			want := fmt.Sprintf("cuse: invalid cell address %q: want A1 form like H2 (columns A-AZ, rows 1-200)", in)
			if err == nil || err.Error() != want {
				t.Fatalf("ParseCell(%q) err = %v, want %q", in, err, want)
			}
		})
	}
}

func TestValidatePasteBlockText(t *testing.T) {
	if err := ValidatePasteBlockText(""); err == nil || err.Error() != "cuse: paste_block text is empty" {
		t.Fatalf("empty text err = %v", err)
	}
	tooLong := "cuse: paste_block text is too long (max 65536 bytes)"
	if err := ValidatePasteBlockText(strings.Repeat("a", 65537)); err == nil || err.Error() != tooLong {
		t.Fatalf("65537 bytes err = %v", err)
	}
	if err := ValidatePasteBlockText(strings.Repeat("中", 21846)); err == nil || err.Error() != tooLong {
		t.Fatalf("21846 CJK runes (65538 bytes) err = %v", err)
	}
	for _, ok := range []string{
		strings.Repeat("a", 65536),
		"=SUM(A1:B2)",
		"含\"引号\"与中文",
		"=IF(I2<H2,\"本周购汇\",\"暂缓\")",
	} {
		if err := ValidatePasteBlockText(ok); err != nil {
			t.Fatalf("ValidatePasteBlockText(%d bytes) error: %v", len(ok), err)
		}
	}
}
