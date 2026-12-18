// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"errors"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/gamecheats"
	"github.com/user-none/eblitui/desktop/storage"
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

func TestCheatRowShowsStoredState(t *testing.T) {
	c, _ := newTestCheatsSection(t, nil, nil)
	c.gameSettings.SetCheatEnabled("ON", true)
	focus := newFakeFocus()

	c.buildCheatRow(focus, "cheat-0", "On cheat", "", "ON", true, 200)
	c.buildCheatRow(focus, "cheat-1", "Off cheat", "", "OFF", true, 200)
	c.buildCheatRow(focus, "cheat-2", "Invalid", "", "ON", false, 200)

	for key, want := range map[string]string{"cheat-0": "On", "cheat-1": "Off", "cheat-2": "Off"} {
		if got := buttonLabel(t, focus.targets[key]); got != want {
			t.Errorf("%s label = %q, want %q", key, got, want)
		}
	}
}

func TestCheatsEnabledCount(t *testing.T) {
	c, _ := newTestCheatsSection(t,
		[]cheats.Cheat{{Name: "A", ID: "A"}, {Name: "B", ID: "B"}},
		[]storage.CustomCheat{{Name: "Mine", Code: "160EF100 0000"}})
	if n := c.EnabledCount(); n != 0 {
		t.Errorf("none on: count %d, want 0", n)
	}

	c.gameSettings.SetCheatEnabled("A", true)
	c.gameSettings.SetCheatEnabled("160EF1000000", true)
	// Enabled IDs with no listed cheat are not counted
	c.gameSettings.SetCheatEnabled("GONE", true)
	if n := c.EnabledCount(); n != 2 {
		t.Errorf("count %d, want 2", n)
	}

	c.gameSettings = nil
	if n := c.EnabledCount(); n != 0 {
		t.Errorf("no settings: count %d, want 0", n)
	}
}

func TestCheatsSetGameNilClears(t *testing.T) {
	c, _ := newTestCheatsSection(t, []cheats.Cheat{{Name: "x", ID: "x"}}, nil)
	c.form = &cheatForm{edit: -1}

	c.SetGame(nil, nil)

	if c.set.Database != nil || c.gameSettings != nil || c.form != nil {
		t.Error("cheat state not cleared by SetGame(nil)")
	}
}

func TestCheatsBuildListZones(t *testing.T) {
	c, focus := newTestCheatsSection(t,
		[]cheats.Cheat{{Name: "A", ID: "A"}, {Name: "B", ID: "B"}},
		[]storage.CustomCheat{{Name: "Mine", Code: "160EF100 0000"}})

	want := []string{customZone, addZone, cheatsZone, allOffZone}
	if got := c.NavZones(); len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Errorf("NavZones = %v, want %v", got, want)
	}
	if got := focus.zones[customZone]; len(got) != 3 || got[0] != "custom-0-edit" || got[1] != "custom-0-delete" || got[2] != "custom-0-toggle" {
		t.Errorf("custom zone = %v", got)
	}
	if got := focus.zones[cheatsZone]; len(got) != 2 || got[0] != "cheat-0" {
		t.Errorf("database zone = %v", got)
	}

	// No cheats at all: only the Add button
	c, focus = newTestCheatsSection(t, nil, nil)
	if got := c.NavZones(); len(got) != 1 || got[0] != addZone {
		t.Errorf("empty NavZones = %v, want [%s]", got, addZone)
	}
	if focus.targets[addKey] == nil {
		t.Error("Add Cheat not registered")
	}
	if focus.targets[allOffKey] != nil {
		t.Error("Turn All Off registered with no cheats")
	}
}

func TestCheatsTurnAllOff(t *testing.T) {
	c, focus := newTestCheatsSection(t,
		[]cheats.Cheat{{Name: "A", ID: "A"}, {Name: "B", ID: "B"}},
		[]storage.CustomCheat{{Name: "Mine", Code: "160EF100 0000"}})
	saved := 0
	c.save = func(string, *storage.GameSettingsFile) error { saved++; return nil }
	c.gameSettings.SetCheatEnabled("A", true)
	c.gameSettings.SetCheatEnabled("B", true)
	c.gameSettings.SetCheatEnabled("160EF1000000", true)
	c.Build(focus)

	pressButton(t, focus.targets[allOffKey])

	if n := len(c.gameSettings.Cheats.Enabled); n != 0 {
		t.Errorf("enabled after Turn All Off = %v, want none", c.gameSettings.Cheats.Enabled)
	}
	if saved != 1 {
		t.Errorf("saved %d times, want 1", saved)
	}
	if focus.pending != allOffKey {
		t.Errorf("pending focus = %q, want %q", focus.pending, allOffKey)
	}
	if len(c.gameSettings.Cheats.Custom) != 1 {
		t.Error("Turn All Off removed a custom cheat")
	}

	c.Build(focus)
	for _, key := range []string{"cheat-0", "cheat-1", "custom-0-toggle"} {
		if got := buttonLabel(t, focus.targets[key]); got != "Off" {
			t.Errorf("%s label = %q, want Off", key, got)
		}
	}
}

