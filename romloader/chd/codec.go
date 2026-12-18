// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

import (
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"
)

const (
	codecCDZL = 0x63647A6C // "cdzl"
	codecCDLZ = 0x63646C7A // "cdlz"
	codecCDFL = 0x6364666C // "cdfl"
	codecCDZS = 0x63647A73 // "cdzs"
)

// cdSync is the 12-byte sync field that starts a data sector
var cdSync = [12]byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00}

// decompressCD decodes a hunk of CD frames compressed with one of the CD
// codecs into a new hunk buffer. The reader's decoders and its sector and
// subcode scratch buffers are reused from hunk to hunk.
//
// A cdzl, cdlz or cdzs hunk is a bit per frame, least significant bit of
// the first byte first, saying the frame's sector had its sync and P/Q
// parity left out; the length of the compressed sector data, 2 bytes, or
// 3 when the hunk is 64 KiB or more; the compressed sector data; and the
// compressed subcode. A cdfl hunk has neither the flags nor the length,
// since an audio sector has no sync or parity; its sector data is FLAC
// frames that end where the subcode begins.
func (rd *Reader) decompressCD(codec uint32, src []byte) ([]byte, error) {
	if codec == codecCDFL {
		return rd.decompressCDFL(src)
	}
	n := rd.framesPerHunk
	flagBytes := (n + 7) / 8
	sizeBytes := 2
	if rd.hunkBytes >= 1<<16 {
		sizeBytes = 3
	}
	if len(src) < flagBytes+sizeBytes {
		return nil, errors.New("CD hunk too short for its frame flags and data length")
	}
	flags := src[:flagBytes]
	dataLen := 0
	for _, b := range src[flagBytes : flagBytes+sizeBytes] {
		dataLen = dataLen<<8 | int(b)
	}
	rest := src[flagBytes+sizeBytes:]
	if dataLen > len(rest) {
		return nil, fmt.Errorf("CD hunk sector data of %d bytes is longer than the %d left", dataLen, len(rest))
	}

	sectors, err := rd.cdSectors(codec, rest[:dataLen])
	if err != nil {
		return nil, fmt.Errorf("decompressing sectors: %w", err)
	}
	var sub []byte
	if codec == codecCDZS {
		sub, err = decompressZstd(&rd.subBuf, rest[dataLen:], rd.zstdDec, n*cdSubcodeSize)
	} else {
		sub, err = rd.inflate.decode(&rd.subBuf, rest[dataLen:], n*cdSubcodeSize)
	}
	if err != nil {
		return nil, fmt.Errorf("decompressing subcode: %w", err)
	}
	return rd.cdFrames(sectors, sub, flags)
}

// cdSectors decodes the sector data of a cdzl, cdlz or cdzs hunk
func (rd *Reader) cdSectors(codec uint32, data []byte) ([]byte, error) {
	size := rd.framesPerHunk * cdSectorSize
	switch codec {
	case codecCDZL:
		return rd.inflate.decode(&rd.sectorBuf, data, size)
	case codecCDLZ:
		return decompressLZMA(&rd.lzmaDec, data, size, rd.hunkBytes)
	case codecCDZS:
		return decompressZstd(&rd.sectorBuf, data, rd.zstdDec, size)
	}
	return nil, fmt.Errorf("unknown CD codec %08x", codec)
}

// decompressCDFL decodes a cdfl hunk: 16-bit stereo FLAC frames holding
// every sector of the hunk, then the compressed subcode
func (rd *Reader) decompressCDFL(src []byte) ([]byte, error) {
	n := rd.framesPerHunk
	sectors, used, err := decodeFLAC(src, 2, 16, n*cdSectorSize/4)
	if err != nil {
		return nil, fmt.Errorf("decompressing FLAC sectors: %w", err)
	}
	var sub []byte
	if used < len(src) {
		sub, err = rd.inflate.decode(&rd.subBuf, src[used:], n*cdSubcodeSize)
		if err != nil {
			return nil, fmt.Errorf("decompressing subcode: %w", err)
		}
	}
	return rd.cdFrames(sectors, sub, nil)
}

// cdFrames builds a hunk's frames, each a 2352-byte sector followed by
// its 96 bytes of subcode. sectors must hold every sector of the hunk;
// subcode missing from the end of sub is left zero. A frame whose bit is
// set in flags gets its sync and its P/Q parity back.
func (rd *Reader) cdFrames(sectors, sub []byte, flags []byte) ([]byte, error) {
	n := rd.framesPerHunk
	if len(sectors) < n*cdSectorSize {
		return nil, fmt.Errorf("sector data is %d bytes, short of the %d the hunk holds", len(sectors), n*cdSectorSize)
	}
	out := make([]byte, n*cdFrameSize)
	for i := range n {
		sector := out[i*cdFrameSize : i*cdFrameSize+cdSectorSize]
		copy(sector, sectors[i*cdSectorSize:])
		if flags != nil && flags[i/8]>>(i%8)&1 != 0 {
			copy(sector, cdSync[:])
			rebuildParity(sector)
		}
		if s := i * cdSubcodeSize; s < len(sub) {
			copy(out[i*cdFrameSize+cdSectorSize:(i+1)*cdFrameSize], sub[s:])
		}
	}
	return out, nil
}

