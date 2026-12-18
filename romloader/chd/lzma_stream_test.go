// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package chd

import (
	"bytes"
	"math/rand"
	"os"
	"testing"
)

// lzmaTestData returns the n bytes the streams in testdata were made
// from: runs of pseudo-random bytes, copies of up to 249 bytes from up to
// 3000 back, and runs of one byte, chosen by a linear congruential
// generator started at seed. The streams were made from this data with
// Python's lzma module (raw LZMA1, lc=3 lp=0 pb=2, end marker):
// lzma_wrap.bin with n=65536 seed=1 and a 4096-byte dictionary,
// lzma_hunk.bin with n=18816 seed=7 and a 65536-byte dictionary.
func lzmaTestData(n int, seed uint32) []byte {
	x := seed
	next := func() uint32 {
		x = (x*1103515245 + 12345) & 0x7FFFFFFF
		return x >> 16
	}
	out := make([]byte, 0, n)
	for len(out) < n {
		switch next() % 3 {
		case 0:
			for range next() % 200 {
				out = append(out, byte(next()&0xFF))
			}
		case 1:
			if len(out) > 3000 {
				s := len(out) - 1 - int(next()%3000)
				for i := range int(next() % 250) {
					out = append(out, out[s+i])
				}
			}
		default:
			b := byte(next() & 0xFF)
			out = append(out, bytes.Repeat([]byte{b}, int(next()%300))...)
		}
	}
	return out[:n]
}

// readStream returns the testdata stream name
func readStream(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestDecodeLZMAWindowWraps tests output 16 times the dictionary: the
// window wraps and the output is collected in steps
func TestDecodeLZMAWindowWraps(t *testing.T) {
	want := lzmaTestData(65536, 1)
	stream := readStream(t, "lzma_wrap.bin")
	got, err := decodeLZMA(stream, 0, 0x5D, lzmaMinWindow)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("decoded %d bytes (%v), want the %d encoded", len(got), err, len(want))
	}
	// Known size larger than the window: same result, stopping at the size
	got, err = decodeLZMA(stream, len(want), 0x5D, lzmaMinWindow)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("with size: %d bytes, %v", len(got), err)
	}
}

// TestLZMADecodeSteps tests decoding in small steps: a match cut off by a
// step's limit continues in the next step
func TestLZMADecodeSteps(t *testing.T) {
	want := lzmaTestData(65536, 1)
	var d lzmaDecoder
	if err := d.reset(readStream(t, "lzma_wrap.bin"), 0, 0x5D, lzmaMinWindow); err != nil {
		t.Fatal(err)
	}
	var out []byte
	for i := 0; !d.ended; i++ {
		start := d.wpos
		n, err := d.decode(1 + i%7)
		if err != nil {
			t.Fatal(err)
		}
		out = d.appendWindow(out, start, n)
		if n == 0 && !d.ended {
			t.Fatal("no progress")
		}
	}
	if !bytes.Equal(out, want) {
		t.Fatalf("stepped decode gave %d bytes, want the %d encoded", len(out), len(want))
	}
}

// TestLZMADecoderReuse tests that a reset decoder decodes the next stream
// as a new one would, including with a declared dictionary far larger
// than the output
func TestLZMADecoderReuse(t *testing.T) {
	hunk, wrap := lzmaTestData(18816, 7), lzmaTestData(65536, 1)
	var d lzmaDecoder
	for i, tt := range []struct {
		name string
		want []byte
		dict uint32
	}{
		{"lzma_hunk.bin", hunk, 1 << 28},
		{"lzma_wrap.bin", wrap, lzmaMinWindow},
		{"lzma_hunk.bin", hunk, 1 << 28},
	} {
		got, err := d.decodeAll(readStream(t, tt.name), len(tt.want), 0x5D, tt.dict)
		if err != nil || !bytes.Equal(got, tt.want) {
			t.Fatalf("stream %d: %d bytes, %v", i, len(got), err)
		}
	}
}

// TestDecodeLZMAWindowLimit tests that a window over the limit is refused,
// and that a known output size caps the window under it
func TestDecodeLZMAWindowLimit(t *testing.T) {
	stream := readStream(t, "lzma_hunk.bin")
	if _, err := decodeLZMA(stream, 0, 0x5D, lzmaMaxWindow+1); err == nil {
		t.Error("window over the limit accepted")
	}
	if _, err := decodeLZMA(stream, 18816, 0x5D, 1<<28); err != nil {
		t.Errorf("declared 256 MB dictionary with an 18816-byte output: %v", err)
	}
}

// TestDecodeLZMACorrupt tests that corrupted streams end in an error or
// wrong data, never a panic
func TestDecodeLZMACorrupt(t *testing.T) {
	stream := readStream(t, "lzma_wrap.bin")
	r := rand.New(rand.NewSource(2))
	for range 200 {
		bad := append([]byte(nil), stream...)
		for range 3 {
			bad[5+r.Intn(len(bad)-5)] ^= byte(1 + r.Intn(255))
		}
		decodeLZMA(bad, 0, 0x5D, lzmaMinWindow)
		decodeLZMA(bad, 65536, 0x5D, 1<<16)
	}
}

// TestDecompressLZMAHunkDictionary tests that CD hunk base data decodes
// with the hunk size as its dictionary: lzma_hunk.bin is the base data of
// an 8-frame hunk
func TestDecompressLZMAHunkDictionary(t *testing.T) {
	const frames = 8
	want := lzmaTestData(frames*cdSectorSize, 7)
	got, err := decompressLZMA(nil, readStream(t, "lzma_hunk.bin"), len(want), frames*cdFrameSize)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("decoded %d bytes that do not match the %d encoded", len(got), len(want))
	}
}
