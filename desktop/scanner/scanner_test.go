package scanner

import (
	"archive/zip"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
)

// discBefore and cartBefore are the row orders of an entry with no grouped
// builds: discs by disc number, carts by name
var (
	discBefore = storage.DiscLess("G", storage.Grouping{})
	cartBefore = storage.CartLess("G", storage.Grouping{})
)

// scanFile identifies the file at path and merges its record, as a scan
// does for each file it finds
func scanFile(s *Scanner, path string) {
	if r, ok := s.identify(path); ok {
		s.mergeRecords([]fileRecord{r})
	}
}

// upsertDiscs adds each disc with upsertRow, starting with no rows
func upsertDiscs(sel int, discs ...storage.GameDisc) ([]storage.GameDisc, int) {
	var rows []storage.GameDisc
	for _, d := range discs {
		rows, sel = upsertRow(rows, sel, d, discFile, discBefore)
	}
	return rows, sel
}

func TestUpsertRowDiscs(t *testing.T) {
	discs, _ := upsertDiscs(0,
		storage.GameDisc{Index: 2, File: "/x/c.chd", Name: "C"},
		storage.GameDisc{Index: 0, File: "/x/a.chd", Name: "A"},
		storage.GameDisc{Index: 1, File: "/x/b.chd", Name: "B"},
	)
	if len(discs) != 3 || discs[0].Index != 0 || discs[1].Index != 1 || discs[2].Index != 2 {
		t.Fatalf("not sorted by index: %+v", discs)
	}

	// Same basename rescanned from a different directory: update in
	// place, no growth, stored path refreshed.
	discs, _ = upsertRow(discs, 0, storage.GameDisc{Index: 1, File: "/y/b.chd", Name: "B"}, discFile, discBefore)
	if len(discs) != 3 || discs[1].File != "/y/b.chd" {
		t.Fatalf("same-basename rescan should update in place: %+v", discs)
	}

	// A variant (same product number and disc number, different
	// filename) is appended, not replaced, and sorts directly after the
	// disc it shares an Index with.
	discs, _ = upsertRow(discs, 0, storage.GameDisc{Index: 0, File: "/x/a (En. Trans).chd", Name: "(En. Trans)"}, discFile, discBefore)
	if len(discs) != 4 {
		t.Fatalf("variant should be appended: %+v", discs)
	}
	if discs[0].File != "/x/a.chd" || discs[1].File != "/x/a (En. Trans).chd" {
		t.Fatalf("variant should sort adjacent to its same-index sibling: %+v", discs)
	}
	if discs[2].Index != 1 || discs[3].Index != 2 {
		t.Fatalf("remaining discs should stay ordered: %+v", discs)
	}
}

func TestUpsertRowKeepsSelection(t *testing.T) {
	// Disc 2 is selected when a translated Disc 1 is found: the selection
	// stays on Disc 2
	discs := []storage.GameDisc{{Index: 0, File: "/x/g1.chd"}, {Index: 1, File: "/x/g2.chd"}}
	discs, sel := upsertRow(discs, 1, storage.GameDisc{Index: 0, File: "/x/g1 (En. Trans).chd"}, discFile, discBefore)
	if discs[sel].File != "/x/g2.chd" || sel != 2 {
		t.Errorf("selection = %d (%s), want 2 (g2)", sel, discs[sel].File)
	}

	// A row added after the selected one leaves the selection as it is
	discs, sel = upsertRow(discs, 0, storage.GameDisc{Index: 2, File: "/x/g3.chd"}, discFile, discBefore)
	if sel != 0 || discs[sel].File != "/x/g1.chd" {
		t.Errorf("selection = %d, want 0", sel)
	}

	// A replaced row keeps its index and the selection
	discs, sel = upsertRow(discs, 2, storage.GameDisc{Index: 1, File: "/y/g2.chd"}, discFile, discBefore)
	if sel != 2 || discs[sel].File != "/y/g2.chd" {
		t.Errorf("selection = %d (%s), want 2 (/y/g2.chd)", sel, discs[sel].File)
	}

	// A selection out of range selects the first row
	if _, sel := upsertRow(discs, 9, storage.GameDisc{Index: 3, File: "/x/g4.chd"}, discFile, discBefore); sel != 0 {
		t.Errorf("selection = %d, want 0 for a selection out of range", sel)
	}
}

