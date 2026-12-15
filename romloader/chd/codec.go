// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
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

// syncPattern is the CD sector sync field (12 bytes).
var syncPattern = [12]byte{0x00, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0x00}

// decompressCD decodes a CD hunk compressed with codec. lzmaDec decodes
// the base data of a cdlz hunk; a reader passes its own so its tables and
// window are reused from hunk to hunk.
func decompressCD(codec uint32, compressed []byte, framesPerHunk int, hunkBytes uint32, zstdDec *zstd.Decoder, lzmaDec *lzmaDecoder) ([]byte, error) {
	// CDFL uses a different layout: raw FLAC frames followed by
	// deflate-compressed subcode, with no ECC/length header.
	if codec == codecCDFL {
		return decompressCDFL(compressed, framesPerHunk)
	}

	// Read ECC flags
	eccFlagBytes := (framesPerHunk + 7) / 8
	if len(compressed) < eccFlagBytes {
		return nil, fmt.Errorf("compressed data too short for ECC flags")
	}
	eccFlags := compressed[:eccFlagBytes]
	pos := eccFlagBytes

	// Read compressed base length
	var baseLen int
	if hunkBytes < 65536 {
		if pos+2 > len(compressed) {
			return nil, fmt.Errorf("compressed data too short for base length")
		}
		baseLen = int(binary.BigEndian.Uint16(compressed[pos : pos+2]))
		pos += 2
	} else {
		if pos+3 > len(compressed) {
			return nil, fmt.Errorf("compressed data too short for base length")
		}
		baseLen = int(compressed[pos])<<16 | int(compressed[pos+1])<<8 | int(compressed[pos+2])
		pos += 3
	}

	if pos+baseLen > len(compressed) {
		return nil, fmt.Errorf("compressed base data overflows buffer")
	}
	compBase := compressed[pos : pos+baseLen]
	compSubcode := compressed[pos+baseLen:]

	// Compute expected sizes for decompressors that need them.
	// Base: worst case all raw frames = framesPerHunk * cdSectorSize
	baseExpected := framesPerHunk * cdSectorSize

	// Select inner decompressors.
	type decompFunc func(data []byte, expectedSize int) ([]byte, error)
	var decompBase, decompSubcode decompFunc

	deflateFunc := func(data []byte, expectedSize int) ([]byte, error) {
		return decompressDeflate(data, expectedSize)
	}
	zstdFunc := func(data []byte, expectedSize int) ([]byte, error) {
		return decompressZstd(data, zstdDec)
	}

	switch codec {
	case codecCDZL:
		decompBase = deflateFunc
		decompSubcode = deflateFunc
	case codecCDLZ:
		dictSize := lzmaDictSize(hunkBytes)
		decompBase = func(data []byte, expectedSize int) ([]byte, error) {
			return decompressLZMA(lzmaDec, data, expectedSize, dictSize)
		}
		decompSubcode = deflateFunc
	case codecCDZS:
		decompBase = zstdFunc
		decompSubcode = zstdFunc
	default:
		return nil, fmt.Errorf("unknown CD codec %08x", codec)
	}

	base, err := decompBase(compBase, baseExpected)
	if err != nil {
		return nil, fmt.Errorf("decompressing base: %w", err)
	}

	subcode, err := decompSubcode(compSubcode, framesPerHunk*cdSubcodeSize)
	if err != nil {
		return nil, fmt.Errorf("decompressing subcode: %w", err)
	}

	// Reconstruct frames. Base data always contains full 2352-byte
	// sectors regardless of ECC flag. The ECC flag controls whether
	// to restore the sync header and regenerate ECC bytes.
	output := make([]byte, framesPerHunk*cdFrameSize)
	basePos := 0
	outPos := 0

	for i := 0; i < framesPerHunk; i++ {
		if basePos+cdSectorSize > len(base) {
			return nil, fmt.Errorf("base data underflow at frame %d", i)
		}
		copy(output[outPos:], base[basePos:basePos+cdSectorSize])

		byteIdx := i / 8
		bitIdx := uint(i % 8)
		eccSet := (eccFlags[byteIdx]>>bitIdx)&1 != 0
		if eccSet {
			// Restore sync header, then regenerate the EDC and P/Q parity
			// the encoder stripped so the sector is byte-faithful.
			copy(output[outPos:], syncPattern[:])
			eccGenerate(output[outPos : outPos+cdSectorSize])
		}

		basePos += cdSectorSize
		outPos += cdSectorSize

		// Subcode (96 bytes)
		scOff := i * cdSubcodeSize
		if scOff+cdSubcodeSize <= len(subcode) {
			copy(output[outPos:], subcode[scOff:scOff+cdSubcodeSize])
		}
		outPos += cdSubcodeSize
	}

	return output, nil
}

