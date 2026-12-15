// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

import (
	"errors"
	"fmt"
)

const (
	// lzmaMaxWindow is the largest window a decoder allocates. A stream
	// whose window would be larger (its declared dictionary, or its
	// output when smaller) is rejected, so a corrupt or crafted stream
	// cannot make the decoder allocate hundreds of megabytes.
	lzmaMaxWindow = 64 << 20

	// lzmaMinWindow is the smallest window, the smallest dictionary an
	// LZMA encoder uses.
	lzmaMinWindow = 4096

	// lzmaOutChunk is the most output one decode step produces when the
	// output does not fit in the window, so the output can be handed on in
	// chunks of a bounded size.
	lzmaOutChunk = 4 << 20

	// lzmaEOS is the distance that marks the end of the stream
	lzmaEOS = 0xFFFFFFFF
)

// decodeLZMA decodes a raw LZMA stream (no file header) with properties
// byte props and dictionary size dictSize. The stream ends at its
// end-of-stream marker, or when dstSize bytes have been produced if
// dstSize > 0.
func decodeLZMA(src []byte, dstSize int, props byte, dictSize uint32) ([]byte, error) {
	// The result may be the decoder's window; d is not reused, so it is
	// the caller's
	var d lzmaDecoder
	return d.decodeAll(src, dstSize, props, dictSize)
}

// resetProbs sets every probability to its initial value, an even chance
// (1024 of 2048)
func resetProbs(probs []uint16) {
	for i := range probs {
		probs[i] = 1024
	}
}

// rangeDecoder implements LZMA range coding. Input past the end of src
// reads as zero bytes; the decoder's checks stop a stream that runs past
// its data.
type rangeDecoder struct {
	src  []byte
	pos  int
	rng  uint32
	code uint32
}

// next returns the next input byte, zero past the end of the input
func (rd *rangeDecoder) next() byte {
	var b byte
	if rd.pos < len(rd.src) {
		b = rd.src[rd.pos]
	}
	rd.pos++
	return b
}

// normalize shifts in the next input byte once the range has narrowed
// below 2^24
func (rd *rangeDecoder) normalize() {
	if rd.rng < 1<<24 {
		rd.rng <<= 8
		rd.code = rd.code<<8 | uint32(rd.next())
	}
}

// decodeBit decodes one bit with the adaptive probability *prob and
// updates it
func (rd *rangeDecoder) decodeBit(prob *uint16) uint32 {
	v := uint32(*prob)
	bound := (rd.rng >> 11) * v
	if rd.code < bound {
		rd.rng = bound
		*prob = uint16(v + (2048-v)>>5)
		rd.normalize()
		return 0
	}
	rd.rng -= bound
	rd.code -= bound
	*prob = uint16(v - v>>5)
	rd.normalize()
	return 1
}

// decodeTree decodes a numBits-bit value most significant bit first
// through the bit tree probs (entries 1 to 2^numBits-1). The range and
// code stay in local variables for the whole value.
func (rd *rangeDecoder) decodeTree(probs []uint16, numBits int) uint32 {
	rng, code := rd.rng, rd.code
	m := uint32(1)
	for range numBits {
		p := &probs[m]
		v := uint32(*p)
		bound := (rng >> 11) * v
		if code < bound {
			rng = bound
			*p = uint16(v + (2048-v)>>5)
			m <<= 1
		} else {
			rng -= bound
			code -= bound
			*p = uint16(v - v>>5)
			m = m<<1 | 1
		}
		if rng < 1<<24 {
			rng <<= 8
			code = code<<8 | uint32(rd.next())
		}
	}
	rd.rng, rd.code = rng, code
	return m - 1<<numBits
}

// decodeReverse decodes a numBits-bit value least significant bit first
// through the bit tree probs (entries 1 to 2^numBits-1)
func (rd *rangeDecoder) decodeReverse(probs []uint16, numBits int) uint32 {
	rng, code := rd.rng, rd.code
	m := uint32(1)
	var result uint32
	for i := range numBits {
		p := &probs[m]
		v := uint32(*p)
		bound := (rng >> 11) * v
		if code < bound {
			rng = bound
			*p = uint16(v + (2048-v)>>5)
			m <<= 1
		} else {
			rng -= bound
			code -= bound
			*p = uint16(v - v>>5)
			m = m<<1 | 1
			result |= 1 << i
		}
		if rng < 1<<24 {
			rng <<= 8
			code = code<<8 | uint32(rd.next())
		}
	}
	rd.rng, rd.code = rng, code
	return result
}

