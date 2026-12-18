// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package upgrade upgrades a version 3 data folder to version 4. The
// library is built again by a full scan of the version 3 scan folders, the
// version 3 user data is carried to the scanned entries, the per-game files
// on disk are moved to their version 4 places, everything the new library
// does not reference is deleted, and the version 4 library.json is written
// last. Until that write the library on disk is version 3, so a stopped
// upgrade starts again from the beginning on the next launch.
package upgrade

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/artwork"
	"github.com/user-none/eblitui/desktop/scanner"
	"github.com/user-none/eblitui/desktop/signing"
	"github.com/user-none/eblitui/desktop/storage"
)

// ErrQuit is returned when the user chose Quit at a question.
var ErrQuit = errors.New("upgrade quit")

// ErrCancelled is returned when the upgrade was cancelled.
var ErrCancelled = errors.New("upgrade cancelled")

// Answers to the artwork index question
const (
	IndexRetry = iota
	IndexContinue
	IndexQuit
)

// Config is what the upgrade needs from the application: what the scanner
// needs to identify the games, the core's grouping, and where the artwork
// index is published. An empty ArtworkURL means the emulator publishes no
// artwork.
type Config struct {
	Extensions  []string
	Disc        bool
	DiscID      coreif.DiscIdentifier
	CartID      coreif.CartridgeIdentifier
	Grouping    storage.Grouping
	ArtworkURL  string
	ArtworkKeys []string
}

// Progress is one progress update: the status text and how far the current
// step is, 0.0 to 1.0.
type Progress struct {
	Status   string
	Fraction float64
}

// Question is asked of the user; the upgrade waits for Answer with the
// index of one of Choices.
type Question struct {
	Text    string
	Choices []string
}

// Upgrader runs the upgrade on a goroutine. Its progress and questions are
// read from channels by the UI, which answers with Answer.
type Upgrader struct {
	cfg Config

	ctx    context.Context
	cancel context.CancelFunc

	progress  chan Progress
	questions chan Question
	answers   chan int
	done      chan error

	mu   sync.Mutex
	scan *scanner.Scanner // the running scan, cancelled with the upgrade
}

// New returns an upgrader for cfg. Call Start to run it.
func New(cfg Config) *Upgrader {
	ctx, cancel := context.WithCancel(context.Background())
	return &Upgrader{
		cfg:       cfg,
		ctx:       ctx,
		cancel:    cancel,
		progress:  make(chan Progress, 10),
		questions: make(chan Question),
		answers:   make(chan int),
		done:      make(chan error, 1),
	}
}

// Start runs the upgrade on a goroutine. Done receives its result: nil
// when the version 4 library was written, ErrQuit, ErrCancelled, or the
// error that stopped it.
func (u *Upgrader) Start() {
	go func() {
		u.done <- u.run()
	}()
}

// Progress returns the progress channel. Updates are dropped when the UI
// has not read the previous ones.
func (u *Upgrader) Progress() <-chan Progress {
	return u.progress
}

// Questions returns the channel questions are asked on.
func (u *Upgrader) Questions() <-chan Question {
	return u.questions
}

// Answer answers the question last received from Questions.
func (u *Upgrader) Answer(choice int) {
	select {
	case u.answers <- choice:
	case <-u.ctx.Done():
	}
}

// Done returns the channel the result is sent on.
func (u *Upgrader) Done() <-chan error {
	return u.done
}

// Cancel stops the upgrade. Nothing is restored: library.json is still
// version 3, so the next launch runs the upgrade again.
func (u *Upgrader) Cancel() {
	u.cancel()
	u.mu.Lock()
	if u.scan != nil {
		u.scan.Cancel()
	}
	u.mu.Unlock()
}

// report sends a progress update without waiting
func (u *Upgrader) report(status string, fraction float64) {
	select {
	case u.progress <- Progress{Status: status, Fraction: fraction}:
	default:
	}
}

// ask asks q and returns the index of the choice made
func (u *Upgrader) ask(q Question) (int, error) {
	select {
	case u.questions <- q:
	case <-u.ctx.Done():
		return 0, ErrCancelled
	}
	select {
	case a := <-u.answers:
		return a, nil
	case <-u.ctx.Done():
		return 0, ErrCancelled
	}
}

