// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package gamecheats

import (
	"encoding/json"
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/user-none/eblitui/desktop/cheats"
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

// key returns a Target with only the entry key.
func key(k string) Target { return Target{Key: k} }

func TestLoadFromCheatFiles(t *testing.T) {
	p := cheatFiles{"game": one(
		content.GameCheat{Name: "Lives", Code: "160EF100 0009"},
		content.GameCheat{Name: "Broken", Code: "not a code"},
		content.GameCheat{Name: "Time", Code: "160C5238 0000\n360C523A 0063"},
	)}
	settings := &storage.GameSettingsFile{}

	s := Load(key("game"), content.GameMetadata{}, p, settings, cheats.SystemSaturn, true, ramSpaces)
	if len(s.Database) != 2 {
		t.Fatalf("database = %+v, want the 2 cheats that parse", s.Database)
	}
	if s.Database[0].Name != "Lives" || s.Database[0].ID != "160EF1000009" || s.Database[0].Code != "160EF100 0009" {
		t.Errorf("database 0 = %+v", s.Database[0])
	}
	if s.Database[1].Name != "Time" || s.Database[1].ID != "160C52380000360C523A0063" || len(s.Database[1].Ops) != 2 {
		t.Errorf("database 1 = %+v", s.Database[1])
	}

	if s := Load(key("other"), content.GameMetadata{}, p, settings, cheats.SystemSaturn, true, ramSpaces); s.Database != nil {
		t.Errorf("game without an entry: database = %+v, want none", s.Database)
	}
	if s := Load(key("game"), content.GameMetadata{}, nil, settings, cheats.SystemSaturn, true, ramSpaces); s.Database != nil {
		t.Errorf("no cheat files: database = %+v, want none", s.Database)
	}
}

// ramSpaces are the spaces of a core with memory access and no ROM access
var ramSpaces = cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat)

func testSet() Set {
	return Set{
		Database: []cheats.Cheat{
			{Name: "DB Lives", ID: "160EF1000000"},
			{Name: "DB Time", ID: "160C52380000"},
		},
		Custom: ParseCustom([]storage.CustomCheat{
			{Name: "My Lives", Code: "160EF100 0000"},
			{Name: "Broken", Code: "not a code"},
			{Name: "Mine", Code: "160EF102+0063"},
		}, cheats.SystemSaturn, true, ramSpaces),
	}
}

func TestParseCustom(t *testing.T) {
	s := testSet()
	if s.Custom[0].Err != nil || s.Custom[0].Cheat.Name != "My Lives" || s.Custom[0].Cheat.ID != "160EF1000000" {
		t.Errorf("custom 0 = %+v", s.Custom[0])
	}
	if s.Custom[1].Err == nil {
		t.Error("invalid custom code parsed without an error")
	}
	if s.Custom[2].Code != "160EF102+0063" {
		t.Errorf("custom 2 code = %q, want it as entered", s.Custom[2].Code)
	}
}

func TestEnabled(t *testing.T) {
	s := testSet()
	settings := &storage.GameSettingsFile{}
	settings.SetCheatEnabled("160EF1000000", true) // custom and database share it
	settings.SetCheatEnabled("160C52380000", true)
	settings.SetCheatEnabled("GONE", true)

	got := s.Enabled(settings)
	if len(got) != 2 || got[0].Name != "My Lives" || got[1].Name != "DB Time" {
		t.Errorf("enabled = %+v, want My Lives then DB Time", got)
	}
}

func TestNameOfID(t *testing.T) {
	s := testSet()
	if name, ok := s.NameOfID("160EF1000000", -1); !ok || name != "My Lives" {
		t.Errorf("custom first: %q %v", name, ok)
	}
	if name, ok := s.NameOfID("160EF1000000", 0); !ok || name != "DB Lives" {
		t.Errorf("skipping the custom cheat: %q %v", name, ok)
	}
	if _, ok := s.NameOfID("160EF1020063", 2); ok {
		t.Error("found the skipped cheat")
	}
	if _, ok := s.NameOfID("NONE", -1); ok {
		t.Error("found a missing ID")
	}
}

