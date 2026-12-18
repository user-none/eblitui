// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"errors"
	"log"

	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/upgrade"
)

// startUpgrade starts the version 3 to 4 library upgrade and shows its
// screen. It runs before startup finishes, so the screens are built with
// an empty library that is never written.
func (a *App) startUpgrade() {
	a.initStartupScreens()
	if a.upgradeScreen == nil {
		a.upgradeScreen = screens.NewUpgradeScreen(a.cancelUpgrade, a.answerUpgrade, a.startUpgrade, a.Exit)
	}
	a.upgradeScreen.Reset()

	src := a.scanSources()
	a.upgrader = upgrade.New(upgrade.Config{
		Extensions:  contentExtensions(a.systemInfo),
		Disc:        a.systemInfo.Disc,
		DiscID:      discIdentifier(a.factory),
		CartID:      cartridgeIdentifier(a.factory),
		Grouping:    a.metadata.Grouping(),
		ArtworkURL:  src.ArtworkURL,
		ArtworkKeys: src.ArtworkKeys,
	})
	a.upgrader.Start()

	a.state = StateUpgrade
	a.rebuildCurrentScreen()
}

// cancelUpgrade stops the running upgrade; the application quits once it
// has stopped
func (a *App) cancelUpgrade() {
	if a.upgrader != nil {
		a.upgrader.Cancel()
	}
}

// answerUpgrade answers the upgrade's question with the choice at index i
// and shows the progress again
func (a *App) answerUpgrade(i int) {
	u := a.upgrader
	if u == nil {
		return
	}
	a.upgradeScreen.Reset()
	a.rebuildCurrentScreen()
	go u.Answer(i)
}

// updateUpgrade shows the running upgrade's progress and questions and
// handles its end. Called each frame while the upgrade screen shows.
func (a *App) updateUpgrade() {
	u := a.upgrader
	if u == nil {
		return
	}
	select {
	case p := <-u.Progress():
		a.upgradeScreen.UpdateProgress(p.Status, p.Fraction)
	default:
	}
	select {
	case q := <-u.Questions():
		a.upgradeScreen.SetQuestion(q.Text, q.Choices)
		a.rebuildCurrentScreen()
	default:
	}
	select {
	case err := <-u.Done():
		a.finishUpgrade(err)
	default:
	}
}

// finishUpgrade handles the end of the upgrade: the upgraded library is
// loaded and startup finishes; Quit and Cancel quit (library.json is still
// version 3); any other error shows the upgrade error screen.
func (a *App) finishUpgrade(err error) {
	a.upgrader = nil
	switch {
	case err == nil:
		if a.loadLibrary() {
			a.finishStartup()
		}
	case errors.Is(err, upgrade.ErrQuit), errors.Is(err, upgrade.ErrCancelled):
		a.Exit()
	default:
		log.Printf("Library upgrade failed: %v", err)
		a.upgradeScreen.SetFailed()
		a.rebuildCurrentScreen()
	}
}

// stopUpgrade cancels a running upgrade and waits for it to stop
func (a *App) stopUpgrade() {
	u := a.upgrader
	if u == nil {
		return
	}
	a.upgrader = nil
	u.Cancel()
	<-u.Done()
}
