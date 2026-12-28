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

// passwordList returns a password list named name with one row
func passwordList(name string) content.PasswordList {
	return content.PasswordList{
		EntryText: content.EntryText{Name: name},
		Rows:      []content.PasswordRow{{Password: "PASS", Effect: "Level 1"}},
	}
}

func TestLoadPasswords(t *testing.T) {
	db := cheatFiles{
		"game": {
			Buttons: []content.ButtonSet{{Codes: []content.ButtonCode{buttonCode("Level Select")}}},
			Passwords: []content.PasswordSet{
				{
					CheatFilter: content.CheatFilter{CRC32: []string{"aaaaaaaa", "bbbbbbbb"}},
					Lists:       []content.PasswordList{passwordList("World Passwords")},
				},
				{
					CheatFilter: content.CheatFilter{CRC32: []string{"aaaaaaaa"}},
					Lists:       []content.PasswordList{passwordList("boss passwords")},
				},
			},
		},
		"device": one(content.GameCheat{Name: "Lives", Code: "FFFE00:0001"}),
	}
	tests := []struct {
		name string
		t    Target
		want []string
	}{
		{"two sets, sorted by name", Target{Key: "game", CRC32: "aaaaaaaa"}, []string{"boss passwords", "World Passwords"}},
		{"one set", Target{Key: "game", CRC32: "bbbbbbbb"}, []string{"World Passwords"}},
		{"build not listed", Target{Key: "game", CRC32: "cccccccc"}, nil},
		{"only device cheats", Target{Key: "device", CRC32: "aaaaaaaa"}, nil},
		{"no file", Target{Key: "missing", CRC32: "aaaaaaaa"}, nil},
	}
	for _, tt := range tests {
		var got []string
		for _, l := range Load(tt.t, content.GameMetadata{}, db, &storage.GameSettingsFile{}, cheats.SystemMegaDrive, true, ramSpaces).Passwords {
			got = append(got, l.Name)
			if len(l.Rows) != 1 {
				t.Errorf("%s: %s has %d rows, want 1", tt.name, l.Name, len(l.Rows))
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: lists %v, want %v", tt.name, got, tt.want)
		}
	}
}
