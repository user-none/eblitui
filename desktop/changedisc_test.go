// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/storage"
)

// fakeDisc is a disc that counts how often it is closed
type fakeDisc struct {
	coreif.DiscReader
	closed int
}

func (d *fakeDisc) Close() error {
	d.closed++
	return nil
}

// fakeDiscCore is a disc core whose save state names the disc in its drive
type fakeDiscCore struct {
	rewindMockEmulator
	in       coreif.DiscReader
	state    []byte // of the disc a change puts in
	err      error  // what ChangeDisc returns
	changing bool
}

func (c *fakeDiscCore) SetDisc(d coreif.DiscReader) { c.in = d }
func (c *fakeDiscCore) ChangeDisc(d coreif.DiscReader) error {
	if c.err != nil {
		return c.err
	}
	c.in, c.changing, c.state = d, true, []byte("new disc")
	return nil
}
func (c *fakeDiscCore) DiscChanging() bool         { return c.changing }
func (c *fakeDiscCore) Serialize() ([]byte, error) { return c.state, nil }
func (c *fakeDiscCore) Deserialize([]byte) error   { return nil }

// discGame returns an entry with two discs and a build with its own game ID
func discGame() storage.GameEntry {
	return storage.GameEntry{GameID: "game", Discs: []storage.GameDisc{
		{Index: 0, ID: "T-1G", CRC32: "aaaaaaaa", File: "d1.chd"},
		{Index: 0, ID: "BETA", CRC32: "cccccccc", File: "beta.chd"},
		{Index: 1, ID: "T-1G", CRC32: "bbbbbbbb", File: "d2.chd"},
	}}
}

// newDiscTest returns a paused game running from disc 1
func newDiscTest(t *testing.T) (*GameplayManager, *fakeDiscCore, *fakeDisc) {
	t.Helper()
	useTempDataDir(t)
	core := &fakeDiscCore{state: []byte("old disc")}
	old := &fakeDisc{}
	game := discGame()
	lib := storage.DefaultLibrary()
	lib.AddGame(game)
	gm := &GameplayManager{
		systemInfo:       coreif.SystemInfo{Disc: true},
		emulator:         core,
		discDrive:        core,
		saveStater:       core,
		disc:             old,
		currentGame:      &game,
		library:          lib,
		config:           storage.DefaultConfig(),
		notification:     NewNotification(),
		saveStateManager: NewSaveStateManager(nil),
		rewindBuffer:     NewRewindBuffer(1, 1, 100),
		emuControl:       NewEmuControl(),
	}
	gm.emuControl.paused = true
	gm.pauseMenu = NewPauseMenu(screens.PauseActions{Slot: gm.saveStateManager.GetCurrentSlot}, nil)
	loc, err := game.SaveLocation(true, 0)
	if err != nil {
		t.Fatal(err)
	}
	gm.saveStateManager.SetGame(game.GameID, loc)
	return gm, core, old
}

// discState returns the resume state in the folder of the game's disc at i
func discState(t *testing.T, i int) string {
	t.Helper()
	game := discGame()
	loc, err := game.SaveLocation(true, i)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(loc.Dir, "resume.state"))
	if err != nil {
		return ""
	}
	return string(data)
}

func TestPauseDiscs(t *testing.T) {
	gm := &GameplayManager{}
	game := discGame()
	want := []screens.PauseDisc{{Index: 0, Label: "Disc 1"}}
	if got := gm.pauseDiscs(&game, 2); !slices.Equal(got, want) {
		t.Errorf("pauseDiscs = %+v, want %+v", got, want)
	}
	if got := gm.pauseDiscs(&game, 1); got != nil {
		t.Errorf("pauseDiscs for a build with no other disc = %+v, want none", got)
	}
}

// TestSwapDisc checks that everything that goes with a disc moves to the new
// one, with an auto-save of the old disc still being written
func TestSwapDisc(t *testing.T) {
	gm, core, old := newDiscTest(t)
	if err := gm.rewindBuffer.Capture(core); err != nil {
		t.Fatal(err)
	}
	gm.rewindBuffer.SetRewinding(true)
	gm.autoSaveState, gm.autoSaveReady = []byte("old cached"), true
	gm.triggerAutoSave()

	disc := &fakeDisc{}
	if err := gm.swapDisc(2, disc, ""); err != nil {
		t.Fatalf("swapDisc: %v", err)
	}
	gm.autoSaveWg.Wait()

	if core.in != disc || gm.disc != disc || disc.closed != 0 || old.closed != 1 {
		t.Errorf("new disc closed %d times, old %d, want the new one in and the old one closed", disc.closed, old.closed)
	}
	if entry, _ := gm.library.Game("game"); entry.SelectedDisc != 2 || gm.currentGame.SelectedDisc != 2 {
		t.Errorf("selected disc = %d and %d, want 2", entry.SelectedDisc, gm.currentGame.SelectedDisc)
	}
	if gm.rewindBuffer.Count() != 0 || gm.rewindBuffer.IsRewinding() {
		t.Errorf("%d rewind states, rewinding %v, want neither", gm.rewindBuffer.Count(), gm.rewindBuffer.IsRewinding())
	}
	if gm.autoSaveState != nil || gm.autoSaveReady {
		t.Error("the old disc's cached state was kept")
	}
	if got := discState(t, 0); got != "old disc" {
		t.Errorf("old disc's resume state = %q", got)
	}
	if got := discState(t, 2); got != "new disc" {
		t.Errorf("new disc's resume state = %q, want the state after the change", got)
	}
	if !gm.discChanging.Load() || !gm.pauseMenu.HasTab(screens.PauseTabDiscs) {
		t.Error("not changing, or no Discs tab")
	}
}

