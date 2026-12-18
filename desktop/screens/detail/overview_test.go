// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/go-rcheevos"
)

func TestRegionText(t *testing.T) {
	for _, tc := range []struct {
		regions []string
		want    string
	}{
		{[]string{"us"}, "USA"},
		{[]string{"eu", "us"}, "Europe, USA"},
		{[]string{"eu", "de", "fr"}, "Europe"},
		{[]string{"de", "fr"}, "Europe"},
		{[]string{"us", "br", "eu", "kr"}, "USA, Europe"},
		{[]string{"jp", "us", "eu"}, "Japan, USA, Europe"},
		{[]string{"jp", "xx"}, "Japan"},
		{[]string{"kr"}, "Unknown"},
		{[]string{"xx"}, "Unknown"},
		{[]string{"USA"}, "Unknown"},
		{nil, "Unknown"},
	} {
		if got := regionText(tc.regions); got != tc.want {
			t.Errorf("regionText(%v) = %q, want %q", tc.regions, got, tc.want)
		}
	}
}

func TestOverviewFinishLoadDropsRetiredLookup(t *testing.T) {
	cb := &fakeCallback{}
	o := NewOverviewSection(cb, storage.DefaultLibrary(), nil, 0, false, func() int { return 800 })

	// Each SetGame retires the lookups started before it
	o.SetGame(&storage.GameEntry{GameID: "A"}, storage.FileStatus{})
	staleGen := o.loadGen
	o.SetGame(&storage.GameEntry{GameID: "B"}, storage.FileStatus{})
	o.achLoading = true

	o.finishLoad(staleGen, true, &rcheevos.UserProgressEntry{NumAchievements: 5}, nil)
	if o.achFound || o.achProgress != nil || !o.achLoading || cb.rebuilds != 0 {
		t.Errorf("retired lookup stored its result: found %v progress %v loading %v rebuilds %d",
			o.achFound, o.achProgress, o.achLoading, cb.rebuilds)
	}

	o.finishLoad(o.loadGen, true, &rcheevos.UserProgressEntry{NumAchievements: 5}, nil)
	if !o.achFound || o.achProgress == nil || o.achLoading || cb.rebuilds != 1 {
		t.Errorf("current lookup not stored: found %v progress %v loading %v rebuilds %d",
			o.achFound, o.achProgress, o.achLoading, cb.rebuilds)
	}

	wantErr := errors.New("open failed")
	o.finishLoad(o.loadGen, false, nil, wantErr)
	if o.achLoadErr != wantErr || o.achFound || o.achProgress != nil || cb.rebuilds != 2 {
		t.Errorf("error not stored: err %v found %v rebuilds %d", o.achLoadErr, o.achFound, cb.rebuilds)
	}
}

func TestOverviewSetGameWithoutManager(t *testing.T) {
	o := NewOverviewSection(&fakeCallback{}, storage.DefaultLibrary(), nil, 0, false, func() int { return 800 })
	o.achLoading = true
	o.achFound = true

	o.SetGame(&storage.GameEntry{GameID: "A", Discs: []storage.GameDisc{{File: "a.cue"}}}, storage.FileStatus{})

	// No manager: state is reset and no lookup starts
	if o.achLoading || o.achFound || o.loadGen != 1 {
		t.Errorf("loading %v found %v gen %d, want reset with generation 1", o.achLoading, o.achFound, o.loadGen)
	}
}

func TestPlayersText(t *testing.T) {
	tests := []struct {
		max  int
		coop bool
		want string
	}{
		{0, false, ""},
		{0, true, "Co-op"},
		{1, false, "1"},
		{2, false, "1-2"},
		{4, true, "1-4, co-op"},
	}
	for _, tt := range tests {
		if got := playersText(tt.max, tt.coop); got != tt.want {
			t.Errorf("playersText(%d, %v) = %q, want %q", tt.max, tt.coop, got, tt.want)
		}
	}
}

// overviewCallback is a callback for building the Overview page of a game
// without metadata
type overviewCallback struct {
	fakeCallback
	md *content.GameMetadata // metadata returned for every game, none when nil
}

func (c *overviewCallback) GameMetadata(string) (content.GameMetadata, bool) {
	if c.md == nil {
		return content.GameMetadata{}, false
	}
	return *c.md, true
}
func (c *overviewCallback) GameTitle(*storage.GameEntry) string { return "Game" }

