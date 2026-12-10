// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package cheats

import (
	"strings"
	"unicode"
)

// Mega Drive bus address ranges used by cheat codes.
const (
	mdROMEnd   = 0x400000 // end of the cartridge ROM area
	mdRAMStart = 0xE00000 // first address of work RAM and its mirrors
	mdRAMEnd   = 0xFFFFFF // last address of work RAM
)

// splitMegaDriveCodes splits a Mega Drive code string into codes at "+",
// spaces and new lines. Two 4 character parts in a row are one Game Genie
// code written with a space in place of the dash, such as "ABCD EFGH".
func splitMegaDriveCodes(code string) []string {
	tokens := strings.FieldsFunc(code, func(r rune) bool {
		return r == '+' || unicode.IsSpace(r)
	})
	var codes []string
	for i := 0; i < len(tokens); i++ {
		if len(tokens[i]) == 4 && i+1 < len(tokens) && len(tokens[i+1]) == 4 {
			codes = append(codes, tokens[i]+"-"+tokens[i+1])
			i++
			continue
		}
		codes = append(codes, tokens[i])
	}
	return codes
}
