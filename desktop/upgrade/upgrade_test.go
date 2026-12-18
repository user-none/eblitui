// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package upgrade

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/scanner"
	"github.com/user-none/eblitui/desktop/storage"
)

// useTempDataDir points the data folder at a new temporary directory and
// returns it
func useTempDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", dir)
	base, err := storage.GetBaseDir()
	if err != nil {
		t.Fatal(err)
	}
	return base
}

// writeFile writes data to the path under base made of parts, creating
// its folders
func writeFile(t *testing.T, base string, data string, parts ...string) string {
	t.Helper()
	p := filepath.Join(append([]string{base}, parts...)...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// readFile returns the content of the file under base, or "" with ok
// false when it does not exist
func readFile(t *testing.T, base string, parts ...string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{base}, parts...)...))
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

// tree returns every file under base with its content, as "path=content"
// lines, for comparing two data folders
func tree(t *testing.T, base string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		if rel == "library.json" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, rel+"="+string(b))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// discIdentifier reads a product number from the first 8 bytes of a
// disc's first sector and the disc number from the digit after it
type discIdentifier struct{}

func (discIdentifier) DiscInfo(disc coreif.DiscReader) (coreif.DiscInfo, bool) {
	sector, err := disc.ReadSector(0)
	if err != nil {
		return coreif.DiscInfo{}, false
	}
	return coreif.DiscInfo{ProductNumber: string(sector[:8]), DiscNumber: int(sector[8] - '0'), DiscTotal: 2}, true
}

// cartIdentifier reads a product number from the first 8 bytes of a ROM
type cartIdentifier struct{}

func (cartIdentifier) CartridgeInfo(rom []byte) (coreif.CartridgeInfo, bool) {
	if len(rom) < 8 {
		return coreif.CartridgeInfo{}, false
	}
	return coreif.CartridgeInfo{ProductNumber: string(rom[:8])}, true
}

// writeDisc writes a cue sheet and its bin named name into dir holding the
// product and disc number discIdentifier reads, and returns the cue path
func writeDisc(t *testing.T, dir, name, product string, number int) string {
	t.Helper()
	const sectorSize = 2352
	bin := make([]byte, 4*sectorSize)
	copy(bin, fmt.Sprintf("%s%d", product, number))
	cue := fmt.Sprintf("FILE \"%s.bin\" BINARY\nTRACK 01 MODE1/2352\nINDEX 01 00:00:00\n", name)
	writeFile(t, dir, string(bin), name+".bin")
	return writeFile(t, dir, cue, name+".cue")
}

// writeLibrary writes a version 3 library.json scanning romDir with games,
// a JSON object of entries
func writeLibrary(t *testing.T, base, romDir, games string) {
	t.Helper()
	lib := fmt.Sprintf(`{"version": 3, "scanDirectories": [{"path": %q, "recursive": true}], "excludedPaths": [], "games": %s}`, romDir, games)
	writeFile(t, base, lib, "library.json")
}

// imageIndex is a signed artwork index server
type imageIndex struct {
	url string
	pub string
}

// artworkServer serves a version 2 index listing images for game keys,
// each "key/localname" -> content, signed with a new key
func artworkServer(t *testing.T, images map[string]string) imageIndex {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	games := map[string][]string{}
	names := make([]string, 0, len(images))
	for n := range images {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		key, local, _ := strings.Cut(n, "/")
		stem := strings.TrimSuffix(local, ".webp")
		typ, region, _ := strings.Cut(stem, "_")
		data := images[n]
		sum := sha256.Sum256([]byte(data))
		ent := fmt.Sprintf(`{"type":%q,"region":%q,"path":"%s/%s","size":%d,"crc32":"%08x","sha256":"%x"}`,
			typ, region, key, local, len(data), crc32.ChecksumIEEE([]byte(data)), sum)
		games[key] = append(games[key], ent)
	}
	var parts []string
	for key, ents := range games {
		parts = append(parts, fmt.Sprintf("%q:[%s]", key, strings.Join(ents, ",")))
	}
	sort.Strings(parts)
	index := []byte(`{"version":2,"games":{` + strings.Join(parts, ",") + `}}`)
	sig := "ed25519 " + base64.StdEncoding.EncodeToString(ed25519.Sign(priv, index)) + "\n"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index-v2.sig":
			w.Write([]byte(sig))
		case "/index-v2.json":
			w.Write(index)
		default:
			http.NotFound(w, r)
		}
	}))
	orig := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	t.Cleanup(func() {
		http.DefaultTransport = orig
		srv.Close()
	})
	return imageIndex{url: srv.URL + "/", pub: "ed25519:" + base64.StdEncoding.EncodeToString(pub)}
}

