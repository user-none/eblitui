// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"errors"
	"fmt"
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
		{[]string{"USA"}, "USA"},
		{[]string{"Europe", "USA"}, "Europe, USA"},
		{[]string{"Europe", "Germany", "France"}, "Europe"},
		{[]string{"Germany", "France"}, "Europe"},
		{[]string{"USA", "Brazil", "Europe", "Korea"}, "USA, Europe"},
		{[]string{"Japan", "USA", "Europe"}, "Japan, USA, Europe"},
		{[]string{"Japan", "Atlantis"}, "Japan"},
		{[]string{"Korea"}, "Unknown"},
		{[]string{"Atlantis"}, "Unknown"},
		{nil, "Unknown"},
	} {
		if got := regionText(tc.regions); got != tc.want {
			t.Errorf("regionText(%v) = %q, want %q", tc.regions, got, tc.want)
		}
	}
}

func TestPublisherText(t *testing.T) {
	soa := content.Publisher{Name: "Sega of America", Regions: []string{"USA"}}
	se := content.Publisher{Name: "Sega Europe", Regions: []string{"Europe", "Germany"}}
	tec := content.Publisher{Name: "Tec Toy", Regions: []string{"Brazil"}}
	for _, tc := range []struct {
		publishers []content.Publisher
		regions    []string
		want       string
	}{
		{[]content.Publisher{soa}, []string{"USA"}, "Sega of America"},
		{[]content.Publisher{se, soa}, []string{"USA", "Europe", "Germany"}, "Sega of America, Sega Europe"},
		{[]content.Publisher{soa, tec, se}, []string{"USA", "Brazil", "Europe"}, "Sega of America, Sega Europe"},
		{[]content.Publisher{se, soa}, []string{"Germany", "USA"}, "Sega Europe, Sega of America"},
		{[]content.Publisher{tec, soa}, []string{"USA"}, "Sega of America"},
		{[]content.Publisher{tec}, []string{"Brazil"}, ""},
		{[]content.Publisher{{Name: "Samsung", Regions: []string{"Korea"}}}, []string{"Korea"}, ""},
		{nil, []string{"USA"}, ""},
	} {
		if got := publisherText(tc.publishers, tc.regions); got != tc.want {
			t.Errorf("publisherText(%v, %v) = %q, want %q", tc.publishers, tc.regions, got, tc.want)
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
}

func (c *overviewCallback) GameMetadata(string) (content.GameMetadata, bool) {
	return content.GameMetadata{}, false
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

func TestOverviewGameID(t *testing.T) {
	game := &storage.GameEntry{GameID: "00054503-00"}
	tests := []struct {
		name        string
		productKeys bool
		md          content.GameMetadata
		hasMetadata bool
		want        string
	}{
		{"metadata serial", false, content.GameMetadata{Serial: "T-1"}, true, "T-1"},
		{"product number key without metadata", true, content.GameMetadata{}, false, "00054503-00"},
		{"metadata without serial", true, content.GameMetadata{Title: "Game"}, true, "00054503-00"},
		{"CRC32 key without metadata", false, content.GameMetadata{}, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := NewOverviewSection(&fakeCallback{}, storage.DefaultLibrary(), nil, 0, tt.productKeys, func() int { return 800 })
			o.SetGame(game, storage.FileStatus{})
			if got := o.gameID(tt.md, tt.hasMetadata); got != tt.want {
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
