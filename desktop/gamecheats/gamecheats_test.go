// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package gamecheats

import (
	"encoding/json"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
)

// cheatFiles is a file system of cheat files, a <key>.json file for each
// game key in its map.
type cheatFiles map[string]content.GameCheats

func (f cheatFiles) Open(name string) (fs.File, error) {
	files := fstest.MapFS{}
	for key, gc := range f {
		data, err := json.Marshal(gc)
		if err != nil {
			return nil, err
		}
		files[key+".json"] = &fstest.MapFile{Data: data}
	}
	return files.Open(name)
}

// one returns cheats with a single unfiltered set of Action Replay cheats.
func one(list ...content.GameCheat) content.GameCheats {
	return content.GameCheats{Sets: []content.CheatSet{{ActionReplay: list}}}
}

func TestMatches(t *testing.T) {
	tgt := Target{Key: "game", ID: "T-1", CRC32: "aabbccdd"}
	tests := []struct {
		name string
		f    content.CheatFilter
		want bool
	}{
		{"no filter", content.CheatFilter{}, true},
		{"id", content.CheatFilter{IDs: []string{"T-2", "T-1"}}, true},
		{"other id", content.CheatFilter{IDs: []string{"T-2"}}, false},
		{"crc", content.CheatFilter{CRC32: []string{"AABBCCDD"}}, true},
		{"other crc", content.CheatFilter{CRC32: []string{"11111111"}}, false},
		{"both", content.CheatFilter{IDs: []string{"T-1"}, CRC32: []string{"aabbccdd"}}, true},
		{"id matches, crc not", content.CheatFilter{IDs: []string{"T-1"}, CRC32: []string{"11111111"}}, false},
	}
	for _, tt := range tests {
		if got := matches(tt.f, tgt); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
	if matches(content.CheatFilter{IDs: []string{"T-1"}}, Target{Key: "game"}) {
		t.Error("row with no ID matched an ID filter")
	}
	if matches(content.CheatFilter{CRC32: []string{"aabbccdd"}}, Target{Key: "game"}) {
		t.Error("row with no CRC matched a CRC filter")
	}
}

func TestGameCodes(t *testing.T) {
	filter := content.CheatFilter{CRC32: []string{"aaaaaaaa"}}
	db := cheatFiles{"game": {
		Buttons:   []content.ButtonSet{{CheatFilter: filter, Codes: []content.ButtonCode{buttonCode("Level Select")}}},
		Passwords: []content.PasswordSet{{CheatFilter: filter, Lists: []content.PasswordList{passwordList("Levels")}}},
	}}
	buttons, passwords := GameCodes(Target{Key: "game", CRC32: "aaaaaaaa"}, db)
	if len(buttons) != 1 || buttons[0].Name != "Level Select" {
		t.Errorf("buttons = %+v, want Level Select", buttons)
	}
	if len(passwords) != 1 || passwords[0].Name != "Levels" {
		t.Errorf("passwords = %+v, want Levels", passwords)
	}
	if b, p := GameCodes(Target{Key: "game", CRC32: "bbbbbbbb"}, db); len(b) != 0 || len(p) != 0 {
		t.Errorf("another build got %+v and %+v", b, p)
	}
	if b, p := GameCodes(Target{Key: "game", CRC32: "aaaaaaaa"}, nil); len(b) != 0 || len(p) != 0 {
		t.Errorf("no cheat files gave %+v and %+v", b, p)
	}
}

func TestSelectedTarget(t *testing.T) {
	g := &storage.GameEntry{GameID: "game", SelectedCart: 1, Carts: []storage.GameCart{
		{File: "a", ID: "T-1", CRC32: "aaaaaaaa"},
		{File: "b", ID: "T-2", CRC32: "bbbbbbbb"},
	}}
	if got := SelectedTarget(g); got != (Target{Key: "game", ID: "T-2", CRC32: "bbbbbbbb"}) {
		t.Errorf("cartridge: %+v", got)
	}
	d := &storage.GameEntry{GameID: "disc", Discs: []storage.GameDisc{{ID: "T-9", CRC32: "cccccccc"}}}
	if got := SelectedTarget(d); got != (Target{Key: "disc", ID: "T-9", CRC32: "cccccccc", Disc: true}) {
		t.Errorf("disc: %+v", got)
	}
	if got := TargetAt(g, false, 5); got != (Target{Key: "game"}) {
		t.Errorf("out of range: %+v", got)
	}
}