// runUpgrade runs an upgrade with cfg to the end, answering each question
// with the next of answers, and returns its result and the questions asked
func runUpgrade(t *testing.T, cfg Config, answers ...int) (error, []string) {
	t.Helper()
	u := New(cfg)
	u.Start()
	var asked []string
	timeout := time.After(30 * time.Second)
	for {
		select {
		case <-u.Progress():
		case q := <-u.Questions():
			asked = append(asked, q.Text)
			if len(answers) == 0 {
				t.Fatalf("unexpected question %q", q.Text)
			}
			u.Answer(answers[0])
			answers = answers[1:]
		case err := <-u.Done():
			return err, asked
		case <-timeout:
			u.Cancel()
			t.Fatal("upgrade did not finish")
		}
	}
}

// loadLibrary loads the upgraded library and returns its games
func loadLibrary(t *testing.T) *storage.Library {
	t.Helper()
	lib, err := storage.LoadLibrary()
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	if errs := lib.Validate(); len(errs) > 0 {
		t.Fatalf("Validate: %v", errs)
	}
	return lib
}

// discGrouping groups the products T-10000G and T-20000G into "game", the
// first released first
var discGrouping = storage.Grouping{
	Targets:   map[string]string{"T-10000G": "game", "T-20000G": "game"},
	Revisions: map[string]int{"T-10000G": 1, "T-20000G": 2},
}

// discSetup writes a disc data folder: T-10000G (two discs) and T-20000G
// (one disc) grouped into "game", the version 3 games with their files,
// and a missing game T-99999G. It returns the data folder and the config.
func discSetup(t *testing.T, art imageIndex) (string, Config) {
	t.Helper()
	base := useTempDataDir(t)
	roms := t.TempDir()
	writeDisc(t, roms, "Game (Disc 1)", "T-10000G", 1)
	writeDisc(t, roms, "Game (Disc 2)", "T-10000G", 2)
	writeDisc(t, roms, "Game B", "T-20000G", 1)
	writeLibrary(t, base, roms, `{
		"T-10000G": {"gameId": "T-10000G", "favorite": true, "playTimeSeconds": 100, "lastPlayed": 80, "added": 10,
			"discs": [{"index": 0, "file": "x"}, {"index": 1, "file": "y"}], "selectedDisc": 1},
		"T-20000G": {"gameId": "T-20000G", "playTimeSeconds": 20, "lastPlayed": 50, "added": 5,
			"discs": [{"index": 0, "file": "z"}]},
		"T-99999G": {"gameId": "T-99999G", "playTimeSeconds": 7, "discs": [{"index": 0, "file": "gone"}]},
		"../x": {"gameId": "../x", "playTimeSeconds": 1}}`)
	writeFile(t, base, `{"version": 1, "games": {"T-88888G": {"gameId": "T-88888G", "playTimeSeconds": 3}}}`, "removed.json")

	writeFile(t, base, "save A", "saves", "T-10000G", "cart.srm")
	writeFile(t, base, "state A1", "saves", "T-10000G", "state-1.state")
	writeFile(t, base, "resume A", "saves", "T-10000G", "resume.state")
	writeFile(t, base, "notes", "saves", "T-10000G", "notes.txt")
	writeFile(t, base, "save B", "saves", "T-20000G", "cart.srm")
	writeFile(t, base, "state B2", "saves", "T-20000G", "state-2.state")
	writeFile(t, base, "save gone", "saves", "T-99999G", "cart.srm")

	writeFile(t, base, `{"saveStates":{"slot":3}}`, "gamesettings", "T-10000G.json")
	writeFile(t, base, `{"saveStates":{"slot":4}}`, "gamesettings", "T-20000G.json")
	writeFile(t, base, `{}`, "gamesettings", "T-99999G.json")

	writeFile(t, base, "shot A", "screenshots", "T-10000G", "1000.png")
	writeFile(t, base, "shot B", "screenshots", "T-20000G", "1000.png")
	writeFile(t, base, "notes", "screenshots", "T-20000G", "notes.txt")

	writeFile(t, base, "front us", "artwork", "T-10000G", "boxart.webp")
	writeFile(t, base, "unmatched", "artwork", "T-10000G", "disc_2_eu.webp")
	writeFile(t, base, "legacy", "artwork", "T-20000G", "boxart.png")

	cfg := Config{
		Extensions:  []string{".cue"},
		Disc:        true,
		DiscID:      discIdentifier{},
		Grouping:    discGrouping,
		ArtworkURL:  art.url,
		ArtworkKeys: []string{art.pub},
	}
	return base, cfg
}

