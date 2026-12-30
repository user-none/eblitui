// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package metadata

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/region"
	"github.com/user-none/eblitui/desktop/storage"
)

// MetadataManager holds the emulator's game metadata.
type MetadataManager struct {
	games map[string]content.GameMetadata
	ids   map[string]string // game ID -> key of the title listing it as its own
}

// NewMetadataManager creates a metadata manager over games, every title's
// metadata keyed by game key, which it takes ownership of. The maps are
// read-only afterwards, so lookups are safe from any goroutine.
func NewMetadataManager(games map[string]content.GameMetadata) *MetadataManager {
	m := &MetadataManager{games: games, ids: map[string]string{}}
	for key, md := range m.games {
		for _, r := range md.Releases {
			if id := ownID(r); id != "" && id != key {
				m.ids[id] = key
			}
		}
	}
	return m
}

// ownID returns the game ID, in library key form, of a release whose ID
// belongs to the title listing it, or "" when r has no ID or its ID is
// another game's (reused), shared (placeholder) or not usable (none): a
// product of the finished game (no IDUse), a build with its own ID or a
// build carrying one of the title's retail IDs.
func ownID(r content.Release) string {
	switch r.IDUse {
	case "", content.IDUseOwn, content.IDUseRetail:
		return storage.CleanGameKey(r.ID)
	}
	return ""
}

// released reports whether md has a release of the finished game.
func released(md content.GameMetadata) bool {
	for _, r := range md.Releases {
		if r.Content == content.ContentFinal {
			return true
		}
	}
	return false
}

// Game returns the metadata for a game key, or for a game ID a title lists
// as its own (see ownID), and true, or false when the emulator has no
// entry for it.
func (m *MetadataManager) Game(gameID string) (content.GameMetadata, bool) {
	if g, ok := m.games[gameID]; ok {
		return g, true
	}
	if key, ok := m.ids[gameID]; ok {
		g, ok := m.games[key]
		return g, ok
	}
	return content.GameMetadata{}, false
}

// Title returns the title to show for a library entry: the metadata title,
// followed by its build type in parentheses (see BuildType) when there is
// one, else the entry's file name without its extension and parenthesized
// tags.
func (m *MetadataManager) Title(game *storage.GameEntry) string {
	if g, ok := m.games[game.GameID]; ok && g.Title != "" {
		if t := BuildType(g, game); t != "" {
			return g.Title + " (" + t + ")"
		}
		return g.Title
	}
	return FallbackName(game)
}

// BuildType returns the build type to show for a library entry with
// metadata md: for a game that was never released (no release of the
// finished game), the build type of its first release; for an entry
// holding only builds grouped into it (each file's game ID is an own-ID
// release md lists), the type of those builds that is listed first among
// the entry's files; otherwise "".
func BuildType(md content.GameMetadata, game *storage.GameEntry) string {
	if len(md.Releases) > 0 && !released(md) {
		return content.BuildType(md.Releases[0].Content)
	}
	types := make(map[string]string, len(md.Releases))
	for _, r := range md.Releases {
		if r.IDUse == content.IDUseOwn && r.ID != "" {
			types[storage.CleanGameKey(r.ID)] = content.BuildType(r.Content)
		}
	}
	best := ""
	ids := game.FileIDs()
	for _, id := range ids {
		t, ok := types[id]
		if id == game.GameID || !ok {
			return ""
		}
		if best == "" || storage.TypeRank(t) < storage.TypeRank(best) {
			best = t
		}
	}
	return best
}

// CartLabel returns the label of the cartridge with whole-file CRC-32 crc
// among md's releases and true, or false when md lists no media with that
// CRC-32. The label is the release label, then " - " and the revision
// unless it is "Original", then the release regions in parentheses, then
// the media variant in parentheses when it has one: "Retail (World)",
// "Retail - Rev A (USA, Europe) (Alt)".
func CartLabel(md content.GameMetadata, crc string) (string, bool) {
	if crc == "" {
		return "", false
	}
	for _, r := range md.Releases {
		for _, media := range r.Media {
			if !strings.EqualFold(media.CRC32, crc) {
				continue
			}
			label := r.Label
			if r.Revision != "" && r.Revision != "Original" {
				label += " - " + r.Revision
			}
			if len(r.Regions) > 0 {
				label += " (" + region.MetadataNames(r.Regions) + ")"
			}
			if media.Variant != "" {
				label += " (" + media.Variant + ")"
			}
			return label, true
		}
	}
	return "", false
}