// decodeDirect decodes numBits bits with a fixed even probability
func (rd *rangeDecoder) decodeDirect(numBits int) uint32 {
	rng, code := rd.rng, rd.code
	var result uint32
	for range numBits {
		rng >>= 1
		code -= rng
		t := uint32(0) - (code >> 31)
		code += rng & t
		if rng < 1<<24 {
			rng <<= 8
			code = code<<8 | uint32(rd.next())
		}
		result = result<<1 + t + 1
	}
	rd.rng, rd.code = rng, code
	return result
}

// Layout of the probability tables in lzmaDecoder.probs. isMatch,
// isRep0Long and the length coders use 16 position states
// (kNumPosBitsMax) whatever pb is, per the LZMA specification.
const (
	probIsMatch    = 0
	probIsRep      = probIsMatch + 12*16
	probIsRepG0    = probIsRep + 12
	probIsRepG1    = probIsRepG0 + 12
	probIsRepG2    = probIsRepG1 + 12
	probIsRep0Long = probIsRepG2 + 12
	probPosSlot    = probIsRep0Long + 12*16
	probSpecPos    = probPosSlot + 4*64
	probAlign      = probSpecPos + 114 // kNumFullDistances - kEndPosModelIndex
	probLen        = probAlign + 16
	probRepLen     = probLen + lenCoderSize
	probLiteral    = probRepLen + lenCoderSize

	// lenCoderSize is a length coder: choice, choice 2, 16 low and 16 mid
	// 3-bit trees and one 8-bit high tree
	lenCoderSize = 2 + 16*8*2 + 256
)

// lzmaDecoder holds the LZMA decoder state. One decoder decodes one
// stream at a time and can be reset for the next without allocating
// again.
type lzmaDecoder struct {
	rd rangeDecoder

	lc, lp  uint
	posMask int

	// probs holds every probability table, laid out by the prob*
	// constants, the literal coders last
	probs []uint16

	// window is the ring of the most recent output, at least as long as
	// any distance a match can reach. wpos is where the next byte goes.
	window []byte
	wpos   int

	total   int64 // bytes produced
	pendLen int   // bytes of a match the last decode step stopped inside
	ended   bool  // the end-of-stream marker was read

	state                  int
	rep0, rep1, rep2, rep3 uint32
}

// reset prepares d to decode the raw LZMA stream src. The window is the
// declared dictionary, or the output size when the output is known and
// smaller, and at least lzmaMinWindow; a window over lzmaMaxWindow is an
// error. Tables and window are reused when large enough.
func (d *lzmaDecoder) reset(src []byte, dstSize int, props byte, dictSize uint32) error {
	lc := uint(props % 9)
	rem := props / 9
	lp := uint(rem % 5)
	pb := uint(rem / 5)
	if pb > 4 {
		return fmt.Errorf("lzma: invalid properties byte 0x%02X", props)
	}
	if len(src) < 5 {
		return errors.New("lzma: source too short for range decoder init")
	}

	w := int64(dictSize)
	if dstSize > 0 && int64(dstSize) < w {
		w = int64(dstSize)
	}
	w = max(w, lzmaMinWindow)
	if w > lzmaMaxWindow {
		return fmt.Errorf("lzma: window of %d bytes exceeds the limit of %d", w, lzmaMaxWindow)
	}
	if cap(d.window) >= int(w) {
		d.window = d.window[:w]
	} else {
		d.window = make([]byte, w)
	}

	n := probLiteral + 0x300<<(lc+lp)
	if cap(d.probs) >= n {
		d.probs = d.probs[:n]
	} else {
		d.probs = make([]uint16, n)
	}
	resetProbs(d.probs)

	d.lc, d.lp = lc, lp
	d.posMask = 1<<pb - 1
	d.wpos, d.total, d.pendLen, d.ended = 0, 0, 0, false
	d.state, d.rep0, d.rep1, d.rep2, d.rep3 = 0, 0, 0, 0, 0

	// The first byte is always 0; the next four are the initial code
	d.rd = rangeDecoder{
		src:  src,
		pos:  5,
		rng:  0xFFFFFFFF,
		code: uint32(src[1])<<24 | uint32(src[2])<<16 | uint32(src[3])<<8 | uint32(src[4]),
	}
	return nil
}