func TestUpgradeDiscs(t *testing.T) {
	art := artworkServer(t, map[string]string{"game/boxart_us.webp": "front us"})
	base, cfg := discSetup(t, art)

	if err, asked := runUpgrade(t, cfg); err != nil || len(asked) != 0 {
		t.Fatalf("upgrade: %v, asked %v", err, asked)
	}

	lib := loadLibrary(t)
	if lib.GameCount() != 1 {
		t.Fatalf("games = %v, want only game", lib.Games())
	}
	g, ok := lib.Game("game")
	if !ok {
		t.Fatal("no game entry")
	}
	if !g.Favorite || g.PlayTimeSeconds != 120 || g.LastPlayed != 80 || g.Added != 5 {
		t.Errorf("user data = %+v, want favorite, 120, 80, 5", g)
	}
	if len(g.Discs) != 3 || g.Discs[0].ID != "T-10000G" || g.Discs[1].ID != "T-10000G" || g.Discs[2].ID != "T-20000G" {
		t.Fatalf("discs = %+v", g.Discs)
	}
	for _, d := range g.Discs {
		if len(d.CRC32) != 8 {
			t.Errorf("disc %s has no CRC-32", d.File)
		}
	}
	// The most recently played game's selected disc number (disc 2)
	if g.SelectedDisc != 1 {
		t.Errorf("selected disc = %d, want 1 (T-10000G disc 2)", g.SelectedDisc)
	}
	dirs := lib.ScanDirectories()
	if len(dirs) != 1 || !dirs[0].Recursive {
		t.Errorf("scan directories = %v", dirs)
	}

	crcA, crcB := g.Discs[0].CRC32, g.Discs[2].CRC32
	want := map[string]string{
		"saves/game/system.srm":                      "save A",
		"saves/game/system-v3-retained-T-20000G.srm": "save B",
		"saves/game/" + crcA + "/state-1.state":      "state A1",
		"saves/game/" + crcA + "/resume.state":       "resume A",
		"saves/game/" + crcB + "/state-2.state":      "state B2",
		"gamesettings/game.json":                     `{"saveStates":{"slot":3}}`,
		"artwork/game/boxart_us.webp":                "front us",
		"screenshots/game/1000.png":                  "",
		"screenshots/game/1000-1.png":                "",
		"removed.json (absent)":                      "",
		"saves/T-10000G (absent)":                    "",
		"saves/T-99999G (absent)":                    "",
		"gamesettings/T-20000G.json (absent)":        "",
		"gamesettings/T-99999G.json (absent)":        "",
		"screenshots/T-20000G (absent)":              "",
		"artwork/T-10000G (absent)":                  "",
		"artwork/T-20000G (absent)":                  "",
	}
	for rel, content := range want {
		if p, ok := strings.CutSuffix(rel, " (absent)"); ok {
			if _, err := os.Lstat(filepath.Join(base, p)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s left behind", p)
			}
			continue
		}
		got, ok := readFile(t, base, strings.Split(rel, "/")...)
		if !ok {
			t.Errorf("%s missing", rel)
		} else if content != "" && got != content {
			t.Errorf("%s = %q, want %q", rel, got, content)
		}
	}
	a, _ := readFile(t, base, "screenshots", "game", "1000.png")
	b, _ := readFile(t, base, "screenshots", "game", "1000-1.png")
	if got := []string{a, b}; !slices.Contains(got, "shot A") || !slices.Contains(got, "shot B") {
		t.Errorf("screenshots = %v, want both", got)
	}
	if got := tree(t, base); len(got) != 9 {
		t.Errorf("data folder holds %d files, want 9:\n%s", len(got), strings.Join(got, "\n"))
	}
}

