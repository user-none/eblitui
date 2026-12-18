// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package gamecheats loads a game's cheats: the database cheats from the
// emulator's cheats source and the custom cheats from its settings file.
// Both the Cheats page and the cheat engine use it, so they agree on
// which cheats exist and which are on.
package gamecheats

import (
	"slices"
	"strings"

	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/metadata"
	"github.com/user-none/eblitui/desktop/storage"
)

// Custom is a custom cheat with its parse result. Cheat is set, with the
// entry's name, when Err is nil.
type Custom struct {
	storage.CustomCheat
	Cheat cheats.Cheat
	Err   error
}

// Set is a game's cheats
type Set struct {
	Database []cheats.Cheat // cheats from the emulator's source that can be applied
	Custom   []Custom       // custom cheats in settings order
	// Master is the game's master code when its cheats source marks it
	// required and it can be applied, nil otherwise. It is not listed;
	// Applied adds it in front of enabled cheats that change ROM.
	Master *cheats.Cheat
}

// Target is the file a game's database cheats are chosen for: the entry
// key, which names the cheats source entry, and the game ID and CRC-32 of
// the cartridge or disc. ID and CRC32 are empty when the row has none.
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

// DatabaseCheatsAllowed reports whether database cheats apply to a build
// whose releases, from metadata.ReleasesByCRC, are releases: true when
// there are none (a translation or a dump the metadata does not list), or
// when any of them is the finished game. A build only in pre-production
// releases (demo, sample, beta, alpha, proto) gets none. Any distribution
// is allowed; the cheat sets name the builds each cheat applies to.
func DatabaseCheatsAllowed(releases []content.Release) bool {
	if len(releases) == 0 {
		return true
	}
	for _, r := range releases {
		if r.Content == content.ContentFinal {
			return true
		}
	}
	return false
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

// specificity ranks a matching filter: 2 with a CRC-32 list, 1 with only
// an ID list, 0 with neither.
func specificity(f content.CheatFilter) int {
	switch {
	case len(f.CRC32) > 0:
		return 2
	case len(f.IDs) > 0:
		return 1
	}
	return 0
}

// masterFor returns the master code entry for t: the most specific entry
// that matches it (a CRC-32 list over an ID list over no filter), the
// first in file order on a tie. ok is false when none matches.
func masterFor(codes []content.MasterCode, t Target) (content.MasterCode, bool) {
	best := -1
	for i, m := range codes {
		if !matches(m.CheatFilter, t) {
			continue
		}
		if best < 0 || specificity(m.CheatFilter) > specificity(codes[best].CheatFilter) {
			best = i
		}
	}
	if best < 0 {
		return content.MasterCode{}, false
	}
	return codes[best], true
}

// databaseList returns the cheats of every set that matches t, Game Genie
// and Action Replay lists together, sorted by name and then code so the
// order does not depend on which sets matched.
func databaseList(gc content.GameCheats, t Target) []content.GameCheat {
	var out []content.GameCheat
	for _, s := range gc.Sets {
		if !matches(s.CheatFilter, t) {
			continue
		}
		out = append(out, s.GameGenie...)
		out = append(out, s.ActionReplay...)
	}
	slices.SortStableFunc(out, func(a, b content.GameCheat) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Code, b.Code)
	})
	return out
}

// Load gets the database cheats for the build t from provider and parses
// the custom cheats in settings. md is the game's metadata (the zero value
// when it has none): a build that it lists only in pre-production releases
// gets no database cheats (see DatabaseCheatsAllowed). sys and bigEndian
// are the core's cheat system and memory byte order, and spaces the
// address spaces the core can access. A nil provider, or one with no entry
// for the game, means the game has no database cheats.
func Load(t Target, md content.GameMetadata, provider content.CheatsSource, settings *storage.GameSettingsFile, sys cheats.System, bigEndian bool, spaces cheats.Spaces) Set {
	var s Set
	if provider != nil && DatabaseCheatsAllowed(metadata.ReleasesByCRC(md, t.CRC32, t.Disc)) {
		if gc, ok := provider.GameCheats(t.Key); ok {
			s.Database = ParseDatabase(databaseList(gc, t), sys, bigEndian, spaces)
			if m, ok := masterFor(gc.MasterCodes, t); ok && m.Required {
				s.Master = parseMaster(m.Code, sys, bigEndian, spaces)
			}
		}
	}
	s.Custom = ParseCustom(settings.Cheats.Custom, sys, bigEndian, spaces)
	return s
}