func TestUpsertRowReplacedRowMoves(t *testing.T) {
	rows := func() []storage.GameDisc {
		return []storage.GameDisc{{Index: 0, File: "/x/a.chd"}, {Index: 1, File: "/x/b.chd"}, {Index: 2, File: "/x/c.chd"}}
	}
	tests := []struct {
		name      string
		sel       int
		r         storage.GameDisc
		wantFiles string
		wantSel   string
	}{
		{"moves back, selected", 0, storage.GameDisc{Index: 3, File: "/y/a.chd"}, "[/x/b.chd /x/c.chd /y/a.chd]", "/y/a.chd"},
		{"moves back, other selected", 2, storage.GameDisc{Index: 3, File: "/y/a.chd"}, "[/x/b.chd /x/c.chd /y/a.chd]", "/x/c.chd"},
		{"moves front, selected", 2, storage.GameDisc{Index: 0, File: "/y/c.chd"}, "[/x/a.chd /y/c.chd /x/b.chd]", "/y/c.chd"},
		{"moves front, other selected", 1, storage.GameDisc{Index: 0, File: "/y/c.chd"}, "[/x/a.chd /y/c.chd /x/b.chd]", "/x/b.chd"},
		{"same number stays", 1, storage.GameDisc{Index: 1, File: "/y/b.chd"}, "[/x/a.chd /y/b.chd /x/c.chd]", "/y/b.chd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, sel := upsertRow(rows(), tt.sel, tt.r, discFile, discBefore)
			files := make([]string, len(got))
			for i, d := range got {
				files[i] = d.File
			}
			if fmt.Sprint(files) != tt.wantFiles {
				t.Errorf("rows = %v, want %s", files, tt.wantFiles)
			}
			if got[sel].File != tt.wantSel {
				t.Errorf("selected %q, want %q", got[sel].File, tt.wantSel)
			}
		})
	}
}

func TestUpsertRowCarts(t *testing.T) {
	names := []string{
		"/r/Sonic The Hedgehog 2 (World) (Beta) (1992-09-14).7z",
		"/r/Sonic The Hedgehog 2 (World).7z",
		"/s/Sonic The Hedgehog 2 (World) (Beta) (~1992-09-xx).7z",
	}
	var carts []storage.GameCart
	sel := 0
	for _, n := range names {
		carts, sel = upsertRow(carts, sel, storage.GameCart{File: n}, cartFile, cartBefore)
	}
	want := []string{names[1], names[0], names[2]}
	for i, c := range carts {
		if c.File != want[i] {
			t.Fatalf("carts = %v, want file name order %v", carts, want)
		}
	}
	// The first file found stays selected as rows are added before it
	if carts[sel].File != names[0] {
		t.Errorf("selected %q, want %q", carts[sel].File, names[0])
	}

	// The same file name in another directory replaces its row
	carts, _ = upsertRow(carts, sel, storage.GameCart{File: "/t/Sonic The Hedgehog 2 (World).7z"}, cartFile, cartBefore)
	if len(carts) != 3 || carts[0].File != "/t/Sonic The Hedgehog 2 (World).7z" {
		t.Errorf("carts = %v, want the moved file to replace its row", carts)
	}
}