func TestUpgradeEqualsFreshScan(t *testing.T) {
	art := artworkServer(t, nil)
	base, cfg := discSetup(t, art)
	if err, _ := runUpgrade(t, cfg); err != nil {
		t.Fatal(err)
	}
	upgraded := loadLibrary(t).Games()

	var lib struct {
		ScanDirectories []storage.ScanDirectory `json:"scanDirectories"`
	}
	if err := storage.ReadJSON(filepath.Join(base, "library.json"), &lib); err != nil {
		t.Fatal(err)
	}
	s := scanner.NewScanner(lib.ScanDirectories, nil, nil, cfg.Extensions, cfg.Disc, cfg.DiscID, nil, scanner.Sources{})
	s.SetGrouping(cfg.Grouping)
	go s.Run()
	for range s.Progress() {
	}
	<-s.Done()
	fresh := s.Games()

	if len(fresh) != len(upgraded) {
		t.Fatalf("upgraded %d games, fresh scan %d", len(upgraded), len(fresh))
	}
	for key, f := range fresh {
		u, ok := upgraded[key]
		if !ok || !slices.Equal(u.Discs, f.Discs) || !slices.Equal(u.Carts, f.Carts) {
			t.Errorf("%s: upgraded %+v, fresh %+v", key, u, f)
		}
	}
}

// cartSetup writes a cartridge data folder: two carts whose ROMs carry the
// product numbers MK-11110 and MK-22220, keyed by CRC-32 in version 3. The
// second is a removed game. It returns the data folder, the config and
// the CRC-32 of each ROM.
func cartSetup(t *testing.T) (string, Config, string, string) {
	t.Helper()
	base := useTempDataDir(t)
	roms := t.TempDir()
	romA, romB := "MK-11110 game a", "MK-22220 game b"
	writeFile(t, roms, romA, "A (USA).md")
	writeFile(t, roms, romB, "B (USA).md")
	crcA := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(romA)))
	crcB := fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(romB)))
	writeLibrary(t, base, roms, fmt.Sprintf(`{%q: {"gameId": %[1]q, "file": "a", "playTimeSeconds": 30, "lastPlayed": 9, "added": 4}}`, crcA))
	writeFile(t, base, fmt.Sprintf(`{"version": 1, "games": {%q: {"gameId": %[1]q, "favorite": true, "playTimeSeconds": 6}}}`, crcB), "removed.json")
	writeFile(t, base, "save A", "saves", crcA, "cart.srm")
	writeFile(t, base, "state A", "saves", crcA, "state-0.state")
	writeFile(t, base, "save B", "saves", crcB, "cart.srm")
	writeFile(t, base, `{"saveStates":{"slot":1}}`, "gamesettings", crcA+".json")
	cfg := Config{Extensions: []string{".md"}, CartID: cartIdentifier{}}
	return base, cfg, crcA, crcB
}

func TestUpgradeCartridges(t *testing.T) {
	base, cfg, crcA, crcB := cartSetup(t)
	if err, _ := runUpgrade(t, cfg); err != nil {
		t.Fatal(err)
	}
	lib := loadLibrary(t)
	a, ok := lib.Game("MK-11110")
	if !ok || a.PlayTimeSeconds != 30 || a.LastPlayed != 9 || a.Added != 4 || len(a.Carts) != 1 || a.Carts[0].CRC32 != crcA {
		t.Errorf("MK-11110 = %+v", a)
	}
	b, ok := lib.Game("MK-22220")
	if !ok || !b.Favorite || b.PlayTimeSeconds != 6 {
		t.Errorf("restored removed game MK-22220 = %+v", b)
	}
	for rel, content := range map[string]string{
		"saves/MK-11110/" + crcA + "/cart.srm":      "save A",
		"saves/MK-11110/" + crcA + "/state-0.state": "state A",
		"saves/MK-22220/" + crcB + "/cart.srm":      "save B",
		"gamesettings/MK-11110.json":                `{"saveStates":{"slot":1}}`,
	} {
		if got, ok := readFile(t, base, strings.Split(rel, "/")...); !ok || got != content {
			t.Errorf("%s = %q, %v, want %q", rel, got, ok, content)
		}
	}
	if got := tree(t, base); len(got) != 4 {
		t.Errorf("data folder holds %d files, want 4:\n%s", len(got), strings.Join(got, "\n"))
	}
}