// ParseDatabase parses the cheats in order, keeping those that
// can be applied. Entries whose code does not parse, or that have an op in
// an address space not in spaces, are left out.
func ParseDatabase(list []content.GameCheat, sys cheats.System, bigEndian bool, spaces cheats.Spaces) []cheats.Cheat {
	var out []cheats.Cheat
	for _, e := range list {
		c, err := cheats.ParseCode(e.Code, sys, bigEndian)
		if err != nil || cheats.CheckSpaces(c, spaces) != nil {
			continue
		}
		c.Name = e.Name
		out = append(out, c)
	}
	return out
}

// parseMaster parses a required master code, returning nil when it is
// empty, does not parse, or has an op in an address space not in spaces.
func parseMaster(code string, sys cheats.System, bigEndian bool, spaces cheats.Spaces) *cheats.Cheat {
	if code == "" {
		return nil
	}
	c, err := cheats.ParseCode(code, sys, bigEndian)
	if err != nil || cheats.CheckSpaces(c, spaces) != nil {
		return nil
	}
	c.Name = "Master code"
	return &c
}

// ParseCustom parses custom cheats. A cheat with an op in an address space
// not in spaces gets cheats.ErrNotSupported.
func ParseCustom(list []storage.CustomCheat, sys cheats.System, bigEndian bool, spaces cheats.Spaces) []Custom {
	out := make([]Custom, len(list))
	for i, e := range list {
		c, err := cheats.ParseCode(e.Code, sys, bigEndian)
		if err == nil {
			err = cheats.CheckSpaces(c, spaces)
		}
		c.Name = e.Name
		out[i] = Custom{CustomCheat: e, Cheat: c, Err: err}
	}
	return out
}

// Enabled returns the cheats that are on, custom cheats first, each ID
// once
func (s Set) Enabled(settings *storage.GameSettingsFile) []cheats.Cheat {
	var out []cheats.Cheat
	seen := make(map[string]bool)
	add := func(c cheats.Cheat) {
		if !seen[c.ID] && settings.CheatEnabled(c.ID) {
			seen[c.ID] = true
			out = append(out, c)
		}
	}
	for _, c := range s.Custom {
		if c.Err == nil {
			add(c.Cheat)
		}
	}
	for _, c := range s.Database {
		add(c)
	}
	return out
}

// Applied returns the cheats to apply for the enabled ones: the master
// code first when the set has one and any enabled cheat changes ROM, then
// the enabled cheats.
func (s Set) Applied(enabled []cheats.Cheat) []cheats.Cheat {
	if s.Master == nil || !slices.ContainsFunc(enabled, changesROM) {
		return enabled
	}
	return append([]cheats.Cheat{*s.Master}, enabled...)
}

// changesROM reports whether any of c's ops is in ROM.
func changesROM(c cheats.Cheat) bool {
	return slices.ContainsFunc(c.Ops, func(op cheats.Op) bool { return op.Space == cheats.SpaceROM })
}

// NameOfID returns the name of the cheat with the given ID. The custom
// cheat at index skip is not considered; pass -1 to consider them all. ok
// is false when no cheat has the ID.
func (s Set) NameOfID(id string, skip int) (name string, ok bool) {
	for i, c := range s.Custom {
		if i != skip && c.Err == nil && c.Cheat.ID == id {
			return c.Name, true
		}
	}
	for _, c := range s.Database {
		if c.ID == id {
			return c.Name, true
		}
	}
	return "", false
}
