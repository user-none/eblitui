// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package scanner

import (
	"context"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/romloader"
)

// writeTaggedDisc writes a one-track cue sheet and bin named name into dir.
// The bin holds the product number and disc number 1 that
// testMultiDiscIdentifier reads, then tag, so discs with the same product
// number differ in their data. Returns the cue path and the CRC-32 of the
// bin, which is the whole-disc CRC-32.
func writeTaggedDisc(t *testing.T, dir, name, product, tag string) (string, string) {
	t.Helper()
	const sectorSize = 2352
	bin := make([]byte, 4*sectorSize)
	copy(bin, product+"1"+tag)
	if err := os.WriteFile(filepath.Join(dir, name+".bin"), bin, 0o644); err != nil {
		t.Fatal(err)
	}
	cue := filepath.Join(dir, name+".cue")
	sheet := fmt.Sprintf("FILE \"%s.bin\" BINARY\n  TRACK 01 MODE1/2352\n    INDEX 01 00:00:00\n", name)
	if err := os.WriteFile(cue, []byte(sheet), 0o644); err != nil {
		t.Fatal(err)
	}
	return cue, fmt.Sprintf("%08x", crc32.ChecksumIEEE(bin))
}

func TestDiscCRC32(t *testing.T) {
	cue, want := writeTaggedDisc(t, t.TempDir(), "game", "T-12345G", "")
	d, err := romloader.OpenDiscLazy(cue)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if got, err := discCRC32(context.Background(), d); err != nil || got != want {
		t.Errorf("discCRC32 = %q, %v, want %s", got, err, want)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := discCRC32(ctx, d); err == nil {
		t.Error("cancelled hash returned a CRC-32")
	}
}

// TestIdentifyDiscCRC tests that a disc the existing entries list with a
// CRC-32 keeps it without a hash, and that any other disc is hashed
func TestIdentifyDiscCRC(t *testing.T) {
	dir := t.TempDir()
	stored, _ := writeTaggedDisc(t, dir, "stored", "T-12345G", "a")
	upgraded, upgradedCRC := writeTaggedDisc(t, dir, "upgraded", "T-12345G", "b")
	fresh, freshCRC := writeTaggedDisc(t, dir, "new", "T-12345G", "c")
	existing := map[string]*storage.GameEntry{"game": {GameID: "game", Discs: []storage.GameDisc{
		{File: stored, CRC32: "0badf00d"},
		{File: upgraded},
	}}}
	s := NewScanner(nil, nil, existing, nil, true, testMultiDiscIdentifier{}, nil, Sources{})
	for _, tc := range []struct{ path, want string }{
		{stored, "0badf00d"},
		{upgraded, upgradedCRC},
		{fresh, freshCRC},
	} {
		r, ok := s.identify(tc.path)
		if !ok || r.crc != tc.want || r.id != "T-12345G" || r.key != "T-12345G" {
			t.Errorf("identify(%s) = %+v, %v, want CRC-32 %s", filepath.Base(tc.path), r, ok, tc.want)
		}
	}
}

// TestScanFiles tests that the records come back in discovery order
// whatever order the workers finish in, that a file that is not a game
// gives no record, and that progress counts the distinct entries found
func TestScanFiles(t *testing.T) {
	dir := t.TempDir()
	roms := map[string]string{
		"a.md": "GAME0001 retail",
		"b.md": "short",
		"c.md": "GAME0001 rev a",
		"d.md": "OTHER001 other",
	}
	paths := writeCarts(t, dir, roms, []string{"a.md", "b.md", "c.md", "d.md"})
	s := NewScanner(nil, nil, nil, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
	records := s.scanFiles(paths)

	want := []string{paths[0], paths[2], paths[3]}
	if len(records) != len(want) {
		t.Fatalf("records = %+v, want %d", records, len(want))
	}
	for i, r := range records {
		if r.file != want[i] {
			t.Errorf("record %d = %s, want %s", i, r.file, want[i])
		}
	}

	var last ScanProgress
	for len(s.progress) > 0 {
		last = <-s.progress
	}
	if last.Progress != 1 || last.GamesFound != 2 || last.Phase != ScanPhaseDiscovery {
		t.Errorf("last progress = %+v, want all files done and 2 games", last)
	}

	s = NewScanner(nil, nil, nil, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
	s.Cancel()
	if records := s.scanFiles(paths); len(records) != 0 {
		t.Errorf("cancelled scan records = %+v, want none", records)
	}
}

// TestRunDiscCRCPlacement tests a scan of discs sharing a product number:
// a disc whose whole-disc CRC-32 a reused or placeholder ID lists goes in
// that game's entry, an unknown disc with an owned ID goes in the owner's
// entry, and an unknown disc with an unowned placeholder ID stays under
// the ID. Every row keeps its own ID and CRC-32.
func TestRunDiscCRCPlacement(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	games := filepath.Join(dir, "games")
	if err := os.Mkdir(games, 0o755); err != nil {
		t.Fatal(err)
	}
	retail, _ := writeTaggedDisc(t, games, "Virtua Fighter (Japan)", "GS-9001J", "retail")
	beta, betaCRC := writeTaggedDisc(t, games, "Virtua Fighter 2 (Beta)", "GS-9001J", "beta")
	unknown, _ := writeTaggedDisc(t, games, "Virtua Fighter (Hack)", "GS-9001J", "hack")
	alien, alienCRC := writeTaggedDisc(t, games, "Alien Trilogy (Beta)", "T-99901G", "alien")
	fifa, fifaCRC := writeTaggedDisc(t, games, "FIFA 97 (Demo)", "T-99901G", "fifa")
	other, _ := writeTaggedDisc(t, games, "Unknown (Demo)", "T-99901G", "other")

	s := NewScanner([]storage.ScanDirectory{{Path: games}}, nil, nil, []string{".cue"}, true, testMultiDiscIdentifier{}, nil, Sources{})
	s.SetGrouping(storage.Grouping{
		Targets: map[string]string{"GS-9001J": "virtua-fighter"},
		CRCTargets: map[string]map[string]string{
			"GS-9001J": {betaCRC: "virtua-fighter-2"},
			"T-99901G": {alienCRC: "alien-trilogy", fifaCRC: "fifa-97"},
		},
	})
	go s.Run()
	for range s.Progress() {
	}
	if result := <-s.Done(); result.Cancelled || len(result.Errors) != 0 {
		t.Fatalf("result = %+v", result)
	}

	want := map[string][]string{
		"virtua-fighter":   {retail, unknown},
		"virtua-fighter-2": {beta},
		"alien-trilogy":    {alien},
		"fifa-97":          {fifa},
		"T-99901G":         {other},
	}
	got := s.Games()
	if len(got) != len(want) {
		t.Errorf("entries = %d, want %d", len(got), len(want))
	}
	for key, files := range want {
		g := got[key]
		if g == nil {
			t.Errorf("entry %s missing", key)
			continue
		}
		var have []string
		for _, d := range g.Discs {
			have = append(have, d.File)
			if d.CRC32 == "" || d.ID == "" {
				t.Errorf("entry %s row %+v, want its ID and CRC-32", key, d)
			}
		}
		slices.Sort(have)
		if !slices.Equal(have, slices.Sorted(slices.Values(files))) {
			t.Errorf("entry %s discs = %v, want %v", key, have, files)
		}
	}
	if d := got["virtua-fighter-2"]; d != nil && (d.Discs[0].ID != "GS-9001J" || d.Discs[0].CRC32 != betaCRC) {
		t.Errorf("beta row = %+v, want ID GS-9001J and CRC-32 %s", d.Discs[0], betaCRC)
	}
}
