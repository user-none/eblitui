// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/region"
)

// Grouping says which game IDs are grouped into another game's entry: a
// development build with its own ID that belongs to a released game, a
// revision released under its own ID (same base ID and regions), or the
// other IDs of an unreleased game with several IDs. It comes from the
// core's metadata; the library only applies it.
type Grouping struct {
	// Targets maps a grouped game ID to the key of the entry it is
	// grouped into.
	Targets map[string]string
	// Types maps a grouped build's game ID to its build type, one of
	// content.BuildTypes, used to order an entry's files. A grouped
	// revision has none.
	Types map[string]string
	// Regions maps a grouped game ID to its regions, metadata region
	// codes, used to order an entry's files.
	Regions map[string][]string
	// Revisions maps the game ID of a product of the finished game to its
	// place among the title's product IDs in release order, from 1, used
	// to list an entry's files oldest first.
	Revisions map[string]int
	// CRCTargets maps a game ID that another game's files reuse, or that
	// unrelated games share as a placeholder, to the CRC-32s (lower case
	// hex) of those files and the key of the entry each belongs in: the
	// whole-file CRC-32 of a cartridge, the whole-disc CRC-32 of a disc. A
	// file with the ID and one of the CRC-32s goes in that entry; any other
	// file with the ID is placed by Target.
	CRCTargets map[string]map[string]string
	// CartOrders maps the whole-file CRC-32 (lower case hex) of each
	// cartridge the metadata lists to where it sorts in its entry.
	CartOrders map[string]CartOrder
}

// CartOrder is where a cartridge the metadata lists by its CRC-32 sorts,
// from its release: Type is the build type, one of content.BuildTypes, or
// empty for a finished release; Distribution the release distribution,
// one of the content Distribution values or empty; Regions the release
// regions (metadata region codes); Revision the place of its ID among the
// title's product IDs (see Grouping.Revisions), 0 when it has none;
// Position its place among the title's media in metadata order.
type CartOrder struct {
	Type         string
	Distribution string
	Regions      []string
	Revision     int
	Position     int
}

// Target returns the key of the entry the files with game ID id belong
// in: the ID it is grouped into, or id itself.
func (g Grouping) Target(id string) string {
	if t, ok := g.Targets[id]; ok {
		return t
	}
	return id
}

// PlacedByCRC reports whether files with game ID id are placed by their
// CRC-32 (FileTarget) rather than by the ID alone.
func (g Grouping) PlacedByCRC(id string) bool {
	_, ok := g.CRCTargets[id]
	return ok
}

// FileTarget returns the key of the entry a file with game ID id and
// CRC-32 crc (lower case hex; whole file for a cartridge, whole disc for a
// disc) belongs in: the entry CRCTargets gives for them, else Target(id).
func (g Grouping) FileTarget(id, crc string) string {
	if t, ok := g.CRCTargets[id][crc]; ok {
		return t
	}
	return g.Target(id)
}

// fileID returns a row's own game ID, or entryKey when the row has none.
func fileID(id, entryKey string) string {
	if id == "" {
		return entryKey
	}
	return id
}

// FileID returns the game ID of the entry's file at index i of its discs
// (disc) or cartridges: the ID the file itself carries, which differs from
// the entry key for a build grouped into the entry. Saves and save states
// are kept under it. Returns the entry key when the index is out of range
// or the row has no ID.
func (g *GameEntry) FileID(disc bool, i int) string {
	switch {
	case disc && i >= 0 && i < len(g.Discs):
		return fileID(g.Discs[i].ID, g.GameID)
	case !disc && i >= 0 && i < len(g.Carts):
		return fileID(g.Carts[i].ID, g.GameID)
	}
	return g.GameID
}

// SelectedFileID returns the game ID of the entry's selected file: its
// selected disc when it has discs, otherwise its selected cartridge.
func (g *GameEntry) SelectedFileID() string {
	if len(g.Discs) > 0 {
		return g.FileID(true, g.SelectedDiscIndex())
	}
	return g.FileID(false, g.SelectedCartIndex())
}

// FileIDs returns the game IDs of all of the entry's files, in row order.
func (g *GameEntry) FileIDs() []string {
	ids := make([]string, 0, len(g.Discs)+len(g.Carts))
	for _, d := range g.Discs {
		ids = append(ids, fileID(d.ID, g.GameID))
	}
	for _, c := range g.Carts {
		ids = append(ids, fileID(c.ID, g.GameID))
	}
	return ids
}

// TypeRank returns where a build type sorts among an entry's files: 0 for
// a retail file (no type), then the position of buildType in
// content.BuildTypes plus one. An unknown type sorts after the known ones.
func TypeRank(buildType string) int {
	if buildType == "" {
		return 0
	}
	if i := slices.Index(content.BuildTypes, buildType); i >= 0 {
		return i + 1
	}
	return len(content.BuildTypes) + 1
}