func TestLoadLeavesOutUnsupportedSpaces(t *testing.T) {
	p := cheatFiles{"game": one(
		content.GameCheat{Name: "RAM", Code: "FFFE5E:0001"},
		content.GameCheat{Name: "ROM", Code: "RHDT-C6VJ"},
		content.GameCheat{Name: "ROM and RAM", Code: "01C728:4E71\nFFFE5E:0001"},
	)}
	settings := &storage.GameSettingsFile{Cheats: storage.CheatSettings{Custom: []storage.CustomCheat{
		{Name: "My ROM", Code: "RHDT-C6VJ"},
		{Name: "My RAM", Code: "FFFE5E:0001"},
	}}}

	s := Load(key("game"), content.GameMetadata{}, p, settings, cheats.SystemMegaDrive, true, ramSpaces)
	if len(s.Database) != 1 || s.Database[0].Name != "RAM" {
		t.Errorf("RAM only: database = %+v, want only the RAM cheat", s.Database)
	}
	if !errors.Is(s.Custom[0].Err, cheats.ErrNotSupported) {
		t.Errorf("RAM only: custom ROM cheat err = %v, want ErrNotSupported", s.Custom[0].Err)
	}
	if s.Custom[1].Err != nil {
		t.Errorf("RAM only: custom RAM cheat err = %v", s.Custom[1].Err)
	}

	all := cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat, cheats.SpaceROM)
	s = Load(key("game"), content.GameMetadata{}, p, settings, cheats.SystemMegaDrive, true, all)
	if len(s.Database) != 3 {
		t.Errorf("RAM and ROM: database = %+v, want all 3", s.Database)
	}
	if s.Custom[0].Err != nil || s.Custom[1].Err != nil {
		t.Errorf("RAM and ROM: custom errs %v, %v", s.Custom[0].Err, s.Custom[1].Err)
	}
}

func TestLoadMasterCode(t *testing.T) {
	all := cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat, cheats.SpaceROM)
	settings := &storage.GameSettingsFile{}
	gc := one(content.GameCheat{Name: "Invincibility", Code: "AVNT-CA8L"})
	gc.MasterCodes = []content.MasterCode{{Code: "REDT-C6X2", Required: true}}

	s := Load(key("game"), content.GameMetadata{}, cheatFiles{"game": gc}, settings, cheats.SystemMegaDrive, true, all)
	if s.Master == nil || s.Master.ID != "REDT-C6X2" || s.Master.Name != "Master code" {
		t.Fatalf("master = %+v, want the master code", s.Master)
	}
	if len(s.Database) != 1 {
		t.Errorf("database = %+v, want only the listed cheat", s.Database)
	}

	for name, m := range map[string]content.MasterCode{
		"not required": {Code: "REDT-C6X2"},
		"empty":        {Required: true},
		"invalid":      {Code: "NOT A CODE", Required: true},
	} {
		g := content.GameCheats{MasterCodes: []content.MasterCode{m}}
		if s := Load(key("x"), content.GameMetadata{}, cheatFiles{"x": g}, settings, cheats.SystemMegaDrive, true, all); s.Master != nil {
			t.Errorf("%s: master = %+v, want none", name, s.Master)
		}
	}
	if s := Load(key("game"), content.GameMetadata{}, cheatFiles{"game": gc}, settings, cheats.SystemMegaDrive, true, ramSpaces); s.Master != nil {
		t.Errorf("no ROM access: master = %+v, want none", s.Master)
	}
}

func TestApplied(t *testing.T) {
	master := cheats.Cheat{Name: "Master code", ID: "M", Ops: []cheats.Op{{Space: cheats.SpaceROM}}}
	rom := cheats.Cheat{Name: "ROM", ID: "R", Ops: []cheats.Op{{Space: cheats.SpaceBus}, {Space: cheats.SpaceROM}}}
	ram := cheats.Cheat{Name: "RAM", ID: "B", Ops: []cheats.Op{{Space: cheats.SpaceBus}}}

	s := Set{Master: &master}
	if got := s.Applied([]cheats.Cheat{ram, rom}); len(got) != 3 || got[0].ID != "M" || got[1].ID != "B" || got[2].ID != "R" {
		t.Errorf("with a ROM cheat: %+v, want the master code first", got)
	}
	if got := s.Applied([]cheats.Cheat{ram}); len(got) != 1 || got[0].ID != "B" {
		t.Errorf("RAM cheats only: %+v, want no master code", got)
	}
	if got := (Set{}).Applied([]cheats.Cheat{rom}); len(got) != 1 || got[0].ID != "R" {
		t.Errorf("no master code: %+v", got)
	}
}

