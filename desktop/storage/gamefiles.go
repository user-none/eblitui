// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"errors"
	"os"
	"slices"
)

// FileStatus reports which of a game's files are missing on disk
type FileStatus struct {
	Missing     bool   // No file of the game is available
	CartMissing []bool // Per Carts row; nil for a game with no cartridge
	DiscMissing []bool // Per Discs row; nil for a game with no disc
}

// missingAt reports rows[idx], or all when idx is out of range
func missingAt(rows []bool, idx int, all bool) bool {
	if idx < 0 || idx >= len(rows) {
		return all
	}
	return rows[idx]
}

// CartMissingAt reports whether the cartridge file at the given Carts
// index is missing. For an index out of range it reports whether the game
// is missing.
func (s FileStatus) CartMissingAt(idx int) bool {
	return missingAt(s.CartMissing, idx, s.Missing)
}

// DiscMissingAt reports whether the disc at the given Discs index is
// missing. For an index out of range it reports whether the game is
// missing.
func (s FileStatus) DiscMissingAt(idx int) bool {
	return missingAt(s.DiscMissing, idx, s.Missing)
}

// SelectedMissing reports whether the file GameEntry.SelectedFile returns
// for g is missing. s must be g's status from CheckFiles.
func (s FileStatus) SelectedMissing(g *GameEntry) bool {
	if len(g.Discs) > 0 {
		return s.DiscMissingAt(g.SelectedDiscIndex())
	}
	return s.CartMissingAt(g.SelectedCartIndex())
}

// HasMissing reports whether any of the game's files is missing
func (s FileStatus) HasMissing() bool {
	return s.Missing || slices.Contains(s.CartMissing, true) || slices.Contains(s.DiscMissing, true)
}

// CheckFiles stats the game's files. A file is missing when it does not
// exist; other stat errors count as present and are reported by launch.
// The game is missing when no file of either section is present,
// including when it has none.
func (g *GameEntry) CheckFiles() FileStatus {
	status := FileStatus{Missing: true}
	status.CartMissing = checkRows(g.Carts, func(c GameCart) string { return c.File }, &status.Missing)
	status.DiscMissing = checkRows(g.Discs, func(d GameDisc) string { return d.File }, &status.Missing)
	return status
}

// checkRows returns whether each row's file is missing, or nil for no
// rows, and clears missing when any row's file is present
func checkRows[T any](rows []T, file func(T) string, missing *bool) []bool {
	if len(rows) == 0 {
		return nil
	}
	out := make([]bool, len(rows))
	for i, r := range rows {
		out[i] = !fileExists(file(r))
		if !out[i] {
			*missing = false
		}
	}
	return out
}

// selectedIndex returns sel, or 0 when sel is not an index of n rows
func selectedIndex(sel, n int) int {
	if sel < 0 || sel >= n {
		return 0
	}
	return sel
}

// SelectedCartIndex returns the Carts index to launch: SelectedCart, or
// the first file when SelectedCart is out of range. Returns 0 for a game
// with no cartridge.
func (g *GameEntry) SelectedCartIndex() int {
	return selectedIndex(g.SelectedCart, len(g.Carts))
}

// SelectedDiscIndex returns the Discs index to launch: SelectedDisc, or
// the first disc when SelectedDisc is out of range. Returns 0 for a game
// with no disc.
func (g *GameEntry) SelectedDiscIndex() int {
	return selectedIndex(g.SelectedDisc, len(g.Discs))
}

// SelectedFile returns the path of the game's selected file: the selected
// disc when the game has discs, otherwise the selected cartridge file.
// Returns "" when the game has neither.
func (g *GameEntry) SelectedFile() string {
	if len(g.Discs) > 0 {
		return g.Discs[g.SelectedDiscIndex()].File
	}
	if len(g.Carts) > 0 {
		return g.Carts[g.SelectedCartIndex()].File
	}
	return ""
}

// RemoveCart removes the Carts row at idx. The selection stays on the same
// file when another row is removed and moves to the first row when the
// selected row is removed.
func (g *GameEntry) RemoveCart(idx int) {
	if idx < 0 || idx >= len(g.Carts) {
		return
	}
	drop := make([]bool, len(g.Carts))
	drop[idx] = true
	g.Carts, g.SelectedCart = removeRows(g.Carts, g.SelectedCartIndex(), drop)
}

// RemoveDisc removes the Discs row at idx. The selection stays on the same
// disc when another row is removed and moves to the first row when the
// selected row is removed.
func (g *GameEntry) RemoveDisc(idx int) {
	if idx < 0 || idx >= len(g.Discs) {
		return
	}
	drop := make([]bool, len(g.Discs))
	drop[idx] = true
	g.Discs, g.SelectedDisc = removeRows(g.Discs, g.SelectedDiscIndex(), drop)
}

// removeRows returns the rows whose drop entry is false and the index of
// the selected row sel among them, or 0 when sel is dropped. drop has one
// entry per row.
func removeRows[T any](rows []T, sel int, drop []bool) ([]T, int) {
	kept := make([]T, 0, len(rows))
	newSel := 0
	for i, r := range rows {
		if drop[i] {
			continue
		}
		if i == sel {
			newSel = len(kept)
		}
		kept = append(kept, r)
	}
	return kept, newSel
}

// RemoveMissing removes the missing files found by CheckFiles, keyed by
// game key: cartridge and disc rows whose file is gone are dropped, and
// games with no file left move to removed.json. A section whose row count
// no longer matches its status is left as it is. Returns the number of
// games changed or removed.
func (lib *Library) RemoveMissing(files map[string]FileStatus) (int, error) {
	var gone []string
	lib.mu.Lock()
	pruned := 0
	for key, status := range files {
		game, ok := lib.data.Games[key]
		if !ok {
			continue
		}
		if status.Missing {
			gone = append(gone, key)
			continue
		}
		changed := false
		if len(status.CartMissing) == len(game.Carts) && slices.Contains(status.CartMissing, true) {
			game.Carts, game.SelectedCart = removeRows(game.Carts, game.SelectedCartIndex(), status.CartMissing)
			changed = true
		}
		if len(status.DiscMissing) == len(game.Discs) && slices.Contains(status.DiscMissing, true) {
			game.Discs, game.SelectedDisc = removeRows(game.Discs, game.SelectedDiscIndex(), status.DiscMissing)
			changed = true
		}
		if changed {
			pruned++
		}
	}
	lib.mu.Unlock()
	if pruned > 0 {
		lib.changed()
	}

	if len(gone) > 0 {
		if err := lib.RemoveGames(gone...); err != nil {
			return 0, err
		}
	}
	return len(gone) + pruned, nil
}

// fileExists reports whether path exists. An empty path does not exist.
func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}
