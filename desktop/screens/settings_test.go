// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/types"
)

func newTestSettingsScreen() *SettingsScreen {
	return NewSettingsScreen(nil, storage.DefaultLibrary(), storage.DefaultConfig(), nil, 0, coreif.SystemInfo{}, "", "", nil, nil)
}

func TestSettingsSelectSection(t *testing.T) {
	s := newTestSettingsScreen()

	s.SelectSection(SettingsSectionLibrary)

	if got := s.sections[s.selected].focusKey; got != SettingsSectionLibrary {
		t.Errorf("selected section = %q, want %q", got, SettingsSectionLibrary)
	}
	if s.pendingFocus != SettingsSectionLibrary {
		t.Errorf("pendingFocus = %q, want %q", s.pendingFocus, SettingsSectionLibrary)
	}
}

// settingsTestCallback accepts rebuild requests
type settingsTestCallback struct{ types.ScreenCallback }

func (settingsTestCallback) RequestRebuild() {}

// TestSettingsProfileNameFocus holds the profile name field to getting its
// focus back after a rebuild, and to navigation moving into and out of it.
func TestSettingsProfileNameFocus(t *testing.T) {
	dir := t.TempDir()
	for _, env := range []string{"XDG_DATA_HOME", "HOME", "USERPROFILE", "APPDATA"} {
		t.Setenv(env, dir)
	}
	config := storage.DefaultConfig()
	id := config.AddProfile(storage.ControllerProfile{SDLID: "a", Controller: "Pad", Name: "one"})
	s := NewSettingsScreen(settingsTestCallback{}, storage.DefaultLibrary(), config, nil, 0, coreif.SystemInfo{}, "", "", nil, nil)
	s.SelectSection("section-input")
	s.Build()
	s.target("input-profile-" + id + "-edit").(*widget.Button).Click()
	event.ExecuteDeferred()
	s.Build()
	s.ClearPendingFocus()

	before := s.target("input-name")
	if before == nil {
		t.Fatal("no name field")
	}
	s.SaveFocusState(before)
	s.Build()
	field := s.target("input-name")
	if field == before {
		t.Fatal("the field was not rebuilt")
	}
	if got := s.GetPendingFocus(); got != field {
		t.Errorf("focus after a rebuild = %v, want the name field", got)
	}

	below := s.FindFocusInDirection(field, types.DirDown)
	if below == nil || below != s.target("input-profile-rumble-dec") {
		t.Fatalf("down from the field = %v, want the rumble row", below)
	}
	if got := s.FindFocusInDirection(below, types.DirUp); got != field {
		t.Errorf("up from the rumble row = %v, want the name field", got)
	}
}

func TestSettingsSelectSectionUnknown(t *testing.T) {
	s := newTestSettingsScreen()
	s.selected = 2
	s.SetPendingFocus("section-input")

	s.SelectSection("section-missing")

	if s.selected != 2 {
		t.Errorf("selected = %d, want 2", s.selected)
	}
	if s.pendingFocus != "section-input" {
		t.Errorf("pendingFocus = %q, want 'section-input'", s.pendingFocus)
	}
}
