// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package cheats

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mdROM(addr, value uint32) Op {
	return Op{Kind: OpSet, Space: SpaceROM, Addr: addr, Size: 2, Mask: 0xFF, Value: value, BigEndian: true}
}

func mdRAM8(addr, value uint32) Op {
	return Op{Kind: OpSet, Space: SpaceBus, Addr: addr, Size: 1, Mask: 0xFF, Value: value}
}

func mdRAM16(addr, value uint32) Op {
	return Op{Kind: OpSet, Space: SpaceBus, Addr: addr, Size: 2, Mask: 0xFF, Value: value, BigEndian: true}
}

func TestSplitMegaDriveCodes(t *testing.T) {
	tests := []struct {
		code string
		want []string
	}{
		{"RHDT-C6VJ", []string{"RHDT-C6VJ"}},
		{"RHDT C6VJ", []string{"RHDT-C6VJ"}},
		{"RHDT C6VJ R1CT C6WW", []string{"RHDT-C6VJ", "R1CT-C6WW"}},
		{"RHDT-C6VJ+FFFE5E:0001\nFFD920:01", []string{"RHDT-C6VJ", "FFFE5E:0001", "FFD920:01"}},
		{"FFEFF-A0008  FFEFFA0008", []string{"FFEFF-A0008", "FFEFFA0008"}},
		{"ABCD", []string{"ABCD"}},
		{" + \n", nil},
	}
	for _, tc := range tests {
		if got := splitMegaDriveCodes(tc.code); !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.code, got, tc.want)
		}
	}
}

func TestMegaDriveGGDecodeSourceExample(t *testing.T) {
	// The format example from the encoding's documentation. Its address is
	// odd, so it is decoded here without the address checks.
	addr, value, err := mdGGDecode("ABD578F7")
	if err != nil || addr != 0xBE47BD || value != 0x1F00 {
		t.Errorf("got %06X:%04X, %v; want BE47BD:1F00", addr, value, err)
	}
}

func TestDecodeMegaDriveGG(t *testing.T) {
	tests := []struct {
		code string
		want Op
	}{
		{"RHDT-C6VJ", mdROM(0x01C728, 0x4E71)},
		{"R1CT-C6WW", mdROM(0x01C552, 0x4E75)},
		{"AJ9T-CA3A", mdROM(0x013F20, 0x6002)},
		{"AD7A-AA88", mdROM(0x00FADE, 0x6000)},
		// No dash, and lower case
		{"RHDTC6VJ", mdROM(0x01C728, 0x4E71)},
		{"rhdt-c6vj", mdROM(0x01C728, 0x4E71)},
	}
	for _, tc := range tests {
		got, ok, err := decodeMegaDriveGG(tc.code)
		if !ok || err != nil {
			t.Errorf("%s: ok %v, err %v", tc.code, ok, err)
			continue
		}
		if !reflect.DeepEqual(got, []Op{tc.want}) {
			t.Errorf("%s:\n got  %+v\n want %+v", tc.code, got, tc.want)
		}
	}
}

func TestDecodeMegaDriveGGRejected(t *testing.T) {
	for name, code := range map[string]string{
		"letter O":        "ROHT-C6VJ",
		"letter I":        "RHDT-C6VI",
		"odd address":     "ABD5-78F7",
		"outside the ROM": "REAE-A6TA",
	} {
		if _, ok, err := decodeMegaDriveGG(code); !ok || err == nil {
			t.Errorf("%s (%s): ok %v, err %v; want a rejected Game Genie code", name, code, ok, err)
		}
	}
}

func TestDecodeMegaDriveGGNotGG(t *testing.T) {
	for _, code := range []string{"FFFE5E:0001", "FFEFFA0008", "ABCD-EFG", "ABCDE-FGH", "ABCD+EFGH", "RHDT-C6V!"} {
		if _, ok, _ := decodeMegaDriveGG(code); ok {
			t.Errorf("%q recognized as a Game Genie code", code)
		}
	}
}

