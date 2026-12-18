// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Hunk types. An entry of the decoded map has one of types 0 to 6. The
// packed map's list of types also holds types 7 to 13: two that repeat the
// type before them and five that stand for a self or parent reference
// whose hunk or unit number follows from the reference before it, so the
// entry fields store nothing for them.
const (
	compCodec0 = 0 // compressed with the header's codec 0
	compCodec1 = 1
	compCodec2 = 2
	compCodec3 = 3
	compNone   = 4 // stored uncompressed
	compSelf   = 5 // the same data as an earlier hunk of this image
	compParent = 6 // the same data as a unit of the parent image

	mapRepeatShort = 7  // the previous type 3 to 18 times
	mapRepeatLong  = 8  // the previous type 19 to 274 times
	mapSelfSame    = 9  // self, the hunk the last self reference named
	mapSelfNext    = 10 // self, the hunk after that one
	mapParentHere  = 11 // parent, the parent unit at this hunk's own position
	mapParentSame  = 12 // parent, the unit the last parent reference named
	mapParentNext  = 13 // parent, the hunk's worth of units after that one
)

type mapEntry struct {
	compression uint8
	length      uint32
	offset      uint64 // file offset, or the hunk or unit a reference names
	crc16       uint16
}

// maxMapFieldBits is the widest map field accepted. Lengths are stored in
// 24 bits, and hunk and unit numbers fit in 21 bits given the logical size
// limit.
const maxMapFieldBits = 24

// mapHeaderBytes is the size of the header before the packed map: its
// length (4 bytes), the file offset of the first hunk's data (6), the
// CRC-16 of the decoded map (2), the widths of the length, self and parent
// fields (1 each) and a reserved byte.
const mapHeaderBytes = 16

// parseMap reads the hunk map at mapOffset. The packed map is a bit stream
// holding a code for the hunk types, every hunk's type in that code, and
// then each hunk's fields in turn. The stored hunks follow each other from
// the first offset, so each one's offset is the sum of the lengths before
// it.
func (rd *Reader) parseMap(mapOffset uint64) error {
	size := uint64(rd.size)
	if mapOffset > size || size-mapOffset < mapHeaderBytes {
		return fmt.Errorf("map header at %d is past the end of the file", mapOffset)
	}
	var hdr [mapHeaderBytes]byte
	if _, err := rd.r.ReadAt(hdr[:], int64(mapOffset)); err != nil {
		return fmt.Errorf("reading map header: %w", err)
	}
	packedLen := binary.BigEndian.Uint32(hdr[0:4])
	firstOffset := uint64(binary.BigEndian.Uint16(hdr[4:6]))<<32 | uint64(binary.BigEndian.Uint32(hdr[6:10]))
	wantCRC := binary.BigEndian.Uint16(hdr[10:12])
	widths := mapWidths{length: int(hdr[12]), self: int(hdr[13]), parent: int(hdr[14])}
	if widths.length > maxMapFieldBits || widths.self > maxMapFieldBits || widths.parent > maxMapFieldBits {
		return fmt.Errorf("map field widths %d/%d/%d exceed %d bits", widths.length, widths.self, widths.parent, maxMapFieldBits)
	}
	if uint64(packedLen) > size-mapOffset-mapHeaderBytes {
		return fmt.Errorf("map of %d bytes extends past the end of the file", packedLen)
	}
	packed := make([]byte, packedLen)
	if _, err := rd.r.ReadAt(packed, int64(mapOffset)+mapHeaderBytes); err != nil {
		return fmt.Errorf("reading compressed map: %w", err)
	}

	bits := &mapBits{data: packed}
	code, err := readTypeCode(bits)
	if err != nil {
		return err
	}
	types, err := readHunkTypes(bits, code, int(rd.totalHunks))
	if err != nil {
		return err
	}
	entries, crc, err := rd.readEntries(bits, types, firstOffset, widths)
	if err != nil {
		return err
	}
	if bits.past() {
		return errors.New("map data ends before the last entry")
	}
	if crc != wantCRC {
		return fmt.Errorf("map CRC %#04x does not match %#04x", crc, wantCRC)
	}
	rd.entries = entries
	return nil
}

// mapWidths are the bit widths of the length, self reference and parent
// reference fields of the packed map
type mapWidths struct {
	length, self, parent int
}

