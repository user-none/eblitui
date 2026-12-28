// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/gamecheats"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// fakeFocus records the targets, zones, and zone transitions a section
// registers
type fakeFocus struct {
	targets     map[string]widget.Focuser
	zones       map[string][]string
	transitions map[string]map[int]navTarget // from zone -> direction -> target
	pending     string
	resets      int // times the scroll position was reset
}

// navTarget is where a zone transition lands
type navTarget struct {
	zone  string
	index int
}

func newFakeFocus() *fakeFocus {
	return &fakeFocus{
		targets:     make(map[string]widget.Focuser),
		zones:       make(map[string][]string),
		transitions: make(map[string]map[int]navTarget),
	}
}

func (f *fakeFocus) RegisterFocusButton(key string, btn *widget.Button) { f.targets[key] = btn }
func (f *fakeFocus) RegisterFocusWidget(key string, w widget.Focuser)   { f.targets[key] = w }
func (f *fakeFocus) SetPendingFocus(key string)                         { f.pending = key }
func (f *fakeFocus) SetScrollContainer(*widgets.ScrollView)             {}
func (f *fakeFocus) SaveScrollPosition()                                {}
func (f *fakeFocus) RestoreScrollPosition()                             {}
func (f *fakeFocus) ResetScrollPosition()                               { f.resets++ }
func (f *fakeFocus) RegisterScrollBar(key string, _ *widgets.ScrollView, bar *widget.Slider) {
	f.targets[key] = bar
}
func (f *fakeFocus) RegisterNavZone(name string, _ string, keys []string, _ int) {
	f.zones[name] = append([]string(nil), keys...)
}
func (f *fakeFocus) SetNavTransition(from string, dir int, to string, index int) {
	if f.transitions[from] == nil {
		f.transitions[from] = make(map[int]navTarget)
	}
	f.transitions[from][dir] = navTarget{zone: to, index: index}
}

// fakeCallback counts rebuild requests and serves metadata from md; other
// callback methods are not used by the section
type fakeCallback struct {
	types.ScreenCallback
	rebuilds int
	md       map[string]content.GameMetadata
}

func (f *fakeCallback) RequestRebuild() { f.rebuilds++ }

func (f *fakeCallback) GameMetadata(key string) (content.GameMetadata, bool) {
	md, ok := f.md[key]
	return md, ok
}

// testRAMSpaces are the spaces of a core with memory access and no ROM
// access
var testRAMSpaces = cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat)

// newTestCheatsSection creates a section for a game with the given
// database cheats and custom cheats. Saving the settings does nothing;
// tests that check it replace c.save.
func newTestCheatsSection(t *testing.T, db []cheats.Cheat, custom []storage.CustomCheat) (*CheatsSection, *fakeFocus) {
	t.Helper()
	c := NewCheatsSection(&fakeCallback{}, nil, cheats.SystemSaturn, true, testRAMSpaces, func() int { return 800 })
	c.save = func(string, *storage.GameSettingsFile) error { return nil }
	c.game = &storage.GameEntry{GameID: "12345678"}
	c.gameSettings = &storage.GameSettingsFile{Cheats: storage.CheatSettings{Custom: custom}}
	c.target = gamecheats.SelectedTarget(c.game)
	c.set = gamecheats.Set{
		Database: db,
		Custom:   gamecheats.ParseCustom(custom, cheats.SystemSaturn, true, testRAMSpaces),
	}
	focus := newFakeFocus()
	c.Build(focus)
	return c, focus
}

func buttonLabel(t *testing.T, f widget.Focuser) string {
	t.Helper()
	btn, ok := f.(*widget.Button)
	if !ok {
		t.Fatalf("%T is not a button", f)
	}
	// The text widget is created when the button is validated for layout
	btn.Validate()
	return btn.Text().Label
}

// pressButton clicks the button f and runs its handlers
func pressButton(t *testing.T, f widget.Focuser) {
	t.Helper()
	btn, ok := f.(*widget.Button)
	if !ok {
		t.Fatalf("%T is not a button", f)
	}
	btn.Click()
	event.ExecuteDeferred()
}

// hasText reports whether any direct child of content is a text widget
// showing label
func hasText(content *widget.Container, label string) bool {
	for _, w := range content.Children() {
		if txt, ok := w.(*widget.Text); ok && txt.Label == label {
			return true
		}
	}
	return false
}

func TestCheatsSetGameNilClears(t *testing.T) {
	c, _ := newTestCheatsSection(t, []cheats.Cheat{{Name: "x", ID: "x"}}, nil)
	c.form = &cheatForm{edit: -1}

	c.SetGame(nil, nil)

	if c.set.Database != nil || c.gameSettings != nil || c.form != nil {
		t.Error("cheat state not cleared by SetGame(nil)")
	}
}