func TestDiscLabelFromFilename(t *testing.T) {
	cases := map[string]string{
		"Panzer Dragoon Saga (USA) (Disc 1).chd": "(USA) (Disc 1)",
		"Bulk Slash (Japan).chd":                 "(Japan)",
		"Bulk Slash (En. Trans).chd":             "(En. Trans)",
		"Sonic Jam.chd":                          "Sonic Jam",
		"NoExtNoMeta":                            "NoExtNoMeta",
	}
	for in, want := range cases {
		if got := discLabelFromFilename(in); got != want {
			t.Errorf("discLabelFromFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsSupportedExtension(t *testing.T) {
	s := &Scanner{extensions: []string{".sms"}}

	supported := []struct {
		ext string
	}{
		{".sms"},
		{".zip"},
		{".7z"},
		{".gz"},
		{".tar.gz"},
		{".rar"},
	}

	for _, tc := range supported {
		t.Run("supported_"+tc.ext, func(t *testing.T) {
			if !s.isSupportedExtension(tc.ext) {
				t.Errorf("isSupportedExtension(%q) = false, want true", tc.ext)
			}
		})
	}

	unsupported := []struct {
		ext string
	}{
		{".txt"},
		{".rom"},
		{".bin"},
		{".gg"},
		{".md"},
		{".iso"},
		{""},
		{".SMS"},  // case sensitive
		{".Zip"},  // case sensitive
		{".sms "}, // trailing space
	}

	for _, tc := range unsupported {
		t.Run("unsupported_"+tc.ext, func(t *testing.T) {
			if s.isSupportedExtension(tc.ext) {
				t.Errorf("isSupportedExtension(%q) = true, want false", tc.ext)
			}
		})
	}
}

func TestScannerIsPathExcluded(t *testing.T) {
	s := &Scanner{
		excludedPaths: map[string]bool{
			"/path/to/exclude":  true,
			"/path/to/file.sms": true,
		},
	}

	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{"exact directory match", "/path/to/exclude", true},
		{"exact file match", "/path/to/file.sms", true},
		{"subdirectory of excluded", "/path/to/exclude" + string(os.PathSeparator) + "subdir", true},
		{"deeper subdirectory", "/path/to/exclude" + string(os.PathSeparator) + "sub" + string(os.PathSeparator) + "deep", true},
		{"not excluded", "/path/to/other", false},
		{"partial prefix no separator", "/path/to/excludemore", false},
		{"parent of excluded", "/path/to", false},
		{"empty path", "", false},
		{"root", "/", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := s.isPathExcluded(tc.path)
			if got != tc.expected {
				t.Errorf("isPathExcluded(%q) = %v, want %v", tc.path, got, tc.expected)
			}
		})
	}
}

func TestScannerIsPathExcludedEmpty(t *testing.T) {
	s := &Scanner{
		excludedPaths: map[string]bool{},
	}

	if s.isPathExcluded("/any/path") {
		t.Error("nothing should be excluded with empty exclusion list")
	}
}

func TestNewScanner(t *testing.T) {
	dirs := []storage.ScanDirectory{
		{Path: "/roms", Recursive: true},
		{Path: "/more", Recursive: false},
	}
	excluded := []string{"/skip/this", "/skip/that"}
	existing := map[string]*storage.GameEntry{
		"aabbccdd": {GameID: "aabbccdd", Favorite: true},
	}

	s := NewScanner(dirs, excluded, existing, []string{".sms"}, false, nil, nil, Sources{})

	if len(s.directories) != 2 {
		t.Errorf("expected 2 directories, got %d", len(s.directories))
	}
	if len(s.excludedPaths) != 2 {
		t.Errorf("expected 2 excluded paths, got %d", len(s.excludedPaths))
	}
	if !s.excludedPaths["/skip/this"] {
		t.Error("excluded path /skip/this not set")
	}
	if !s.excludedPaths["/skip/that"] {
		t.Error("excluded path /skip/that not set")
	}
	if s.existingGames == nil {
		t.Fatal("existingGames should not be nil")
	}
	if !s.existingGames["aabbccdd"].Favorite {
		t.Error("existing game not preserved")
	}
}

func TestScanDirectoryNonRecursive(t *testing.T) {
	// Create temp directory structure
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "subdir")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Create test files
	os.WriteFile(filepath.Join(tmpDir, "game1.sms"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "game2.zip"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "readme.txt"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(subDir, "game3.sms"), []byte("test"), 0644)

	s := &Scanner{
		excludedPaths: map[string]bool{},
		extensions:    []string{".sms"},
	}

	// Non-recursive should not include subdir files
	files, err := s.scanDirectory(storage.ScanDirectory{Path: tmpDir, Recursive: false})
	if err != nil {
		t.Fatal(err)
	}

	// Should find game1.sms and game2.zip but not readme.txt or subdir/game3.sms
	if len(files) != 2 {
		t.Errorf("expected 2 files, got %d: %v", len(files), files)
	}
}

func TestScanDirectoryRecursive(t *testing.T) {
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "subdir")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}

	os.WriteFile(filepath.Join(tmpDir, "game1.sms"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(subDir, "game2.sms"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(subDir, "readme.txt"), []byte("test"), 0644)

	s := &Scanner{
		excludedPaths: map[string]bool{},
		extensions:    []string{".sms"},
	}

	// Recursive should include subdir files
	files, err := s.scanDirectory(storage.ScanDirectory{Path: tmpDir, Recursive: true})
	if err != nil {
		t.Fatal(err)
	}

	// Should find game1.sms and subdir/game2.sms but not readme.txt
	if len(files) != 2 {
		t.Errorf("expected 2 files, got %d: %v", len(files), files)
	}
}

func TestScanDirectoryWithExclusions(t *testing.T) {
	tmpDir := t.TempDir()
	excludedDir := filepath.Join(tmpDir, "excluded")
	includedDir := filepath.Join(tmpDir, "included")
	if err := os.MkdirAll(excludedDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(includedDir, 0755); err != nil {
		t.Fatal(err)
	}

	os.WriteFile(filepath.Join(excludedDir, "game1.sms"), []byte("test"), 0644)
	os.WriteFile(filepath.Join(includedDir, "game2.sms"), []byte("test"), 0644)

	s := &Scanner{
		excludedPaths: map[string]bool{
			excludedDir: true,
		},
		extensions: []string{".sms"},
	}

	files, err := s.scanDirectory(storage.ScanDirectory{Path: tmpDir, Recursive: true})
	if err != nil {
		t.Fatal(err)
	}

	// Should find only game2.sms (excluded dir skipped)
	if len(files) != 1 {
		t.Errorf("expected 1 file, got %d: %v", len(files), files)
	}
}

func TestScannerCancellation(t *testing.T) {
	s := NewScanner(nil, nil, nil, nil, false, nil, nil, Sources{})

	if s.isCancelled() {
		t.Error("new scanner should not be cancelled")
	}

	s.Cancel()
	if !s.isCancelled() {
		t.Error("scanner should be cancelled after Cancel()")
	}

	// Calling Cancel twice should not panic
	s.Cancel()
}

func TestScannerGamesCount(t *testing.T) {
	s := NewScanner(nil, nil, nil, nil, false, nil, nil, Sources{})

	if s.gamesCount() != 0 {
		t.Errorf("expected 0 games, got %d", s.gamesCount())
	}

	s.games["abc"] = &storage.GameEntry{GameID: "abc"}
	if s.gamesCount() != 1 {
		t.Errorf("expected 1 game, got %d", s.gamesCount())
	}
}

func TestScanCartridgeUsesExistingEntry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	rom := []byte("cartridge data")
	path := filepath.Join(dir, "Game (USA).sms")
	if err := os.WriteFile(path, rom, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	key := fmt.Sprintf("%08x", crc32.ChecksumIEEE(rom))

	// A removed entry has no added time, so it is added again when found
	start := time.Now().Unix()
	tests := []struct {
		name      string
		existing  *storage.GameEntry
		keepAdded bool
	}{
		{"moved library entry", &storage.GameEntry{GameID: key, Carts: []storage.GameCart{{File: "/old/Game (USA).sms"}}, Favorite: true, PlayTimeSeconds: 90, LastPlayed: 7, Added: 3}, true},
		{"removed entry", &storage.GameEntry{GameID: key, Favorite: true, PlayTimeSeconds: 90, LastPlayed: 7}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			existing := map[string]*storage.GameEntry{key: tt.existing}
			s := NewScanner(nil, nil, existing, []string{".sms"}, false, nil, nil, Sources{})
			scanFile(s, path)

			got := s.Games()[key]
			if got == nil {
				t.Fatal("game not found by scan")
			}
			if len(got.Carts) != 1 || got.Carts[0].File != path {
				t.Errorf("Carts = %v, want one row for %q", got.Carts, path)
			}
			if !got.Favorite || got.PlayTimeSeconds != 90 || got.LastPlayed != 7 || got.GameID != key {
				t.Errorf("user data not kept: %+v", got)
			}
			if tt.keepAdded && got.Added != 3 {
				t.Errorf("Added = %d, want 3", got.Added)
			}
			if !tt.keepAdded && got.Added < start {
				t.Errorf("Added = %d, want the scan time (>= %d)", got.Added, start)
			}
		})
	}
}

// testCartridgeIdentifier reads a product number from the start of a ROM,
// standing in for a core's own header layout. A ROM shorter than 8 bytes
// cannot be read.
type testCartridgeIdentifier struct{}

func (testCartridgeIdentifier) CartridgeInfo(rom []byte) (coreif.CartridgeInfo, bool) {
	if len(rom) < 8 {
		return coreif.CartridgeInfo{}, false
	}
	return coreif.CartridgeInfo{ProductNumber: string(rom[:8])}, true
}

// TestScanCartridgeIdentifier tests that a core with a cartridge
// identifier keys cartridges by the cleaned product number, and that a
// cartridge without a usable product number is not added.
func TestScanCartridgeIdentifier(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		rom  []byte
		key  string
	}{
		{"product number", []byte("T-25046 rest of rom"), "T-25046 "},
		{"path separators removed", []byte("T-1/2\\34 rest of rom"), "T-1234"},
		{"too short to read", []byte("short"), ""},
		{"traversal name", []byte("..\x00\x00\x00\x00\x00\x00 rest"), ""},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(dir, fmt.Sprintf("game%d.md", i))
			if err := os.WriteFile(path, tt.rom, 0o644); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			s := NewScanner(nil, nil, nil, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
			scanFile(s, path)

			games := s.Games()
			crc := fmt.Sprintf("%08x", crc32.ChecksumIEEE(tt.rom))
			if games[crc] != nil {
				t.Errorf("cartridge keyed by CRC32 %s, want product number", crc)
			}
			if tt.key == "" {
				if len(games) != 0 {
					t.Errorf("expected no game, got %v", games)
				}
				return
			}
			got := games[tt.key]
			if got == nil {
				t.Fatalf("game %q not found, got %v", tt.key, games)
			}
			if got.GameID != tt.key || len(got.Carts) != 1 || got.Carts[0].File != path {
				t.Errorf("entry = %+v, want GameID %q File %q", got, tt.key, path)
			}
		})
	}
}