// decompressCDFL handles the CDFL (CD FLAC) codec which stores raw FLAC
// frames followed by deflate-compressed subcode, without the ECC/length
// header used by other CD codecs.
func decompressCDFL(compressed []byte, framesPerHunk int) ([]byte, error) {
	// Total samples to decode: each sector is 2352 bytes treated as
	// 16-bit stereo audio = 588 sample pairs per sector.
	totalSamples := framesPerHunk * cdSectorSize / 4 // 16-bit * 2 channels = 4 bytes per sample pair

	base, consumed, err := decodeFLAC(compressed, 2, 16, totalSamples)
	if err != nil {
		return nil, fmt.Errorf("decompressing CDFL base: %w", err)
	}

	// Remaining compressed data is deflate-compressed subcode
	var subcode []byte
	if consumed < len(compressed) {
		subcode, err = decompressDeflate(compressed[consumed:], framesPerHunk*cdSubcodeSize)
		if err != nil {
			return nil, fmt.Errorf("decompressing CDFL subcode: %w", err)
		}
	}

	// Reassemble frames: sector data + subcode per frame
	output := make([]byte, framesPerHunk*cdFrameSize)
	basePos := 0
	outPos := 0

	for i := 0; i < framesPerHunk; i++ {
		if basePos+cdSectorSize <= len(base) {
			copy(output[outPos:], base[basePos:basePos+cdSectorSize])
		}
		basePos += cdSectorSize
		outPos += cdSectorSize

		scOff := i * cdSubcodeSize
		if scOff+cdSubcodeSize <= len(subcode) {
			copy(output[outPos:], subcode[scOff:scOff+cdSubcodeSize])
		}
		outPos += cdSubcodeSize
	}

	return output, nil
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

// decompressDeflate inflates data, failing with errDecompressedTooLarge if it
// holds more than limit bytes. A hunk stream's size is known from its frame
// count, and deflate can expand about 1000 times, so an unbounded read would
// let a small stream allocate far more than any hunk needs.
func decompressDeflate(data []byte, limit int) ([]byte, error) {
	fr := flate.NewReader(bytes.NewReader(data))
	defer fr.Close()
	out, err := io.ReadAll(io.LimitReader(fr, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(out) > limit {
		return nil, errDecompressedTooLarge
	}
	return out, nil
}

// decompressLZMA decodes CHD LZMA base data (properties 0x5D) with d. The
// result may be d's window, valid until d decodes again; the caller copies
// it into the hunk's frames before then.
func decompressLZMA(d *lzmaDecoder, data []byte, expectedSize int, dictSize uint32) ([]byte, error) {
	if d == nil {
		d = new(lzmaDecoder)
	}
	return d.decodeAll(data, expectedSize, 0x5D, dictSize)
}

// lzmaDictSize computes the LZMA dictionary size for CHD.
// This mirrors libchdr's lzma_compute_aligned_dictionary_size with level=9.
func lzmaDictSize(hunkBytes uint32) uint32 {
	// Level 9 on 64-bit: dictSize = 1 << (sizeof(size_t)/2 + 24) = 1 << 28
	dictSize := uint32(1 << 28)

	// Alignment step from LzmaEnc_WriteProperties
	if dictSize >= (1 << 21) {
		kDictMask := uint32((1 << 20) - 1)
		aligned := (dictSize + kDictMask) &^ kDictMask
		if aligned < dictSize {
			return aligned
		}
	}
	return dictSize
}

func decompressZstd(data []byte, dec *zstd.Decoder) ([]byte, error) {
	return dec.DecodeAll(data, nil)
}
