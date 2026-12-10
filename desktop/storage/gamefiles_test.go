package storage

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// touch creates an empty file in dir and returns its path
func touch(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

func TestCheckFilesCartridge(t *testing.T) {
	dir := t.TempDir()
	present := touch(t, dir, "a.sms")

	tests := []struct {
		name string
		file string
		want bool
	}{
		{"present", present, false},
		{"missing", filepath.Join(dir, "gone.sms"), true},
		{"empty path", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status := (&GameEntry{Carts: []GameCart{{File: tt.file}}}).CheckFiles()
			if status.Missing != tt.want {
				t.Errorf("Missing = %v, want %v", status.Missing, tt.want)
			}
			if !slices.Equal(status.CartMissing, []bool{tt.want}) {
				t.Errorf("CartMissing = %v, want [%v]", status.CartMissing, tt.want)
			}
			if status.DiscMissing != nil {
				t.Errorf("DiscMissing = %v, want nil", status.DiscMissing)
			}
		})
	}
}

func TestCheckFilesCarts(t *testing.T) {
	dir := t.TempDir()
	present := touch(t, dir, "a.md")
	gone := filepath.Join(dir, "b.md")

	g := &GameEntry{Carts: []GameCart{{File: gone}, {File: present}}}
	status := g.CheckFiles()
	if status.Missing {
		t.Error("Missing = true, want false")
	}
	if !slices.Equal(status.CartMissing, []bool{true, false}) {
		t.Errorf("CartMissing = %v, want [true false]", status.CartMissing)
	}
	if !status.HasMissing() {
		t.Error("HasMissing = false, want true")
	}
}

func TestCheckFilesNoRows(t *testing.T) {
	status := (&GameEntry{}).CheckFiles()
	if !status.Missing || status.CartMissing != nil || status.DiscMissing != nil {
		t.Errorf("status = %+v, want Missing with no rows", status)
	}
}

func TestCheckFilesBothSections(t *testing.T) {
	dir := t.TempDir()
	present := touch(t, dir, "d1.chd")
	gone := filepath.Join(dir, "a.md")

	g := &GameEntry{Carts: []GameCart{{File: gone}}, Discs: []GameDisc{{File: present}}}
	status := g.CheckFiles()
	if status.Missing {
		t.Error("Missing = true, want false with a disc present")
	}
	if !slices.Equal(status.CartMissing, []bool{true}) || !slices.Equal(status.DiscMissing, []bool{false}) {
		t.Errorf("status = %+v, want cart missing and disc present", status)
	}

	g.Discs[0].File = filepath.Join(dir, "d2.chd")
	if status := g.CheckFiles(); !status.Missing {
		t.Error("Missing = false, want true with every file gone")
	}
}

func TestCheckFilesDiscs(t *testing.T) {
	dir := t.TempDir()
	present := touch(t, dir, "d1.chd")
	gone := filepath.Join(dir, "d2.chd")

	t.Run("some missing", func(t *testing.T) {
		g := &GameEntry{Discs: []GameDisc{{File: present}, {File: gone}}}
		status := g.CheckFiles()
		if status.Missing {
			t.Error("Missing = true, want false")
		}
		if !slices.Equal(status.DiscMissing, []bool{false, true}) {
			t.Errorf("DiscMissing = %v, want [false true]", status.DiscMissing)
		}
	})

	t.Run("all missing", func(t *testing.T) {
		g := &GameEntry{Discs: []GameDisc{{File: gone}, {File: ""}}}
		status := g.CheckFiles()
		if !status.Missing {
			t.Error("Missing = false, want true")
		}
		if !slices.Equal(status.DiscMissing, []bool{true, true}) {
			t.Errorf("DiscMissing = %v, want [true true]", status.DiscMissing)
		}
	})
}

func TestFileStatusMissingAt(t *testing.T) {
	discs := FileStatus{DiscMissing: []bool{false, true}}
	if discs.DiscMissingAt(0) {
		t.Error("DiscMissingAt(0) = true, want false")
	}
	if !discs.DiscMissingAt(1) {
		t.Error("DiscMissingAt(1) = false, want true")
	}

	carts := FileStatus{CartMissing: []bool{true, false}}
	if !carts.CartMissingAt(0) {
		t.Error("CartMissingAt(0) = false, want true")
	}
	if carts.CartMissingAt(1) {
		t.Error("CartMissingAt(1) = true, want false")
	}

	gone := FileStatus{Missing: true}
	if !gone.CartMissingAt(0) || !gone.DiscMissingAt(0) {
		t.Error("index out of range does not report the game missing")
	}
}

