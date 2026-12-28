// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// inputFocus records the buttons and pending focus a section registers
type inputFocus struct {
	targets map[string]widget.Focuser
	pending string
}

func newInputFocus() *inputFocus {
	return &inputFocus{targets: make(map[string]widget.Focuser)}
}

func (f *inputFocus) RegisterFocusButton(key string, btn *widget.Button) { f.targets[key] = btn }
func (f *inputFocus) RegisterFocusWidget(key string, w widget.Focuser)   { f.targets[key] = w }
func (f *inputFocus) SetPendingFocus(key string)                         { f.pending = key }
func (f *inputFocus) SetScrollContainer(*widgets.ScrollView)             {}
func (f *inputFocus) SaveScrollPosition()                                {}
func (f *inputFocus) RestoreScrollPosition()                             {}
func (f *inputFocus) ResetScrollPosition()                               {}
func (f *inputFocus) RegisterScrollBar(key string, _ *widgets.ScrollView, bar *widget.Slider) {
	f.targets[key] = bar
}
func (f *inputFocus) RegisterNavZone(string, string, []string, int) {}
func (f *inputFocus) SetNavTransition(string, int, string, int)     {}

// inputCallback counts rebuild requests
type inputCallback struct {
	types.ScreenCallback
	rebuilds int
}

func (c *inputCallback) RequestRebuild() { c.rebuilds++ }

// pressInputButton clicks the button f and runs its handlers
func pressInputButton(t *testing.T, f widget.Focuser) {
	t.Helper()
	btn, ok := f.(*widget.Button)
	if !ok {
		t.Fatalf("%T is not a button", f)
	}
	btn.Click()
	event.ExecuteDeferred()
}

// inputButtonLabel returns the label the button f shows
func inputButtonLabel(t *testing.T, f widget.Focuser) string {
	t.Helper()
	btn, ok := f.(*widget.Button)
	if !ok {
		t.Fatalf("%T is not a button", f)
	}
	btn.Validate()
	return btn.Text().Label
}

func TestProfileDeleteTwoPresses(t *testing.T) {
	// Keep any config write in a temp data directory
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", dir)

	config := storage.DefaultConfig()
	p1 := config.AddProfile(storage.ControllerProfile{Name: "Pad"})
	p2 := config.AddProfile(storage.ControllerProfile{Name: "Other"})
	config.SetPlayerProfile(0, p1)
	s := NewInputSection(&inputCallback{}, config, coreif.SystemInfo{})
	focus := newInputFocus()
	s.focus = focus
	delKey := "input-profile-" + p1 + "-delete"
	build := func() {
		profs := config.Values().Input.Profiles
		s.buildProfileRow(focus, &profs[0])
	}

	// The first press arms the delete and keeps focus on it
	build()
	pressInputButton(t, focus.targets[delKey])
	if len(config.Values().Input.Profiles) != 2 {
		t.Fatal("profile deleted on the first press")
	}
	if focus.pending != delKey {
		t.Errorf("pending focus = %q, want %q", focus.pending, delKey)
	}
	build()
	if got := inputButtonLabel(t, focus.targets[delKey]); got != "Confirm Delete" {
		t.Fatalf("armed label = %q, want Confirm Delete", got)
	}

	// Back cancels the armed delete
	if !s.HandleBack() {
		t.Error("HandleBack did not report the cancel")
	}
	if s.HandleBack() {
		t.Error("HandleBack handled with nothing armed")
	}
	build()
	if got := inputButtonLabel(t, focus.targets[delKey]); got != "Delete" {
		t.Errorf("label after Back = %q, want Delete", got)
	}

	// Two presses delete the profile and unassign its player
	pressInputButton(t, focus.targets[delKey])
	build()
	pressInputButton(t, focus.targets[delKey])
	input := config.Values().Input
	if len(input.Profiles) != 1 || input.Profiles[0].ID != p2 {
		t.Errorf("profiles = %+v, want only %s", input.Profiles, p2)
	}
	if input.Players[0].Profile != "" {
		t.Errorf("player 1 profile = %q, want none", input.Players[0].Profile)
	}
	if focus.pending != "input-new-profile" {
		t.Errorf("pending focus = %q, want New Profile", focus.pending)
	}
}