func TestUpgradeCartridgeKeyUnchanged(t *testing.T) {
	// Without a cartridge identifier the version 4 key is the CRC-32 too
	base, cfg, crcA, _ := cartSetup(t)
	cfg.CartID = nil
	if err, _ := runUpgrade(t, cfg); err != nil {
		t.Fatal(err)
	}
	if g, ok := loadLibrary(t).Game(crcA); !ok || g.PlayTimeSeconds != 30 {
		t.Errorf("%s = %+v", crcA, g)
	}
	if got, ok := readFile(t, base, "saves", crcA, crcA, "cart.srm"); !ok || got != "save A" {
		t.Errorf("cart.srm = %q, %v", got, ok)
	}
	if _, ok := readFile(t, base, "saves", crcA, "cart.srm"); ok {
		t.Error("version 3 cart.srm left in place")
	}
	if got, ok := readFile(t, base, "gamesettings", crcA+".json"); !ok || got != `{"saveStates":{"slot":1}}` {
		t.Errorf("settings = %q, %v", got, ok)
	}
}

func TestUpgradeIndexQuestion(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	orig := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	t.Cleanup(func() {
		http.DefaultTransport = orig
		srv.Close()
	})
	art := imageIndex{url: srv.URL + "/", pub: artworkServerKey(t)}

	// Retry, then continue without artwork: all artwork is deleted
	base, cfg := discSetup(t, art)
	err, asked := runUpgrade(t, cfg, IndexRetry, IndexContinue)
	if err != nil || len(asked) != 2 || asked[0] != "Artwork information could not be downloaded." {
		t.Fatalf("upgrade: %v, asked %v", err, asked)
	}
	if _, err := os.Stat(filepath.Join(base, "artwork", "game")); !errors.Is(err, os.ErrNotExist) {
		t.Error("artwork kept without an index")
	}

	// Quit: nothing changes and the library is still version 3
	base, cfg = discSetup(t, art)
	before := tree(t, base)
	if err, _ := runUpgrade(t, cfg, IndexQuit); !errors.Is(err, ErrQuit) {
		t.Fatalf("upgrade: %v, want ErrQuit", err)
	}
	if _, err := storage.LoadLibrary(); !errors.Is(err, storage.ErrNeedsUpgrade) {
		t.Errorf("LoadLibrary after quit: %v, want ErrNeedsUpgrade", err)
	}
	if after := tree(t, base); !slices.Equal(before, after) {
		t.Errorf("quit changed the data folder:\n%s", strings.Join(after, "\n"))
	}
}

// artworkServerKey returns a public key in the algorithm:base64 form
func artworkServerKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return "ed25519:" + base64.StdEncoding.EncodeToString(pub)
}

func TestUpgradeIndexNotVerified(t *testing.T) {
	// An index signed by an untrusted key: no question, no artwork kept
	art := artworkServer(t, map[string]string{"game/boxart_us.webp": "front us"})
	art.pub = artworkServerKey(t)
	base, cfg := discSetup(t, art)
	if err, asked := runUpgrade(t, cfg); err != nil || len(asked) != 0 {
		t.Fatalf("upgrade: %v, asked %v", err, asked)
	}
	if _, err := os.Stat(filepath.Join(base, "artwork", "game")); !errors.Is(err, os.ErrNotExist) {
		t.Error("artwork kept with an index that does not verify")
	}
}

func TestUpgradeCancel(t *testing.T) {
	art := artworkServer(t, nil)
	base, cfg := discSetup(t, art)
	before := tree(t, base)
	u := New(cfg)
	u.Cancel()
	u.Start()
	if err := <-u.Done(); !errors.Is(err, ErrCancelled) {
		t.Fatalf("cancelled upgrade: %v", err)
	}
	if _, err := storage.LoadLibrary(); !errors.Is(err, storage.ErrNeedsUpgrade) {
		t.Errorf("LoadLibrary after cancel: %v, want ErrNeedsUpgrade", err)
	}
	if after := tree(t, base); !slices.Equal(before, after) {
		t.Errorf("cancel before any step changed the data folder")
	}
}