// buildOverview builds the Overview page of game, with every file
// present, and returns the section and the focus manager it registered
// with
func buildOverview(t *testing.T, lib *storage.Library, game *storage.GameEntry) (*OverviewSection, *fakeFocus) {
	t.Helper()
	o := NewOverviewSection(&overviewCallback{}, lib, nil, 0, false, func() int { return 800 })
	status := storage.FileStatus{CartMissing: make([]bool, len(game.Carts)), DiscMissing: make([]bool, len(game.Discs))}
	if len(game.Carts) == 0 {
		status.CartMissing = nil
	}
	if len(game.Discs) == 0 {
		status.DiscMissing = nil
	}
	o.SetGame(game, status)
	focus := newFakeFocus()
	o.Build(focus)
	return o, focus
}

// TestOverviewSelectionReloadsAchievements tests that choosing a cartridge
// or disc row retires the lookup of the previously selected file and
// clears its progress, so the page shows the progress of the selected
// file.
func TestOverviewSelectionReloadsAchievements(t *testing.T) {
	tests := []struct {
		name string
		game *storage.GameEntry
		key  string
	}{
		{"cartridge", &storage.GameEntry{GameID: "g", Carts: []storage.GameCart{{File: "/roms/a.md"}, {File: "/roms/b.md"}}}, "cart-1"},
		{"disc", &storage.GameEntry{GameID: "g", Discs: []storage.GameDisc{{Index: 0, File: "/roms/d1.cue"}, {Index: 1, File: "/roms/d2.cue"}}}, "disc-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lib := storage.DefaultLibrary()
			lib.AddGame(*tt.game)
			o, focus := buildOverview(t, lib, tt.game)
			gen := o.loadGen
			o.achFound = true
			o.achProgress = &rcheevos.UserProgressEntry{NumAchievements: 5}

			pressButton(t, focus.targets[tt.key])
			if o.loadGen != gen+1 {
				t.Errorf("loadGen = %d, want %d", o.loadGen, gen+1)
			}
			if o.achFound || o.achProgress != nil {
				t.Errorf("found %v progress %v, want the previous file's progress cleared", o.achFound, o.achProgress)
			}
		})
	}
}