func TestSelectedFileAndMissing(t *testing.T) {
	tests := []struct {
		name        string
		game        GameEntry
		status      FileStatus
		wantFile    string
		wantMissing bool
	}{
		{"none", GameEntry{}, FileStatus{Missing: true}, "", true},
		{"cart", GameEntry{Carts: []GameCart{{File: "a.md"}, {File: "b.md"}}, SelectedCart: 1},
			FileStatus{CartMissing: []bool{false, true}}, "b.md", true},
		{"cart out of range", GameEntry{Carts: []GameCart{{File: "a.md"}}, SelectedCart: 4},
			FileStatus{CartMissing: []bool{false}}, "a.md", false},
		{"disc", GameEntry{Discs: []GameDisc{{File: "d1.chd"}, {File: "d2.chd"}}, SelectedDisc: 1},
			FileStatus{DiscMissing: []bool{true, false}}, "d2.chd", false},
		{"both uses discs", GameEntry{Carts: []GameCart{{File: "a.md"}}, Discs: []GameDisc{{File: "d1.chd"}}},
			FileStatus{CartMissing: []bool{true}, DiscMissing: []bool{false}}, "d1.chd", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.game.SelectedFile(); got != tt.wantFile {
				t.Errorf("SelectedFile = %q, want %q", got, tt.wantFile)
			}
			if got := tt.status.SelectedMissing(&tt.game); got != tt.wantMissing {
				t.Errorf("SelectedMissing = %v, want %v", got, tt.wantMissing)
			}
		})
	}
}