// cheatsByCart holds the cheat file of one game with one Action Replay
// set per cartridge, filtered by CRC-32
var cheatsByCart = fstest.MapFS{"game.json": {Data: []byte(`{"sets": [
	{"crc32": ["aaaaaaaa"], "action_replay": [{"name": "First", "code": "160EF100 0001"}]},
	{"crc32": ["bbbbbbbb"], "action_replay": [{"name": "Second", "code": "160EF100 0002"}]}]}`)}}

func TestCheatsFollowSelectedCart(t *testing.T) {
	cb := &fakeCallback{md: map[string]content.GameMetadata{"game": {Releases: []content.Release{
		{Label: "Retail", Content: content.ContentFinal, Media: []content.Media{{CRC32: "aaaaaaaa"}}},
		{Label: "Retail", Revision: "Rev A", Content: content.ContentFinal, Media: []content.Media{{CRC32: "bbbbbbbb"}}},
	}}}}
	c := NewCheatsSection(cb, cheatsByCart, cheats.SystemSaturn, true, testRAMSpaces, func() int { return 800 })
	game := &storage.GameEntry{GameID: "game", Carts: []storage.GameCart{
		{File: "a.bin", ID: "T-1", CRC32: "aaaaaaaa"},
		{File: "b.bin", ID: "T-1", CRC32: "bbbbbbbb"},
	}}
	c.SetGame(game, &storage.GameSettingsFile{})
	if len(c.set.Database) != 1 || c.set.Database[0].Name != "First" {
		t.Fatalf("first cart: database = %+v, want First", c.set.Database)
	}
	if got := c.fileLabel(); got != "Retail" {
		t.Errorf("first cart label = %q, want Retail", got)
	}

	game.SelectedCart = 1
	content := widget.NewContainer()
	c.followSelection()
	c.buildLists(newFakeFocus(), content)
	if len(c.set.Database) != 1 || c.set.Database[0].Name != "Second" {
		t.Fatalf("second cart: database = %+v, want Second", c.set.Database)
	}
	if !hasText(content, "For Retail - Rev A") {
		t.Error("second cart: file label not shown")
	}
}

// tabFiles holds a game with button codes and passwords for the cartridge
// aaaaaaaa and passwords for bbbbbbbb, one with button codes only, and one
// with neither
var tabFiles = fstest.MapFS{
	"game.json": {Data: []byte(`{
		"sets": [{"action_replay": [{"name": "Lives", "code": "160EF100 0001"}]}],
		"buttons": [{
			"crc32": ["aaaaaaaa"],
			"codes": [{"name": "Test", "input": "Hold(A+B)", "where": "Power on", "warning": "Erases saved games"}]
		}],
		"passwords": [{
			"crc32": ["aaaaaaaa", "bbbbbbbb"],
			"lists": [{"name": "Levels", "where": "Password screen", "rows": [{"password": "ABCD", "effect": "Level 1"}, {"password": "EFGH", "effect": "Level 2"}]}]
		}]}`)},
	"buttons.json": {Data: []byte(`{"sets": [], "buttons": [{"codes": [{"name": "Test", "input": "A"}]}]}`)},
	"plain.json":   {Data: []byte(`{"sets": [{"action_replay": [{"name": "Lives", "code": "160EF100 0001"}]}]}`)},
}

// twoCarts returns the game key with the cartridges aaaaaaaa and bbbbbbbb
func twoCarts(key string) *storage.GameEntry {
	return &storage.GameEntry{GameID: key, Carts: []storage.GameCart{
		{File: "a.bin", CRC32: "aaaaaaaa"},
		{File: "b.bin", CRC32: "bbbbbbbb"},
	}}
}

// newTabbedSection creates a section showing game from tabFiles
func newTabbedSection(game *storage.GameEntry) (*CheatsSection, *fakeFocus) {
	c := NewCheatsSection(&fakeCallback{}, tabFiles, cheats.SystemSaturn, true, testRAMSpaces, func() int { return 800 })
	c.save = func(string, *storage.GameSettingsFile) error { return nil }
	c.SetGame(game, &storage.GameSettingsFile{})
	focus := newFakeFocus()
	c.Build(focus)
	return c, focus
}

// texts returns the labels of every text in content, in order
func texts(content *widget.Container) []string {
	var out []string
	for _, w := range content.Children() {
		switch w := w.(type) {
		case *widget.Text:
			out = append(out, w.Label)
		case *widget.Container:
			out = append(out, texts(w)...)
		}
	}
	return out
}