func TestCheatsInvalidCustomRow(t *testing.T) {
	c, focus := newTestCheatsSection(t, nil, []storage.CustomCheat{{Name: "Broken", Code: "not a code"}})
	c.gameSettings.SetCheatEnabled("NOTACODE", true)
	c.Build(focus)
	if got := buttonLabel(t, focus.targets["custom-0-toggle"]); got != "Off" {
		t.Errorf("invalid custom toggle = %q, want Off", got)
	}
}

func openTestForm(t *testing.T, c *CheatsSection, i int, name, code string) {
	t.Helper()
	c.openForm(i)
	if c.form == nil {
		t.Fatal("form not opened")
	}
	c.form.name.SetText(name)
	c.form.code.SetText(code)
	c.Build(c.focus)
}

func TestCheatFormZones(t *testing.T) {
	c, focus := newTestCheatsSection(t, nil, nil)
	c.openForm(-1)
	c.Build(focus)

	if focus.pending != formNameKey {
		t.Errorf("pending focus = %q, want the Name field", focus.pending)
	}
	if got := c.NavZones(); len(got) != 2 || got[0] != formFieldsZone || got[1] != formButtonsZone {
		t.Errorf("form NavZones = %v", got)
	}
	if _, ok := focus.targets[formCodeKey].(*widgets.MultiLineInput); !ok {
		t.Errorf("Code field = %T, want a MultiLineInput", focus.targets[formCodeKey])
	}
}

func TestCheatFormErrors(t *testing.T) {
	db := []cheats.Cheat{{Name: "DB Lives", ID: "160EF1000000"}}
	tests := []struct {
		name, code, want string
	}{
		{"", "160EF100 0001", "Enter a name"},
		{"Lives", "  \n", "Enter a code"},
		{"Lives", "F6000924 FFFF", "Invalid code: code contains only master codes"},
		{"Lives", "160EF100\n0000", `This code is already used by "DB Lives"`},
	}
	for _, tc := range tests {
		c, _ := newTestCheatsSection(t, db, nil)
		openTestForm(t, c, -1, tc.name, tc.code)
		c.saveForm(c.focus)
		if c.form == nil || c.form.err != tc.want {
			var got string
			if c.form != nil {
				got = c.form.err
			}
			t.Errorf("%q / %q: error %q, want %q", tc.name, tc.code, got, tc.want)
		}
		if len(c.gameSettings.Cheats.Custom) != 0 {
			t.Errorf("%q / %q: saved despite the error", tc.name, tc.code)
		}
	}
}

func TestCheatFormAdd(t *testing.T) {
	c, _ := newTestCheatsSection(t, nil, nil)
	var savedCRC string
	var saved []storage.CustomCheat
	c.save = func(crc string, s *storage.GameSettingsFile) error {
		savedCRC = crc
		saved = append([]storage.CustomCheat(nil), s.Cheats.Custom...)
		return nil
	}
	openTestForm(t, c, -1, "  Infinite Lives  ", "160EF100 0000\n160C5238 0000\n")
	c.saveForm(c.focus)

	if c.form != nil {
		t.Fatalf("form still open: %q", c.form.err)
	}
	want := storage.CustomCheat{Name: "Infinite Lives", Code: "160EF100 0000\n160C5238 0000"}
	if len(c.gameSettings.Cheats.Custom) != 1 || c.gameSettings.Cheats.Custom[0] != want {
		t.Errorf("custom = %+v, want [%+v]", c.gameSettings.Cheats.Custom, want)
	}
	if len(c.gameSettings.Cheats.Enabled) != 0 {
		t.Error("a new cheat started on")
	}
	if c.focus.(*fakeFocus).pending != "custom-0-toggle" {
		t.Errorf("pending focus = %q", c.focus.(*fakeFocus).pending)
	}

	// The game's settings were saved with the new cheat
	if savedCRC != "12345678" || len(saved) != 1 || saved[0] != want {
		t.Errorf("saved %q %+v, want 12345678 [%+v]", savedCRC, saved, want)
	}
}

