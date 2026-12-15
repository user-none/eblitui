// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package romloader

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

// hashTestImage is a cue sheet and its bin files
type hashTestImage struct {
	name string
	cue  string
	bins map[string][]byte
}

// patternBin returns sectors sectors of bytes that differ by position and
// by seed
func patternBin(sectors int, seed byte) []byte {
	data := make([]byte, sectors*2352)
	for i := range data {
		data[i] = byte(i*13) ^ byte(i>>8) ^ seed
	}
	return data
}

// hashTestImages are a disc of one bin per track with generated pregap
// and postgap silence, and a disc of three tracks in one bin with an
// in-file pregap
var hashTestImages = []hashTestImage{
	{
		name: "bin per track",
		cue: "FILE \"a.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n" +
			"FILE \"b.bin\" BINARY\n  TRACK 02 AUDIO\n    PREGAP 00:00:02\n    INDEX 01 00:00:00\n    POSTGAP 00:00:01\n" +
			"FILE \"c.bin\" BINARY\n  TRACK 03 AUDIO\n    INDEX 01 00:00:00\n",
		bins: map[string][]byte{"a.bin": patternBin(600, 1), "b.bin": patternBin(5, 2), "c.bin": patternBin(450, 3)},
	},
	{
		name: "one bin",
		cue: "FILE \"game.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n" +
			"  TRACK 02 AUDIO\n    INDEX 00 00:04:00\n    INDEX 01 00:06:00\n" +
			"  TRACK 03 AUDIO\n    INDEX 01 00:08:10\n",
		bins: map[string][]byte{"game.bin": patternBin(900, 4)},
	},
}

// openHashTestImage writes img as a cue and bins, or as a zip of them with
// method, and opens it
func openHashTestImage(t *testing.T, img hashTestImage, asZip bool, method uint16) *Disc {
	t.Helper()
	var path string
	if asZip {
		entries := []zipTestEntry{{name: "game.cue", data: []byte(img.cue), method: zip.Store}}
		for name, data := range img.bins {
			entries = append(entries, zipTestEntry{name: name, data: data, method: method})
		}
		path = writeTestZip(t, entries)
	} else {
		dir := t.TempDir()
		for name, data := range img.bins {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
		path = filepath.Join(dir, "game.cue")
		if err := os.WriteFile(path, []byte(img.cue), 0644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := OpenDiscLazy(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// sectorData returns the data of tracks first to last read a sector at a
// time with ReadSector, what Hash must equal
func sectorData(t *testing.T, d *Disc, first, last int) []byte {
	t.Helper()
	var out []byte
	for i := first; i <= last; i++ {
		_, _, frames, _, start, _ := d.Track(i)
		for s := range frames {
			sector, err := d.ReadSector(start + s)
			if err != nil {
				t.Fatalf("ReadSector(%d): %v", start+s, err)
			}
			out = append(out, sector...)
		}
	}
	return out
}

// TestDiscHashMatchesReadSector tests that Hash feeds exactly the bytes
// ReadSector gives, for the whole disc and each track, for bin/cue and for
// stored and deflated zips, with two hashes at once
func TestDiscHashMatchesReadSector(t *testing.T) {
	formats := []struct {
		name   string
		zip    bool
		method uint16
	}{{"cue", false, 0}, {"zip deflate", true, zip.Deflate}, {"zip store", true, zip.Store}}
	for _, img := range hashTestImages {
		for _, f := range formats {
			t.Run(img.name+"/"+f.name, func(t *testing.T) {
				d := openHashTestImage(t, img, f.zip, f.method)
				ref := openHashTestImage(t, img, f.zip, f.method)
				if d.NumTracks() != 3 {
					t.Fatalf("tracks = %d, want 3", d.NumTracks())
				}
				cases := []struct{ track, first, last int }{{WholeDisc, 0, 2}, {0, 0, 0}, {1, 1, 1}, {2, 2, 2}}
				// Single tracks out of order too, so a zip bin is read
				// again from its start
				cases = append(cases, struct{ track, first, last int }{0, 0, 0})
				for _, c := range cases {
					want := sectorData(t, ref, c.first, c.last)
					crc, sha := crc32.NewIEEE(), sha1.New()
					if err := d.Hash(context.Background(), c.track, crc, sha); err != nil {
						t.Fatalf("Hash(%d): %v", c.track, err)
					}
					if crc.Sum32() != crc32.ChecksumIEEE(want) {
						t.Errorf("Hash(%d) CRC-32 %08x, want %08x", c.track, crc.Sum32(), crc32.ChecksumIEEE(want))
					}
					if s := sha1.Sum(want); !bytes.Equal(sha.Sum(nil), s[:]) {
						t.Errorf("Hash(%d) SHA-1 differs from the sectors'", c.track)
					}
				}
			})
		}
	}
}

// TestDiscHashFallback tests the sector-at-a-time path of a backend
// without a fast path
func TestDiscHashFallback(t *testing.T) {
	d := &Disc{backend: &fakeDiscBackend{tracks: []fakeTrack{
		{number: 1, typ: "MODE1_RAW", frames: 3, startLBA: 0},
		{number: 2, typ: "AUDIO", frames: 2, startLBA: 3},
	}}}
	crc := crc32.NewIEEE()
	if err := d.Hash(context.Background(), WholeDisc, crc); err != nil {
		t.Fatal(err)
	}
	if want := crc32.ChecksumIEEE(sectorData(t, d, 0, 1)); crc.Sum32() != want {
		t.Errorf("fallback CRC-32 %08x, want %08x", crc.Sum32(), want)
	}
}

// TestDiscHashErrors tests an out-of-range track and a cancelled context
func TestDiscHashErrors(t *testing.T) {
	d := openHashTestImage(t, hashTestImages[1], true, zip.Deflate)
	for _, track := range []int{-2, 3} {
		if err := d.Hash(context.Background(), track, crc32.NewIEEE()); err == nil {
			t.Errorf("Hash(%d) accepted", track)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Hash(ctx, WholeDisc, crc32.NewIEEE()); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Hash error = %v, want context.Canceled", err)
	}
}

// TestDiscHashZipChecked tests that a deflated bin whose data does not
// match the zip directory is an error, as it is for OpenDisc, even when
// the hashed track is only part of the bin
func TestDiscHashZipChecked(t *testing.T) {
	img := hashTestImages[1]
	bin := img.bins["game.bin"]
	for _, tc := range []struct {
		name  string
		alter func(h *zip.FileHeader)
	}{
		{"CRC-32", func(h *zip.FileHeader) { h.CRC32 ^= 1 }},
		{"size", func(h *zip.FileHeader) { h.UncompressedSize64 -= 2352 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := rawDeflateEntry(t, "game.bin", bin)
			tc.alter(&e.header)
			path := writeTestZip(t, []zipTestEntry{{name: "game.cue", data: []byte(img.cue), method: zip.Store}, e})
			if d, err := OpenDisc(path); err == nil {
				d.Close()
				t.Fatal("OpenDisc accepted the zip")
			}
			for _, track := range []int{WholeDisc, 0} {
				d, err := OpenDiscLazy(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := d.Hash(context.Background(), track, crc32.NewIEEE()); err == nil {
					t.Errorf("Hash(%d) accepted the zip", track)
				}
				d.Close()
			}
		})
	}
}