func TestDatabaseCheatsAllowed(t *testing.T) {
	final := func(dist string) content.Release {
		return content.Release{Content: content.ContentFinal, Distribution: dist}
	}
	tests := []struct {
		name     string
		releases []content.Release
		want     bool
	}{
		{"no releases", nil, true},
		{"retail", []content.Release{final(content.DistributionRetail)}, true},
		{"rerelease", []content.Release{final(content.DistributionRerelease)}, true},
		{"compilation", []content.Release{final(content.DistributionCompilation)}, true},
		{"channel", []content.Release{final(content.DistributionChannel)}, true},
		{"no distribution", []content.Release{final("")}, true},
		{"final and proto", []content.Release{{Content: "proto"}, final(content.DistributionRetail)}, true},
	}
	for _, c := range content.BuildContents {
		tests = append(tests, struct {
			name     string
			releases []content.Release
			want     bool
		}{c, []content.Release{{Content: c}}, false})
	}
	for _, tt := range tests {
		if got := DatabaseCheatsAllowed(tt.releases); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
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

func TestMasterFor(t *testing.T) {
	codes := []content.MasterCode{
		{Code: "ALL"},
		{CheatFilter: content.CheatFilter{IDs: []string{"T-1"}}, Code: "ID", Required: true},
		{CheatFilter: content.CheatFilter{CRC32: []string{"aabbccdd"}}, Code: "CRC"},
	}
	tests := []struct {
		name string
		t    Target
		want string
	}{
		{"crc over id", Target{ID: "T-1", CRC32: "aabbccdd"}, "CRC"},
		{"id over none", Target{ID: "T-1", CRC32: "11111111"}, "ID"},
		{"none", Target{ID: "T-2"}, "ALL"},
	}
	for _, tt := range tests {
		m, ok := masterFor(codes, tt.t)
		if !ok || m.Code != tt.want {
			t.Errorf("%s: got %+v %v, want %s", tt.name, m, ok, tt.want)
		}
	}
	if _, ok := masterFor(codes[1:], Target{ID: "T-2"}); ok {
		t.Error("no matching entry: got a master code")
	}
}

func TestLoadFiltersSets(t *testing.T) {
	gc := content.GameCheats{
		MasterCodes: []content.MasterCode{
			{CheatFilter: content.CheatFilter{IDs: []string{"T-1"}}, Code: "000200:6002", Required: true},
			{CheatFilter: content.CheatFilter{CRC32: []string{"bbbbbbbb"}}, Code: "000200:6004"},
		},
		Sets: []content.CheatSet{
			{ActionReplay: []content.GameCheat{{Name: "b all", Code: "FFFE00:0001"}}},
			{CheatFilter: content.CheatFilter{IDs: []string{"T-1"}}, GameGenie: []content.GameCheat{{Name: "A id", Code: "000300:4E71"}}},
			{CheatFilter: content.CheatFilter{CRC32: []string{"aaaaaaaa"}}, ActionReplay: []content.GameCheat{{Name: "c crc", Code: "FFFE02:0001"}}},
			{CheatFilter: content.CheatFilter{IDs: []string{"T-2"}, CRC32: []string{"cccccccc"}}, ActionReplay: []content.GameCheat{{Name: "d both", Code: "FFFE04:0001"}}},
		},
	}
	md := content.GameMetadata{Releases: []content.Release{
		{Content: content.ContentFinal, Media: []content.Media{{CRC32: "aaaaaaaa"}, {CRC32: "bbbbbbbb"}, {CRC32: "cccccccc"}}},
		{Content: "proto", Media: []content.Media{{CRC32: "dddddddd"}}},
	}}
	p := cheatFiles{"game": gc}
	all := cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat, cheats.SpaceROM)
	settings := &storage.GameSettingsFile{}
	names := func(s Set) []string {
		var out []string
		for _, c := range s.Database {
			out = append(out, c.Name)
		}
		return out
	}
	tests := []struct {
		name   string
		t      Target
		want   []string
		master bool
	}{
		{"id and crc", Target{Key: "game", ID: "T-1", CRC32: "aaaaaaaa"}, []string{"A id", "b all", "c crc"}, true},
		{"crc master not required", Target{Key: "game", ID: "T-1", CRC32: "bbbbbbbb"}, []string{"A id", "b all"}, false},
		{"both filters", Target{Key: "game", ID: "T-2", CRC32: "cccccccc"}, []string{"b all", "d both"}, false},
		{"translation", Target{Key: "game", ID: "T-1", CRC32: "eeeeeeee"}, []string{"A id", "b all"}, true},
		{"no id or crc", Target{Key: "game"}, []string{"b all"}, false},
		{"pre-production", Target{Key: "game", ID: "T-1", CRC32: "dddddddd"}, nil, false},
	}
	for _, tt := range tests {
		s := Load(tt.t, md, p, settings, cheats.SystemMegaDrive, true, all)
		got := names(s)
		if len(got) != len(tt.want) {
			t.Errorf("%s: database %v, want %v", tt.name, got, tt.want)
			continue
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Errorf("%s: database %v, want %v", tt.name, got, tt.want)
				break
			}
		}
		if (s.Master != nil) != tt.master {
			t.Errorf("%s: master %+v, want present %v", tt.name, s.Master, tt.master)
		}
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