// testDiscIdentifier reads a product number from the start of a disc's
// first sector, standing in for a core's own header layout.
type testDiscIdentifier struct{}

func (testDiscIdentifier) DiscInfo(disc coreif.DiscReader) (coreif.DiscInfo, bool) {
	sector, err := disc.ReadSector(0)
	if err != nil {
		return coreif.DiscInfo{}, false
	}
	return coreif.DiscInfo{ProductNumber: string(sector[:8]), DiscNumber: 1, DiscTotal: 1}, true
}

// TestScanDiscFormats tests that a disc is found and keyed by its
// product number whether it is a cue sheet with its bin or a zip of both.
func TestScanDiscFormats(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)

	const sectorSize = 2352
	bin := make([]byte, 4*sectorSize)
	copy(bin, "T-12345G")
	cue := []byte("FILE \"Game (USA).bin\" BINARY\nTRACK 01 MODE1/2352\nINDEX 01 00:00:00\n")

	cuePath := filepath.Join(dir, "Game (USA).cue")
	if err := os.WriteFile(cuePath, cue, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Game (USA).bin"), bin, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	zipPath := filepath.Join(dir, "Game (USA).zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	zw := zip.NewWriter(zf)
	for name, data := range map[string][]byte{"Game (USA).cue": cue, "Game (USA).bin": bin} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip Create: %v", err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip Write: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip Close: %v", err)
	}
	if err := zf.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// A zip that holds no disc is skipped.
	otherPath := filepath.Join(dir, "notes.zip")
	of, err := os.Create(otherPath)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	ow := zip.NewWriter(of)
	if w, err := ow.Create("readme.txt"); err != nil {
		t.Fatalf("zip Create: %v", err)
	} else if _, err := w.Write([]byte("not a disc")); err != nil {
		t.Fatalf("zip Write: %v", err)
	}
	if err := ow.Close(); err != nil {
		t.Fatalf("zip Close: %v", err)
	}
	if err := of.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	for _, path := range []string{cuePath, zipPath} {
		t.Run(filepath.Ext(path), func(t *testing.T) {
			s := NewScanner(nil, nil, nil, nil, true, testDiscIdentifier{}, nil, Sources{})
			scanFile(s, otherPath)
			scanFile(s, path)

			games := s.Games()
			if len(games) != 1 {
				t.Fatalf("found %d games, want 1", len(games))
			}
			got := games["T-12345G"]
			if got == nil {
				t.Fatal("disc not found by scan")
			}
			if len(got.Discs) != 1 || got.Discs[0].File != path || got.Discs[0].Name != "(USA)" {
				t.Errorf("Discs = %+v, want one disc at %q named (USA)", got.Discs, path)
			}
			// The disc is hashed on the disc opened to identify it
			if want := fmt.Sprintf("%08x", crc32.ChecksumIEEE(bin)); len(got.Discs) == 1 && got.Discs[0].CRC32 != want {
				t.Errorf("CRC-32 = %q, want %s", got.Discs[0].CRC32, want)
			}
		})
	}
}

