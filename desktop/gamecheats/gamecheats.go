// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package gamecheats loads a game's cheats: the database cheats from the
// emulator's cheat files and the custom cheats from its settings file.
// Both the Cheats page and the cheat engine use it, so they agree on
// which cheats exist and which are on. It also loads the button codes and
// passwords the game itself accepts.
package gamecheats

import (
	"io/fs"
	"slices"
	"strings"

	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
)

// Target is the file a game's cheats, button codes and passwords are chosen
// for: the entry key, which names the game's cheat file, and the game ID
// and CRC-32 of the cartridge or disc. ID and CRC32 are empty when the row
// has none.
type Target struct {
	Key   string
	ID    string
	CRC32 string
	Disc  bool
}

// TargetAt returns the Target of g's disc (disc) or cartridge at index i.
// An index out of range gives a Target with only the entry key.
func TargetAt(g *storage.GameEntry, disc bool, i int) Target {
	t := Target{Key: g.GameID, Disc: disc}
	switch {
	case disc && i >= 0 && i < len(g.Discs):
		t.ID, t.CRC32 = g.Discs[i].ID, g.Discs[i].CRC32
	case !disc && i >= 0 && i < len(g.Carts):
		t.ID, t.CRC32 = g.Carts[i].ID, g.Carts[i].CRC32
	}
	return t
}

// SelectedTarget returns the Target of g's selected file: its selected
// disc when it has discs, otherwise its selected cartridge.
func SelectedTarget(g *storage.GameEntry) Target {
	if len(g.Discs) > 0 {
		return TargetAt(g, true, g.SelectedDiscIndex())
	}
	return TargetAt(g, false, g.SelectedCartIndex())
}

// GameCodes returns the button codes and passwords for the build t from the
// cheat files in db, as in the Set that Load returns. A nil db, or one with
// no file for the game, gives none.
func GameCodes(t Target, db fs.FS) ([]content.ButtonCode, []content.PasswordList) {
	gc, ok := content.ReadGameCheats(db, t.Key)
	if !ok {
		return nil, nil
	}
	return buttonCodes(gc, t), passwordLists(gc, t)
}

// matches reports whether filter f picks the build t: IDs is empty or
// lists t.ID, and CRC32 is empty or lists t.CRC32.
func matches(f content.CheatFilter, t Target) bool {
	if len(f.IDs) > 0 && !slices.Contains(f.IDs, t.ID) {
		return false
	}
	if len(f.CRC32) > 0 && !slices.ContainsFunc(f.CRC32, func(c string) bool { return strings.EqualFold(c, t.CRC32) }) {
		return false
	}
	return true
}

// compareNames orders names without regard to case
func compareNames(a, b string) int {
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}
