// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

// crc16 returns the CRC-16 CHD images use for the hunk map and for each
// hunk: polynomial 0x1021, initial value 0xFFFF, most significant bit
// first, no final XOR.
func crc16(data []byte) uint16 {
	return crc16Update(0xFFFF, data)
}

// crc16Tables are the slicing-by-8 tables: crc16Tables[0][b] is what the
// eight bit steps of polynomial 0x1021 add to the CRC for a high byte b,
// and crc16Tables[k][b] is the CRC of byte b followed by k zero bytes
var crc16Tables = func() (t [8][256]uint16) {
	for i := range t[0] {
		crc := uint16(i) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
		t[0][i] = crc
	}
	for k := 1; k < 8; k++ {
		for i := range t[k] {
			prev := t[k-1][i]
			t[k][i] = prev<<8 ^ t[0][prev>>8]
		}
	}
	return t
}()

// crc16Update continues a CRC-16 over more data, eight bytes at a time:
// the CRC folds into the group's first two bytes, and each byte's effect
// on the CRC after the rest of the group is looked up at once. The bytes
// after the last whole group go one at a time.
func crc16Update(crc uint16, data []byte) uint16 {
	t := &crc16Tables
	for len(data) >= 8 {
		crc = t[7][byte(crc>>8)^data[0]] ^ t[6][byte(crc)^data[1]] ^
			t[5][data[2]] ^ t[4][data[3]] ^ t[3][data[4]] ^
			t[2][data[5]] ^ t[1][data[6]] ^ t[0][data[7]]
		data = data[8:]
	}
	for _, b := range data {
		crc = crc<<8 ^ t[0][byte(crc>>8)^b]
	}
	return crc
}