// useTempDataDir keeps any config write in a temp data directory
func useTempDataDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("APPDATA", dir)
}

func TestProfileSticksRow(t *testing.T) {
	useTempDataDir(t)

	tests := []struct {
		name   string
		sticks int
		stored string
		labels []string // shown label, then after each press
		saved  []string // stored value after each press
	}{
		{"1-stick core from empty", 1, "", []string{"Left stick as D-pad", "Left analog", "Left stick as D-pad"},
			[]string{storage.SticksLeft, storage.SticksDpad}},
		{"1-stick core with left_right stored", 1, storage.SticksLeftRight, []string{"Left analog", "Left stick as D-pad"},
			[]string{storage.SticksDpad}},
		{"1-stick core with unknown stored", 1, "right", []string{"Left stick as D-pad", "Left analog"},
			[]string{storage.SticksLeft}},
		{"2-stick core cycles all three", 2, storage.SticksDpad, []string{"Left stick as D-pad", "Left analog", "Left + Right analog", "Left stick as D-pad"},
			[]string{storage.SticksLeft, storage.SticksLeftRight, storage.SticksDpad}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := storage.DefaultConfig()
			id := config.AddProfile(storage.ControllerProfile{Name: "Pad", Sticks: tt.stored})
			cb := &inputCallback{}
			s := NewInputSection(cb, config, coreif.SystemInfo{Analog: coreif.AnalogInfo{Sticks: tt.sticks}})
			s.profileID = id
			focus := newInputFocus()
			s.focus = focus
			stored := func() *storage.ControllerProfile {
				input := config.Values().Input
				return input.ProfileByID(id)
			}
			build := func() {
				s.buildProfileSticksRow(focus, stored())
			}

			build()
			if got := inputButtonLabel(t, focus.targets["input-profile-sticks"]); got != tt.labels[0] {
				t.Fatalf("initial label = %q, want %q", got, tt.labels[0])
			}
			for i, want := range tt.saved {
				pressInputButton(t, focus.targets["input-profile-sticks"])
				if got := stored().Sticks; got != want {
					t.Fatalf("press %d: stored = %q, want %q", i+1, got, want)
				}
				if focus.pending != "input-profile-sticks" {
					t.Errorf("press %d: pending focus = %q, want input-profile-sticks", i+1, focus.pending)
				}
				build()
				if got := inputButtonLabel(t, focus.targets["input-profile-sticks"]); got != tt.labels[i+1] {
					t.Fatalf("press %d: label = %q, want %q", i+1, got, tt.labels[i+1])
				}
			}
		})
	}
}

func TestProfileNavZonesSticks(t *testing.T) {
	s := &InputSection{view: inputViewProfile}
	if got := s.NavZones(); len(got) != 3 || got[1] != "input-pad-bindings" {
		t.Errorf("no analog: zones = %v, want rumble, bindings, actions", got)
	}
	s.systemInfo.Analog.Sticks = 1
	if got := s.NavZones(); len(got) != 4 || got[1] != "input-profile-sticks" {
		t.Errorf("analog: zones = %v, want rumble, sticks, bindings, actions", got)
	}
}

// newProfileFixture is an input section whose connected controllers the
// test sets, showing the new-profile view.
type newProfileFixture struct {
	*InputSection
	config *storage.Config
	focus  *inputFocus
	cb     *inputCallback
	pads   []padModel
}

func newNewProfileFixture(t *testing.T, pads []padModel, profiles ...storage.ControllerProfile) *newProfileFixture {
	t.Helper()
	useTempDataDir(t)
	f := &newProfileFixture{
		config: storage.DefaultConfig(),
		focus:  newInputFocus(),
		cb:     &inputCallback{},
		pads:   pads,
	}
	for _, p := range profiles {
		f.config.AddProfile(p)
	}
	f.InputSection = NewInputSection(f.cb, f.config, coreif.SystemInfo{})
	f.listModels = func() []padModel { return f.pads }
	f.Build(f.focus)
	pressInputButton(t, f.focus.targets["input-new-profile"])
	f.rebuild()
	return f
}

// rebuild builds the section again, as a requested rebuild does
func (f *newProfileFixture) rebuild() {
	f.focus.targets = make(map[string]widget.Focuser)
	f.Build(f.focus)
}

