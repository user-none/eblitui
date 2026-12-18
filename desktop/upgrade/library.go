// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package upgrade

import (
	"fmt"
	"log"
	"sort"

	"github.com/user-none/eblitui/desktop/storage"
)

// v3Library is the part of a version 3 library.json the upgrade reads.
// Its keys are only looked up, never used in a path.
type v3Library struct {
	Version         int                     `json:"version"`
	ScanDirectories []storage.ScanDirectory `json:"scanDirectories"`
	ExcludedPaths   []string                `json:"excludedPaths"`
	Games           map[string]*v3Entry     `json:"games"`
}

// v3Entry is a version 3 game: the user data and, for a disc game, its
// discs and selected disc. Its key is the cartridge's CRC-32 or the disc
// game's product number.
type v3Entry struct {
	Favorite        bool     `json:"favorite"`
	PlayTimeSeconds int64    `json:"playTimeSeconds"`
	LastPlayed      int64    `json:"lastPlayed"`
	Added           int64    `json:"added"`
	Discs           []v3Disc `json:"discs"`
	SelectedDisc    int      `json:"selectedDisc"`
}

// v3Disc is a version 3 disc; only its number is read
type v3Disc struct {
	Index int `json:"index"`
}

// v3Removed is the part of a version 3 removed.json the upgrade reads
type v3Removed struct {
	Games map[string]*v3Entry `json:"games"`
}

// readLibrary reads the version 3 library.json
func readLibrary() (*v3Library, error) {
	path, err := storage.GetLibraryPath()
	if err != nil {
		return nil, err
	}
	var lib v3Library
	if err := storage.ReadJSON(path, &lib); err != nil {
		return nil, fmt.Errorf("read library: %w", err)
	}
	if lib.Version != 3 {
		return nil, fmt.Errorf("library version %d is not 3", lib.Version)
	}
	return &lib, nil
}

// readRemoved reads the version 3 removed.json. It is a helper: one that
// is missing or cannot be read is treated as empty.
func readRemoved() map[string]*v3Entry {
	path, err := storage.GetRemovedGamesPath()
	if err != nil {
		return nil
	}
	var removed v3Removed
	if err := storage.ReadJSON(path, &removed); err != nil {
		log.Printf("Upgrade: removed games not read: %v", err)
		return nil
	}
	return removed.Games
}

// rowName returns the version 3 key a version 4 row matches: a cartridge
// row's CRC-32, a disc row's game ID
func rowName(g *storage.GameEntry, disc bool, i int) string {
	if disc {
		return g.FileID(true, i)
	}
	return g.Carts[i].CRC32
}

// carryUserData updates each scanned entry from the version 3 games its
// rows match: each row's CRC-32 (cartridge) or game ID (disc) is looked up
// as a key of the version 3 library, then of the removed games. A match
// adds its user data (storage.MergeUserData) and the most recently played
// match gives the selected file. An entry without a match keeps the
// scan's values. Version 3 games no row matches are ignored.
func carryUserData(games map[string]*storage.GameEntry, lib, removed map[string]*v3Entry) {
	keys := make([]string, 0, len(games))
	for key := range games {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		g := games[key]
		seen := map[string]bool{}
		var best *v3Entry
		bestName, bestDisc := "", false
		match := func(disc bool, i int) {
			name := rowName(g, disc, i)
			if name == "" || seen[name] {
				return
			}
			seen[name] = true
			old := lib[name]
			if old == nil {
				old = removed[name]
			}
			if old == nil {
				return
			}
			storage.MergeUserData(g, &storage.GameEntry{
				Favorite:        old.Favorite,
				PlayTimeSeconds: old.PlayTimeSeconds,
				LastPlayed:      old.LastPlayed,
				Added:           old.Added,
			})
			if best == nil || old.LastPlayed > best.LastPlayed {
				best, bestName, bestDisc = old, name, disc
			}
		}
		for i := range g.Discs {
			match(true, i)
		}
		for i := range g.Carts {
			match(false, i)
		}
		if best == nil {
			continue
		}
		if bestDisc {
			g.SelectedDisc = selectedDiscRow(g, bestName, best)
		} else {
			for i := range g.Carts {
				if g.Carts[i].CRC32 == bestName {
					g.SelectedCart = i
					break
				}
			}
		}
	}
}

// selectedDiscRow returns the row of g's disc with game ID name whose
// number is the version 3 game's selected disc, else the first row with
// that game ID
func selectedDiscRow(g *storage.GameEntry, name string, old *v3Entry) int {
	want := -1
	if old.SelectedDisc >= 0 && old.SelectedDisc < len(old.Discs) {
		want = old.Discs[old.SelectedDisc].Index
	}
	first := -1
	for i := range g.Discs {
		if g.FileID(true, i) != name {
			continue
		}
		if first < 0 {
			first = i
		}
		if g.Discs[i].Index == want {
			return i
		}
	}
	return max(first, 0)
}