// writeCarts writes each named ROM into dir with the given contents and
// returns their paths in the same order
func writeCarts(t *testing.T, dir string, roms map[string]string, order []string) []string {
	t.Helper()
	paths := make([]string, len(order))
	for i, name := range order {
		paths[i] = filepath.Join(dir, name)
		if err := os.WriteFile(paths[i], []byte(roms[name]), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	return paths
}

// cartFiles returns the files of the carts
func cartFiles(carts []storage.GameCart) []string {
	files := make([]string, len(carts))
	for i, c := range carts {
		files[i] = c.File
	}
	return files
}

func TestScanCartridgeMergesSameKey(t *testing.T) {
	dir := t.TempDir()
	roms := map[string]string{
		"Sonic The Hedgehog 2 (World) (Beta) (1992-09-14).md": "00001051 beta",
		"Sonic The Hedgehog 2 (World).md":                     "00001051 retail",
		"Sonic The Hedgehog 2 (World) (Rev A).md":             "00001051 rev a",
	}
	// Retail files first by name, then the beta by its file name tag
	want := []string{
		filepath.Join(dir, "Sonic The Hedgehog 2 (World).md"),
		filepath.Join(dir, "Sonic The Hedgehog 2 (World) (Rev A).md"),
		filepath.Join(dir, "Sonic The Hedgehog 2 (World) (Beta) (1992-09-14).md"),
	}
	orders := [][]string{
		{"Sonic The Hedgehog 2 (World) (Beta) (1992-09-14).md", "Sonic The Hedgehog 2 (World) (Rev A).md", "Sonic The Hedgehog 2 (World).md"},
		{"Sonic The Hedgehog 2 (World).md", "Sonic The Hedgehog 2 (World) (Rev A).md", "Sonic The Hedgehog 2 (World) (Beta) (1992-09-14).md"},
	}
	for _, order := range orders {
		paths := writeCarts(t, dir, roms, order)
		s := NewScanner(nil, nil, nil, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
		for _, p := range paths {
			scanFile(s, p)
		}
		games := s.Games()
		if len(games) != 1 {
			t.Fatalf("games = %d, want one entry for the key", len(games))
		}
		g := games["00001051"]
		if g == nil {
			t.Fatalf("entry for key missing: %v", games)
		}
		if got := cartFiles(g.Carts); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("order %v: carts = %v, want %v", order, got, want)
		}
		// A new game launches its first file by name
		if g.SelectedCart != 0 {
			t.Errorf("order %v: SelectedCart = %d, want 0", order, g.SelectedCart)
		}
	}
}

// TestScanCartridgeGrouped tests that a file whose game ID is grouped
// goes into the entry it is grouped into, keeping its own ID, ranked after
// the retail file, while a file with an ungrouped ID keeps its own entry;
// and that the scan never deletes the entry the build had before.
func TestScanCartridgeGrouped(t *testing.T) {
	dir := t.TempDir()
	roms := map[string]string{
		"Game Beta Build.md": "BETA0001 beta",
		"Game (World).md":    "RETAIL01 retail",
		"Other (World).md":   "OTHER001 other",
	}
	paths := writeCarts(t, dir, roms, []string{"Game Beta Build.md", "Game (World).md", "Other (World).md"})
	existing := map[string]*storage.GameEntry{
		"BETA0001": {GameID: "BETA0001", Carts: []storage.GameCart{{File: paths[0], ID: "BETA0001"}}, PlayTimeSeconds: 9},
	}
	s := NewScanner(nil, nil, existing, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
	s.SetGrouping(storage.Grouping{
		Targets: map[string]string{"BETA0001": "RETAIL01"},
		Types:   map[string]string{"BETA0001": "Beta"},
	})
	for _, p := range paths {
		scanFile(s, p)
	}
	games := s.Games()
	g := games["RETAIL01"]
	if g == nil {
		t.Fatalf("games = %v, want the RETAIL01 entry", games)
	}
	if got := cartFiles(g.Carts); fmt.Sprint(got) != fmt.Sprint([]string{paths[1], paths[0]}) {
		t.Errorf("carts = %v, want retail then the grouped beta", got)
	}
	if g.Carts[1].ID != "BETA0001" || g.Carts[0].ID != "RETAIL01" || g.SelectedCart != 0 {
		t.Errorf("rows = %+v sel %d, want each file's own ID and the retail file selected", g.Carts, g.SelectedCart)
	}
	if _, ok := games["BETA0001"]; ok {
		t.Error("scan created an entry for the grouped ID")
	}
	if o := games["OTHER001"]; o == nil || len(o.Carts) != 1 {
		t.Errorf("ungrouped file entry = %+v", o)
	}
	// The scan only adds: the build's old entry is not returned, so merging
	// the scan leaves it as it was
	if existing["BETA0001"] == nil || len(existing["BETA0001"].Carts) != 1 {
		t.Error("scan changed the build's existing entry")
	}
}

// TestScanCartridgeCRCPlacement tests that a cartridge whose ID another
// game's cartridges reuse is placed by its CRC-32: a known CRC-32 puts it
// in the other game's entry, any other CRC-32 leaves it in its ID's entry,
// and the row keeps its own ID and the CRC-32.
func TestScanCartridgeCRCPlacement(t *testing.T) {
	dir := t.TempDir()
	roms := map[string]string{
		"Sequel (Beta).md": "FIRST001 sequel beta",
		"First (World).md": "FIRST001 first retail",
	}
	paths := writeCarts(t, dir, roms, []string{"Sequel (Beta).md", "First (World).md"})
	betaCRC := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(roms["Sequel (Beta).md"])))
	s := NewScanner(nil, nil, nil, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
	s.SetGrouping(storage.Grouping{
		CRCTargets: map[string]map[string]string{"FIRST001": {betaCRC: "SEQUEL01"}},
	})
	for _, p := range paths {
		scanFile(s, p)
	}
	games := s.Games()
	seq := games["SEQUEL01"]
	if seq == nil || len(seq.Carts) != 1 || seq.Carts[0].File != paths[0] {
		t.Fatalf("SEQUEL01 = %+v, want the beta", seq)
	}
	if seq.Carts[0].ID != "FIRST001" || seq.Carts[0].CRC32 != betaCRC {
		t.Errorf("beta row = %+v, want its own ID and CRC-32", seq.Carts[0])
	}
	first := games["FIRST001"]
	if first == nil || len(first.Carts) != 1 || first.Carts[0].File != paths[1] {
		t.Fatalf("FIRST001 = %+v, want only the retail file", first)
	}
	if first.Carts[0].CRC32 == "" {
		t.Error("retail row with a CRC-placed ID has no CRC-32")
	}

	// An ID not placed by CRC-32 keeps its CRC-32 too
	s = NewScanner(nil, nil, nil, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
	scanFile(s, paths[1])
	retailCRC := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(roms["First (World).md"])))
	if c := s.Games()["FIRST001"].Carts[0]; c.CRC32 != retailCRC {
		t.Errorf("row = %+v, want CRC-32 %s", c, retailCRC)
	}
}

func TestScanCartridgeRescanKeepsSelection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	roms := map[string]string{
		"Game (World) (Rev A).md": "00001051 rev a",
		"Game (World).md":         "00001051 retail",
	}
	paths := writeCarts(t, dir, roms, []string{"Game (World) (Rev A).md", "Game (World).md"})
	existing := map[string]*storage.GameEntry{
		"00001051": {
			GameID:          "00001051",
			Carts:           []storage.GameCart{{File: paths[0]}},
			PlayTimeSeconds: 40,
			Added:           5,
		},
	}
	s := NewScanner(nil, nil, existing, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
	for _, p := range paths {
		scanFile(s, p)
	}
	g := s.Games()["00001051"]
	if g == nil || len(g.Carts) != 2 || g.PlayTimeSeconds != 40 || g.Added != 5 {
		t.Fatalf("entry = %+v, want two carts and user data kept", g)
	}
	if g.Carts[0].File != paths[1] || g.Carts[g.SelectedCart].File != paths[0] {
		t.Errorf("carts = %v selected %d, want the new file first and Rev A still selected", cartFiles(g.Carts), g.SelectedCart)
	}
	if existing["00001051"].Carts[0].File != paths[0] || len(existing["00001051"].Carts) != 1 {
		t.Error("scan changed the existing entry's carts")
	}
}

// TestSortEntries tests that the scan puts every entry's files in order at
// its end, rows of files not seen in the scan included, keeping the
// selected file.
func TestSortEntries(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	roms := map[string]string{"Game (Beta).md": "00001051 beta"}
	paths := writeCarts(t, dir, roms, []string{"Game (Beta).md"})
	betaCRC := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(roms["Game (Beta).md"])))
	existing := map[string]*storage.GameEntry{
		"00001051": {
			GameID: "00001051",
			Carts: []storage.GameCart{
				{File: "/elsewhere/Game (World) (Rev A).md", ID: "00001051", CRC32: "00000002"},
				{File: "/elsewhere/Game (World).md", ID: "00001051", CRC32: "00000001"},
			},
			SelectedCart: 1,
		},
	}
	s := NewScanner(nil, nil, existing, []string{".md"}, false, nil, testCartridgeIdentifier{}, Sources{})
	s.SetGrouping(storage.Grouping{CartOrders: map[string]storage.CartOrder{
		"00000001": {Regions: []string{"world"}, Position: 0},
		"00000002": {Regions: []string{"world"}, Position: 1},
		betaCRC:    {Type: "Beta", Regions: []string{"world"}, Position: 2},
	}})
	scanFile(s, paths[0])
	s.sortEntries()
	g := s.Games()["00001051"]
	want := []string{"/elsewhere/Game (World).md", "/elsewhere/Game (World) (Rev A).md", paths[0]}
	if !slices.Equal(cartFiles(g.Carts), want) {
		t.Errorf("carts = %v, want %v", cartFiles(g.Carts), want)
	}
	if g.Carts[g.SelectedCart].File != want[0] {
		t.Errorf("selected %q, want %q", g.Carts[g.SelectedCart].File, want[0])
	}
}

