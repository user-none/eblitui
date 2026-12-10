// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package cheats

import (
	"fmt"
	"strings"
)

// mdGGAlphabet is the Mega Drive Game Genie character set. Each character
// is 5 bits, its index in the string.
const mdGGAlphabet = "ABCDEFGHJKLMNPRSTVWXYZ0123456789"

// decodeMegaDriveGG decodes one Mega Drive Game Genie code: 8 characters,
// written as XXXX-XXXX or without the dash. The code patches a 16-bit word
// of cartridge ROM.
//
// ok is false when the code does not have the shape of a Game Genie code.
// A code with that shape is rejected when it has a character outside the
// Game Genie set, an odd address, or an address outside the cartridge ROM
// area.
func decodeMegaDriveGG(code string) ([]Op, bool, error) {
	chars, ok := mdGGChars(code)
	if !ok {
		return nil, false, nil
	}
	addr, value, err := mdGGDecode(chars)
	if err != nil {
		return nil, true, err
	}
	if addr%2 != 0 {
		return nil, true, fmt.Errorf("odd address %06X", addr)
	}
	if addr >= mdROMEnd {
		return nil, true, fmt.Errorf("address %06X is outside the cartridge ROM", addr)
	}
	return []Op{{Kind: OpSet, Space: SpaceROM, Addr: addr, Size: 2, Mask: 0xFF, Value: value, BigEndian: true}}, true, nil
}

// normalizeMegaDriveGG returns a Game Genie code decoded by
// decodeMegaDriveGG as it is written: upper case, with a dash after the
// fourth character, such as RHDT-C6VJ.
func normalizeMegaDriveGG(code string) string {
	chars, _ := mdGGChars(code)
	return chars[:4] + "-" + chars[4:]
}

// mdGGChars returns the 8 code characters, upper case, of a code shaped
// like a Game Genie code: 8 letters and digits, with or without a dash
// after the fourth.
func mdGGChars(code string) (string, bool) {
	if len(code) == 9 && code[4] == '-' {
		code = code[:4] + code[5:]
	}
	if len(code) != 8 {
		return "", false
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
			return "", false
		}
	}
	return strings.ToUpper(code), true
}

// mdGGDecode decodes 8 upper case Game Genie characters to the bus address
// and 16-bit value they patch. The 40 bits of the characters, first
// character highest, are bytes c0-c4. The address is c2 c1 c4, high to
// low. The value's high byte is c3 rotated right by 3 bits and its low
// byte is c0.
func mdGGDecode(chars string) (addr, value uint32, err error) {
	var bits uint64
	for i := 0; i < len(chars); i++ {
		n := strings.IndexByte(mdGGAlphabet, chars[i])
		if n < 0 {
			return 0, 0, fmt.Errorf("%q is not a Game Genie character", chars[i])
		}
		bits = bits<<5 | uint64(n)
	}
	c0 := uint32(bits>>32) & 0xFF
	c1 := uint32(bits>>24) & 0xFF
	c2 := uint32(bits>>16) & 0xFF
	c3 := uint32(bits>>8) & 0xFF
	c4 := uint32(bits) & 0xFF

	addr = c2<<16 | c1<<8 | c4
	hi := (c3>>3 | c3<<5) & 0xFF
	value = hi<<8 | c0
	return addr, value, nil
}