// readHunkTypes decodes the type of each of n hunks with code. A repeat
// type gives the previous type again for a run of hunks, type 0 when no
// type came before.
func readHunkTypes(bits *mapBits, code *typeCode, n int) ([]uint8, error) {
	types := make([]uint8, n)
	var last uint8
	for i := 0; i < n; {
		sym, err := code.decode(bits)
		if err != nil {
			return nil, fmt.Errorf("hunk %d type: %w", i, err)
		}
		run := 1
		switch sym {
		case mapRepeatShort:
			k, err := code.decode(bits)
			if err != nil {
				return nil, fmt.Errorf("hunk %d repeat count: %w", i, err)
			}
			run = 3 + int(k)
		case mapRepeatLong:
			hi, err := code.decode(bits)
			if err != nil {
				return nil, fmt.Errorf("hunk %d repeat count: %w", i, err)
			}
			lo, err := code.decode(bits)
			if err != nil {
				return nil, fmt.Errorf("hunk %d repeat count: %w", i, err)
			}
			run = 19 + int(hi)<<4 + int(lo)
		default:
			last = sym
		}
		for ; run > 0 && i < n; run-- {
			types[i] = last
			i++
		}
		if bits.past() {
			return nil, errors.New("map data ends before the last hunk type")
		}
	}
	return types, nil
}

// readEntries reads each hunk's fields for its type and returns the
// entries and the CRC-16 of the decoded map. The CRC covers each entry as
// it decodes, before a self reference is pointed past another one: its
// type, 24-bit length, 48-bit offset and hunk CRC, big-endian.
//
// Stored data must lie inside the file, and a hunk may only refer to an
// earlier hunk, as images are written. That keeps self references
// acyclic. Each one is pointed straight at the stored hunk it ends at,
// which the earlier entry already is, so reading one takes a single step.
func (rd *Reader) readEntries(bits *mapBits, types []uint8, firstOffset uint64, w mapWidths) ([]mapEntry, uint16, error) {
	size := uint64(rd.size)
	unitsPerHunk := uint64(rd.hunkBytes / rd.unitBytes)
	entries := make([]mapEntry, len(types))
	next := firstOffset
	var lastSelf, lastParent uint64
	crc := crc16(nil)
	for i, typ := range types {
		e := mapEntry{compression: typ}
		switch typ {
		case compCodec0, compCodec1, compCodec2, compCodec3:
			e.length = bits.read(w.length)
			e.crc16 = uint16(bits.read(16))
			e.offset = next
		case compNone:
			e.length = rd.hunkBytes
			e.crc16 = uint16(bits.read(16))
			e.offset = next
		case compSelf:
			lastSelf = uint64(bits.read(w.self))
			e.offset = lastSelf
		case mapSelfSame:
			e.compression, e.offset = compSelf, lastSelf
		case mapSelfNext:
			lastSelf++
			e.compression, e.offset = compSelf, lastSelf
		case compParent:
			lastParent = uint64(bits.read(w.parent))
			e.offset = lastParent
		case mapParentHere:
			lastParent = uint64(i) * unitsPerHunk
			e.compression, e.offset = compParent, lastParent
		case mapParentSame:
			e.compression, e.offset = compParent, lastParent
		case mapParentNext:
			lastParent += unitsPerHunk
			e.compression, e.offset = compParent, lastParent
		default:
			return nil, 0, fmt.Errorf("hunk %d has map type %d", i, typ)
		}
		next += uint64(e.length)
		raw := entryBytes(e)
		crc = crc16Update(crc, raw[:])

		switch e.compression {
		case compCodec0, compCodec1, compCodec2, compCodec3, compNone:
			if e.offset > size || uint64(e.length) > size-e.offset {
				return nil, 0, fmt.Errorf("hunk %d data at %d+%d extends past the end of the file", i, e.offset, e.length)
			}
		case compSelf:
			if e.offset >= uint64(i) {
				return nil, 0, fmt.Errorf("hunk %d refers to hunk %d, which is not earlier", i, e.offset)
			}
			if ref := entries[e.offset]; ref.compression == compSelf {
				e.offset = ref.offset
			}
		}
		entries[i] = e
	}
	return entries, crc, nil
}

// entryBytes returns e as the map CRC covers it
func entryBytes(e mapEntry) [12]byte {
	var b [12]byte
	b[0] = e.compression
	b[1], b[2], b[3] = byte(e.length>>16), byte(e.length>>8), byte(e.length)
	binary.BigEndian.PutUint16(b[4:6], uint16(e.offset>>32))
	binary.BigEndian.PutUint32(b[6:10], uint32(e.offset))
	binary.BigEndian.PutUint16(b[10:12], e.crc16)
	return b
}