func TestCheatTabsShown(t *testing.T) {
	c, focus := newTabbedSection(twoCarts("game"))
	if got, want := focus.zones[tabsZone], []string{deviceTabKey, buttonsTabKey, passwordsTabKey}; !slices.Equal(got, want) {
		t.Fatalf("tabs = %v, want %v", got, want)
	}
	if want := []string{tabsZone, addZone, cheatsZone, allOffZone}; !slices.Equal(c.NavZones(), want) {
		t.Errorf("zones = %v, want %v", c.NavZones(), want)
	}
	if got := focus.transitions[tabsZone][types.DirDown]; got.zone != addZone {
		t.Errorf("Down from the tabs goes to %q, want %q", got.zone, addZone)
	}

	// The form replaces the tabs
	c.openForm(-1)
	focus = newFakeFocus()
	c.Build(focus)
	if focus.zones[tabsZone] != nil {
		t.Error("tabs shown with the form open")
	}

	_, focus = newTabbedSection(twoCarts("buttons"))
	if got, want := focus.zones[tabsZone], []string{deviceTabKey, buttonsTabKey}; !slices.Equal(got, want) {
		t.Errorf("tabs with no passwords = %v, want %v", got, want)
	}

	c, focus = newTabbedSection(twoCarts("plain"))
	if focus.zones[tabsZone] != nil {
		t.Error("tabs shown for a game with no button codes or passwords")
	}
	if want := []string{addZone, cheatsZone, allOffZone}; !slices.Equal(c.NavZones(), want) {
		t.Errorf("zones without tabs = %v, want %v", c.NavZones(), want)
	}
}

func TestCheatTabSwitch(t *testing.T) {
	for index, key := range []string{deviceTabKey, buttonsTabKey, passwordsTabKey} {
		c, focus := newTabbedSection(twoCarts("game"))
		if index > 0 {
			pressButton(t, focus.targets[key])
			if focus.resets != 1 || focus.pending != key {
				t.Fatalf("%s pressed: resets %d, pending %q", key, focus.resets, focus.pending)
			}
			focus = newFakeFocus()
			c.Build(focus)
			if want := []string{tabsZone, barZone}; !slices.Equal(c.NavZones(), want) {
				t.Errorf("%s: zones = %v, want %v", key, c.NavZones(), want)
			}
			if got := focus.transitions[tabsZone][types.DirDown]; got.zone != barZone {
				t.Errorf("%s: Down from the tabs goes to %q, want %q", key, got.zone, barZone)
			}
			if focus.targets[addKey] != nil {
				t.Errorf("%s: Add Cheat shown", key)
			}
		}

		// Up from the page and from its scroll bar goes to the open tab
		if got := focus.zones[barZone]; len(got) != 1 || focus.targets[got[0]] == nil {
			t.Errorf("%s: scroll bar zone = %v, want the registered scroll bar", key, got)
		}
		for _, zone := range []string{c.NavZones()[1], barZone} {
			if got, want := focus.transitions[zone][types.DirUp], (navTarget{tabsZone, index}); got != want {
				t.Errorf("%s: Up from %s goes to %v, want %v", key, zone, got, want)
			}
		}

		// The open tab keeps the scroll position
		focus.resets = 0
		pressButton(t, focus.targets[key])
		if focus.resets != 0 {
			t.Errorf("%s: pressing the open tab reset the scroll position", key)
		}

		// Another game starts on Cheat Codes
		c.SetGame(twoCarts("game"), &storage.GameSettingsFile{})
		if c.tab != deviceTab {
			t.Errorf("%s: tab kept for the next game", key)
		}
	}
}

func TestCheatTabFollowsSelectedCart(t *testing.T) {
	for _, tt := range []struct {
		open, want cheatsTab
	}{
		{buttonsTab, deviceTab}, // the second cartridge has no button codes
		{passwordsTab, passwordsTab},
	} {
		game := twoCarts("game")
		c, _ := newTabbedSection(game)
		c.tab = tt.open
		game.SelectedCart = 1
		focus := newFakeFocus()
		c.Build(focus)
		if c.tab != tt.want {
			t.Errorf("tab %d open: tab %d after the change, want %d", tt.open, c.tab, tt.want)
		}
		if got, want := focus.zones[tabsZone], []string{deviceTabKey, passwordsTabKey}; !slices.Equal(got, want) {
			t.Errorf("tabs = %v, want %v", got, want)
		}
	}
}

func TestWrappedText(t *testing.T) {
	input := strings.Repeat("Up, Down, Left, Right, ", 12) + "Start"
	txt := wrappedText(input, style.Text, 300, 0)
	lines := strings.Split(txt.Label, "\n")
	if len(lines) < 2 {
		t.Fatalf("a long input is on %d line", len(lines))
	}
	for _, l := range lines {
		if w := style.MeasureWidth(l); w > 300 {
			t.Errorf("line %q is %v wide, want at most 300", l, w)
		}
	}
	if got := strings.Join(lines, " "); got != input {
		t.Errorf("wrapped text = %q, want all of %q", got, input)
	}
	// A password that fits keeps its spaces
	if got := wrappedText("  AB  C", style.Text, 300, 0).Label; got != "  AB  C" {
		t.Errorf("short text = %q, want it unchanged", got)
	}
}