// discTiers are the releases a disc row's label is looked for in, in
// order: retail releases of the finished game, any release of the
// finished game, any release
var discTiers = []func(content.Release) bool{
	func(r content.Release) bool {
		return r.Content == content.ContentFinal && r.Distribution == content.DistributionRetail
	},
	func(r content.Release) bool { return r.Content == content.ContentFinal },
	func(content.Release) bool { return true },
}

// DiscLabel returns the label of a disc row and true, found the way
// CartLabel finds a cartridge's: by crc, the CRC-32 of the disc's data
// (every track's raw sectors, the whole disc as one image), among the
// whole-disc CRC-32s of md's media, the releases in discTiers order. The
// label is the release label, " - " and the revision unless it is
// "Original", the release regions in parentheses, "(Disc n)" when the
// release has more than one disc (the media's disc number, else disc),
// then the media variant in parentheses when it has one: "Retail - 1.002
// (Japan)", "Retail (USA) (Disc 2)". The same disc in several products,
// such as a retail and a not-for-sale release, takes the first. ok is
// false when crc is empty or md lists no media with it, such as a
// translation, a modified or unknown dump, or a disc not hashed; the row
// then shows its file name.
func DiscLabel(md content.GameMetadata, crc string, disc int) (string, bool) {
	for _, keep := range discTiers {
		for _, r := range md.Releases {
			if !keep(r) {
				continue
			}
			m, ok := r.Disc(crc, disc)
			if !ok {
				continue
			}
			label := r.Label
			if r.Revision != "" && r.Revision != "Original" {
				label += " - " + r.Revision
			}
			if len(r.Regions) > 0 {
				label += " (" + region.MetadataNames(r.Regions) + ")"
			}
			if r.DiscCount > 1 && m.DiscNumber > 0 {
				label += fmt.Sprintf(" (Disc %d)", m.DiscNumber)
			}
			if m.Variant != "" {
				label += " (" + m.Variant + ")"
			}
			return label, true
		}
	}
	return "", false
}

// DiscRowLabel returns the text for a disc of a library entry with metadata
// md: its release (see DiscLabel), else its file name, which keeps the tags of
// an unknown dump, a translation or a disc not hashed, else its number.
func DiscRowLabel(md content.GameMetadata, d storage.GameDisc) string {
	if label, ok := DiscLabel(md, d.CRC32, d.Index+1); ok {
		return label
	}
	if d.Name != "" {
		return d.Name
	}
	return fmt.Sprintf("Disc %d", d.Index+1)
}

// Grouping returns the grouping of game IDs the metadata gives:
//   - each own-ID pre-production release is grouped into the entry of the
//     title listing it, with its build type and regions;
//   - each ID of a product of the finished game into the title's entry,
//     with its place among the title's IDs in release order and its
//     regions;
//   - each build carrying one of the title's retail IDs into the title's
//     entry;
//   - each reused-ID pre-production release's and each placeholder-ID
//     release's media CRC-32s (a cartridge's whole-file CRC-32, a disc's
//     whole-disc CRC-32) place those files in the title's entry;
//   - each listed cartridge CRC-32 sorts by its release: build type,
//     distribution, regions, place of its ID among the title's product
//     IDs (for a product of the finished game) and position among the
//     title's media.
//
// IDs are in library key form.
func (m *MetadataManager) Grouping() storage.Grouping {
	g := storage.Grouping{
		Targets:    map[string]string{},
		Types:      map[string]string{},
		Regions:    map[string][]string{},
		Revisions:  map[string]int{},
		CRCTargets: map[string]map[string]string{},
		CartOrders: map[string]storage.CartOrder{},
	}
	for key, md := range m.games {
		revisions := 0
		for _, r := range md.Releases {
			id := storage.CleanGameKey(r.ID)
			if id == "" || id == key {
				continue
			}
			switch r.IDUse {
			case content.IDUseOwn:
				g.Targets[id] = key
				g.Types[id] = content.BuildType(r.Content)
				g.Regions[id] = append(g.Regions[id], r.Regions...)
			case content.IDUseReused, content.IDUsePlaceholder:
				for _, media := range r.Media {
					crc := strings.ToLower(mediaCRC(media))
					if crc == "" {
						continue
					}
					if g.CRCTargets[id] == nil {
						g.CRCTargets[id] = map[string]string{}
					}
					g.CRCTargets[id][crc] = key
				}
			case "":
				if _, ok := g.Revisions[id]; !ok {
					revisions++
					g.Revisions[id] = revisions
				}
				g.Targets[id] = key
				g.Regions[id] = append(g.Regions[id], r.Regions...)
			case content.IDUseRetail:
				g.Targets[id] = key
			}
		}
		position := 0
		for _, r := range md.Releases {
			revision := 0
			if id := storage.CleanGameKey(r.ID); r.IDUse == "" && id != "" && id != key {
				revision = g.Revisions[id]
			}
			for _, media := range r.Media {
				crc := strings.ToLower(media.CRC32)
				if crc == "" {
					continue
				}
				g.CartOrders[crc] = storage.CartOrder{
					Type:         content.BuildType(r.Content),
					Distribution: r.Distribution,
					Regions:      r.Regions,
					Revision:     revision,
					Position:     position,
				}
				position++
			}
		}
	}
	return g
}

