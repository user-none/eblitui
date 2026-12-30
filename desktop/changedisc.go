// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"log"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/metadata"
	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/romloader"
)

// Changing the disc of a running game. The user picks a disc on the pause
// menu (changeDisc). It is opened on a goroutine of its own, which can take
// seconds, while the game stays paused and the Ebiten thread keeps drawing
// (pollDiscOpening). Then it is put in the drive (swapDisc) and the game goes
// on. The core changes the disc over the next frames, and discChanging is set
// until it is done.

// discOpening is a disc being opened for a change
type discOpening struct {
	index int // the disc's place in the game's Discs
	done  chan openedDisc
}

// openedDisc is the outcome of opening a disc: disc, or err. hash is its
// achievements hash, empty when no achievements are loaded.
type openedDisc struct {
	disc coreif.DiscReader
	hash string
	err  error
}

// discLabel returns the text for game's disc at index
func (gm *GameplayManager) discLabel(game *storage.GameEntry, index int) string {
	if index < 0 || index >= len(game.Discs) {
		return ""
	}
	return metadata.DiscRowLabel(gm.metadataOf(game.GameID), game.Discs[index])
}

// pauseDiscs returns the discs the pause menu shows while game runs from its
// disc at current: those it can be changed to, in the game's order
func (gm *GameplayManager) pauseDiscs(game *storage.GameEntry, current int) []screens.PauseDisc {
	var discs []screens.PauseDisc
	for _, i := range game.ChangeDiscs(gm.metadataOf(game.GameID), current) {
		discs = append(discs, screens.PauseDisc{Index: i, Label: gm.discLabel(game, i)})
	}
	return discs
}

// changeDisc starts a change to the running game's disc at index: it closes
// the pause menu, keeps the game paused, and opens the disc.
func (gm *GameplayManager) changeDisc(index int) {
	if gm.discDrive == nil || index < 0 || index >= len(gm.currentGame.Discs) {
		return
	}
	gm.pauseMenu.Hide()
	gm.notification.ShowShort("Opening disc")
	o := &discOpening{index: index, done: make(chan openedDisc, 1)}
	gm.discOpening = o

	file := gm.currentGame.Discs[index].File
	hashed := gm.achievementManager != nil && gm.achievementManager.IsGameLoaded()
	go func() {
		disc, err := romloader.OpenDisc(file)
		if err != nil {
			o.done <- openedDisc{err: err}
			return
		}
		opened := openedDisc{disc: disc}
		if hashed {
			opened.hash = gm.achievementManager.ComputeGameHashFromDisc(disc, uint32(gm.raConsoleID))
		}
		o.done <- opened
	}()
}

// pollDiscOpening finishes the change once the disc is open, and resumes the
// game. A disc that cannot be used leaves the game as it was. Called from
// Update while a disc is being opened.
func (gm *GameplayManager) pollDiscOpening() {
	if gm.achievementManager != nil {
		gm.achievementManager.Idle()
	}
	var opened openedDisc
	select {
	case opened = <-gm.discOpening.done:
	default:
		if !gm.notification.IsVisible() {
			gm.notification.ShowShort("Opening disc")
		}
		return
	}
	index := gm.discOpening.index
	gm.discOpening = nil

	err := opened.err
	if err == nil {
		if err = gm.swapDisc(index, opened.disc, opened.hash); err != nil {
			opened.disc.Close()
		}
	}
	if err != nil {
		log.Printf("Failed to change disc: %v", err)
		gm.notification.ShowDefault("Failed to change disc")
	}
	gm.Resume()
}

// stopDiscOpening waits for a disc being opened and closes it, so the change
// is not made
func (gm *GameplayManager) stopDiscOpening() {
	if gm.discOpening == nil {
		return
	}
	if opened := <-gm.discOpening.done; opened.disc != nil {
		opened.disc.Close()
	}
	gm.discOpening = nil
}

// swapDisc puts disc, the running game's disc at index, in the core's drive,
// and moves what goes with a disc to it: the selected disc, the save states,
// the cheats, the rumble and the achievements. The emulation goroutine must be
// paused. On an error nothing has changed and the caller closes disc.
func (gm *GameplayManager) swapDisc(index int, disc coreif.DiscReader, hash string) error {
	if err := gm.discDrive.ChangeDisc(disc); err != nil {
		return err
	}
	if gm.disc != nil {
		gm.disc.Close()
	}
	gm.disc = disc

	game := gm.currentGame
	gm.library.SetSelectedDisc(game.GameID, index)
	game.SelectedDisc = index

	// A state cached for the old disc must not go to the new disc's folder
	gm.autoSaveStateMu.Lock()
	gm.autoSaveState = nil
	gm.autoSaveReady = false
	gm.autoSaveStateMu.Unlock()
	saveLoc, err := game.SaveLocation(true, index)
	if err != nil {
		log.Printf("No save location for %s: %v", game.GameID, err)
	}
	gm.saveStateManager.SetGame(game.GameID, saveLoc)

	// The menu can be opened with the rewind key held, which leaves the
	// buffer rewinding. The next rewind would then not pause the game.
	if gm.rewindBuffer != nil {
		gm.rewindBuffer.Reset()
		gm.rewindBuffer.SetRewinding(false)
	}

	gm.cheatEngine = nil
	gm.rumbleEngine = nil
	if gm.memoryInspector != nil {
		gm.cheatEngine = gm.loadCheats(game, index, gm.emulator)
		if input := gm.config.Values().Input; input.RumbleEnabled() {
			gm.rumbleEngine = gm.loadRumbleRuleset(rumbleTargetAt(game, true, index), gm.memoryInspector)
		}
	}
	gm.pauseMenu.SetGame(gm.pauseGameFor(game, index, gm.emulator))
	if gm.achievementManager != nil {
		gm.achievementManager.ChangeDisc(hash)
	}

	gm.discChanging.Store(true)
	gm.discNotified = false

	// The new disc's folder can hold a resume state from an earlier session.
	// It is replaced now, so a crash does not leave it as the one to resume.
	// The write started when the menu opened is finished first, since
	// triggerAutoSave does nothing during one.
	gm.autoSaveWg.Wait()
	gm.triggerAutoSave()
	return nil
}

// notifyDiscChange keeps the user told while the core changes the disc, and
// says when it is done. Called from Update while the game runs.
func (gm *GameplayManager) notifyDiscChange() {
	changing := gm.discChanging.Load()
	switch {
	case changing && (!gm.discNotified || !gm.notification.IsVisible()):
		gm.notification.ShowShort("Changing to " + gm.discLabel(gm.currentGame, gm.currentGame.SelectedDiscIndex()))
	case !changing && gm.discNotified:
		gm.notification.ShowShort("Disc changed")
	}
	gm.discNotified = changing
}
