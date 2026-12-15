// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

// crc16 returns the CRC-16 CHD images use for the hunk map and for each
// hunk: polynomial 0x1021, initial value 0xFFFF, most significant bit
// first, no final XOR.
func crc16(data []byte) uint16 {
	return crc16Update(0xFFFF, data)
}

// crc16Table holds, for each value of the CRC's high byte, what the eight
// bit steps of polynomial 0x1021 add to the CRC
var crc16Table = func() (t [256]uint16) {
	for i := range t {
		crc := uint16(i) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
		t[i] = crc
	}
	return t
}()

// crc16Update continues a CRC-16 over more data, a byte at a time through
// crc16Table.
func crc16Update(crc uint16, data []byte) uint16 {
	for _, b := range data {
		crc = crc<<8 ^ crc16Table[byte(crc>>8)^b]
	}
	return crc
}