func (f *newProfileFixture) press(t *testing.T, key string) {
	t.Helper()
	pressInputButton(t, f.focus.targets[key])
	f.rebuild()
}

func (f *newProfileFixture) check(t *testing.T, controller, name string) {
	t.Helper()
	if f.newController != controller {
		t.Errorf("selected controller = %q, want %q", f.newController, controller)
	}
	if got := f.nameInput.GetText(); got != name {
		t.Errorf("name = %q, want %q", got, name)
	}
}

var (
	padA = padModel{sdlID: "a", name: "Pad A", count: 1}
	padB = padModel{sdlID: "b", name: "Pad B", count: 1}
)

func profileFor(m padModel, name string) storage.ControllerProfile {
	return storage.ControllerProfile{SDLID: m.sdlID, Controller: m.name, Name: name}
}

func TestNewProfileDefaults(t *testing.T) {
	tests := []struct {
		name       string
		profiles   []storage.ControllerProfile
		controller string
		suggested  string
	}{
		{"no profiles", nil, "Pad A", "Profile 1"},
		{"first has a profile", []storage.ControllerProfile{profileFor(padA, "default")}, "Pad B", "Profile 1"},
		{"all have profiles", []storage.ControllerProfile{profileFor(padA, "default"), profileFor(padB, "x")}, "Pad A", "Profile 1"},
		{"lowest free number", []storage.ControllerProfile{
			profileFor(padB, "Profile 2"), profileFor(padA, "Profile 1"), profileFor(padA, "Profile 3"),
		}, "Pad A", "Profile 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newNewProfileFixture(t, []padModel{padA, padB}, tt.profiles...)
			f.check(t, tt.controller, tt.suggested)
			if f.focus.pending != "input-newp-create" {
				t.Errorf("pending focus = %q, want Create", f.focus.pending)
			}

			before := len(f.config.Values().Input.Profiles)
			f.press(t, "input-newp-create")
			profs := f.config.Values().Input.Profiles
			if len(profs) != before+1 {
				t.Fatalf("%d profiles, want %d", len(profs), before+1)
			}
			if p := profs[before]; p.Controller != tt.controller || p.Name != tt.suggested {
				t.Errorf("created %q for %q, want %q for %q", p.Name, p.Controller, tt.suggested, tt.controller)
			}
		})
	}
}

func TestNewProfileControllerChange(t *testing.T) {
	f := newNewProfileFixture(t, []padModel{padA, padB}, profileFor(padB, "Profile 1"))
	f.check(t, "Pad A", "Profile 1")

	// The suggestion follows the controller
	f.press(t, "input-model-1")
	f.check(t, "Pad B", "Profile 2")

	// A typed name stays
	f.nameInput.SetText("mine")
	f.press(t, "input-model-0")
	f.check(t, "Pad A", "mine")

	// An empty name gets a suggestion again
	f.nameInput.SetText(" ")
	f.press(t, "input-model-1")
	f.check(t, "Pad B", "Profile 2")
}

func TestNewProfileErrorKeepsName(t *testing.T) {
	f := newNewProfileFixture(t, []padModel{padA}, profileFor(padA, "taken"))

	f.nameInput.SetText("taken")
	f.press(t, "input-newp-create")
	if f.nameError == "" {
		t.Error("no error for a name in use")
	}
	f.check(t, "Pad A", "taken")

	f.nameInput.SetText("")
	f.press(t, "input-newp-create")
	if f.nameError != "Name required" {
		t.Errorf("error = %q, want Name required", f.nameError)
	}
	f.check(t, "Pad A", "")

	// The next new profile starts over
	f.press(t, "input-newp-cancel")
	f.press(t, "input-new-profile")
	f.check(t, "Pad A", "Profile 1")
}

