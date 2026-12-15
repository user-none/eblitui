// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package romloader

import (
	"context"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
)

// WholeDisc selects every track of a disc, in track order (see Disc.Hash).
const WholeDisc = -1

// hashBlockSize is how much image data the hash fast paths read, or
// decode, between writes to the hashes and checks for cancellation
const hashBlockSize = 1 << 20

// Hash feeds the data of track (an index from 0, as Track takes), or of
// every track in order for WholeDisc, to each of hashes in one read: the
// raw 2352-byte sectors ReadSector returns for each track's sectors, from
// its start LBA for its frame count. The caller reads each result with
// Sum. Hashing is a sequential read of the image that bypasses the
// sector-at-a-time access ReadSector gives emulation, so it suits a disc
// opened with OpenDiscLazy. It stops with ctx's error when ctx is done.
func (d *Disc) Hash(ctx context.Context, track int, hashes ...hash.Hash) error {
	first, last := track, track
	if track == WholeDisc {
		first, last = 0, d.NumTracks()-1
	} else if track < 0 || track >= d.NumTracks() {
		return fmt.Errorf("romloader: track %d out of range (0-%d)", track, d.NumTracks()-1)
	}
	ws := make([]io.Writer, len(hashes))
	for i, h := range hashes {
		ws[i] = h
	}
	w := io.MultiWriter(ws...)
	if th, ok := d.backend.(trackHasher); ok {
		return th.hashTracks(ctx, first, last, w)
	}
	return hashBySector(ctx, d.backend, first, last, w)
}

// trackHasher is a backend with a fast path for Disc.Hash: it writes the
// data of tracks first to last to w exactly as reading their sectors with
// ReadSector would
type trackHasher interface {
	hashTracks(ctx context.Context, first, last int, w io.Writer) error
}

// hashBySector writes the data of tracks first to last of b to w a sector
// at a time through ReadSector, for a backend without a fast path
func hashBySector(ctx context.Context, b discBackend, first, last int, w io.Writer) error {
	for i := first; i <= last; i++ {
		_, _, frames, _, start, _ := b.Track(i)
		for s := 0; s < frames; s++ {
			if s%1024 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			data, err := b.ReadSector(start + s)
			if err != nil {
				return err
			}
			if _, err := w.Write(data); err != nil {
				return err
			}
		}
	}
	return nil
}

// hashTracks is the bin/cue fast path: each track's generated silence as
// zero blocks and its sectors read from its bin in large blocks, a stored
// bin by offset and a deflated zip bin decoded forward once. Tracks that
// follow each other in one deflated bin share one pass over it. Every
// deflated bin it reads from is decoded to its end and checked against
// the zip directory, as opening it for reading does, so a damaged zip is
// an error rather than a hash that only looks wrong.
func (b *binCueBackend) hashTracks(ctx context.Context, first, last int, w io.Writer) error {
	buf := make([]byte, hashBlockSize)
	var stream zipStream
	for i := first; i <= last; i++ {
		t := &b.tracks[i]
		if err := writeZeros(ctx, w, buf, int64(t.leadSilence)*cueSectorBytes); err != nil {
			return err
		}
		n := int64(t.fileFrames) * cueSectorBytes
		var err error
		if e, ok := t.bin.r.(*zipEntry); ok {
			err = stream.copyRange(ctx, e, t.fileOffset, n, w)
		} else {
			err = copyAt(ctx, t.bin.r, t.fileOffset, n, w, buf)
		}
		if err != nil {
			return fmt.Errorf("cue: hashing track %d: %w", t.number, err)
		}
		if err := writeZeros(ctx, w, buf, int64(t.trailSilence)*cueSectorBytes); err != nil {
			return err
		}
	}
	return stream.finish(ctx)
}

// writeZeros writes n zero bytes to w, using buf as the zero block
func writeZeros(ctx context.Context, w io.Writer, buf []byte, n int64) error {
	if n == 0 {
		return nil
	}
	clear(buf)
	for n > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		k := min(n, int64(len(buf)))
		if _, err := w.Write(buf[:k]); err != nil {
			return err
		}
		n -= k
	}
	return nil
}

// copyAt writes the n bytes of r at off to w, reading them into buf in
// blocks
func copyAt(ctx context.Context, r io.ReaderAt, off, n int64, w io.Writer, buf []byte) error {
	for n > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		k := min(n, int64(len(buf)))
		got, err := r.ReadAt(buf[:k], off)
		if int64(got) < k {
			if err == nil || err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return err
		}
		if _, err := w.Write(buf[:k]); err != nil {
			return err
		}
		off += k
		n -= k
	}
	return nil
}

// zipStream decodes one deflated zip entry forward from its start with its
// own inflater, without the index, checkpoints and cache random access
// keeps. Its position carries over to the next range of the same entry,
// so ranges in order need one pass; a range before the position starts
// the entry again. It keeps the CRC-32 of everything decoded, so finish
// can check the entry against the zip directory.
type zipStream struct {
	inf     inflater
	entry   *zipEntry
	pos     int64  // uncompressed offset of pending's first byte
	pending []byte // decoded and not yet consumed
	crc     uint32 // CRC-32 of the bytes before pos
}

// copyRange writes the n uncompressed bytes of e at off to w. Moving to
// another entry finishes the one before.
func (s *zipStream) copyRange(ctx context.Context, e *zipEntry, off, n int64, w io.Writer) error {
	if s.entry != e {
		if err := s.finish(ctx); err != nil {
			return err
		}
	}
	if s.entry != e || off < s.pos {
		if err := s.inf.reset(e.r, e.off, e.csize, inflatePoint{}, nil); err != nil {
			return err
		}
		s.entry, s.pos, s.pending, s.crc = e, 0, nil, 0
	}
	if err := s.take(ctx, off-s.pos, nil); err != nil {
		return err
	}
	return s.take(ctx, n, w)
}

// take consumes the next n decoded bytes, writing them to w when it is not
// nil
func (s *zipStream) take(ctx context.Context, n int64, w io.Writer) error {
	since := int64(hashBlockSize) // check before the first block too
	for n > 0 {
		if len(s.pending) == 0 {
			if since >= hashBlockSize {
				if err := ctx.Err(); err != nil {
					return err
				}
				since = 0
			}
			out, err := s.inf.next()
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			if err != nil {
				return err
			}
			s.pending = out
			continue
		}
		k := min(n, int64(len(s.pending)))
		if w != nil {
			if _, err := w.Write(s.pending[:k]); err != nil {
				return err
			}
		}
		s.crc = crc32.Update(s.crc, crc32.IEEETable, s.pending[:k])
		s.pending = s.pending[k:]
		s.pos += k
		since += k
		n -= k
	}
	return nil
}

// finish decodes the rest of the current entry, when there is one, and
// checks that the stream ends at the size the zip directory gives and that
// its data has the CRC-32 the directory gives
func (s *zipStream) finish(ctx context.Context) error {
	e := s.entry
	if e == nil {
		return nil
	}
	s.entry = nil
	if err := s.take(ctx, e.size-s.pos, nil); err != nil {
		return fmt.Errorf("zip: entry %q: %w", e.name, err)
	}
	extra := len(s.pending) > 0
	for !extra {
		out, err := s.inf.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("zip: entry %q: %w", e.name, err)
		}
		extra = len(out) > 0
	}
	if extra {
		return fmt.Errorf("zip: entry %q: data is longer than the %d bytes the zip directory gives", e.name, e.size)
	}
	if s.crc != e.crc {
		return fmt.Errorf("zip: entry %q: CRC-32 %08x does not match %08x", e.name, s.crc, e.crc)
	}
	return nil
}