// frameTrackControl returns the control byte of the track containing the
// absolute CHD frame index, and whether the frame falls in any track. Frames in
// inter-track padding belong to no track (ok=false); they are unaddressable and
// never read through ReadSector.
func (rd *Reader) frameTrackControl(absFrame int) (uint8, bool) {
	for i := range rd.tracks {
		t := &rd.tracks[i]
		if absFrame >= t.chdStart && absFrame < t.chdStart+t.Frames {
			return t.Control, true
		}
	}
	return 0, false
}

// swapFrames byte-swaps, in place, the 16-bit sample pairs of every sector in a
// decoded hunk whose track is audio (audio=true) or data (audio=false). It is
// the single point that maps CHD-native big-endian storage to the canonical
// representation: little-endian audio, byte-exact data. Base codecs reconstruct
// frames big-endian, so their audio is swapped to little-endian; the FLAC codec
// decodes native little-endian, so its data sectors are swapped back to their
// true (big-endian sample) order while audio is left as-is. A hunk straddling a
// track boundary swaps only the matching frames.
func (rd *Reader) swapFrames(idx int, hunk []byte, audio bool) {
	first := idx * rd.framesPerHunk
	for i := 0; i < rd.framesPerHunk; i++ {
		ctrl, ok := rd.frameTrackControl(first + i)
		if !ok || (ctrl == 0x01) != audio {
			continue
		}
		off := i * cdFrameSize
		if off+cdSectorSize > len(hunk) {
			break
		}
		sec := hunk[off : off+cdSectorSize]
		for j := 0; j+1 < len(sec); j += 2 {
			sec[j], sec[j+1] = sec[j+1], sec[j]
		}
	}
}

// errDecompressedTooLarge is returned when a hunk stream inflates to more
// than the frames it belongs to can hold.
var errDecompressedTooLarge = errors.New("decompressed data larger than the hunk holds")

// deflateDecoder inflates raw deflate streams with one decompressor, reset
// for each stream rather than made anew. The zero value is ready to use.
type deflateDecoder struct {
	src bytes.Reader
	fr  io.ReadCloser
}

// decode inflates data into the scratch buffer *dst, growing it when it is
// too small, and returns the output, which is valid until *dst is used
// again. It fails with errDecompressedTooLarge if data holds more than limit
// bytes. A hunk stream's size is known from its frame count, and deflate can
// expand about 1000 times, so an unbounded read would let a small stream
// allocate far more than any hunk needs.
func (d *deflateDecoder) decode(dst *[]byte, data []byte, limit int) ([]byte, error) {
	d.src.Reset(data)
	if d.fr == nil {
		d.fr = flate.NewReader(&d.src)
	} else if err := d.fr.(flate.Resetter).Reset(&d.src, nil); err != nil {
		return nil, err
	}
	if cap(*dst) < limit+1 {
		*dst = make([]byte, limit+1)
	}
	// One byte past limit is read, so a longer stream is caught without
	// decoding more of it
	buf := (*dst)[:limit+1]
	n := 0
	for n < len(buf) {
		k, err := d.fr.Read(buf[n:])
		n += k
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if n > limit {
		return nil, errDecompressedTooLarge
	}
	return buf[:n], nil
}

// decompressLZMA decodes CHD LZMA base data (properties 0x5D) with d. The
// result may be d's window, valid until d decodes again; the caller copies
// it into the hunk's frames before then.
//
// The stream is raw LZMA with no header, so it does not carry its
// dictionary size. Each hunk is a stream of its own, so no match reaches
// back past the start of the hunk, and a dictionary of hunkBytes, the most
// a hunk holds, decodes every valid stream.
func decompressLZMA(d *lzmaDecoder, data []byte, expectedSize int, hunkBytes uint32) ([]byte, error) {
	if d == nil {
		d = new(lzmaDecoder)
	}
	return d.decodeAll(data, expectedSize, 0x5D, hunkBytes)
}

// decompressZstd decodes data with dec into the scratch buffer *dst, growing
// it when it is too small, and returns the output, which is valid until *dst
// is used again. It fails with errDecompressedTooLarge if the output is
// longer than limit.
func decompressZstd(dst *[]byte, data []byte, dec *zstd.Decoder, limit int) ([]byte, error) {
	out, err := dec.DecodeAll(data, (*dst)[:0])
	if err != nil {
		return nil, err
	}
	*dst = out
	if len(out) > limit {
		return nil, errDecompressedTooLarge
	}
	return out, nil
}