func TestCheatFormEditMovesEnabledID(t *testing.T) {
	c, _ := newTestCheatsSection(t, nil, []storage.CustomCheat{{Name: "Lives", Code: "160EF100 0000"}})
	c.gameSettings.SetCheatEnabled("160EF1000000", true)

	openTestForm(t, c, 0, "Lives", "160EF100 0063")
	if c.form.name.GetText() != "Lives" {
		t.Errorf("edit form name = %q", c.form.name.GetText())
	}
	c.saveForm(c.focus)

	if c.form != nil {
		t.Fatalf("form still open: %q", c.form.err)
	}
	if c.gameSettings.CheatEnabled("160EF1000000") || !c.gameSettings.CheatEnabled("160EF1000063") {
		t.Errorf("enabled = %v, want the new code on and the old off", c.gameSettings.Cheats.Enabled)
	}

	// Saving an edit unchanged is not a duplicate of itself
	openTestForm(t, c, 0, "Lives", "160EF100 0063")
	c.saveForm(c.focus)
	if c.form != nil {
		t.Errorf("unchanged edit rejected: %q", c.form.err)
	}
}

func TestCheatFormCancelKeepsSettings(t *testing.T) {
	c, _ := newTestCheatsSection(t, nil, []storage.CustomCheat{{Name: "Lives", Code: "160EF100 0000"}})
	openTestForm(t, c, 0, "Other", "160EF100 0001")
	if !c.HandleBack() {
		t.Fatal("Back did not close the form")
	}
	if c.form != nil || c.gameSettings.Cheats.Custom[0].Name != "Lives" {
		t.Errorf("cancel changed the cheat: %+v", c.gameSettings.Cheats.Custom)
	}
	if c.focus.(*fakeFocus).pending != "custom-0-edit" {
		t.Errorf("pending focus = %q, want the Edit button", c.focus.(*fakeFocus).pending)
	}
	if c.HandleBack() {
		t.Error("Back reported handled with no form open")
	}
}

func TestCheatDelete(t *testing.T) {
	c, _ := newTestCheatsSection(t, nil, []storage.CustomCheat{
		{Name: "A", Code: "160EF100 0000"},
		{Name: "B", Code: "160EF100 0001"},
	})
	c.gameSettings.SetCheatEnabled("160EF1000000", true)

	c.deleteCustom(0)

	if len(c.gameSettings.Cheats.Custom) != 1 || c.gameSettings.Cheats.Custom[0].Name != "B" {
		t.Errorf("custom = %+v, want only B", c.gameSettings.Cheats.Custom)
	}
	if c.gameSettings.CheatEnabled("160EF1000000") {
		t.Error("deleted cheat still enabled")
	}
	if c.focus.(*fakeFocus).pending != addKey {
		t.Errorf("pending focus = %q, want Add Cheat", c.focus.(*fakeFocus).pending)
	}
}

func TestCheatDeleteTwoPresses(t *testing.T) {
	c, focus := newTestCheatsSection(t, nil, []storage.CustomCheat{{Name: "A", Code: "160EF100 0000"}})
	delKey := customKey(0, "delete")

	// The first press arms the delete and keeps focus on it
	pressButton(t, focus.targets[delKey])
	if len(c.gameSettings.Cheats.Custom) != 1 {
		t.Fatal("cheat deleted on the first press")
	}
	if focus.pending != delKey {
		t.Errorf("pending focus = %q, want %q", focus.pending, delKey)
	}
	c.Build(focus)
	if got := buttonLabel(t, focus.targets[delKey]); got != "Confirm Delete" {
		t.Fatalf("armed label = %q, want Confirm Delete", got)
	}

	// Back cancels the armed delete
	if !c.HandleBack() {
		t.Error("HandleBack did not report the cancel")
	}
	if c.HandleBack() {
		t.Error("HandleBack handled with nothing armed")
	}
	c.Build(focus)
	if got := buttonLabel(t, focus.targets[delKey]); got != "Delete" {
		t.Errorf("label after Back = %q, want Delete", got)
	}

	// Two presses delete the cheat
	pressButton(t, focus.targets[delKey])
	c.Build(focus)
	pressButton(t, focus.targets[delKey])
	if len(c.gameSettings.Cheats.Custom) != 0 {
		t.Errorf("custom = %+v after confirming, want none", c.gameSettings.Cheats.Custom)
	}
}