// mediaCRC returns the CRC-32 that identifies a medium's file: the
// whole-file CRC-32 of a cartridge, else the whole-disc CRC-32 of a disc,
// "" when the metadata lists neither.
func mediaCRC(media content.Media) string {
	if media.CRC32 != "" {
		return media.CRC32
	}
	if media.Total != nil {
		return media.Total.CRC32
	}
	return ""
}

// Info returns the keys a library entry is sorted and searched by: its
// title and its supported region codes in the order of its metadata
// regions, none when the core has no metadata for it.
func (m *MetadataManager) Info(game *storage.GameEntry) storage.GameKeys {
	k := storage.GameKeys{Title: m.Title(game)}
	if g, ok := m.games[game.GameID]; ok {
		k.Regions = region.Codes(Regions(g))
	}
	return k
}

// FallbackName returns a name for a library entry without metadata: the
// file name of its first disc, or of its first cartridge file, without the
// extension and anything from the first " (" on. Returns "" when the entry
// has no file.
func FallbackName(game *storage.GameEntry) string {
	var file string
	switch {
	case len(game.Discs) > 0:
		file = game.Discs[0].File
	case len(game.Carts) > 0:
		file = game.Carts[0].File
	}
	if file == "" {
		return ""
	}
	name := filepath.Base(file)
	name = strings.TrimSuffix(name, filepath.Ext(name))
	if idx := strings.Index(name, " ("); idx > 0 {
		name = strings.TrimSpace(name[:idx])
	}
	return name
}

var monthNames = [...]string{"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December"}

// FirstReleaseDate returns the earliest date the title came out in a
// supported region (see region.Code): from the dates of its sales releases
// of the finished game (retail, edition, bundle), else of any release of
// the finished game, else of any release. Dates in other regions are
// ignored. A partial date sorts after the full dates it could be, so 1991
// comes after 1991-05-03 and 1991-05 after 1991-05-03. Returns "" when no
// release has a date in a supported region.
func FirstReleaseDate(md content.GameMetadata) string {
	for _, keep := range releaseTiers {
		if d := earliestDate(md.Releases, keep); d != "" {
			return d
		}
	}
	return ""
}

// releaseTiers are the releases a title-wide value is taken from, in order
// of preference: the sales releases of the finished game (retail, edition,
// bundle), any release of the finished game, any release
var releaseTiers = []func(content.Release) bool{
	func(r content.Release) bool {
		if r.Content != content.ContentFinal {
			return false
		}
		switch r.Distribution {
		case content.DistributionRetail, content.DistributionEdition, content.DistributionBundle:
			return true
		}
		return false
	},
	func(r content.Release) bool { return r.Content == content.ContentFinal },
	func(content.Release) bool { return true },
}

// supportedRegion reports whether a metadata region code is a supported
// region or region.World, which stands for all of them
func supportedRegion(code string) bool {
	return code == region.World || region.Code(code) != ""
}