func TestOverviewGameID(t *testing.T) {
	tests := []struct {
		name        string
		productKeys bool
		game        *storage.GameEntry
		want        string
	}{
		{"selected cartridge's ID", true, &storage.GameEntry{GameID: "sonic-the-hedgehog", Carts: []storage.GameCart{{ID: "00001009-00"}, {ID: "G-4026-00"}}, SelectedCart: 1}, "G-4026-00"},
		{"selected disc's ID", true, &storage.GameEntry{GameID: "bug", Discs: []storage.GameDisc{{ID: "MK-81004"}, {ID: "GS-9063"}}, SelectedDisc: 1}, "GS-9063"},
		{"product number key without metadata", true, &storage.GameEntry{GameID: "00054503-00", Carts: []storage.GameCart{{}}}, "00054503-00"},
		{"CRC32 keys", false, &storage.GameEntry{GameID: "aabbccdd", Carts: []storage.GameCart{{ID: "aabbccdd"}}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := NewOverviewSection(&fakeCallback{}, storage.DefaultLibrary(), nil, 0, tt.productKeys, func() int { return 800 })
			o.SetGame(tt.game, storage.FileStatus{})
			if got := o.gameID(); got != tt.want {
				t.Errorf("gameID = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOverviewCartridgesSection(t *testing.T) {
	carts := []storage.GameCart{
		{File: "/roms/Sonic The Hedgehog 2 (World).md"},
		{File: "/roms/Sonic The Hedgehog 2 (World) (Beta) (1992-09-14).md"},
	}

	t.Run("one cart shows no list", func(t *testing.T) {
		o, focus := buildOverview(t, storage.DefaultLibrary(), &storage.GameEntry{GameID: "g", Carts: carts[:1]})
		if len(o.cartKeys) != 0 || len(focus.zones) != 0 || o.NavZones() != nil {
			t.Errorf("cart keys %v zones %v, want none", o.cartKeys, focus.zones)
		}
	})

	t.Run("two carts listed and selectable", func(t *testing.T) {
		lib := storage.DefaultLibrary()
		game := &storage.GameEntry{GameID: "g", Carts: carts, SelectedCart: 1}
		lib.AddGame(*game)
		o, focus := buildOverview(t, lib, game)
		if fmt.Sprint(o.cartKeys) != "[cart-0 cart-1]" || fmt.Sprint(focus.zones[cartsZone]) != "[cart-0 cart-1]" {
			t.Fatalf("cart keys %v zones %v", o.cartKeys, focus.zones)
		}
		if fmt.Sprint(o.NavZones()) != "[carts]" {
			t.Errorf("NavZones = %v, want [carts]", o.NavZones())
		}
		if got := buttonLabel(t, focus.targets["cart-0"]); got != "Sonic The Hedgehog 2 (World)" {
			t.Errorf("row 0 label = %q", got)
		}
		if got := buttonLabel(t, focus.targets["cart-1"]); got != "> Sonic The Hedgehog 2 (World) (Beta) (1992-09-14)" {
			t.Errorf("row 1 label = %q", got)
		}

		pressButton(t, focus.targets["cart-0"])
		if game.SelectedCart != 0 {
			t.Errorf("SelectedCart = %d, want 0", game.SelectedCart)
		}
		if g, _ := lib.Game("g"); g.SelectedCart != 0 {
			t.Errorf("library SelectedCart = %d, want 0", g.SelectedCart)
		}
	})
}

// TestOverviewCartridgesMetadataLabels tests that a cartridge row whose
// CRC-32 the game's metadata lists shows the release label, and a row
// without a listed CRC-32 shows its file name.
func TestOverviewCartridgesMetadataLabels(t *testing.T) {
	md := content.GameMetadata{Title: "Game", Releases: []content.Release{
		{Label: "Retail", Content: content.ContentFinal, Revision: "Rev A", Regions: []string{"world"},
			Media: []content.Media{{CRC32: "11111111"}}},
	}}
	game := &storage.GameEntry{GameID: "g", Carts: []storage.GameCart{
		{File: "/roms/Game (World) (Rev A).md", CRC32: "11111111"},
		{File: "/roms/Game (World) (Hack).md", CRC32: "22222222"},
		{File: "/roms/Game (World) (Old).md"},
	}}
	o := NewOverviewSection(&overviewCallback{md: &md}, storage.DefaultLibrary(), nil, 0, false, func() int { return 800 })
	o.SetGame(game, storage.FileStatus{CartMissing: make([]bool, len(game.Carts))})
	focus := newFakeFocus()
	o.Build(focus)
	want := []string{"> Retail - Rev A (World)", "Game (World) (Hack)", "Game (World) (Old)"}
	for i, w := range want {
		if got := buttonLabel(t, focus.targets[fmt.Sprintf("cart-%d", i)]); got != w {
			t.Errorf("row %d label = %q, want %q", i, got, w)
		}
	}
}

func TestOverviewDiscsAndCartridgesZones(t *testing.T) {
	game := &storage.GameEntry{
		GameID: "g",
		Carts:  []storage.GameCart{{File: "/roms/a.md"}, {File: "/roms/b.md"}},
		Discs:  []storage.GameDisc{{Index: 0, File: "/roms/d1.cue"}, {Index: 1, File: "/roms/d2.cue"}},
	}
	o, focus := buildOverview(t, storage.DefaultLibrary(), game)
	if fmt.Sprint(o.NavZones()) != "[discs carts]" {
		t.Fatalf("NavZones = %v, want [discs carts]", o.NavZones())
	}
	if got := focus.transitions[discsZone][types.DirDown]; got != (navTarget{cartsZone, types.NavIndexFirst}) {
		t.Errorf("down from discs = %+v", got)
	}
	if got := focus.transitions[cartsZone][types.DirUp]; got != (navTarget{discsZone, types.NavIndexLast}) {
		t.Errorf("up from carts = %+v", got)
	}
}

func TestAddSelectionListTruncates(t *testing.T) {
	o := NewOverviewSection(&fakeCallback{}, storage.DefaultLibrary(), nil, 0, false, func() int { return 800 })
	long := strings.Repeat("Sonic & Knuckles + Sonic The Hedgehog 2 ", 6)
	focus := newFakeFocus()
	keys := o.addSelectionList(widget.NewContainer(), focus, selectionList{
		header:   "Cartridges",
		keyBase:  "cart",
		labels:   []string{long, "Short"},
		selected: 0,
		missing:  func(i int) bool { return i == 1 },
		width:    300,
		choose:   func(int) {},
	})
	if fmt.Sprint(keys) != "[cart-0 cart-1]" {
		t.Fatalf("keys = %v", keys)
	}
	btn := focus.targets["cart-0"].(*widget.Button)
	if got := buttonLabel(t, btn); len(got) >= len("> "+long) || len(btn.GetWidget().ToolTips) != 1 {
		t.Errorf("long label %q not truncated with a tooltip (%d tooltips)", got, len(btn.GetWidget().ToolTips))
	}
	short := focus.targets["cart-1"].(*widget.Button)
	if got := buttonLabel(t, short); got != "[!] Short" || len(short.GetWidget().ToolTips) != 0 {
		t.Errorf("short label = %q with %d tooltips, want \"[!] Short\" and none", got, len(short.GetWidget().ToolTips))
	}
}

func TestOverviewTitleText(t *testing.T) {
	game := &storage.GameEntry{GameID: "MK-10044-00"}
	tests := []struct {
		name        string
		md          content.GameMetadata
		hasMetadata bool
		want        string
	}{
		{"metadata title without build type", content.GameMetadata{Title: "Comix Zone", Releases: []content.Release{{Label: "Beta", Content: "beta"}}}, true, "Comix Zone"},
		{"metadata without title", content.GameMetadata{Releases: []content.Release{{Label: "Beta", Content: "beta"}}}, true, "Game"},
		{"no metadata", content.GameMetadata{}, false, "Game"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := NewOverviewSection(&overviewCallback{}, storage.DefaultLibrary(), nil, 0, false, func() int { return 800 })
			o.SetGame(game, storage.FileStatus{})
			if got := o.titleText(tt.md, tt.hasMetadata); got != tt.want {
				t.Errorf("titleText = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildDateText(t *testing.T) {
	tests := []struct {
		date string
		want string
	}{
		{"1995-05-26", "May 26, 1995"},
		{"1993-07", "Jul 1993"},
		{"1994", "1994"},
		{"", "Unknown"},
		{"1993-13", "1993-13"},
		{"1994-xx-xx", "1994-xx-xx"},
	}
	for _, tt := range tests {
		if got := buildDateText(tt.date); got != tt.want {
			t.Errorf("buildDateText(%q) = %q, want %q", tt.date, got, tt.want)
		}
	}
}

func TestBuildText(t *testing.T) {
	titles := map[string]string{"00004049-01": "Sonic The Hedgehog"}
	title := func(id string) string { return titles[id] }
	tests := []struct {
		r    content.Release
		want string
	}{
		{content.Release{BuildDate: "1993-07-31", ID: "MK-1058-00", IDUse: content.IDUseRetail}, "Jul 31, 1993"},
		{content.Release{BuildDate: "1993-07-31", ID: "X", IDUse: content.IDUseOwn}, "Jul 31, 1993"},
		{content.Release{BuildDate: "1992-08-21", ID: "00004049-01", IDUse: content.IDUseReused}, "Aug 21, 1992 (ID of Sonic The Hedgehog)"},
		{content.Release{ID: "NOTITLE", IDUse: content.IDUseReused}, "Unknown (ID of NOTITLE)"},
		{content.Release{ID: "00000000-00", IDUse: content.IDUsePlaceholder}, "Unknown (shared ID)"},
		{content.Release{IDUse: content.IDUseNone}, "Unknown (no ID)"},
		{content.Release{BuildDate: "1995-05-26"}, "May 26, 1995"},
	}
	for _, tt := range tests {
		if got := buildText(tt.r, title); got != tt.want {
			t.Errorf("buildText(%+v) = %q, want %q", tt.r, got, tt.want)
		}
	}
}

func TestPreproductionReleases(t *testing.T) {
	rs := []content.Release{
		{Label: "Retail", Content: content.ContentFinal},
		{Label: "Beta 1", Content: "beta"},
		{Label: "Sega Channel", Content: content.ContentFinal},
		{Label: "Taikenban", Content: "demo"},
	}
	got := preproductionReleases(rs)
	if len(got) != 2 || got[0].Label != "Beta 1" || got[1].Label != "Taikenban" {
		t.Errorf("preproductionReleases = %+v", got)
	}
}

func TestVersionRows(t *testing.T) {
	final := content.ContentFinal
	rs := []content.Release{
		{Label: "Retail", Content: final, Revision: "Rev A"},
		{Label: "Virtual Console", Content: final, Revision: "Rev A"},
		{Label: "Sonic Classic Collection", Content: final},
		{Label: "Beta", Content: "beta", Revision: "1.000"},
		{Label: "Retail", Content: final, Revision: "1.000", Regions: []string{"jp"}},
		{Label: "Satakore", Content: final, Revision: "1.000", Regions: []string{"jp"}},
		{Label: "Retail", Content: final, Revision: "Rev A", Regions: []string{"us", "eu"}},
		{Content: final, Revision: "1.001", Regions: []string{"us"}},
		{Label: "Retail", Content: final, Revision: "1.000", Regions: []string{"jp"}},
		{Label: "Retail", Content: final, Revision: "1.002", Regions: []string{"br", "de"}},
	}
	want := [][2]string{
		{"Rev A", "Retail, Virtual Console"},
		{"Unknown", "Sonic Classic Collection"},
		{"1.000", "Retail, Satakore (Japan)"},
		{"Rev A", "Retail (USA, Europe)"},
		{"1.001", "Unknown (USA)"},
		{"1.002", "Retail (Brazil, Germany)"},
	}
	if got := versionRows(rs); !slices.Equal(got, want) {
		t.Errorf("versionRows = %q, want %q", got, want)
	}
}
