// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"log"
	"sync/atomic"

	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/storage"
)

// CleanManager runs Clean Library. The game files are checked in the
// background while the progress screen shows how far the check is, then
// the missing discs and games are removed on the UI thread. Clean Library
// works on local files only. A cancelled clean changes nothing.
type CleanManager struct {
	// Active clean, nil when none is running
	active *cleanRun

	// External dependencies (not owned by CleanManager)
	library  *storage.Library
	screen   *screens.ScanProgressScreen
	grouping storage.Grouping // the core's grouping of game IDs

	// Callbacks to App
	onProgress func() // Called when progress updates (triggers UI rebuild)
	onComplete func(msg string)
}

// NewCleanManager creates a new clean manager. grouping is the core's
// grouping of game IDs, used to remove files listed in an entry they no
// longer belong in.
func NewCleanManager(library *storage.Library, screen *screens.ScanProgressScreen, grouping storage.Grouping, onProgress func(), onComplete func(msg string)) *CleanManager {
	return &CleanManager{
		library:    library,
		screen:     screen,
		grouping:   grouping,
		onProgress: onProgress,
		onComplete: onComplete,
	}
}

// Start begins checking the library's files in the background
func (cm *CleanManager) Start() {
	// Games returns copies, so the check never reads the library itself
	cm.active = newCleanRun()
	cm.screen.SetScanner(cm.active)
	go cm.active.check(cm.library.Games())
}

// Update polls for clean progress and completion.
// Should be called each frame while cleaning.
func (cm *CleanManager) Update() {
	if cm.active == nil {
		return
	}

	select {
	case p := <-cm.active.progress:
		cm.screen.UpdateProgress(screens.ScanProgress{
			Progress:   p.progress,
			CountText:  "Missing: " + gameCount(p.missing),
			StatusText: "Checking game files...",
		})
		if cm.onProgress != nil {
			cm.onProgress()
		}
	default:
	}

	select {
	case res := <-cm.active.done:
		cm.handleComplete(res)
	default:
	}
}

// handleComplete removes the missing files the check found, then the files listed in an entry they no longer belong in
// by the grouping, or nothing when it was cancelled (res is nil). Missing
// files go first: their removal is keyed by the entries the check saw.
func (cm *CleanManager) handleComplete(res *cleanResult) {
	cm.active = nil

	var msg string
	if res != nil {
		n, err := cm.library.RemoveMissing(res.files)
		if err == nil {
			n += cm.library.RemoveMisgrouped(cm.grouping)
		}
		msg = cleanMessage(n, err)
	}
	if cm.onComplete != nil {
		cm.onComplete(msg)
	}
}

// cleanMessage returns the notification for a finished clean that
// changed n games
func cleanMessage(n int, err error) string {
	switch {
	case err != nil:
		log.Printf("Failed to clean library: %v", err)
		return "Failed to clean library"
	case n == 0:
		return "Nothing to clean"
	default:
		return "Cleaned " + gameCount(n)
	}
}

// cleanProgress is one progress update from a running clean
type cleanProgress struct {
	progress float64 // Fraction of games checked
	missing  int     // Games with a missing file so far
}

// cleanResult is what a finished, uncancelled check found
type cleanResult struct {
	files map[string]storage.FileStatus // games with a missing file
}

// cleanRun is one background check of the library's files
type cleanRun struct {
	cancelled atomic.Bool
	progress  chan cleanProgress
	done      chan *cleanResult
}

func newCleanRun() *cleanRun {
	return &cleanRun{
		progress: make(chan cleanProgress, 10),
		done:     make(chan *cleanResult, 1),
	}
}

// Cancel stops the check; the run then reports no files
func (r *cleanRun) Cancel() {
	r.cancelled.Store(true)
}

// check stats every game's files and sends the games with a missing file
// on done, or nil when cancelled
func (r *cleanRun) check(games map[string]storage.GameEntry) {
	files := make(map[string]storage.FileStatus)
	checked := 0
	for key, game := range games {
		if r.cancelled.Load() {
			r.done <- nil
			return
		}
		if status := game.CheckFiles(); status.HasMissing() {
			files[key] = status
		}
		checked++

		// Skip the update when the UI has not read the previous ones
		select {
		case r.progress <- cleanProgress{progress: float64(checked) / float64(len(games)), missing: len(files)}:
		default:
		}
	}
	if r.cancelled.Load() {
		r.done <- nil
		return
	}
	r.done <- &cleanResult{files: files}
}