// Regions returns the title's regions, metadata region codes in release
// order, each once: those of the first release tier (see releaseTiers)
// that reaches a supported region, else of the first tier with any
// region. region.World becomes the supported regions, region.All.
func Regions(md content.GameMetadata) []string {
	var fallback []string
	for _, keep := range releaseTiers {
		var out []string
		supported := false
		for _, r := range md.Releases {
			if !keep(r) {
				continue
			}
			for _, c := range r.Regions {
				codes := []string{c}
				if c == region.World {
					codes = region.All
				}
				for _, x := range codes {
					if !slices.Contains(out, x) {
						out = append(out, x)
					}
				}
				supported = supported || supportedRegion(c)
			}
		}
		if supported {
			return out
		}
		if fallback == nil {
			fallback = out
		}
	}
	return fallback
}

// PublisherNames returns the title's publishers, each once, in the order
// of its supported regions (see Regions): for each region, the publishers
// the first release tier with one there names for that region or for
// region.World.
func PublisherNames(md content.GameMetadata) []string {
	var names []string
	for _, code := range region.Codes(Regions(md)) {
		for _, keep := range releaseTiers {
			found := false
			for _, r := range md.Releases {
				if !keep(r) {
					continue
				}
				for _, p := range r.Publishers {
					if p.Region != region.World && region.Code(p.Region) != code {
						continue
					}
					found = true
					if !slices.Contains(names, p.Name) {
						names = append(names, p.Name)
					}
				}
			}
			if found {
				break
			}
		}
	}
	return names
}

// JapaneseTitle returns the title in Japanese script: the "ja" title of a
// Japanese release, the first release tier first, or "" when none has one
func JapaneseTitle(md content.GameMetadata) string {
	for _, keep := range releaseTiers {
		for _, r := range md.Releases {
			if !keep(r) {
				continue
			}
			for _, t := range r.Titles {
				if t.Region == region.JP && t.Language == "ja" && t.Title != "" {
					return t.Title
				}
			}
		}
	}
	return ""
}

// OverviewText returns the English text that describes the title: its
// written overview, else the English back of box text of a USA release,
// else of a European release, else of a Japanese release (a
// translation), the first release tier first in each region. Returns ""
// when there is none.
func OverviewText(md content.GameMetadata) string {
	if md.Overview != "" {
		return md.Overview
	}
	for _, code := range region.All {
		for _, keep := range releaseTiers {
			for _, r := range md.Releases {
				if !keep(r) {
					continue
				}
				for _, b := range r.BoxText {
					if b.Language == "en" && b.Text != "" && region.Code(b.Region) == code {
						return b.Text
					}
				}
			}
		}
	}
	return ""
}

// earliestDate returns the earliest date in a supported region (or
// region.World) of the releases keep accepts, or "" when there is none
func earliestDate(rs []content.Release, keep func(content.Release) bool) string {
	best, bestKey := "", ""
	for _, r := range rs {
		if !keep(r) {
			continue
		}
		for _, rd := range r.ReleaseDates {
			if rd.Date == "" || !supportedRegion(rd.Region) {
				continue
			}
			if k := dateSortKey(rd.Date); best == "" || k < bestKey {
				best, bestKey = rd.Date, k
			}
		}
	}
	return best
}

// dateSortKey returns a key that orders metadata dates, filling the
// unknown month and day of YYYY and YYYY-MM with 99 so a partial date
// sorts after every full date it could be
func dateSortKey(date string) string {
	switch len(date) {
	case 4:
		return date + "-99-99"
	case 7:
		return date + "-99"
	}
	return date
}

// FormatReleaseDate formats a metadata release date for display:
// YYYY-MM-DD and YYYY-MM become "Month YYYY" and YYYY is returned as is.
// Any other value is returned unchanged.
func FormatReleaseDate(date string) string {
	var y, mo, d int
	if n, _ := fmt.Sscanf(date, "%4d-%2d-%2d", &y, &mo, &d); n == 3 && len(date) == 10 && mo >= 1 && mo <= 12 {
		return fmt.Sprintf("%s %d", monthNames[mo-1], y)
	}
	if n, _ := fmt.Sscanf(date, "%4d-%2d", &y, &mo); n == 2 && len(date) == 7 && mo >= 1 && mo <= 12 {
		return fmt.Sprintf("%s %d", monthNames[mo-1], y)
	}
	return date
}