func TestSelectedDiscIndex(t *testing.T) {
	tests := []struct {
		name     string
		discs    int
		selected int
		want     int
	}{
		{"cartridge", 0, 0, 0},
		{"in range", 3, 2, 2},
		{"negative", 3, -1, 0},
		{"past end", 3, 3, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &GameEntry{Discs: make([]GameDisc, tt.discs), SelectedDisc: tt.selected}
			if got := g.SelectedDiscIndex(); got != tt.want {
				t.Errorf("SelectedDiscIndex() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRemoveDisc(t *testing.T) {
	discs := func() []GameDisc {
		return []GameDisc{{Index: 0, File: "a"}, {Index: 0, File: "a2"}, {Index: 1, File: "b"}}
	}
	tests := []struct {
		name      string
		selected  int
		remove    int
		wantFiles []string
		wantSel   int
	}{
		{"earlier row keeps selected disc", 2, 0, []string{"a2", "b"}, 1},
		{"later row keeps selection", 0, 2, []string{"a", "a2"}, 0},
		{"selected row moves to first", 1, 1, []string{"a", "b"}, 0},
		{"out of range ignored", 1, 3, []string{"a", "a2", "b"}, 1},
		{"negative ignored", 1, -1, []string{"a", "a2", "b"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &GameEntry{Discs: discs(), SelectedDisc: tt.selected}
			g.RemoveDisc(tt.remove)
			var files []string
			for _, d := range g.Discs {
				files = append(files, d.File)
			}
			if !slices.Equal(files, tt.wantFiles) {
				t.Errorf("files = %v, want %v", files, tt.wantFiles)
			}
			if g.SelectedDisc != tt.wantSel {
				t.Errorf("SelectedDisc = %d, want %d", g.SelectedDisc, tt.wantSel)
			}
		})
	}
}

// missingFiles checks every game in lib and returns the statuses of the
// games with a missing file
func missingFiles(lib *Library) map[string]FileStatus {
	files := make(map[string]FileStatus)
	for key, game := range lib.data.Games {
		if status := game.CheckFiles(); status.HasMissing() {
			files[key] = status
		}
	}
	return files
}

func TestFileStatusHasMissing(t *testing.T) {
	tests := []struct {
		name   string
		status FileStatus
		want   bool
	}{
		{"cartridge present", FileStatus{}, false},
		{"cartridge missing", FileStatus{Missing: true}, true},
		{"discs present", FileStatus{DiscMissing: []bool{false, false}}, false},
		{"one disc missing", FileStatus{DiscMissing: []bool{false, true}}, true},
		{"carts present", FileStatus{CartMissing: []bool{false, false}}, false},
		{"one cart missing", FileStatus{CartMissing: []bool{true, false}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.status.HasMissing(); got != tt.want {
				t.Errorf("HasMissing() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRemoveMissing(t *testing.T) {
	useTempDataDir(t)
	roms := t.TempDir()
	cart := touch(t, roms, "cart.sms")
	d1 := touch(t, roms, "d1.chd")
	gone := filepath.Join(roms, "gone")

	lib := loadPersistedLibrary(t)
	lib.AddGame(GameEntry{GameID: "cart", Carts: []GameCart{{File: cart}}})
	lib.AddGame(GameEntry{GameID: "lostcart", Carts: []GameCart{{File: gone}}, PlayTimeSeconds: 30})
	lib.AddGame(GameEntry{
		GameID:       "partial",
		Discs:        []GameDisc{{Index: 0, File: gone}, {Index: 1, File: d1}},
		SelectedDisc: 1,
	})
	lib.AddGame(GameEntry{GameID: "lostdisc", Discs: []GameDisc{{Index: 0, File: gone}}})

	n, err := lib.RemoveMissing(missingFiles(lib))
	if err != nil {
		t.Fatalf("RemoveMissing: %v", err)
	}
	if n != 3 {
		t.Errorf("RemoveMissing() = %d, want 3", n)
	}

	lib.Flush()
	saved := loadSavedLibrary(t)
	for _, l := range []*Library{lib, saved} {
		if len(l.data.Games) != 2 || l.data.Games["cart"] == nil || l.data.Games["partial"] == nil {
			t.Fatalf("games = %v, want cart and partial", l.data.Games)
		}
		p := l.data.Games["partial"]
		if len(p.Discs) != 1 || p.Discs[0].File != d1 || p.SelectedDisc != 0 {
			t.Errorf("partial = %+v, want only d1 selected", p)
		}
	}

	removed, err := LoadRemovedGames()
	if err != nil {
		t.Fatalf("LoadRemovedGames: %v", err)
	}
	if len(removed.Games) != 2 || removed.Games["lostdisc"] == nil {
		t.Errorf("removed = %v, want lostcart and lostdisc", removed.Games)
	}
	if g := removed.Games["lostcart"]; g == nil || g.PlayTimeSeconds != 30 {
		t.Errorf("removed lostcart = %+v, want play time kept", g)
	}
}

func TestRemoveMissingOnlyPrunedDiscs(t *testing.T) {
	useTempDataDir(t)
	roms := t.TempDir()
	d1 := touch(t, roms, "d1.chd")

	lib := loadPersistedLibrary(t)
	lib.AddGame(GameEntry{GameID: "partial", Discs: []GameDisc{{File: d1}, {File: filepath.Join(roms, "gone")}}})

	n, err := lib.RemoveMissing(missingFiles(lib))
	if err != nil {
		t.Fatalf("RemoveMissing: %v", err)
	}
	if n != 1 {
		t.Errorf("RemoveMissing() = %d, want 1", n)
	}
	lib.Flush()
	if saved := loadSavedLibrary(t); len(saved.data.Games["partial"].Discs) != 1 {
		t.Errorf("saved discs = %v, want 1", saved.data.Games["partial"].Discs)
	}
	path, _ := GetRemovedGamesPath()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("removed.json written when no game was removed")
	}
}

func TestRemoveMissingNothingMissing(t *testing.T) {
	useTempDataDir(t)
	lib := loadPersistedLibrary(t)
	lib.AddGame(GameEntry{GameID: "cart", Carts: []GameCart{{File: touch(t, t.TempDir(), "cart.sms")}}})
	lib.Flush()
	path, _ := GetLibraryPath()
	if err := os.Remove(path); err != nil {
		t.Fatalf("Remove library.json: %v", err)
	}

	n, err := lib.RemoveMissing(missingFiles(lib))
	if err != nil {
		t.Fatalf("RemoveMissing: %v", err)
	}
	if n != 0 {
		t.Errorf("RemoveMissing() = %d, want 0", n)
	}
	lib.Flush()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("library.json written when nothing changed")
	}
}

func TestRemoveMissingSkipsStaleStatus(t *testing.T) {
	useTempDataDir(t)
	lib := DefaultLibrary()
	lib.AddGame(GameEntry{GameID: "discs", Discs: []GameDisc{{File: "a"}, {File: "b"}, {File: "c"}}})
	lib.AddGame(GameEntry{GameID: "carts", Carts: []GameCart{{File: "a"}, {File: "b"}}})

	// The statuses no longer match the library: an unknown game, and a
	// disc count that changed since the check
	n, err := lib.RemoveMissing(map[string]FileStatus{
		"unknown": {Missing: true},
		"discs":   {DiscMissing: []bool{true, false}},
		"carts":   {CartMissing: []bool{true}},
	})
	if err != nil {
		t.Fatalf("RemoveMissing: %v", err)
	}
	if n != 0 {
		t.Errorf("RemoveMissing() = %d, want 0", n)
	}
	if got := len(lib.data.Games["discs"].Discs); got != 3 {
		t.Errorf("discs = %d, want 3 untouched", got)
	}
	if got := len(lib.data.Games["carts"].Carts); got != 2 {
		t.Errorf("carts = %d, want 2 untouched", got)
	}
}

func TestRemoveCart(t *testing.T) {
	carts := func() []GameCart {
		return []GameCart{{File: "a"}, {File: "b"}, {File: "c"}}
	}
	tests := []struct {
		name      string
		selected  int
		remove    int
		wantFiles []string
		wantSel   int
	}{
		{"earlier row keeps selected file", 2, 0, []string{"b", "c"}, 1},
		{"later row keeps selection", 0, 2, []string{"a", "b"}, 0},
		{"selected row moves to first", 1, 1, []string{"a", "c"}, 0},
		{"out of range ignored", 1, 3, []string{"a", "b", "c"}, 1},
		{"negative ignored", 1, -1, []string{"a", "b", "c"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &GameEntry{Carts: carts(), SelectedCart: tt.selected}
			g.RemoveCart(tt.remove)
			var files []string
			for _, c := range g.Carts {
				files = append(files, c.File)
			}
			if !slices.Equal(files, tt.wantFiles) {
				t.Errorf("files = %v, want %v", files, tt.wantFiles)
			}
			if g.SelectedCart != tt.wantSel {
				t.Errorf("SelectedCart = %d, want %d", g.SelectedCart, tt.wantSel)
			}
		})
	}
}

func TestRemoveMissingCarts(t *testing.T) {
	useTempDataDir(t)
	roms := t.TempDir()
	a := touch(t, roms, "a.md")
	c := touch(t, roms, "c.md")
	gone := filepath.Join(roms, "b.md")

	lib := loadPersistedLibrary(t)
	lib.AddGame(GameEntry{GameID: "partial", Carts: []GameCart{{File: a}, {File: gone}, {File: c}}, SelectedCart: 2})
	lib.AddGame(GameEntry{GameID: "lost", Carts: []GameCart{{File: gone}, {File: gone + "2"}}})

	n, err := lib.RemoveMissing(missingFiles(lib))
	if err != nil {
		t.Fatalf("RemoveMissing: %v", err)
	}
	if n != 2 {
		t.Errorf("RemoveMissing() = %d, want 2", n)
	}
	p, ok := lib.Game("partial")
	if !ok || len(p.Carts) != 2 || p.Carts[0].File != a || p.Carts[1].File != c || p.SelectedCart != 1 {
		t.Errorf("partial = %+v, want a and c with c still selected", p)
	}
	if lib.HasGame("lost") {
		t.Error("game with every cart missing still in the library")
	}
}

func TestSelectedCartIndex(t *testing.T) {
	tests := []struct {
		name     string
		carts    int
		selected int
		want     int
	}{
		{"no carts", 0, 0, 0},
		{"in range", 3, 2, 2},
		{"negative", 3, -1, 0},
		{"past end", 3, 3, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &GameEntry{Carts: make([]GameCart, tt.carts), SelectedCart: tt.selected}
			if got := g.SelectedCartIndex(); got != tt.want {
				t.Errorf("SelectedCartIndex() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLibrarySetSelectedCartAndRemoveCart(t *testing.T) {
	lib := DefaultLibrary()
	lib.AddGame(GameEntry{GameID: "g", Carts: []GameCart{{File: "a"}, {File: "b"}, {File: "c"}}})
	lib.SetSelectedCart("g", 2)
	lib.RemoveCart("g", 0)
	g, _ := lib.Game("g")
	if len(g.Carts) != 2 || g.Carts[g.SelectedCart].File != "c" {
		t.Errorf("game = %+v, want b and c with c selected", g)
	}
}

func TestGameCartName(t *testing.T) {
	tests := []struct {
		file string
		want string
	}{
		{"/roms/Sonic The Hedgehog 2 (World) (Beta) (1992-09-14).7z", "Sonic The Hedgehog 2 (World) (Beta) (1992-09-14)"},
		{"/roms/Vol. 1 (Japan).md", "Vol. 1 (Japan)"},
		{"/roms/Plain", "Plain"},
	}
	for _, tt := range tests {
		if got := (GameCart{File: tt.file}).Name(); got != tt.want {
			t.Errorf("Name(%q) = %q, want %q", tt.file, got, tt.want)
		}
	}
}