func TestCheatStaleIndexIgnored(t *testing.T) {
	c, _ := newTestCheatsSection(t, nil, []storage.CustomCheat{{Name: "A", Code: "160EF100 0000"}})
	c.deleteCustom(0)

	// Handlers from a build before the delete carry indexes past the list
	c.deleteCustom(0)
	c.deleteCustom(-1)
	c.openForm(0)

	if len(c.gameSettings.Cheats.Custom) != 0 || len(c.set.Custom) != 0 {
		t.Errorf("custom = %+v, want none", c.gameSettings.Cheats.Custom)
	}
	if c.form != nil {
		t.Error("form opened for a cheat that no longer exists")
	}
}

func TestValidateCheatName(t *testing.T) {
	if ok, _ := validateCheatName("Infinite Lives"); !ok {
		t.Error("plain name rejected")
	}
	ok, repl := validateCheatName("two\nlines")
	if ok || repl == nil || *repl != "two lines" {
		t.Errorf("line break: ok %v replacement %v", ok, repl)
	}
	long := make([]rune, storage.MaxCustomCheatNameLen+5)
	for i := range long {
		long[i] = 'a'
	}
	ok, repl = validateCheatName(string(long))
	if ok || repl == nil || len([]rune(*repl)) != storage.MaxCustomCheatNameLen {
		t.Errorf("long name not trimmed to the limit")
	}
}

// newMegaDriveCheatsSection creates a Mega Drive section for a core with
// the given spaces and custom cheats
func newMegaDriveCheatsSection(t *testing.T, spaces cheats.Spaces, custom []storage.CustomCheat) (*CheatsSection, *fakeFocus) {
	t.Helper()
	c := NewCheatsSection(&fakeCallback{}, nil, cheats.SystemMegaDrive, true, spaces, func() int { return 800 })
	c.save = func(string, *storage.GameSettingsFile) error { return nil }
	focus := newFakeFocus()
	c.focus = focus
	c.SetGame(&storage.GameEntry{GameID: "MK-1079-00"}, &storage.GameSettingsFile{Cheats: storage.CheatSettings{Custom: custom}})
	c.Build(focus)
	return c, focus
}

func TestCheatsUnsupportedCustomRow(t *testing.T) {
	c, focus := newMegaDriveCheatsSection(t, testRAMSpaces, []storage.CustomCheat{{Name: "ROM", Code: "RHDT-C6VJ"}})
	if !errors.Is(c.set.Custom[0].Err, cheats.ErrNotSupported) {
		t.Fatalf("custom err = %v, want ErrNotSupported", c.set.Custom[0].Err)
	}
	c.gameSettings.SetCheatEnabled("RHDT-C6VJ", true)
	c.Build(focus)
	if got := buttonLabel(t, focus.targets["custom-0-toggle"]); got != "Off" {
		t.Errorf("unsupported custom toggle = %q, want Off", got)
	}
	if n := c.EnabledCount(); n != 0 {
		t.Errorf("enabled count %d, want 0", n)
	}
}

func TestCheatFormUnsupported(t *testing.T) {
	c, _ := newMegaDriveCheatsSection(t, testRAMSpaces, nil)
	openTestForm(t, c, -1, "ROM", "RHDT-C6VJ")
	c.saveForm(c.focus)
	if c.form == nil || c.form.err != "Not supported by this emulator" {
		t.Errorf("form = %+v, want the not supported message", c.form)
	}
	if len(c.gameSettings.Cheats.Custom) != 0 {
		t.Error("saved an unsupported cheat")
	}

	all := cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat, cheats.SpaceROM)
	c, _ = newMegaDriveCheatsSection(t, all, nil)
	openTestForm(t, c, -1, "ROM", "RHDT-C6VJ")
	c.saveForm(c.focus)
	if c.form != nil || len(c.gameSettings.Cheats.Custom) != 1 {
		t.Errorf("ROM access: form %+v, custom %+v; want the cheat saved", c.form, c.gameSettings.Cheats.Custom)
	}
}