// cancelled returns ErrCancelled once the upgrade is cancelled
func (u *Upgrader) cancelled() error {
	if u.ctx.Err() != nil {
		return ErrCancelled
	}
	return nil
}

// run is the upgrade, step by step
func (u *Upgrader) run() error {
	u.report("Reading library...", 0)
	old, err := readLibrary()
	if err != nil {
		return err
	}
	removed := readRemoved()

	ix, err := u.fetchIndex()
	if err != nil {
		return err
	}

	games, err := u.scanGames(old.ScanDirectories, old.ExcludedPaths)
	if err != nil {
		return err
	}

	carryUserData(games, old.Games, removed)
	if err := u.cancelled(); err != nil {
		return err
	}

	u.report("Moving files...", 0)
	if err := u.moveFiles(games, ix); err != nil {
		return err
	}

	u.report("Cleaning up...", 0)
	if err := u.cleanUp(games, ix); err != nil {
		return err
	}
	if err := u.cancelled(); err != nil {
		return err
	}

	u.report("Saving library...", 1)
	return storage.WriteLibrary(old.ScanDirectories, old.ExcludedPaths, games)
}

// fetchIndex fetches and verifies the version 2 artwork index. When it
// cannot be downloaded the user is asked to retry, continue without
// artwork, or quit. An index that downloads but does not verify is logged
// and the upgrade continues without artwork (nil index).
func (u *Upgrader) fetchIndex() (*artwork.Index, error) {
	if u.cfg.ArtworkURL == "" {
		return nil, nil
	}
	keys, keyErrs := signing.ParseKeys(u.cfg.ArtworkKeys)
	for _, e := range keyErrs {
		log.Printf("Artwork key: %v", e)
	}
	for {
		u.report("Checking artwork information...", 0)
		ix, err := artwork.FetchIndex(u.cfg.ArtworkURL, keys)
		if err == nil {
			return ix, nil
		}
		if !errors.Is(err, artwork.ErrIndexDownload) {
			log.Printf("Upgrade: artwork index %s: %v", u.cfg.ArtworkURL, err)
			return nil, nil
		}
		log.Printf("Upgrade: artwork index %s: %v", u.cfg.ArtworkURL, err)
		choice, err := u.ask(Question{
			Text:    "Artwork information could not be downloaded.",
			Choices: []string{"Retry", "Continue without artwork", "Quit"},
		})
		if err != nil {
			return nil, err
		}
		switch choice {
		case IndexRetry:
			continue
		case IndexContinue:
			return nil, nil
		default:
			return nil, ErrQuit
		}
	}
}

// scanGames scans dirs into an empty library, as a first scan would, with
// no artwork, and returns the games found. Scan errors, such as a scan
// folder that cannot be read, are logged; the games in it are not found.
func (u *Upgrader) scanGames(dirs []storage.ScanDirectory, excluded []string) (map[string]*storage.GameEntry, error) {
	s := scanner.NewScanner(dirs, excluded, nil, u.cfg.Extensions, u.cfg.Disc, u.cfg.DiscID, u.cfg.CartID, scanner.Sources{})
	s.SetGrouping(u.cfg.Grouping)
	u.mu.Lock()
	u.scan = s
	u.mu.Unlock()
	if u.ctx.Err() != nil {
		s.Cancel()
	}
	go s.Run()

	var result scanner.ScanResult
	progress := s.Progress()
	for done := false; !done; {
		select {
		case p, ok := <-progress:
			if !ok {
				progress = nil
				continue
			}
			u.report(p.StatusText, p.Progress)
		case result = <-s.Done():
			done = true
		}
	}
	u.mu.Lock()
	u.scan = nil
	u.mu.Unlock()

	if result.Cancelled || u.ctx.Err() != nil {
		return nil, ErrCancelled
	}
	for _, e := range result.Errors {
		log.Printf("Upgrade: scan: %v", e)
	}
	return s.Games(), nil
}

// removeIfExists removes the file at path, ignoring one that does not exist
func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}