func TestUpgradeRunsAgainAfterAStop(t *testing.T) {
	// A stop after moving the files, and after the clean up, followed by a
	// new run gives the same data folder as an uninterrupted upgrade
	art := artworkServer(t, map[string]string{"game/boxart_us.webp": "front us"})
	base, cfg := discSetup(t, art)
	if err, _ := runUpgrade(t, cfg); err != nil {
		t.Fatal(err)
	}
	want := tree(t, base)

	for _, stopAfter := range []string{"move", "clean"} {
		t.Run(stopAfter, func(t *testing.T) {
			base, cfg := discSetup(t, art)
			u := New(cfg)
			go func() {
				for range u.Progress() {
				}
			}()
			old, err := readLibrary()
			if err != nil {
				t.Fatal(err)
			}
			ix, err := u.fetchIndex()
			if err != nil {
				t.Fatal(err)
			}
			games, err := u.scanGames(old.ScanDirectories, old.ExcludedPaths)
			if err != nil {
				t.Fatal(err)
			}
			carryUserData(games, old.Games, readRemoved())
			if err := u.moveFiles(games, ix); err != nil {
				t.Fatal(err)
			}
			if stopAfter == "clean" {
				if err := u.cleanUp(games, ix); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := storage.LoadLibrary(); !errors.Is(err, storage.ErrNeedsUpgrade) {
				t.Fatalf("library after a stop: %v, want still version 3", err)
			}

			if err, _ := runUpgrade(t, cfg); err != nil {
				t.Fatal(err)
			}
			if got := tree(t, base); !slices.Equal(got, want) {
				t.Errorf("after a stop:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func TestUpgradeUnreadableRemoved(t *testing.T) {
	base, cfg, _, _ := cartSetup(t)
	writeFile(t, base, "not json", "removed.json")
	if err, _ := runUpgrade(t, cfg); err != nil {
		t.Fatal(err)
	}
	lib := loadLibrary(t)
	if b, ok := lib.Game("MK-22220"); !ok || b.PlayTimeSeconds != 0 {
		t.Errorf("MK-22220 = %+v, want found with no user data", b)
	}
	if _, err := os.Stat(filepath.Join(base, "removed.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("removed.json kept")
	}
}

func TestUpgradeDoesNotFollowLinks(t *testing.T) {
	base, cfg, crcA, _ := cartSetup(t)
	outside := t.TempDir()
	target := writeFile(t, outside, "keep me", "cart.srm")
	if err := os.Symlink(outside, filepath.Join(base, "saves", "MK-11110")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if err := os.Symlink(target, filepath.Join(base, "saves", crcA, "resume.state")); err != nil {
		t.Fatal(err)
	}
	if err, _ := runUpgrade(t, cfg); err != nil {
		t.Fatal(err)
	}
	if got, ok := readFile(t, outside, "cart.srm"); !ok || got != "keep me" {
		t.Errorf("file outside the data folder = %q, %v", got, ok)
	}
	if fi, err := os.Lstat(filepath.Join(base, "saves", "MK-11110")); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		t.Error("link left in saves/")
	}
}

func TestUpgradeMissingScanFolder(t *testing.T) {
	// Games in a scan folder that cannot be read are ignored with their files
	base, cfg, crcA, _ := cartSetup(t)
	var lib v3Library
	if err := storage.ReadJSON(filepath.Join(base, "library.json"), &lib); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(lib.ScanDirectories[0].Path); err != nil {
		t.Fatal(err)
	}
	if err, _ := runUpgrade(t, cfg); err != nil {
		t.Fatal(err)
	}
	if n := loadLibrary(t).GameCount(); n != 0 {
		t.Errorf("games = %d, want 0", n)
	}
	if _, ok := readFile(t, base, "saves", crcA, "cart.srm"); ok {
		t.Error("files of a game not found kept")
	}
}

func TestMoveSettingsOverAnotherNamesFile(t *testing.T) {
	// The entry key K is also a version 3 name; B and C sort before K.
	// B's file is moved over K.json. A stop after the move and a new run
	// must keep B's settings, not move C's over them.
	base := useTempDataDir(t)
	writeFile(t, base, "K", "gamesettings", "K.json")
	writeFile(t, base, "B", "gamesettings", "B.json")
	writeFile(t, base, "C", "gamesettings", "C.json")
	games := map[string]*storage.GameEntry{"K": {GameID: "K", Discs: []storage.GameDisc{
		{Index: 0, File: "b", ID: "B"}, {Index: 0, File: "c", ID: "C"}, {Index: 0, File: "k", ID: "K"}}}}
	u := New(Config{})
	for run := 0; run < 2; run++ {
		if err := u.moveSettings(games, places(games)); err != nil {
			t.Fatal(err)
		}
		if got, _ := readFile(t, base, "gamesettings", "K.json"); got != "B" {
			t.Fatalf("run %d: K.json = %q, want B's settings", run+1, got)
		}
	}
}
