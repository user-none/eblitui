// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package gamecheats

import (
	"errors"
	"testing"

	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
)

// fakeProvider serves cheats for the serials in its map.
type fakeProvider map[string]content.GameCheats

func (f fakeProvider) GameCheats(serial string) (content.GameCheats, bool) {
	gc, ok := f[serial]
	return gc, ok
}

func TestLoadFromProvider(t *testing.T) {
	p := fakeProvider{"T-1234G": {Serial: "T-1234G", MasterCode: "F6000914 C305", Cheats: []content.GameCheat{
		{Name: "Lives", Code: "160EF100 0009"},
		{Name: "Broken", Code: "not a code"},
		{Name: "Time", Code: "160C5238 0000\n360C523A 0063"},
	}}}
	settings := &storage.GameSettingsFile{}

	s := Load("T-1234G", p, settings, cheats.SystemSaturn, true, ramSpaces)
	if len(s.Database) != 2 {
		t.Fatalf("database = %+v, want the 2 cheats that parse", s.Database)
	}
	if s.Database[0].Name != "Lives" || s.Database[0].ID != "160EF1000009" || s.Database[0].Code != "160EF100 0009" {
		t.Errorf("database 0 = %+v", s.Database[0])
	}
	if s.Database[1].Name != "Time" || s.Database[1].ID != "160C52380000360C523A0063" || len(s.Database[1].Ops) != 2 {
		t.Errorf("database 1 = %+v", s.Database[1])
	}

	if s := Load("T-9999G", p, settings, cheats.SystemSaturn, true, ramSpaces); s.Database != nil {
		t.Errorf("game without an entry: database = %+v, want none", s.Database)
	}
	if s := Load("T-1234G", nil, settings, cheats.SystemSaturn, true, ramSpaces); s.Database != nil {
		t.Errorf("nil provider: database = %+v, want none", s.Database)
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
	p := fakeProvider{"MK-1079-00": {Serial: "MK-1079-00", Cheats: []content.GameCheat{
		{Name: "RAM", Code: "FFFE5E:0001"},
		{Name: "ROM", Code: "RHDT-C6VJ"},
		{Name: "ROM and RAM", Code: "01C728:4E71\nFFFE5E:0001"},
	}}}
	settings := &storage.GameSettingsFile{Cheats: storage.CheatSettings{Custom: []storage.CustomCheat{
		{Name: "My ROM", Code: "RHDT-C6VJ"},
		{Name: "My RAM", Code: "FFFE5E:0001"},
	}}}

	s := Load("MK-1079-00", p, settings, cheats.SystemMegaDrive, true, ramSpaces)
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
	s = Load("MK-1079-00", p, settings, cheats.SystemMegaDrive, true, all)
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
	gc := content.GameCheats{Serial: "T-83096-00", MasterCode: "REDT-C6X2", MasterCodeRequired: true, Cheats: []content.GameCheat{
		{Name: "Invincibility", Code: "AVNT-CA8L"},
	}}

	s := Load("T-83096-00", fakeProvider{"T-83096-00": gc}, settings, cheats.SystemMegaDrive, true, all)
	if s.Master == nil || s.Master.ID != "REDT-C6X2" || s.Master.Name != "Master code" {
		t.Fatalf("master = %+v, want the master code", s.Master)
	}
	if len(s.Database) != 1 {
		t.Errorf("database = %+v, want only the listed cheat", s.Database)
	}

	for name, g := range map[string]content.GameCheats{
		"not required": {MasterCode: "REDT-C6X2"},
		"empty":        {MasterCodeRequired: true},
		"invalid":      {MasterCode: "NOT A CODE", MasterCodeRequired: true},
	} {
		if s := Load("X", fakeProvider{"X": g}, settings, cheats.SystemMegaDrive, true, all); s.Master != nil {
			t.Errorf("%s: master = %+v, want none", name, s.Master)
		}
	}
	if s := Load("T-83096-00", fakeProvider{"T-83096-00": gc}, settings, cheats.SystemMegaDrive, true, ramSpaces); s.Master != nil {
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