func TestDecodeMegaDriveAR(t *testing.T) {
	tests := []struct {
		code string
		want Op
	}{
		// RAM: $00VV is a byte write, at even and odd addresses
		{"FFFE5E:0001", mdRAM8(0xFFFE5E, 0x01)},
		{"FFD921:0063", mdRAM8(0xFFD921, 0x63)},
		{"FFD921:63", mdRAM8(0xFFD921, 0x63)},
		// RAM: any other value is a word write
		{"FFFFD0:0100", mdRAM16(0xFFFFD0, 0x0100)},
		// RAM mirror addresses are kept; the core maps them
		{"E0FE5E:0001", mdRAM8(0xE0FE5E, 0x01)},
		// ROM: always a word, including $00VV values
		{"01C728:4E71", mdROM(0x01C728, 0x4E71)},
		{"01C728:0001", mdROM(0x01C728, 0x0001)},
		{"01C728:01", mdROM(0x01C728, 0x0001)},
		// 10 digit forms
		{"FFEFFA0008", mdRAM8(0xFFEFFA, 0x08)},
		{"FFEFF-A0008", mdRAM8(0xFFEFFA, 0x08)},
		{"ffeffa0108", mdRAM16(0xFFEFFA, 0x0108)},
	}
	for _, tc := range tests {
		got, ok, err := decodeMegaDriveAR(tc.code)
		if !ok || err != nil {
			t.Errorf("%s: ok %v, err %v", tc.code, ok, err)
			continue
		}
		if !reflect.DeepEqual(got, []Op{tc.want}) {
			t.Errorf("%s:\n got  %+v\n want %+v", tc.code, got, tc.want)
		}
	}
}

func TestDecodeMegaDriveARRejected(t *testing.T) {
	for name, code := range map[string]string{
		"placeholder XX":     "FF9940:XX",
		"placeholder ??":     "FFA204:??",
		"partial":            "FFA204:h?",
		"3 digit value":      "FFA204:123",
		"odd ROM address":    "01C729:4E71",
		"odd RAM word":       "FFD921:0163",
		"I/O address":        "A10003:0040",
		"between ROM and IO": "400000:0001",
		"Z80 RAM":            "A00000:0001",
	} {
		if _, ok, err := decodeMegaDriveAR(code); !ok || err == nil {
			t.Errorf("%s (%s): ok %v, err %v; want a rejected Action Replay code", name, code, ok, err)
		}
	}
}

func TestDecodeMegaDriveARNotAR(t *testing.T) {
	for _, code := range []string{"RHDT-C6VJ", "FFFE5:0001", "FFFE5G:0001", "FFEFFA000", "FFEF-FA0008", "FFEFFA00089"} {
		if _, ok, _ := decodeMegaDriveAR(code); ok {
			t.Errorf("%q recognized as an Action Replay code", code)
		}
	}
}

func TestParseCodeMegaDrive(t *testing.T) {
	c, err := ParseCode("RHDT C6VJ + FFFE5E:0001\nAJ9T-CA3A", SystemMegaDrive, true)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	want := []Op{mdROM(0x01C728, 0x4E71), mdRAM8(0xFFFE5E, 0x01), mdROM(0x013F20, 0x6002)}
	if !reflect.DeepEqual(c.Ops, want) {
		t.Errorf("ops:\n got  %+v\n want %+v", c.Ops, want)
	}
	if !slices.Equal(c.Formats, []string{"Game Genie", "Action Replay"}) {
		t.Errorf("formats %q", c.Formats)
	}
	if c.ID != "RHDT-C6VJ+FFFE5E:0001+AJ9T-CA3A" {
		t.Errorf("ID %q", c.ID)
	}
	if c.Code != "RHDT-C6VJ FFFE5E:0001 AJ9T-CA3A" {
		t.Errorf("Code %q", c.Code)
	}
}

func TestParseCodeMegaDriveFormats(t *testing.T) {
	for code, want := range map[string][]string{
		"RHDT-C6VJ\nR1CT-C6WW":    {"Game Genie"},
		"FFFE5E:0001+FFD920:0001": {"Action Replay"},
		"01C728:4E71 FFFE5E:0001": {"Action Replay"},
	} {
		c, err := ParseCode(code, SystemMegaDrive, true)
		if err != nil || !slices.Equal(c.Formats, want) {
			t.Errorf("%q: formats %q, err %v; want %q", code, c.Formats, err, want)
		}
	}
}