// mapBits reads the packed map as a stream of bits, most significant bit
// of each byte first. Reads past the end give zero bits; past reports
// whether any did.
type mapBits struct {
	data []byte
	pos  int // bits read
}

// read returns the next n bits (at most 32) as a number, the first bit
// read as its most significant bit
func (b *mapBits) read(n int) uint32 {
	var v uint32
	for n > 0 {
		var cur byte
		if i := b.pos >> 3; i < len(b.data) {
			cur = b.data[i]
		}
		left := 8 - b.pos&7 // unread bits in the current byte
		take := min(left, n)
		v = v<<take | uint32(cur>>(left-take))&(1<<take-1)
		b.pos += take
		n -= take
	}
	return v
}

// past reports whether more bits were read than the data holds
func (b *mapBits) past() bool {
	return b.pos > 8*len(b.data)
}

// Hunk type code. The packed map stores only the length of each of the 16
// types' codes; the codes follow from the lengths. Codes are given from
// the longest length down: the codes of one length are consecutive
// numbers, in type order, and the first code of the next shorter length is
// half the number after the last code of the longer one. Lengths 1, 2 and
// 2 give the codes 1, 00 and 01.
const (
	typeSymbols    = 16
	typeLengthBits = 4                     // width of each stored code length
	maxTypeCodeLen = 1<<typeLengthBits - 1 // the longest length it can store
)

// typeCode decodes the hunk type code. The codes of length n are the
// numbers first[n] to first[n]+count[n]-1, and the types they stand for
// are syms[index[n]] onward, in order.
type typeCode struct {
	first [maxTypeCodeLen + 1]uint32
	count [maxTypeCodeLen + 1]uint32
	index [maxTypeCodeLen + 1]int
	syms  []uint8
}

// readTypeCode reads the code lengths of the 16 hunk types and builds the
// code. Each length is 4 bits. A length of 1 is an escape: a following 1
// is the length 1 itself, and any other value v is followed by a count c
// and gives c+3 types the length v.
func readTypeCode(bits *mapBits) (*typeCode, error) {
	var lengths [typeSymbols]uint8
	for i := 0; i < typeSymbols; {
		v := bits.read(typeLengthBits)
		run := 1
		if v == 1 {
			v = bits.read(typeLengthBits)
			if v != 1 {
				run = int(bits.read(typeLengthBits)) + 3
			}
		}
		if run > typeSymbols-i {
			return nil, fmt.Errorf("map code lengths: a run of %d at type %d passes type %d", run, i, typeSymbols-1)
		}
		for ; run > 0; run-- {
			lengths[i] = uint8(v)
			i++
		}
	}
	return newTypeCode(lengths[:])
}

// newTypeCode builds the code for the given code length of each type, 0
// for a type without a code. Lengths that give more codes of one length
// than it has, or a code that begins with another, are an error. A set of
// lengths that leaves codes unused is allowed.
func newTypeCode(lengths []uint8) (*typeCode, error) {
	c := &typeCode{}
	for n := 1; n <= maxTypeCodeLen; n++ {
		c.index[n] = len(c.syms)
		for sym, l := range lengths {
			if int(l) == n {
				c.syms = append(c.syms, uint8(sym))
				c.count[n]++
			}
		}
	}
	if len(c.syms) == 0 {
		return nil, errors.New("map code has no types")
	}
	// A longer length that ends on an odd number leaves the next code half
	// way through a pair, so a code of any shorter length would begin with
	// that length's last code.
	next := uint32(0)
	unpaired := false
	for n := maxTypeCodeLen; n >= 1; n-- {
		if c.count[n] > 0 && unpaired {
			return nil, fmt.Errorf("map code: codes of length %d begin with a longer code", n)
		}
		c.first[n] = next
		next += c.count[n]
		if next > 1<<n {
			return nil, fmt.Errorf("map code: more codes of length %d than it has", n)
		}
		unpaired = unpaired || next&1 != 0
		next >>= 1
	}
	return c, nil
}

// decode reads one code and returns the type it stands for
func (c *typeCode) decode(bits *mapBits) (uint8, error) {
	var v uint32
	for n := 1; n <= maxTypeCodeLen; n++ {
		v = v<<1 | bits.read(1)
		if k := v - c.first[n]; v >= c.first[n] && k < c.count[n] {
			return c.syms[c.index[n]+int(k)], nil
		}
	}
	return 0, errors.New("bits match no map code")
}