// decodeAll decodes the raw LZMA stream src: up to its end-of-stream
// marker, or dstSize bytes when dstSize > 0. When the output fits in the
// window, the result is the window itself, valid until d is reset;
// otherwise the output is decoded in steps of at most lzmaOutChunk bytes
// and collected into a new slice.
func (d *lzmaDecoder) decodeAll(src []byte, dstSize int, props byte, dictSize uint32) ([]byte, error) {
	if err := d.reset(src, dstSize, props, dictSize); err != nil {
		return nil, err
	}
	if dstSize > 0 && dstSize <= len(d.window) {
		n, err := d.decode(dstSize)
		if err != nil {
			return nil, err
		}
		return d.window[:n], nil
	}
	var out []byte
	if dstSize > 0 {
		out = make([]byte, 0, dstSize)
	}
	step := min(len(d.window), lzmaOutChunk)
	for !d.ended && (dstSize <= 0 || len(out) < dstSize) {
		limit := step
		if dstSize > 0 {
			limit = min(limit, dstSize-len(out))
		}
		start := d.wpos
		n, err := d.decode(limit)
		if err != nil {
			return nil, err
		}
		out = d.appendWindow(out, start, n)
		if n == 0 {
			break
		}
	}
	return out, nil
}

// appendWindow appends the n window bytes from start, wrapping at the end
// of the window, to out
func (d *lzmaDecoder) appendWindow(out []byte, start, n int) []byte {
	if k := min(n, len(d.window)-start); k > 0 {
		out = append(out, d.window[start:start+k]...)
		n -= k
	}
	return append(out, d.window[:n]...)
}

// decode produces up to limit bytes into the window from wpos, at most the
// window's length so no unread byte is overwritten, and returns how many.
// It stops early at the end-of-stream marker. A match the limit cuts off
// continues in the next call.
func (d *lzmaDecoder) decode(limit int) (int, error) {
	limit = min(limit, len(d.window))
	n := 0
	if d.pendLen > 0 {
		c := min(d.pendLen, limit)
		d.copyMatch(c)
		d.pendLen -= c
		n += c
	}
	for n < limit && !d.ended {
		posState := int(d.total) & d.posMask
		if d.rd.decodeBit(&d.probs[probIsMatch+d.state<<4+posState]) == 0 {
			d.putByte(d.decodeLiteral())
			d.state = litNextState[d.state]
			n++
			continue
		}

		var length int
		if d.rd.decodeBit(&d.probs[probIsRep+d.state]) == 0 {
			// Match with a new distance
			length = d.decodeLength(probLen, posState)
			dist := d.decodeDistance(length)
			if dist == lzmaEOS {
				d.ended = true
				break
			}
			if int64(dist) >= d.total || int(dist) >= len(d.window) {
				return n, fmt.Errorf("lzma: distance %d exceeds the data", dist)
			}
			d.rep3, d.rep2, d.rep1, d.rep0 = d.rep2, d.rep1, d.rep0, dist
			d.state = matchNextState[d.state]
		} else {
			if int64(d.rep0) >= d.total {
				return n, errors.New("lzma: repeated match before any data")
			}
			if d.rd.decodeBit(&d.probs[probIsRepG0+d.state]) == 0 {
				if d.rd.decodeBit(&d.probs[probIsRep0Long+d.state<<4+posState]) == 0 {
					// Short repeat: one byte at rep0
					d.state = shortRepNextState[d.state]
					d.putByte(d.window[d.back(d.rep0)])
					n++
					continue
				}
			} else if d.rd.decodeBit(&d.probs[probIsRepG1+d.state]) == 0 {
				d.rep0, d.rep1 = d.rep1, d.rep0
			} else if d.rd.decodeBit(&d.probs[probIsRepG2+d.state]) == 0 {
				d.rep0, d.rep1, d.rep2 = d.rep2, d.rep0, d.rep1
			} else {
				d.rep0, d.rep1, d.rep2, d.rep3 = d.rep3, d.rep0, d.rep1, d.rep2
			}
			if int64(d.rep0) >= d.total {
				return n, errors.New("lzma: repeated match before its data")
			}
			length = d.decodeLength(probRepLen, posState)
			d.state = repNextState[d.state]
		}
		c := min(length, limit-n)
		d.copyMatch(c)
		d.pendLen = length - c
		n += c
	}
	return n, nil
}

// back returns the window index of the byte dist+1 bytes before wpos.
// dist is less than the window length and the bytes produced.
func (d *lzmaDecoder) back(dist uint32) int {
	i := d.wpos - int(dist) - 1
	if i < 0 {
		i += len(d.window)
	}
	return i
}

// putByte appends b to the window
func (d *lzmaDecoder) putByte(b byte) {
	d.window[d.wpos] = b
	d.wpos++
	if d.wpos == len(d.window) {
		d.wpos = 0
	}
	d.total++
}

