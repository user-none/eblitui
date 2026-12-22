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