// testMultiDiscIdentifier reads a product number from the start of a
// disc's first sector and the disc number from the digit after it
type testMultiDiscIdentifier struct{}

func (testMultiDiscIdentifier) DiscInfo(disc coreif.DiscReader) (coreif.DiscInfo, bool) {
	sector, err := disc.ReadSector(0)
	if err != nil {
		return coreif.DiscInfo{}, false
	}
	return coreif.DiscInfo{ProductNumber: string(sector[:8]), DiscNumber: int(sector[8] - '0'), DiscTotal: 2}, true
}

// writeDisc writes a cue sheet and its bin named name into dir, holding
// the product number and disc number the test identifier reads, and
// returns the cue sheet's path
func writeDisc(t *testing.T, dir, name, product string, number int) string {
	t.Helper()
	const sectorSize = 2352
	bin := make([]byte, 4*sectorSize)
	copy(bin, fmt.Sprintf("%s%d", product, number))
	cue := fmt.Sprintf("FILE \"%s.bin\" BINARY\nTRACK 01 MODE1/2352\nINDEX 01 00:00:00\n", name)
	if err := os.WriteFile(filepath.Join(dir, name+".bin"), bin, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	path := filepath.Join(dir, name+".cue")
	if err := os.WriteFile(path, []byte(cue), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

func TestScanDiscSelection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	d2 := writeDisc(t, dir, "Game (USA) (Disc 2)", "T-12345G", 2)
	d1 := writeDisc(t, dir, "Game (USA) (Disc 1)", "T-12345G", 1)
	tr := writeDisc(t, dir, "Game (USA) (Disc 1) (En. Trans)", "T-12345G", 1)

	t.Run("new game launches disc 1", func(t *testing.T) {
		s := NewScanner(nil, nil, nil, nil, true, testMultiDiscIdentifier{}, nil, Sources{})
		scanFile(s, d2)
		scanFile(s, d1)
		g := s.Games()["T-12345G"]
		if g == nil || len(g.Discs) != 2 || g.Discs[g.SelectedDisc].File != d1 {
			t.Fatalf("entry = %+v, want disc 1 selected", g)
		}
	})

	t.Run("rescan keeps the selected disc", func(t *testing.T) {
		existing := map[string]*storage.GameEntry{
			"T-12345G": {
				GameID:       "T-12345G",
				Discs:        []storage.GameDisc{{Index: 0, File: d1, Name: "(USA) (Disc 1)"}, {Index: 1, File: d2, Name: "(USA) (Disc 2)"}},
				SelectedDisc: 1,
			},
		}
		s := NewScanner(nil, nil, existing, nil, true, testMultiDiscIdentifier{}, nil, Sources{})
		scanFile(s, tr)
		g := s.Games()["T-12345G"]
		if g == nil || len(g.Discs) != 3 || g.Discs[1].File != tr || g.Discs[g.SelectedDisc].File != d2 {
			t.Fatalf("entry = %+v, want the translation added and disc 2 still selected", g)
		}
	})
}

// TestScanDiscGrouped tests that a demo disc whose product number is
// grouped goes into the game's entry after the game's discs, keeping its
// own ID
func TestScanDiscGrouped(t *testing.T) {
	dir := t.TempDir()
	demo := writeDisc(t, dir, "Game Taikenban (Japan)", "DEMO-01G", 1)
	d1 := writeDisc(t, dir, "Game (Japan) (Disc 1)", "T-12345G", 1)
	s := NewScanner(nil, nil, nil, nil, true, testMultiDiscIdentifier{}, nil, Sources{})
	s.SetGrouping(storage.Grouping{
		Targets: map[string]string{"DEMO-01G": "T-12345G"},
		Types:   map[string]string{"DEMO-01G": "Demo"},
	})
	scanFile(s, demo)
	scanFile(s, d1)
	g := s.Games()["T-12345G"]
	if g == nil || len(s.Games()) != 1 || len(g.Discs) != 2 {
		t.Fatalf("games = %v, want one entry with both discs", s.Games())
	}
	if g.Discs[0].File != d1 || g.Discs[1].File != demo || g.Discs[1].ID != "DEMO-01G" || g.Discs[0].ID != "T-12345G" {
		t.Errorf("discs = %+v, want the game's disc, then the demo with its own ID", g.Discs)
	}
}
