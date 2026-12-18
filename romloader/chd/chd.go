// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"
)

const (
	magic        = "MComprHD"
	v5HeaderSize = 124

	cdSectorSize  = 2352
	cdSubcodeSize = 96
	cdFrameSize   = 2448 // sector + subcode

	// maxHunkBytes is the largest hunk size images are created with.
	maxHunkBytes = 1024 * 1024
	// maxImageFrames bounds the logical size in frames. It is more than
	// twice the 450,000 frames of a disc running to 99:59:74.
	maxImageFrames = 1 << 20

	cacheSlots = 8
)

// Reader reads sectors from a CHD V5 disc image.
type Reader struct {
	r             io.ReaderAt
	size          int64 // total file size, bounding every offset read from the file
	codecs        [4]uint32
	logicalBytes  uint64
	hunkBytes     uint32
	unitBytes     uint32
	totalHunks    uint32
	framesPerHunk int
	entries       []mapEntry
	tracks        []Track
	cache         [cacheSlots]cacheEntry
	cacheAge      uint64
	zstdDec       *zstd.Decoder
	lzmaDec       lzmaDecoder    // reused for every cdlz hunk
	inflate       deflateDecoder // reused for every deflate stream

	// Scratch buffers reused from hunk to hunk: the compressed hunk as
	// read, and its decoded sector data and subcode. A decoded hunk is not
	// one of them, since the cache keeps it and ReadSector returns parts
	// of it.
	compBuf   []byte
	sectorBuf []byte
	subBuf    []byte
}

// Track describes a single CD track from CHD metadata.
type Track struct {
	Number   int
	Type     string // "MODE1_RAW", "AUDIO", etc.
	Frames   int
	Pregap   int
	Control  uint8 // CTRL/ADR byte (0x41=data, 0x01=audio)
	startLBA int   // first data LBA for this track
	chdStart int   // first CHD frame index (includes pregap)
}

// StartLBA returns the first data LBA for this track.
func (t Track) StartLBA() int {
	return t.startLBA
}

type cacheEntry struct {
	hunkIdx int
	data    []byte
	age     uint64
}

// Open parses a CHD V5 file and returns a Reader.
// The caller must provide an io.ReaderAt and the total file size.
func Open(r io.ReaderAt, size int64) (*Reader, error) {
	if size < v5HeaderSize {
		return nil, errors.New("chd: file too small for header")
	}

	var hdr [v5HeaderSize]byte
	if _, err := r.ReadAt(hdr[:], 0); err != nil {
		return nil, fmt.Errorf("chd: reading header: %w", err)
	}

	if string(hdr[0:8]) != magic {
		return nil, errors.New("chd: invalid magic")
	}

	headerLen := binary.BigEndian.Uint32(hdr[8:12])
	version := binary.BigEndian.Uint32(hdr[12:16])
	if version != 5 {
		return nil, fmt.Errorf("chd: unsupported version %d", version)
	}
	if headerLen != v5HeaderSize {
		return nil, fmt.Errorf("chd: header length %d, want %d for version 5", headerLen, v5HeaderSize)
	}

	rd := &Reader{r: r, size: size}
	rd.codecs[0] = binary.BigEndian.Uint32(hdr[16:20])
	rd.codecs[1] = binary.BigEndian.Uint32(hdr[20:24])
	rd.codecs[2] = binary.BigEndian.Uint32(hdr[24:28])
	rd.codecs[3] = binary.BigEndian.Uint32(hdr[28:32])
	rd.logicalBytes = binary.BigEndian.Uint64(hdr[32:40])
	mapOffset := binary.BigEndian.Uint64(hdr[40:48])
	metaOffset := binary.BigEndian.Uint64(hdr[48:56])
	rd.hunkBytes = binary.BigEndian.Uint32(hdr[56:60])
	rd.unitBytes = binary.BigEndian.Uint32(hdr[60:64])

	// A CD image stores 2448-byte frames (a 2352-byte sector plus 96 bytes
	// of subcode) and uses the frame as its unit. Hunks hold whole frames,
	// up to the 1 MiB largest hunk size images are created with. The logical
	// size is a whole number of frames, bounded so the hunk map built from
	// it stays small.
	if rd.unitBytes != cdFrameSize {
		return nil, fmt.Errorf("chd: unit size %d, want the %d-byte CD frame", rd.unitBytes, cdFrameSize)
	}
	if rd.hunkBytes == 0 || rd.hunkBytes%cdFrameSize != 0 || rd.hunkBytes > maxHunkBytes {
		return nil, fmt.Errorf("chd: hunk size %d is not a whole number of %d-byte frames up to %d bytes", rd.hunkBytes, cdFrameSize, maxHunkBytes)
	}
	if rd.logicalBytes%cdFrameSize != 0 || rd.logicalBytes/cdFrameSize > maxImageFrames {
		return nil, fmt.Errorf("chd: logical size %d is not a whole number of frames up to %d frames", rd.logicalBytes, maxImageFrames)
	}
	rd.totalHunks = uint32((rd.logicalBytes + uint64(rd.hunkBytes) - 1) / uint64(rd.hunkBytes))
	rd.framesPerHunk = int(rd.hunkBytes) / cdFrameSize

	if err := rd.parseMap(mapOffset); err != nil {
		return nil, fmt.Errorf("chd: parsing map: %w", err)
	}

	if err := rd.parseMetadata(metaOffset); err != nil {
		return nil, fmt.Errorf("chd: parsing metadata: %w", err)
	}

	// A hunk never decodes to more than hunkBytes, so cap each zstd stream
	// there. Without it a frame header can declare up to 64 GiB of content,
	// which the decoder allocates before decoding.
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(rd.hunkBytes)))
	if err != nil {
		return nil, fmt.Errorf("chd: creating zstd decoder: %w", err)
	}
	rd.zstdDec = dec

	for i := range rd.cache {
		rd.cache[i].hunkIdx = -1
	}

	return rd, nil
}