func TestNewProfileHotPlug(t *testing.T) {
	f := newNewProfileFixture(t, nil)
	if f.focus.pending != "input-newp-cancel" || f.FirstNavZone() != "input-newp-actions" {
		t.Errorf("no controllers: pending %q zone %q, want Cancel and actions", f.focus.pending, f.FirstNavZone())
	}

	// change sets the connected controllers and holds Update to requesting
	// one rebuild for them
	change := func(pads ...padModel) {
		t.Helper()
		f.pads = pads
		before := f.cb.rebuilds
		f.Update()
		f.Update()
		if f.cb.rebuilds != before+1 {
			t.Fatalf("%d rebuilds for a controller change, want 1", f.cb.rebuilds-before)
		}
		f.rebuild()
		f.Update()
		if f.cb.rebuilds != before+1 {
			t.Fatal("rebuild requested with no controller change")
		}
	}

	change(padA)
	f.check(t, "Pad A", "Profile 1")
	if f.focus.pending != "input-newp-create" || f.FirstNavZone() != "input-models" {
		t.Errorf("connected: pending %q zone %q, want Create and models", f.focus.pending, f.FirstNavZone())
	}

	// Another controller leaves the selection and a typed name alone
	f.nameInput.SetText("mine")
	change(padA, padB)
	f.check(t, "Pad A", "mine")

	// Losing the selected one selects what is left
	change(padB)
	f.check(t, "Pad B", "mine")

	// The name outlasts having no controller
	change()
	if f.focus.pending != "input-newp-cancel" || f.focus.targets["input-newp-create"] != nil {
		t.Errorf("disconnected: pending %q, want Cancel and no Create", f.focus.pending)
	}
	change(padA)
	f.check(t, "Pad A", "mine")
}

// TestNewProfileHotPlugWhileTyping holds a controller change to leaving the
// focus on the name field while it is in use, unless the field goes away.
func TestNewProfileHotPlugWhileTyping(t *testing.T) {
	f := newNewProfileFixture(t, []padModel{padA})
	change := func(pads ...padModel) string {
		if f.focus.targets[nameFieldKey] != widget.Focuser(f.nameInput) {
			t.Fatal("name field is not registered for focus restoration")
		}
		f.nameInput.Focus(true)
		f.focus.pending = ""
		f.pads = pads
		f.Update()
		f.rebuild()
		return f.focus.pending
	}

	if got := change(padA, padB); got != "" {
		t.Errorf("connected: pending focus = %q, want none", got)
	}
	if got := change(padB); got != "" {
		t.Errorf("disconnected: pending focus = %q, want none", got)
	}
	if got := change(); got != "input-newp-cancel" {
		t.Errorf("none left: pending focus = %q, want Cancel", got)
	}
}

func TestProfileEditKeepsName(t *testing.T) {
	f := newNewProfileFixture(t, []padModel{padA}, profileFor(padA, "one"), profileFor(padA, "two"))
	f.press(t, "input-newp-cancel")
	id := f.config.Values().Input.Profiles[0].ID
	edit := "input-profile-" + id + "-edit"

	f.press(t, edit)
	if got := f.nameInput.GetText(); got != "one" {
		t.Fatalf("name = %q, want the saved name", got)
	}

	// A typed name outlasts another change and a rejected Done
	f.nameInput.SetText("two")
	f.press(t, "input-reset-pad")
	if got := f.nameInput.GetText(); got != "two" {
		t.Errorf("after a change: name = %q, want the typed name", got)
	}
	f.press(t, "input-profile-done")
	if got := f.nameInput.GetText(); got != "two" || f.nameError == "" {
		t.Errorf("rejected: name = %q error %q, want the typed name and an error", got, f.nameError)
	}

	// Leaving drops it
	f.HandleBack()
	f.rebuild()
	f.press(t, edit)
	if got := f.nameInput.GetText(); got != "one" {
		t.Errorf("reopened: name = %q, want the saved name", got)
	}
}

func TestCreateProfileSticksDefault(t *testing.T) {
	useTempDataDir(t)

	config := storage.DefaultConfig()
	s := NewInputSection(&inputCallback{}, config, coreif.SystemInfo{})
	s.focus = newInputFocus()
	s.newSDLID = "sdl1"
	s.newController = "Pad"
	s.nameInput = widgets.StyledTextInput("Profile name", false, 200)
	s.nameInput.SetText("one")

	s.createProfile()

	profs := config.Values().Input.Profiles
	if len(profs) != 1 {
		t.Fatalf("profiles = %+v, want one", profs)
	}
	if profs[0].Sticks != storage.SticksDpad {
		t.Errorf("new profile Sticks = %q, want %q", profs[0].Sticks, storage.SticksDpad)
	}
}
