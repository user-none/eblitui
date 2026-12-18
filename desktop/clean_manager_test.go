package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/storage"
)

// useTempDataDir points the data directory at a temporary directory
func useTempDataDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", dir)
}

// touchROM creates an empty file in dir and returns its path
func touchROM(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

func TestCleanMessage(t *testing.T) {
	tests := []struct {
		n    int
		err  error
		want string
	}{
		{0, nil, "Nothing to clean"},
		{1, nil, "Cleaned 1 game"},
		{2, nil, "Cleaned 2 games"},
		{0, errors.New("disk full"), "Failed to clean library"},
	}
	for _, tt := range tests {
		if got := cleanMessage(tt.n, tt.err); got != tt.want {
			t.Errorf("cleanMessage(%d, %v) = %q, want %q", tt.n, tt.err, got, tt.want)
		}
	}
}

func TestCleanRunCheck(t *testing.T) {
	roms := t.TempDir()
	present := touchROM(t, roms, "a.sms")
	gone := filepath.Join(roms, "gone.sms")
	games := map[string]storage.GameEntry{
		"present": {GameID: "present", Carts: []storage.GameCart{{File: present}}},
		"lost":    {GameID: "lost", Carts: []storage.GameCart{{File: gone}}},
		"partial": {GameID: "partial", Discs: []storage.GameDisc{{File: present}, {File: gone}}},
	}

	r := newCleanRun()
	r.check(games)
	res := <-r.done
	if res == nil {
		t.Fatal("check sent no result")
	}
	files := res.files

	if len(files) != 2 {
		t.Fatalf("files = %v, want lost and partial", files)
	}
	if !files["lost"].Missing {
		t.Error("lost not missing")
	}
	if p := files["partial"]; p.Missing || !p.DiscMissingAt(1) || p.DiscMissingAt(0) {
		t.Errorf("partial = %+v, want only disc 2 missing", p)
	}
}

func TestCleanRunCancelled(t *testing.T) {
	r := newCleanRun()
	r.Cancel()
	r.check(map[string]storage.GameEntry{"lost": {GameID: "lost", Carts: []storage.GameCart{{File: filepath.Join(t.TempDir(), "gone")}}}})

	if res := <-r.done; res != nil {
		t.Errorf("cancelled run sent %+v, want nil", res)
	}
}

// runClean starts a clean and calls Update until it completes, returning
// the completion message
func runClean(t *testing.T, cm *CleanManager, cancel bool) string {
	t.Helper()
	var msg string
	completed := false
	cm.onComplete = func(m string) {
		msg = m
		completed = true
	}
	cm.Start()
	if cancel {
		cm.screen.Cancel()
	}
	deadline := time.Now().Add(5 * time.Second)
	for !completed {
		if time.Now().After(deadline) {
			t.Fatal("clean did not complete")
		}
		cm.Update()
	}
	return msg
}

func TestCleanManagerRemovesMissing(t *testing.T) {
	useTempDataDir(t)
	roms := t.TempDir()
	lib := storage.DefaultLibrary()
	lib.AddGame(storage.GameEntry{GameID: "present", Carts: []storage.GameCart{{File: touchROM(t, roms, "a.sms")}}})
	lib.AddGame(storage.GameEntry{GameID: "lost", Carts: []storage.GameCart{{File: filepath.Join(roms, "gone.sms")}}, PlayTimeSeconds: 40})
	cm := NewCleanManager(lib, screens.NewScanProgressScreen(), storage.Grouping{}, nil, nil)

	if msg := runClean(t, cm, false); msg != "Cleaned 1 game" {
		t.Errorf("message = %q, want Cleaned 1 game", msg)
	}
	if lib.HasGame("lost") || !lib.HasGame("present") {
		t.Errorf("library games = %v, want only present", lib.Games())
	}
	removed, err := storage.LoadRemovedGames()
	if err != nil {
		t.Fatalf("LoadRemovedGames: %v", err)
	}
	if g := removed.Games["lost"]; g == nil || g.PlayTimeSeconds != 40 {
		t.Errorf("removed lost = %+v, want play time kept", g)
	}
}

// TestCleanManagerRemovesMisgrouped tests that Clean Library removes a
// file from the entry it no longer belongs in when the grouping put it in
// another entry too, deleting the emptied entry
func TestCleanManagerRemovesMisgrouped(t *testing.T) {
	useTempDataDir(t)
	roms := t.TempDir()
	beta := touchROM(t, roms, "beta.md")
	lib := storage.DefaultLibrary()
	lib.AddGame(storage.GameEntry{GameID: "RETAIL", Carts: []storage.GameCart{
		{File: touchROM(t, roms, "game.md"), ID: "RETAIL"}, {File: beta, ID: "BETA"}}})
	lib.AddGame(storage.GameEntry{GameID: "BETA", PlayTimeSeconds: 8, Carts: []storage.GameCart{{File: beta, ID: "BETA"}}})
	grouping := storage.Grouping{Targets: map[string]string{"BETA": "RETAIL"}, Types: map[string]string{"BETA": "Beta"}}

	if msg := runClean(t, NewCleanManager(lib, screens.NewScanProgressScreen(), grouping, nil, nil), false); msg != "Cleaned 1 game" {
		t.Errorf("message = %q, want Cleaned 1 game", msg)
	}
	if lib.HasGame("BETA") {
		t.Error("BETA entry kept after its file was grouped into RETAIL")
	}
	if r, _ := lib.Game("RETAIL"); len(r.Carts) != 2 || r.PlayTimeSeconds != 8 {
		t.Errorf("RETAIL = %+v, want both files and BETA's play time", r)
	}
}

func TestCleanManagerCancelChangesNothing(t *testing.T) {
	useTempDataDir(t)
	lib := storage.DefaultLibrary()
	lib.AddGame(storage.GameEntry{GameID: "lost", Carts: []storage.GameCart{{File: filepath.Join(t.TempDir(), "gone.sms")}}})
	cm := NewCleanManager(lib, screens.NewScanProgressScreen(), storage.Grouping{}, nil, nil)

	if msg := runClean(t, cm, true); msg != "" {
		t.Errorf("message = %q, want none", msg)
	}
	if !lib.HasGame("lost") {
		t.Error("cancelled clean removed a game")
	}
}
