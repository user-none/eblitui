// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

import (
	"strings"
	"testing"
)

// writeCode writes a code given as a string of 0s and 1s
func writeCode(w *bitWriter, code string) {
	for _, c := range code {
		w.write(uint64(c-'0'), 1)
	}
}

// TestMapBitsRead tests reads that cross bytes, of zero bits, and past the
// end of the data
func TestMapBitsRead(t *testing.T) {
	b := &mapBits{data: []byte{0xA5, 0x3C}}
	if got := b.read(3); got != 0b101 {
		t.Fatalf("first 3 bits = %b, want 101", got)
	}
	if got := b.read(0); got != 0 {
		t.Fatalf("0 bits = %d, want 0", got)
	}
	if got := b.read(9); got != 0b001010011 {
		t.Fatalf("next 9 bits = %b, want 001010011", got)
	}
	if b.past() {
		t.Fatal("past the end after 12 of 16 bits")
	}
	if got := b.read(8); got != 0b11000000 {
		t.Fatalf("last 4 bits and 4 past the end = %b, want 11000000", got)
	}
	if !b.past() {
		t.Fatal("not past the end after reading 20 of 16 bits")
	}
}

// TestTypeCodeAssignment tests that codes are given from the longest
// length down, in type order within a length
func TestTypeCodeAssignment(t *testing.T) {
	tests := []struct {
		lengths []uint8
		codes   map[uint8]string
	}{
		// The documented example: lengths 1, 2, 2 give 1, 00, 01.
		{[]uint8{1, 2, 2}, map[uint8]string{0: "1", 1: "00", 2: "01"}},
		// Length 3 first: 000 and 001, then length 2 from 2>>1 = 1.
		{[]uint8{2, 2, 2, 3, 3}, map[uint8]string{3: "000", 4: "001", 0: "01", 1: "10", 2: "11"}},
		// Types without a code are skipped.
		{[]uint8{0, 2, 0, 1, 2}, map[uint8]string{1: "00", 4: "01", 3: "1"}},
	}
	for _, tt := range tests {
		c, err := newTypeCode(tt.lengths)
		if err != nil {
			t.Fatalf("lengths %v: %v", tt.lengths, err)
		}
		for sym, code := range tt.codes {
			var w bitWriter
			writeCode(&w, code)
			got, err := c.decode(&mapBits{data: w.buf})
			if err != nil || got != sym {
				t.Errorf("lengths %v: code %s gave %d (%v), want %d", tt.lengths, code, got, err, sym)
			}
		}
	}
}

// TestTypeCodeRejected tests that lengths giving too many codes of a
// length, a code that begins with another, or no codes are refused
func TestTypeCodeRejected(t *testing.T) {
	for _, lengths := range [][]uint8{
		{1, 1, 1},       // three codes of length 1
		{1, 2},          // 00 then 0: the length 1 code begins 00
		{3, 3, 3, 1},    // 000, 001, 010, then 1: 3>>1 leaves 011 half used
		{0, 0, 0, 0, 0}, // no codes
	} {
		if _, err := newTypeCode(lengths); err == nil {
			t.Errorf("lengths %v accepted", lengths)
		}
	}
}

