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
	"strings"
)

const (
	// MaxCellCols is the largest spreadsheet column goto_cell accepts (AZ).
	MaxCellCols = 52
	// MaxCellRows is the largest spreadsheet row goto_cell accepts.
	MaxCellRows = 200
	// MaxPasteBlockBytes is the largest paste_block text accepted, in UTF-8 bytes.
	MaxPasteBlockBytes = 65536
)

// Cell is a spreadsheet address in A1 form.
type Cell struct {
	Col  int    // 1-based column, 1..MaxCellCols
	Row  int    // 1-based row, 1..MaxCellRows
	Name string // normalized address, e.g. "H2"
}

// ParseCell parses an A1-form spreadsheet address such as "H2" or "$H$2".
// Letters are case-insensitive; a "$" before the column and/or row is allowed.
// Columns are limited to A-AZ and rows to 1-MaxCellRows.
func ParseCell(addr string) (Cell, error) {
	invalid := fmt.Errorf("cuse: invalid cell address %q: want A1 form like H2 (columns A-AZ, rows 1-200)", addr)
	s := addr
	if strings.HasPrefix(s, "$") {
		s = s[1:]
	}
	letters := 0
	for letters < len(s) && ((s[letters] >= 'A' && s[letters] <= 'Z') || (s[letters] >= 'a' && s[letters] <= 'z')) {
		letters++
	}
	if letters == 0 || letters > 2 {
		return Cell{}, invalid
	}
	colName := strings.ToUpper(s[:letters])
	col := 0
	for i := 0; i < len(colName); i++ {
		col = col*26 + int(colName[i]-'A') + 1
	}
	if col > MaxCellCols {
		return Cell{}, invalid
	}
	rest := s[letters:]
	if strings.HasPrefix(rest, "$") {
		rest = rest[1:]
	}
	if len(rest) == 0 || len(rest) > 3 || rest[0] == '0' {
		return Cell{}, invalid
	}
	row := 0
	for i := 0; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return Cell{}, invalid
		}
		row = row*10 + int(rest[i]-'0')
	}
	if row < 1 || row > MaxCellRows {
		return Cell{}, invalid
	}
	name := colName + rest
	return Cell{Col: col, Row: row, Name: name}, nil
}

// ValidatePasteBlockText checks the text passed to paste_block.
func ValidatePasteBlockText(text string) error {
	if text == "" {
		return errors.New("cuse: paste_block text is empty")
	}
	if len(text) > MaxPasteBlockBytes {
		return errors.New("cuse: paste_block text is too long (max 65536 bytes)")
	}
	return nil
}