func TestParseCodeMegaDriveErrors(t *testing.T) {
	tests := []struct {
		code    string
		wantErr string
	}{
		{"", "no code"},
		{"+", "unsupported code format"},
		{"HELLO", "unsupported code format"},
		{"RHDT-C6VJ FF9940:XX", "FF9940:XX: "},
		{"RHDT-C6VJ HELLO", "HELLO: unsupported code format"},
		{"ABD5-78F7", "odd address"},
	}
	for _, tc := range tests {
		_, err := ParseCode(tc.code, SystemMegaDrive, true)
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%q: err %v, want one containing %q", tc.code, err, tc.wantErr)
		}
	}
	if _, err := ParseCode("HELLO", SystemMegaDrive, true); !errors.Is(err, errUnsupportedFormat) {
		t.Errorf("single unsupported code: err %v, want errUnsupportedFormat", err)
	}
}

func TestParseCodeMegaDriveLittleEndianCore(t *testing.T) {
	c, err := ParseCode("RHDT-C6VJ FFD921:0063", SystemMegaDrive, false)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	rom := mdROM(0x01C728, 0x4E71)
	rom.BigEndian = false
	want := []Op{rom, mdRAM8(0xFFD920, 0x63)}
	if !reflect.DeepEqual(c.Ops, want) {
		t.Errorf("ops:\n got  %+v\n want %+v", c.Ops, want)
	}
}

func TestParseCodeSaturnFormats(t *testing.T) {
	c, err := ParseCode("160FFC12+0000", SystemSaturn, true)
	if err != nil || !slices.Equal(c.Formats, []string{"Action Replay"}) {
		t.Errorf("formats %q, err %v", c.Formats, err)
	}
}

func TestCheckSpaces(t *testing.T) {
	c, err := ParseCode("RHDT-C6VJ FFFE5E:0001", SystemMegaDrive, true)
	if err != nil {
		t.Fatalf("err %v", err)
	}
	ram := SpaceSet(SpaceBus, SpaceFlat)
	if err := CheckSpaces(c, ram); !errors.Is(err, ErrNotSupported) {
		t.Errorf("RAM only: err %v, want ErrNotSupported", err)
	}
	if err := CheckSpaces(c, SpaceSet(SpaceBus, SpaceFlat, SpaceROM)); err != nil {
		t.Errorf("RAM and ROM: err %v", err)
	}
	ramOnly, _ := ParseCode("FFFE5E:0001", SystemMegaDrive, true)
	if err := CheckSpaces(ramOnly, ram); err != nil {
		t.Errorf("RAM cheat with RAM only: err %v", err)
	}
}

func TestSpaceSet(t *testing.T) {
	s := SpaceSet(SpaceBus, SpaceROM)
	if !s.Has(SpaceBus) || !s.Has(SpaceROM) || s.Has(SpaceFlat) {
		t.Errorf("SpaceSet(SpaceBus, SpaceROM) = %08b", s)
	}
	if SpaceSet().Has(SpaceBus) {
		t.Error("empty set has SpaceBus")
	}
}

func TestParseCodeMegaDriveIDNormalized(t *testing.T) {
	for _, group := range [][]string{
		{"RHDT-C6VJ", "RHDTC6VJ", "rhdt c6vj", "RHDT C6VJ"},
		{"FFFE5E:0001", "FFFE5E:01", "fffe5e:0001", "FFFE5E0001", "FFFE5-E0001"},
		{"01C728:4E71", "01c7284e71", "01C72-84E71"},
		{"RHDT-C6VJ+FFFE5E:01", "RHDTC6VJ FFFE5E0001", "rhdt c6vj\nfffe5e:0001"},
	} {
		first, err := ParseCode(group[0], SystemMegaDrive, true)
		if err != nil {
			t.Fatalf("%q: %v", group[0], err)
		}
		for _, code := range group[1:] {
			c, err := ParseCode(code, SystemMegaDrive, true)
			if err != nil {
				t.Errorf("%q: %v", code, err)
				continue
			}
			if c.ID != first.ID || c.Code != first.Code {
				t.Errorf("%q: ID %q, Code %q; want %q, %q as for %q", code, c.ID, c.Code, first.ID, first.Code, group[0])
			}
		}
	}
}

func TestParseCodeMegaDriveIDDistinct(t *testing.T) {
	a, errA := ParseCode("RHDT-C6VJ", SystemMegaDrive, true)
	b, errB := ParseCode("RHDT-C6VJ+AJ9T-CA3A", SystemMegaDrive, true)
	if errA != nil || errB != nil {
		t.Fatalf("errors %v, %v", errA, errB)
	}
	if a.ID == b.ID {
		t.Errorf("one and two codes share ID %q", a.ID)
	}
}