// distributionOrder is the order finished releases sort in by
// distribution: the original retail release first, then the releases
// closest to it.
var distributionOrder = []string{
	content.DistributionRetail,
	content.DistributionEdition,
	content.DistributionBundle,
	content.DistributionNotForSale,
	content.DistributionRerelease,
	content.DistributionCompilation,
	content.DistributionChannel,
}

// DistributionRank returns where a finished release with distribution
// sorts among an entry's files: its position in distributionOrder, after
// them when it is empty or unknown.
func DistributionRank(distribution string) int {
	if i := slices.Index(distributionOrder, distribution); i >= 0 {
		return i
	}
	return len(distributionOrder)
}

// RegionRank returns where a file with regions (metadata region codes)
// sorts by region: the position in region.All of its first supported
// region (USA, then Europe, then Japan), then region.World, then a file
// with neither.
func RegionRank(regions []string) int {
	best := len(region.All) + 1
	for _, c := range region.Codes(regions) {
		best = min(best, slices.Index(region.All, c))
	}
	if best > len(region.All) && slices.Contains(regions, region.World) {
		best = len(region.All)
	}
	return best
}

// nameRegions returns the regions, as metadata region codes, in a file
// name's first parenthesized tag that names any ("Game (USA, Europe)
// (Beta)" gives "us", "eu"), or none. Only World and the supported
// regions count.
func nameRegions(name string) []string {
	for _, m := range tagPattern.FindAllStringSubmatch(name, -1) {
		var found []string
		for _, n := range strings.Split(m[1], ",") {
			c := region.FromName(strings.TrimSpace(n))
			if c == region.World || region.Code(c) != "" {
				found = append(found, c)
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}

// tagPattern matches a parenthesized tag in a file name
var tagPattern = regexp.MustCompile(`\(([^()]*)\)`)

// rowOrder is where an entry's file sorts, compared in field order
type rowOrder struct {
	rank     int // TypeRank: finished game first, then by build type
	dist     int // DistributionRank of a listed finished release, else 0
	region   int // RegionRank
	revision int // place among the title's product IDs: oldest first
	position int // place among the title's media; unlisted files after listed ones
}

// less reports whether o sorts before p, or false and done false when they
// sort the same
func (o rowOrder) less(p rowOrder) (less, done bool) {
	switch {
	case o.rank != p.rank:
		return o.rank < p.rank, true
	case o.dist != p.dist:
		return o.dist < p.dist, true
	case o.region != p.region:
		return o.region < p.region, true
	case o.revision != p.revision:
		return o.revision < p.revision, true
	case o.position != p.position:
		return o.position < p.position, true
	}
	return false, false
}

// orderOf returns where an entry's file sorts. A cartridge whose CRC-32 crc
// the metadata lists sorts by its release (g.CartOrders), a finished
// release by its distribution before its region. Otherwise a
// grouped file takes its build type, regions and revision from g; any
// other file's build type and regions come from the tags in its name
// ("(Beta", "(Proto 2)", "(USA, Europe)"), as a best effort: a file
// named without them sorts as retail with no region. A file the metadata
// does not list sorts after the listed files it otherwise ties with.
func orderOf(id, entryKey, name, crc string, g Grouping) rowOrder {
	if c, ok := g.CartOrders[crc]; ok && crc != "" {
		o := rowOrder{rank: TypeRank(c.Type), region: RegionRank(c.Regions), revision: c.Revision, position: c.Position}
		if c.Type == "" {
			o.dist = DistributionRank(c.Distribution)
		}
		return o
	}
	id = fileID(id, entryKey)
	o := rowOrder{rank: -1, position: math.MaxInt}
	if id != entryKey {
		if t, ok := g.Types[id]; ok {
			o.rank = TypeRank(t)
		}
		o.revision = g.Revisions[id]
	}
	if o.rank < 0 {
		o.rank = 0
		for _, t := range content.BuildTypes {
			if strings.Contains(name, "("+t) {
				o.rank = TypeRank(t)
				break
			}
		}
	}
	regions, ok := g.Regions[id]
	if !ok || id == entryKey {
		regions = nameRegions(name)
	}
	o.region = RegionRank(regions)
	return o
}

// CartLess returns the order of an entry's cartridge rows, the file most
// likely to be played first: the finished game before builds by build
// type, then a listed finished release by distribution (DistributionRank),
// then by region (USA, Europe, Japan, World), then the title's product IDs
// oldest first, then in metadata order, then by name.
func CartLess(entryKey string, g Grouping) func(a, b GameCart) bool {
	return func(a, b GameCart) bool {
		oa := orderOf(a.ID, entryKey, a.Name(), a.CRC32, g)
		ob := orderOf(b.ID, entryKey, b.Name(), b.CRC32, g)
		if less, done := oa.less(ob); done {
			return less
		}
		return a.Name() < b.Name()
	}
}

// DiscLess returns the order of an entry's disc rows in the same way as
// CartLess, then by disc number, so a game's own discs come before a
// grouped demo's.
func DiscLess(entryKey string, g Grouping) func(a, b GameDisc) bool {
	return func(a, b GameDisc) bool {
		oa := orderOf(a.ID, entryKey, a.Name, "", g)
		ob := orderOf(b.ID, entryKey, b.Name, "", g)
		if less, done := oa.less(ob); done {
			return less
		}
		return a.Index < b.Index
	}
}

// sortRows orders rows with less, keeping sel on the same row; a sel out
// of range selects the first row after sorting.
func sortRows[T any](rows []T, sel int, less func(a, b T) bool) ([]T, int) {
	if len(rows) == 0 {
		return rows, 0
	}
	if sel < 0 || sel >= len(rows) {
		sel = -1
	}
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool { return less(rows[idx[i]], rows[idx[j]]) })
	out := make([]T, len(rows))
	newSel := 0
	for i, from := range idx {
		out[i] = rows[from]
		if from == sel {
			newSel = i
		}
	}
	return out, newSel
}

// SortFiles orders the entry's disc and cartridge rows, keeping the
// selected disc and cartridge on the same file.
func (g *GameEntry) SortFiles(grouping Grouping) {
	g.Discs, g.SelectedDisc = sortRows(g.Discs, g.SelectedDisc, DiscLess(g.GameID, grouping))
	g.Carts, g.SelectedCart = sortRows(g.Carts, g.SelectedCart, CartLess(g.GameID, grouping))
}

// MergeUserData adds src's user data to dst: play time is added, last
// played is the later one, added is the earlier one that is set, and
// favorite is kept if either has it.
func MergeUserData(dst, src *GameEntry) {
	dst.PlayTimeSeconds += src.PlayTimeSeconds
	dst.LastPlayed = max(dst.LastPlayed, src.LastPlayed)
	if src.Added != 0 && (dst.Added == 0 || src.Added < dst.Added) {
		dst.Added = src.Added
	}
	dst.Favorite = dst.Favorite || src.Favorite
}

// RemoveMisgrouped is the Clean Library step for grouping that changed
// after files were scanned: a file listed in more than one entry is
// removed from the entries it does not belong in by grouping, when it is
// also listed in the entry it belongs in (for a file placed by its CRC-32,
// the entry Grouping.FileTarget gives; otherwise the entry its game ID is
// grouped into, else the entry of its game ID). An entry left with
// no file is deleted and its user data merged into the entry the file
// belongs in. Files listed once are left alone. Returns the number of
// entries changed or deleted.
func (lib *Library) RemoveMisgrouped(grouping Grouping) int {
	lib.mu.Lock()
	n := removeMisgrouped(lib.data.Games, grouping)
	lib.mu.Unlock()
	if n > 0 {
		lib.changed()
	}
	return n
}

// removeMisgrouped is RemoveMisgrouped on games.
func removeMisgrouped(games map[string]*GameEntry, grouping Grouping) int {
	holders := make(map[string][]string) // file -> keys of the entries listing it
	crcs := make(map[string]string)      // file -> its CRC-32 from any row that has it
	for key, game := range games {
		for _, c := range game.Carts {
			holders[c.File] = append(holders[c.File], key)
			if c.CRC32 != "" {
				crcs[c.File] = c.CRC32
			}
		}
		for _, d := range game.Discs {
			holders[d.File] = append(holders[d.File], key)
			if d.CRC32 != "" {
				crcs[d.File] = d.CRC32
			}
		}
	}

	// wrong reports whether the row for file with game ID id belongs in
	// another entry than key that lists it too. A file placed by its CRC-32
	// is judged only when a row of the file has the CRC-32.
	wrong := func(key, file, id string) (string, bool) {
		keys := holders[file]
		if len(keys) < 2 {
			return "", false
		}
		id = fileID(id, key)
		target := grouping.Target(id)
		if grouping.PlacedByCRC(id) {
			crc, ok := crcs[file]
			if !ok {
				return "", false
			}
			target = grouping.FileTarget(id, crc)
		}
		return target, target != key && slices.Contains(keys, target)
	}

	changed := make(map[string]bool)
	keys := make([]string, 0, len(games))
	for key := range games {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		game := games[key]
		var into string
		dropCarts := make([]bool, len(game.Carts))
		dropDiscs := make([]bool, len(game.Discs))
		drop := false
		for i, c := range game.Carts {
			if t, ok := wrong(key, c.File, c.ID); ok {
				dropCarts[i], drop, into = true, true, t
			}
		}
		for i, d := range game.Discs {
			if t, ok := wrong(key, d.File, d.ID); ok {
				dropDiscs[i], drop, into = true, true, t
			}
		}
		if !drop {
			continue
		}
		game.Carts, game.SelectedCart = removeRows(game.Carts, game.SelectedCartIndex(), dropCarts)
		game.Discs, game.SelectedDisc = removeRows(game.Discs, game.SelectedDiscIndex(), dropDiscs)
		changed[key] = true
		if len(game.Carts) == 0 && len(game.Discs) == 0 {
			if dst := games[into]; dst != nil {
				MergeUserData(dst, game)
			}
			delete(games, key)
		}
	}
	return len(changed)
}