// copyMatch appends n bytes copied from rep0+1 bytes back, in runs that
// end at the window's end: a run whose source is wholly behind it is one
// copy, an overlapping run (a distance shorter than the run) goes byte by
// byte, repeating the bytes it has just written.
func (d *lzmaDecoder) copyMatch(n int) {
	w := d.window
	for n > 0 {
		src := d.back(d.rep0)
		k := min(n, len(w)-d.wpos, len(w)-src)
		if src < d.wpos && d.wpos-src < k {
			dst := w[d.wpos : d.wpos+k]
			s := w[src : src+k]
			for i := range dst {
				dst[i] = s[i]
			}
		} else {
			copy(w[d.wpos:d.wpos+k], w[src:src+k])
		}
		d.wpos += k
		if d.wpos == len(w) {
			d.wpos = 0
		}
		d.total += int64(k)
		n -= k
	}
}

// decodeLiteral decodes one literal byte. After a match the literal coder
// is steered by the byte at rep0 until the first bit that differs from
// it. The range and code stay in local variables for the whole byte.
func (d *lzmaDecoder) decodeLiteral() byte {
	var prev byte
	if d.total > 0 {
		prev = d.window[d.back(0)]
	}
	litState := (int(d.total)&(1<<d.lp-1))<<d.lc | int(prev)>>(8-d.lc)
	probs := d.probs[probLiteral+litState*0x300 : probLiteral+litState*0x300+0x300]

	if d.state < 7 {
		return byte(d.rd.decodeTree(probs, 8))
	}

	matchByte := uint32(d.window[d.back(d.rep0)])
	rd := &d.rd
	rng, code := rd.rng, rd.code
	symbol := uint32(1)
	matched := true
	for symbol < 0x100 {
		var p *uint16
		var matchBit uint32
		if matched {
			matchBit = matchByte >> 7 & 1
			matchByte <<= 1
			p = &probs[(1+matchBit)<<8+symbol]
		} else {
			p = &probs[symbol]
		}
		v := uint32(*p)
		bound := (rng >> 11) * v
		var bit uint32
		if code < bound {
			rng = bound
			*p = uint16(v + (2048-v)>>5)
		} else {
			rng -= bound
			code -= bound
			*p = uint16(v - v>>5)
			bit = 1
		}
		if rng < 1<<24 {
			rng <<= 8
			code = code<<8 | uint32(rd.next())
		}
		symbol = symbol<<1 | bit
		if matched && bit != matchBit {
			matched = false
		}
	}
	rd.rng, rd.code = rng, code
	return byte(symbol)
}

// decodeLength decodes a match length with the length coder at offset
// coder in probs: 2-9 from a low tree, 10-17 from a mid tree, both per
// position state, else 18-273 from the high tree
func (d *lzmaDecoder) decodeLength(coder, posState int) int {
	p := d.probs[coder : coder+lenCoderSize]
	if d.rd.decodeBit(&p[0]) == 0 {
		return int(d.rd.decodeTree(p[2+posState*8:], 3)) + 2
	}
	if d.rd.decodeBit(&p[1]) == 0 {
		return int(d.rd.decodeTree(p[2+16*8+posState*8:], 3)) + 10
	}
	return int(d.rd.decodeTree(p[2+16*8*2:], 8)) + 18
}

// decodeDistance decodes the distance of a match of length length: a
// 6-bit slot per length bucket, then reverse-coded low bits for slots up
// to 13, or direct bits and 4 reverse-coded alignment bits above
func (d *lzmaDecoder) decodeDistance(length int) uint32 {
	bucket := min(length-2, 3)
	slot := d.rd.decodeTree(d.probs[probPosSlot+bucket*64:], 6)
	if slot < 4 {
		return slot
	}
	numDirect := int(slot>>1) - 1
	dist := (2 | slot&1) << numDirect
	if slot < 14 {
		// The reverse tree for this slot starts dist-slot-1 into specPos
		// (one before specPos for slot 4), its first used entry at index 1
		start := probSpecPos + int(dist) - int(slot) - 1
		return dist + d.rd.decodeReverse(d.probs[start:], numDirect)
	}
	dist += d.rd.decodeDirect(numDirect-4) << 4
	return dist + d.rd.decodeReverse(d.probs[probAlign:probAlign+16], 4)
}

// State transition tables (12 states)
var litNextState = [12]int{0, 0, 0, 0, 1, 2, 3, 4, 5, 6, 4, 5}
var matchNextState = [12]int{7, 7, 7, 7, 7, 7, 7, 10, 10, 10, 10, 10}
var repNextState = [12]int{8, 8, 8, 8, 8, 8, 8, 11, 11, 11, 11, 11}
var shortRepNextState = [12]int{9, 9, 9, 9, 9, 9, 9, 11, 11, 11, 11, 11}