func TestCheatSubtext(t *testing.T) {
	for _, tc := range []struct {
		code string
		want string
	}{
		{"RHDT-C6VJ\nR1CT-C6WW", "Game Genie: RHDT-C6VJ R1CT-C6WW"},
		{"FFFE5E:0001", "Action Replay: FFFE5E:0001"},
		{"rhdt c6vj + FFFE5E:01", "Game Genie, Action Replay: RHDT-C6VJ FFFE5E:0001"},
	} {
		ch, err := cheats.ParseCode(tc.code, cheats.SystemMegaDrive, true)
		if err != nil {
			t.Fatalf("%q: %v", tc.code, err)
		}
		if got := cheatSubtext(ch); got != tc.want {
			t.Errorf("%q: subtext %q, want %q", tc.code, got, tc.want)
		}
	}
	if got := cheatSubtext(cheats.Cheat{Code: "A  B"}); got != "A B" {
		t.Errorf("no formats: subtext %q, want the code", got)
	}
}

func TestCodeErrorText(t *testing.T) {
	if got := codeErrorText(cheats.ErrNotSupported); got != "Not supported by this emulator" {
		t.Errorf("not supported: %q", got)
	}
	if got := codeErrorText(errors.New("bad")); got != "Invalid code: bad" {
		t.Errorf("other error: %q", got)
	}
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

func TestCheatsMasterNotice(t *testing.T) {
	c, focus := newTestCheatsSection(t, []cheats.Cheat{{Name: "A", ID: "A"}}, nil)
	content := widget.NewContainer()
	c.buildLists(focus, content)
	if hasText(content, masterNotice) {
		t.Error("notice shown without a required master code")
	}

	c.set.Master = &cheats.Cheat{Name: "Master code", ID: "M"}
	content = widget.NewContainer()
	c.buildLists(focus, content)
	if !hasText(content, masterNotice) {
		t.Error("notice not shown with a required master code")
	}
}

func TestCheatFormStoresNormalizedCode(t *testing.T) {
	c, _ := newMegaDriveCheatsSection(t, testRAMSpaces, nil)
	openTestForm(t, c, -1, "Lives", "fffe5e:01 + FFD9200001")
	c.saveForm(c.focus)
	if c.form != nil {
		t.Fatalf("form still open: %q", c.form.err)
	}
	if got := c.gameSettings.Cheats.Custom[0].Code; got != "FFFE5E:0001 FFD920:0001" {
		t.Errorf("stored code %q, want FFFE5E:0001 FFD920:0001", got)
	}
}

func TestCheatFormStoresSaturnCodeAsTyped(t *testing.T) {
	c, _ := newTestCheatsSection(t, nil, nil)
	openTestForm(t, c, -1, "Lives", "160ef100 0009")
	c.saveForm(c.focus)
	if c.form != nil {
		t.Fatalf("form still open: %q", c.form.err)
	}
	if got := c.gameSettings.Cheats.Custom[0].Code; got != "160ef100 0009" {
		t.Errorf("stored code %q, want it as typed", got)
	}
}

// cheatsByCart serves one game with one Action Replay set per cartridge,
// filtered by CRC-32
type cheatsByCart struct{}

func (cheatsByCart) GameCheats(string) (content.GameCheats, bool) {
	return content.GameCheats{Sets: []content.CheatSet{
		{CheatFilter: content.CheatFilter{CRC32: []string{"aaaaaaaa"}}, ActionReplay: []content.GameCheat{{Name: "First", Code: "160EF100 0001"}}},
		{CheatFilter: content.CheatFilter{CRC32: []string{"bbbbbbbb"}}, ActionReplay: []content.GameCheat{{Name: "Second", Code: "160EF100 0002"}}},
	}}, true
}

func TestCheatsFollowSelectedCart(t *testing.T) {
	cb := &fakeCallback{md: map[string]content.GameMetadata{"game": {Releases: []content.Release{
		{Label: "Retail", Content: content.ContentFinal, Media: []content.Media{{CRC32: "aaaaaaaa"}}},
		{Label: "Retail", Revision: "Rev A", Content: content.ContentFinal, Media: []content.Media{{CRC32: "bbbbbbbb"}}},
	}}}}
	c := NewCheatsSection(cb, cheatsByCart{}, cheats.SystemSaturn, true, testRAMSpaces, func() int { return 800 })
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
