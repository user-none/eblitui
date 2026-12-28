// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package gamecheats

import (
	"slices"
	"testing"

	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
)

// buttonCode returns a button code named name
func buttonCode(name string) content.ButtonCode {
	return content.ButtonCode{EntryText: content.EntryText{Name: name}, Input: "A, B"}
}

func TestLoadButtons(t *testing.T) {
	db := cheatFiles{
		"game": {
			Buttons: []content.ButtonSet{
				{
					CheatFilter: content.CheatFilter{CRC32: []string{"aaaaaaaa", "bbbbbbbb"}},
					Codes:       []content.ButtonCode{buttonCode("sound test"), buttonCode("Level Select")},
				},
				{
					CheatFilter: content.CheatFilter{CRC32: []string{"aaaaaaaa"}},
					Codes:       []content.ButtonCode{buttonCode("Debug Mode")},
				},
				{
					CheatFilter: content.CheatFilter{IDs: []string{"T-9"}},
					Codes:       []content.ButtonCode{buttonCode("By ID")},
				},
			},
			Passwords: []content.PasswordSet{{Lists: []content.PasswordList{passwordList("Levels")}}},
		},
		"device": one(content.GameCheat{Name: "Lives", Code: "FFFE00:0001"}),
	}
	// Button codes are kept for a build that gets no database cheats
	md := content.GameMetadata{Releases: []content.Release{
		{Content: "proto", Media: []content.Media{{CRC32: "bbbbbbbb"}}},
	}}
	settings := &storage.GameSettingsFile{}
	tests := []struct {
		name string
		t    Target
		want []string
	}{
		{"two sets, sorted by name", Target{Key: "game", CRC32: "aaaaaaaa"}, []string{"Debug Mode", "Level Select", "sound test"}},
		{"pre-production, upper case crc", Target{Key: "game", CRC32: "BBBBBBBB"}, []string{"Level Select", "sound test"}},
		{"by id", Target{Key: "game", ID: "T-9", CRC32: "cccccccc"}, []string{"By ID"}},
		{"build not listed", Target{Key: "game", CRC32: "cccccccc"}, nil},
		{"only device cheats", Target{Key: "device", CRC32: "aaaaaaaa"}, nil},
		{"no file", Target{Key: "missing", CRC32: "aaaaaaaa"}, nil},
	}
	for _, tt := range tests {
		var got []string
		for _, c := range Load(tt.t, md, db, settings, cheats.SystemMegaDrive, true, ramSpaces).Buttons {
			got = append(got, c.Name)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: codes %v, want %v", tt.name, got, tt.want)
		}
	}
	s := Load(Target{Key: "game", CRC32: "aaaaaaaa"}, md, nil, settings, cheats.SystemMegaDrive, true, ramSpaces)
	if s.Buttons != nil || s.Passwords != nil {
		t.Errorf("nil cheat files: codes %v lists %v, want none", s.Buttons, s.Passwords)
	}
}
