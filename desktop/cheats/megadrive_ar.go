// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package cheats

import (
	"fmt"
	"strconv"
	"strings"
)

// decodeMegaDriveAR decodes one Mega Drive Pro Action Replay code: a 6
// hex digit bus address and a 4 hex digit value, written as AAAAAA:VVVV,
// AAAAAA:VV (the same as AAAAAA:00VV), or 10 digits with or without a dash
// after the fifth (AAAAAVVVVV, AAAAA-AVVVV).
//
// The address selects what is written:
//
//	below $400000: cartridge ROM; the device patches 16-bit words, so the
//	  value is always a word and the address must be even
//	$E00000-$FFFFFF: work RAM; a value of $00VV is a byte write of VV and
//	  any other value a word write, which needs an even address
//
// ok is false when the code does not have the shape of a Pro Action
// Replay code. A code with that shape is rejected when its value is not
// hex (such as XX placeholders), its address is outside ROM and RAM, or
// its address is odd for a word.
func decodeMegaDriveAR(code string) ([]Op, bool, error) {
	addrStr, valueStr, ok := splitMegaDriveAR(code)
	if !ok {
		return nil, false, nil
	}
	if (len(valueStr) != 2 && len(valueStr) != 4) || !isHex(valueStr) {
		return nil, true, fmt.Errorf("value %q is not 2 or 4 hex digits", valueStr)
	}
	a, _ := strconv.ParseUint(addrStr, 16, 32)
	v, _ := strconv.ParseUint(valueStr, 16, 32)
	addr, value := uint32(a), uint32(v)

	switch {
	case addr < mdROMEnd:
		if addr%2 != 0 {
			return nil, true, fmt.Errorf("odd ROM address %06X", addr)
		}
		return []Op{{Kind: OpSet, Space: SpaceROM, Addr: addr, Size: 2, Mask: 0xFF, Value: value, BigEndian: true}}, true, nil
	case addr >= mdRAMStart && addr <= mdRAMEnd:
		if value <= 0xFF {
			return []Op{{Kind: OpSet, Space: SpaceBus, Addr: addr, Size: 1, Mask: 0xFF, Value: value}}, true, nil
		}
		if addr%2 != 0 {
			return nil, true, fmt.Errorf("16-bit value at odd address %06X", addr)
		}
		return []Op{{Kind: OpSet, Space: SpaceBus, Addr: addr, Size: 2, Mask: 0xFF, Value: value, BigEndian: true}}, true, nil
	default:
		return nil, true, fmt.Errorf("address %06X is not ROM or RAM", addr)
	}
}

// normalizeMegaDriveAR returns a Pro Action Replay code decoded by
// decodeMegaDriveAR as it is written: upper case, its 6 digit address and
// 4 digit value separated by a colon, such as FFFE5E:0001 for FFFE5E:01.
func normalizeMegaDriveAR(code string) string {
	addr, value, _ := splitMegaDriveAR(code)
	if len(value) == 2 {
		value = "00" + value
	}
	return strings.ToUpper(addr + ":" + value)
}

// splitMegaDriveAR splits a code shaped like a Pro Action Replay code into
// its 6 digit address and its value, which is not checked. ok is false
// for any other shape.
func splitMegaDriveAR(code string) (addr, value string, ok bool) {
	if a, v, found := strings.Cut(code, ":"); found {
		if len(a) != 6 || !isHex(a) {
			return "", "", false
		}
		return a, v, true
	}
	if len(code) == 11 && code[5] == '-' {
		code = code[:5] + code[6:]
	}
	if len(code) != 10 || !isHex(code) {
		return "", "", false
	}
	return code[:6], code[6:], true
}

// isHex reports whether s is made only of hex digits.
func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