// TestDiscChangeRefused checks that a disc that does not open, or that the
// core refuses, leaves the game as it was and resumes it
func TestDiscChangeRefused(t *testing.T) {
	for _, tt := range []struct {
		name    string
		coreErr error
		openErr error
	}{
		{"core", errors.New("refused"), nil},
		{"open", nil, errors.New("no file")},
	} {
		gm, core, old := newDiscTest(t)
		core.err = tt.coreErr
		if err := gm.rewindBuffer.Capture(core); err != nil {
			t.Fatal(err)
		}
		disc := &fakeDisc{}
		opened := openedDisc{disc: disc}
		if tt.openErr != nil {
			opened = openedDisc{err: tt.openErr}
		}
		gm.discOpening = &discOpening{index: 2, done: make(chan openedDisc, 1)}
		gm.pollDiscOpening()
		if gm.discOpening == nil || !gm.notification.IsVisible() || gm.resumeInputGuard {
			t.Errorf("%s: the change went on before the disc was open", tt.name)
		}
		gm.discOpening.done <- opened
		gm.pollDiscOpening()

		if tt.openErr == nil && disc.closed != 1 {
			t.Errorf("%s: the new disc was closed %d times, want 1", tt.name, disc.closed)
		}
		if gm.disc != old || old.closed != 0 || gm.currentGame.SelectedDisc != 0 || gm.rewindBuffer.Count() != 1 ||
			gm.discChanging.Load() || discState(t, 2) != "" {
			t.Errorf("%s: the game changed", tt.name)
		}
		if gm.discOpening != nil || !gm.resumeInputGuard {
			t.Errorf("%s: the game was not resumed", tt.name)
		}
	}
}

// TestExitWhileOpening checks that leaving the game while a disc is opening
// waits for it and closes it
func TestExitWhileOpening(t *testing.T) {
	gm, core, old := newDiscTest(t)
	gm.emuControl = nil // no emulation goroutine to stop
	o := &discOpening{index: 2, done: make(chan openedDisc)}
	gm.discOpening = o
	disc := &fakeDisc{}
	go func() { o.done <- openedDisc{disc: disc} }()
	gm.Exit(false)
	if disc.closed != 1 || old.closed != 1 || core.in != nil || gm.discOpening != nil {
		t.Errorf("new disc closed %d times, old %d, want each closed once and no change", disc.closed, old.closed)
	}
}

// TestRewindWhileChanging checks that no rewind state is taken and the rewind
// key counts as released while the disc is being changed, and that both work
// again after
func TestRewindWhileChanging(t *testing.T) {
	gm, core, _ := newDiscTest(t)
	for _, tt := range []struct {
		changing bool
		states   int
		hold     int
	}{{false, 1, 5}, {true, 1, 0}, {false, 2, 5}} {
		core.changing = tt.changing
		gm.captureRewind()
		if gm.discChanging.Load() != tt.changing || gm.rewindBuffer.Count() != tt.states {
			t.Errorf("changing %v: flag %v and %d rewind states, want %d", tt.changing, gm.discChanging.Load(), gm.rewindBuffer.Count(), tt.states)
		}
		if got := gm.rewindHold(5); got != tt.hold {
			t.Errorf("changing %v: rewind key held %d, want %d", tt.changing, got, tt.hold)
		}
	}
}

// TestNotifyDiscChange checks what the user is told during a change and after
func TestNotifyDiscChange(t *testing.T) {
	gm, _, _ := newDiscTest(t)
	message := func() string {
		gm.notification.mu.Lock()
		defer gm.notification.mu.Unlock()
		return gm.notification.message
	}
	gm.notifyDiscChange()
	if got := message(); got != "" {
		t.Errorf("message with no change = %q", got)
	}
	gm.discChanging.Store(true)
	for range 2 {
		gm.notifyDiscChange()
		if got := message(); got != "Changing to Disc 1" {
			t.Errorf("message during the change = %q", got)
		}
		gm.notification.Clear() // it ran out
	}
	gm.discChanging.Store(false)
	gm.notifyDiscChange()
	if got := message(); got != "Disc changed" {
		t.Errorf("message after the change = %q", got)
	}
	gm.notification.Clear()
	gm.notifyDiscChange()
	if got := message(); got != "" {
		t.Errorf("message later = %q, want none", got)
	}
}

// TestLaunchNoSlot checks that a core without the place for its content
// fails the launch
func TestLaunchNoSlot(t *testing.T) {
	game := discGame()
	game.Carts = []storage.GameCart{{File: "game.bin"}}
	for _, tt := range []struct {
		disc    bool
		message string
		err     error
	}{
		{true, "Failed to load disc", errNoDiscDrive},
		{false, "Failed to load ROM", errNoCartridgeSlot},
	} {
		gm := &GameplayManager{systemInfo: coreif.SystemInfo{Disc: tt.disc}}
		failure := gm.prepareLaunch(&gameLaunch{game: &game, emu: rewindMockEmulator{}})
		if failure == nil || failure.message != tt.message || failure.err != tt.err {
			t.Errorf("disc %v: failure = %+v, want %q", tt.disc, failure, tt.message)
		}
	}
}