// ReadSector returns the 2352-byte sector data at the given LBA.
func (rd *Reader) ReadSector(lba int) ([]byte, error) {
	frameIdx, err := rd.lbaToFrame(lba)
	if err != nil {
		return nil, err
	}

	hunkIdx := frameIdx / rd.framesPerHunk
	frameInHunk := frameIdx % rd.framesPerHunk

	hunkData, err := rd.getHunk(hunkIdx)
	if err != nil {
		return nil, fmt.Errorf("chd: reading hunk %d: %w", hunkIdx, err)
	}

	off := frameInHunk * cdFrameSize
	if off+cdSectorSize > len(hunkData) {
		return nil, fmt.Errorf("chd: frame %d out of hunk bounds", frameInHunk)
	}
	return hunkData[off : off+cdSectorSize], nil
}

// Sectors calls fn with the raw 2352-byte data of count sectors from lba,
// in order, as ReadSector returns them. The sectors must lie in one track.
// Each hunk is fetched once for all its sectors. The slice passed to fn is
// valid only during the call. An error from fn stops the walk and is
// returned.
func (rd *Reader) Sectors(lba, count int, fn func(sector []byte) error) error {
	if count <= 0 {
		return nil
	}
	frame, err := rd.lbaToFrame(lba)
	if err != nil {
		return err
	}
	if rd.trackOf(lba) != rd.trackOf(lba+count-1) {
		return fmt.Errorf("chd: sectors %d to %d are not in one track", lba, lba+count-1)
	}
	if _, err := rd.lbaToFrame(lba + count - 1); err != nil {
		return err
	}
	for count > 0 {
		hunkIdx := frame / rd.framesPerHunk
		hunkData, err := rd.getHunk(hunkIdx)
		if err != nil {
			return fmt.Errorf("chd: reading hunk %d: %w", hunkIdx, err)
		}
		for f := frame % rd.framesPerHunk; f < rd.framesPerHunk && count > 0; f++ {
			off := f * cdFrameSize
			if off+cdSectorSize > len(hunkData) {
				return fmt.Errorf("chd: frame %d out of hunk bounds", f)
			}
			if err := fn(hunkData[off : off+cdSectorSize]); err != nil {
				return err
			}
			frame++
			count--
		}
	}
	return nil
}

// Tracks returns a copy of the track list.
func (rd *Reader) Tracks() []Track {
	out := make([]Track, len(rd.tracks))
	copy(out, rd.tracks)
	return out
}

// Close releases resources held by the reader.
func (rd *Reader) Close() {
	if rd.zstdDec != nil {
		rd.zstdDec.Close()
		rd.zstdDec = nil
	}
}

// trackOf returns the index of the track whose LBAs start at or before
// lba, the last such track, or -1 when lba is before the first track
func (rd *Reader) trackOf(lba int) int {
	for i := len(rd.tracks) - 1; i >= 0; i-- {
		if lba >= rd.tracks[i].startLBA {
			return i
		}
	}
	return -1
}

func (rd *Reader) lbaToFrame(lba int) (int, error) {
	for i := len(rd.tracks) - 1; i >= 0; i-- {
		t := &rd.tracks[i]
		if lba >= t.startLBA {
			offset := lba - t.startLBA
			if offset >= t.Frames {
				return 0, fmt.Errorf("chd: LBA %d beyond track %d", lba, t.Number)
			}
			return t.chdStart + offset, nil
		}
	}
	return 0, fmt.Errorf("chd: LBA %d before first track", lba)
}

