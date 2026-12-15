package chd

import "testing"

// TestCRC16CheckValue tests the CRC against the standard check input for
// polynomial 0x1021 with initial value 0xFFFF, no reflection and no final
// XOR.
func TestCRC16CheckValue(t *testing.T) {
	if got := crc16([]byte("123456789")); got != 0x29B1 {
		t.Fatalf("crc16 = %#04x, want 0x29b1", got)
	}
	if got := crc16(nil); got != 0xFFFF {
		t.Fatalf("crc16(nil) = %#04x, want 0xffff", got)
	}
}

// crc16Bitwise is the CRC-16 computed one bit at a time, the definition
// crc16Update's table follows
func crc16Bitwise(crc uint16, data []byte) uint16 {
	for _, b := range data {
		crc ^= uint16(b) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// TestCRC16MatchesBitwise tests that the table-driven CRC equals the
// bit-at-a-time definition for every byte value, for longer data and when
// the data is fed in parts.
func TestCRC16MatchesBitwise(t *testing.T) {
	for b := range 256 {
		data := []byte{byte(b)}
		if got, want := crc16(data), crc16Bitwise(0xFFFF, data); got != want {
			t.Fatalf("crc16(%#02x) = %#04x, want %#04x", b, got, want)
		}
	}
	data := make([]byte, 2352*3)
	for i := range data {
		data[i] = byte(i*131 + i/7)
	}
	want := crc16Bitwise(0xFFFF, data)
	if got := crc16(data); got != want {
		t.Fatalf("crc16(long) = %#04x, want %#04x", got, want)
	}
	if got := crc16Update(crc16Update(0xFFFF, data[:1000]), data[1000:]); got != want {
		t.Fatalf("crc16 in two parts = %#04x, want %#04x", got, want)
	}
	// Every length up to 40, so each tail after whole 8-byte groups is
	// covered, from several starting values
	for n := range 41 {
		for _, start := range []uint16{0xFFFF, 0, 0x1234} {
			if got, want := crc16Update(start, data[3:3+n]), crc16Bitwise(start, data[3:3+n]); got != want {
				t.Fatalf("crc16Update(%#04x, %d bytes) = %#04x, want %#04x", start, n, got, want)
			}
		}
	}
}
