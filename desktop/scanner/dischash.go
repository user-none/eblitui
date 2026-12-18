// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package scanner

import (
	"context"
	"fmt"
	"hash/crc32"

	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/romloader"
)

// discCRC returns the CRC-32 of the disc image at path, opened as d. A
// file the existing entries list with a CRC-32 keeps it and is not read
// again; any other file, new or from a library upgraded from before discs
// were hashed, is hashed once. A disc that cannot be hashed, or whose hash
// a cancelled scan stopped, has none ("") and is placed by its game ID.
func (s *Scanner) discCRC(d *romloader.Disc, path string) string {
	if prev, ok := s.knownDisc(path); ok && prev.CRC32 != "" {
		return prev.CRC32
	}
	crc, err := discCRC32(s.ctx, d)
	if err != nil {
		return ""
	}
	return crc
}

// discCRC32 returns the CRC-32 (lower case hex) of the disc d: every
// track's raw sectors in track order, the whole disc as one image, which is
// the CRC-32 preservation projects list for it. It reads the image once
// through romloader's Disc.Hash, so the value does not depend on how the
// image stores its tracks (a CHD, a bin per track, one bin for the disc, or
// a zip of them). It stops with ctx's error when ctx is done.
func discCRC32(ctx context.Context, d *romloader.Disc) (string, error) {
	h := crc32.NewIEEE()
	if err := d.Hash(ctx, romloader.WholeDisc, h); err != nil {
		return "", err
	}
	return fmt.Sprintf("%08x", h.Sum32()), nil
}

// knownDisc returns the disc row for the image at path in the existing
// entries (the library and the removed games), and false when none lists
// it. The index of rows is built on first use, once, so scan workers can
// call it at the same time.
func (s *Scanner) knownDisc(path string) (storage.GameDisc, bool) {
	s.knownOnce.Do(func() {
		s.knownDiscs = map[string]storage.GameDisc{}
		for _, g := range s.existingGames {
			if g == nil {
				continue
			}
			for _, d := range g.Discs {
				s.knownDiscs[d.File] = d
			}
		}
	})
	d, ok := s.knownDiscs[path]
	return d, ok
}