func (rd *Reader) getHunk(idx int) ([]byte, error) {
	if idx < 0 || idx >= int(rd.totalHunks) {
		return nil, fmt.Errorf("hunk index %d out of range", idx)
	}

	// Check cache
	for i := range rd.cache {
		if rd.cache[i].hunkIdx == idx {
			rd.cacheAge++
			rd.cache[i].age = rd.cacheAge
			return rd.cache[i].data, nil
		}
	}

	entry := &rd.entries[idx]
	var data []byte
	var err error

	switch entry.compression {
	case compSelf:
		// Self-reference: decompress the referenced hunk
		refIdx := int(entry.offset)
		data, err = rd.getHunk(refIdx)
		if err != nil {
			return nil, fmt.Errorf("self-ref hunk %d: %w", refIdx, err)
		}
		// Copy so we don't share the cache slice
		cp := make([]byte, len(data))
		copy(cp, data)
		// The referenced hunk was converted for its own position, where
		// audio frames differ from stored form by a sample swap. Undo that,
		// then convert for this hunk's position, whose tracks may differ.
		rd.swapFrames(refIdx, cp, true)
		rd.swapFrames(idx, cp, true)
		data = cp
	case compNone:
		// Uncompressed: read directly from file.
		data = make([]byte, rd.hunkBytes)
		if _, err := rd.r.ReadAt(data, int64(entry.offset)); err != nil {
			return nil, fmt.Errorf("reading uncompressed hunk %d: %w", idx, err)
		}
		if got := crc16(data); got != entry.crc16 {
			return nil, fmt.Errorf("hunk %d CRC %#04x does not match %#04x", idx, got, entry.crc16)
		}
		rd.swapFrames(idx, data, true)
	case compParent:
		return nil, fmt.Errorf("parent compression not supported (hunk %d)", idx)
	default:
		// Codec 0-3
		if entry.compression > 3 {
			return nil, fmt.Errorf("unsupported compression type %d", entry.compression)
		}
		if cap(rd.compBuf) < int(entry.length) {
			rd.compBuf = make([]byte, entry.length)
		}
		compressed := rd.compBuf[:entry.length]
		if _, err := rd.r.ReadAt(compressed, int64(entry.offset)); err != nil {
			return nil, fmt.Errorf("reading compressed data: %w", err)
		}
		codec := rd.codecs[entry.compression]
		data, err = rd.decompress(codec, compressed)
		if err != nil {
			return nil, fmt.Errorf("decompressing hunk %d (codec %08x): %w", idx, codec, err)
		}
		if got := rd.storedCRC(data, codec); got != entry.crc16 {
			return nil, fmt.Errorf("hunk %d CRC %#04x does not match %#04x", idx, got, entry.crc16)
		}
		// CDFL decodes native little-endian (audio already canonical, data must
		// be swapped to its true order); the other CD codecs reconstruct big-endian
		// frames (data already byte-exact, audio must be swapped). Data hunks can
		// reach either path - codec is by ratio.
		rd.swapFrames(idx, data, codec != codecCDFL)
	}

	// Store in cache, evict oldest
	rd.cacheAge++
	evictIdx := 0
	minAge := rd.cache[0].age
	for i := 1; i < cacheSlots; i++ {
		if rd.cache[i].age < minAge {
			minAge = rd.cache[i].age
			evictIdx = i
		}
	}
	rd.cache[evictIdx] = cacheEntry{
		hunkIdx: idx,
		data:    data,
		age:     rd.cacheAge,
	}

	return data, nil
}

// decompress decodes a compressed hunk with the given codec. The result is
// the codec's output before any byte order conversion; getHunk checks its
// CRC and then converts it.
func (rd *Reader) decompress(codec uint32, compressed []byte) ([]byte, error) {
	switch codec {
	case codecCDZL, codecCDLZ, codecCDFL, codecCDZS:
		return rd.decompressCD(codec, compressed)
	default:
		return nil, fmt.Errorf("unsupported codec %08x", codec)
	}
}

// storedCRC returns the CRC-16 of a decoded hunk in the byte order images
// store it in, which is what the map entry's CRC covers. The FLAC codec
// decodes CD sector data as little-endian samples while images store it as
// big-endian samples, so for that codec each sector's 16-bit pairs are
// swapped back; the subcode is stored as is.
func (rd *Reader) storedCRC(data []byte, codec uint32) uint16 {
	if codec != codecCDFL {
		return crc16(data)
	}
	crc := crc16(nil)
	var pair [2]byte
	for f := 0; f < rd.framesPerHunk; f++ {
		off := f * cdFrameSize
		for j := off; j < off+cdSectorSize; j += 2 {
			pair[0], pair[1] = data[j+1], data[j]
			crc = crc16Update(crc, pair[:])
		}
		crc = crc16Update(crc, data[off+cdSectorSize:off+cdFrameSize])
	}
	return crc
}