// TestTypeCodeUnusedCode tests that bits matching no code of an
// incomplete code are an error
func TestTypeCodeUnusedCode(t *testing.T) {
	c, err := newTypeCode([]uint8{2, 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.decode(&mapBits{data: []byte{0xFF, 0xFF}}); err == nil {
		t.Fatal("bits 11... matched a code of lengths 2, 2")
	}
}

// TestReadTypeCodeEscape tests the stored code lengths: a plain length, a
// length of 1 written as 1 1, and a run written as 1 v c for c+3 types
func TestReadTypeCodeEscape(t *testing.T) {
	var w bitWriter
	w.write(1, 4)  // escape
	w.write(1, 4)  // a literal length 1 for type 0
	w.write(1, 4)  // escape
	w.write(5, 4)  // length 5
	w.write(11, 4) // for 11+3 = 14 types, 1 to 14
	w.write(4, 4)  // type 15: length 4
	lengths := []uint8{1, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 4}
	want, err := newTypeCode(lengths)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readTypeCode(&mapBits{data: w.buf})
	if err != nil {
		t.Fatal(err)
	}
	if got.first != want.first || got.count != want.count || string(got.syms) != string(want.syms) {
		t.Fatalf("read code %+v, want %+v", got, want)
	}
}

// TestReadTypeCodeRunTooLong tests that a run of lengths past the last
// type is refused
func TestReadTypeCodeRunTooLong(t *testing.T) {
	var w bitWriter
	w.write(4, 4) // type 0
	w.write(1, 4)
	w.write(4, 4)
	w.write(13, 4) // 16 more types
	if _, err := readTypeCode(&mapBits{data: w.buf}); err == nil {
		t.Fatal("run of 16 lengths from type 1 accepted")
	}
}

// fourBitCode is the code the image fixtures use: every type a 4-bit code
// equal to the type
func fourBitCode(t *testing.T) *typeCode {
	t.Helper()
	lengths := make([]uint8, typeSymbols)
	for i := range lengths {
		lengths[i] = 4
	}
	c, err := newTypeCode(lengths)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestReadHunkTypesRepeats tests the two repeat types, a repeat before any
// type (type 0) and a run cut off at the last hunk
func TestReadHunkTypesRepeats(t *testing.T) {
	var w bitWriter
	w.write(mapRepeatShort, 4)
	w.write(0, 4) // 3 of type 0
	w.write(compSelf, 4)
	w.write(mapRepeatShort, 4)
	w.write(2, 4) // 5 more of type 5
	w.write(compNone, 4)
	w.write(mapRepeatLong, 4)
	w.write(1, 4)
	w.write(2, 4) // 19 + 16 + 2 = 37 more of type 4
	w.write(compCodec1, 4)
	w.write(mapRepeatShort, 4)
	w.write(15, 4) // 18 more of type 1, cut off at the last hunk

	want := strings.Repeat("\x00", 3) + strings.Repeat("\x05", 6) +
		strings.Repeat("\x04", 38) + strings.Repeat("\x01", 3)
	got, err := readHunkTypes(&mapBits{data: w.buf}, fourBitCode(t), len(want))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("types %v, want %v", got, []byte(want))
	}
}

// TestReadHunkTypesPastEnd tests that a map ending before the last type is
// refused
func TestReadHunkTypesPastEnd(t *testing.T) {
	var w bitWriter
	w.write(compNone, 4)
	if _, err := readHunkTypes(&mapBits{data: w.buf}, fourBitCode(t), 4); err == nil {
		t.Fatal("4 types read from 1 byte")
	}
}

// TestReadEntriesReferences tests each self and parent type: stored
// references, the same and next hunk or unit again, and the parent unit at
// the hunk's own position. A self reference to a self reference points at
// the stored hunk, and the map CRC covers the entries as decoded.
func TestReadEntriesReferences(t *testing.T) {
	const framesPerHunk = 8
	rd := &Reader{hunkBytes: framesPerHunk * cdFrameSize, unitBytes: cdFrameSize, size: 1 << 20}
	widths := mapWidths{length: 12, self: 6, parent: 10}

	var w bitWriter
	types := []uint8{compCodec0, compNone, compSelf, mapSelfSame, mapSelfNext, compParent, mapParentHere, mapParentSame, mapParentNext}
	w.write(300, 12) // hunk 0: 300 bytes
	w.write(0xBEEF, 16)
	w.write(0x1234, 16) // hunk 1: uncompressed
	w.write(1, 6)       // hunk 2: self, hunk 1
	// hunk 3: self, hunk 1 again; hunk 4: self, hunk 2, which is hunk 1
	w.write(77, 10) // hunk 5: parent unit 77
	// hunk 6: parent unit 6*8 = 48; hunk 7: 48 again; hunk 8: 56

	first := uint64(124)
	decoded := []mapEntry{
		{compCodec0, 300, first, 0xBEEF},
		{compNone, rd.hunkBytes, first + 300, 0x1234},
		{compSelf, 0, 1, 0},
		{compSelf, 0, 1, 0},
		{compSelf, 0, 2, 0},
		{compParent, 0, 77, 0},
		{compParent, 0, 48, 0},
		{compParent, 0, 48, 0},
		{compParent, 0, 56, 0},
	}
	var raw []byte
	for _, e := range decoded {
		b := entryBytes(e)
		raw = append(raw, b[:]...)
	}

	entries, crc, err := rd.readEntries(&mapBits{data: w.buf}, types, first, widths)
	if err != nil {
		t.Fatal(err)
	}
	if crc != crc16(raw) {
		t.Errorf("map CRC %#04x, want %#04x", crc, crc16(raw))
	}
	want := append([]mapEntry(nil), decoded...)
	want[4].offset = 1 // hunk 2 refers on to hunk 1
	for i := range want {
		if entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, entries[i], want[i])
		}
	}
}

// TestReadEntriesRejected tests that a type with no entry layout, a self
// reference to a later hunk, and stored data past the end of the file are
// refused
func TestReadEntriesRejected(t *testing.T) {
	rd := &Reader{hunkBytes: 8 * cdFrameSize, unitBytes: cdFrameSize, size: 1000}
	widths := mapWidths{length: 12, self: 6, parent: 10}
	tests := []struct {
		name  string
		types []uint8
		write func(w *bitWriter)
	}{
		{"type 14", []uint8{14}, func(*bitWriter) {}},
		{"repeat type", []uint8{mapRepeatShort}, func(*bitWriter) {}},
		{"self to itself", []uint8{compSelf}, func(w *bitWriter) { w.write(0, 6) }},
		{"self to later", []uint8{compNone, compSelf}, func(w *bitWriter) { w.write(0, 16); w.write(5, 6) }},
		{"past file end", []uint8{compCodec0}, func(w *bitWriter) { w.write(900, 12); w.write(0, 16) }},
	}
	for _, tt := range tests {
		var w bitWriter
		tt.write(&w)
		if _, _, err := rd.readEntries(&mapBits{data: w.buf}, tt.types, 200, widths); err == nil {
			t.Errorf("%s: accepted", tt.name)
		}
	}
}
