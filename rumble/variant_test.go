// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package rumble

import (
	"slices"
	"strings"
	"testing"
)

const variantSource = `game: Sky Runner
system: saturn
---
variant us ids T-99901H
variant jp ids "T-99901G V1", "T-12016,0.0" disc 1, 2
variant fix crc32 0a1b2c3d

const hp_addr us 0x06000010 jp 0x06000020 fix 0x06000030
const slots   us 4 jp 2 fix 4
const playing 6

watch hp byte hp_addr
watch mode byte 0x06000000
watch enemies byte 0x06000100 stride 2 count slots
def ingame mode == playing

on hp decreased while ingame: pulse 1.0 100ms

const boss_addr jp 0x06000200 only jp
watch boss byte boss_addr only jp
on boss decreased: pulse 0.5 100ms only jp
`

func TestParseVariants(t *testing.T) {
	rs, err := Parse([]byte(variantSource))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []Variant{
		{Name: "us", IDs: []string{"T-99901H"}, Line: 4},
		{Name: "jp", IDs: []string{"T-99901G V1", "T-12016,0.0"}, Discs: []int{1, 2}, Line: 5},
		{Name: "fix", CRC32: []string{"0a1b2c3d"}, Line: 6},
	}
	if len(rs.Variants) != len(want) {
		t.Fatalf("variants = %+v", rs.Variants)
	}
	for i := range want {
		g, w := rs.Variants[i], want[i]
		if g.Name != w.Name || !slices.Equal(g.IDs, w.IDs) || !slices.Equal(g.CRC32, w.CRC32) || !slices.Equal(g.Discs, w.Discs) || g.Line != w.Line {
			t.Errorf("variant %d = %+v, want %+v", i, g, w)
		}
	}
	if rs.Watches[0].Address != 0x06000010 {
		t.Errorf("Parse resolves the first variant: hp address = 0x%X", rs.Watches[0].Address)
	}
}

func TestParseVariantResolves(t *testing.T) {
	cases := []struct {
		variant string
		hp      uint32
		count   int
		watches int
		rules   int
	}{
		{"us", 0x06000010, 4, 3, 1},
		{"jp", 0x06000020, 2, 4, 2},
		{"fix", 0x06000030, 4, 3, 1},
	}
	for _, tc := range cases {
		t.Run(tc.variant, func(t *testing.T) {
			rs, err := ParseVariant([]byte(variantSource), tc.variant)
			if err != nil {
				t.Fatalf("ParseVariant: %v", err)
			}
			if rs.Watches[0].Address != tc.hp {
				t.Errorf("hp address = 0x%X, want 0x%X", rs.Watches[0].Address, tc.hp)
			}
			if rs.Watches[2].Count != tc.count {
				t.Errorf("enemies count = %d, want %d", rs.Watches[2].Count, tc.count)
			}
			if len(rs.Watches) != tc.watches || len(rs.Rules) != tc.rules {
				t.Errorf("watches=%d rules=%d, want %d and %d", len(rs.Watches), len(rs.Rules), tc.watches, tc.rules)
			}
		})
	}
}

func TestParseVariantNames(t *testing.T) {
	if _, err := ParseVariant([]byte(variantSource), "eu"); err == nil || !strings.Contains(err.Error(), `unknown variant "eu"`) {
		t.Errorf("unknown variant: err = %v", err)
	}
	if _, err := ParseVariant([]byte(variantSource), ""); err == nil || !strings.Contains(err.Error(), "none was named") {
		t.Errorf("no variant named: err = %v", err)
	}
	plain := "watch hp byte 0x10\non hp decreased: pulse 1.0 100ms\n"
	if _, err := ParseVariant([]byte(plain), ""); err != nil {
		t.Errorf("file without variants: %v", err)
	}
	if _, err := ParseVariant([]byte(plain), "us"); err == nil {
		t.Error("variant named for a file without variants accepted")
	}
}

func TestVariantEnginesBindSeparately(t *testing.T) {
	sys := System{BigEndian: true, Regions: []Region{{Name: "low", Start: 0x06000000, Size: 0x18}}}
	src := "variant us ids A\nvariant jp ids B\nconst addr us 0x06000010 jp 0x06000020\nwatch hp byte addr\non hp decreased: pulse 1.0 100ms\n"
	us, err := ParseVariant([]byte(src), "us")
	if err != nil {
		t.Fatalf("ParseVariant us: %v", err)
	}
	if _, err := NewEngine(us, sys, 1); err != nil {
		t.Errorf("us binds inside the region: %v", err)
	}
	jp, err := ParseVariant([]byte(src), "jp")
	if err != nil {
		t.Fatalf("ParseVariant jp: %v", err)
	}
	if _, err := NewEngine(jp, sys, 1); err == nil || !strings.Contains(err.Error(), "0x6000020") {
		t.Errorf("jp address outside the region: err = %v", err)
	}
}

func TestConstWatchIntegers(t *testing.T) {
	src := "const base 0x100\nconst step 4\nconst n 3\nconst ko 0\nconst fo 2\nconst po 8\n" +
		"watch a byte base\n" +
		"watch b word base stride step count n\n" +
		"watch c byte base stride step count n key ko 7 field fo\n" +
		"watch d byte ptr base offset po\n" +
		"on a changed: pulse 1.0 100ms\n"
	rs, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	w := rs.Watches
	if w[0].Address != 0x100 || w[1].Stride != 4 || w[1].Count != 3 || w[2].KeyOffset != 0 || w[2].FieldOffset != 2 || w[3].Offset != 8 {
		t.Fatalf("watches = %+v", w)
	}
}

func TestSelectVariant(t *testing.T) {
	src := "variant any\n" +
		"variant us ids A\n" +
		"variant us2 ids A disc 2\n" +
		"variant rev crc32 0000000a\n" +
		"variant d3 disc 3\n" +
		"watch x byte 1\non x changed: pulse 1.0 100ms\n"
	rs, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	cases := []struct {
		id, crc string
		disc    int
		want    string
	}{
		{"B", "ffffffff", 1, "any"},
		{"A", "ffffffff", 1, "us"},
		{"A", "ffffffff", 2, "us2"},
		{"A", "0000000A", 2, "rev"},
		{"", "", 3, "d3"},
		{"", "", 0, "any"},
	}
	for _, tc := range cases {
		got, ok := rs.SelectVariant(tc.id, tc.crc, tc.disc)
		if !ok || got != tc.want {
			t.Errorf("SelectVariant(%q, %q, %d) = %q, %v; want %q", tc.id, tc.crc, tc.disc, got, ok, tc.want)
		}
	}

	only, err := Parse([]byte("variant us ids A\nwatch x byte 1\non x changed: pulse 1.0 100ms\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, ok := only.SelectVariant("B", "", 0); ok {
		t.Error("a build matching no variant is supported")
	}
	if _, ok := only.SelectVariant("", "", 0); ok {
		t.Error("a build with no ID matches an ids variant")
	}
	none, err := Parse([]byte("watch x byte 1\non x changed: pulse 1.0 100ms\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if name, ok := none.SelectVariant("B", "", 0); !ok || name != "" {
		t.Errorf("no variants: %q, %v", name, ok)
	}
}

func TestVariantErrors(t *testing.T) {
	const rule = "watch x byte 1\non x changed: pulse 1.0 100ms\n"
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"missing value", "variant us\nvariant jp\nconst a us 1\n" + rule, `const "a" has no value for variant "jp"`},
		{"unknown const variant", "variant us\nconst a us 1 eu 2\n" + rule, `const "a" names unknown variant "eu"`},
		{"value twice", "variant us\nconst a us 1 us 2\n" + rule, `gives variant "us" twice`},
		{"value outside only", "variant us\nvariant jp\nconst a us 1 jp 2 only us\n" + rule, `which its only clause leaves out`},
		{"per-variant without variants", "const a us 1\n" + rule, `unknown variant "us"`},
		{"unknown only", "variant us\nwatch y byte 2 only eu\n" + rule, `only names unknown variant "eu"`},
		{"only twice", "variant us\nwatch y byte 2 only us, us\n" + rule, `only lists variant "us" twice`},
		{"only empty", "variant us\nwatch y byte 2 only\n" + rule, "expected a variant name after only"},
		{"only not last", "variant us\nvariant jp\nwatch y byte 2 only us jp\n" + rule, "which ends the statement"},
		{"reference excluded", "variant us ids A\nvariant jp ids B\nwatch y byte 2 only us\non y changed: pulse 1.0 100ms\n" + rule, `variant jp: line 4`},
		{"variant errors not prefixed", "variant a\nvariant b\n" + rule, "line 2: variants"},
		{"tie ids", "variant us ids A\nvariant us2 ids A, B\n" + rule, `variants "us" and "us2" can both be selected`},
		{"tie none", "variant a\nvariant b\n" + rule, `variants "a" and "b" can both be selected`},
		{"tie crc", "variant a crc32 0000000a ids A\nvariant b crc32 0000000a\n" + rule, `variants "a" and "b"`},
		{"duplicate variant", "variant us\nvariant us ids B\n" + rule, `duplicate variant "us"`},
		{"variant after body", "watch y byte 2\nvariant us\n" + rule, "variant statements come before every other statement"},
		{"variant name clash", "variant x ids A\n" + rule, `variant "x" has the name of a watch`},
		{"keyword variant", "variant only\n" + rule, `variant name "only" is a keyword`},
		{"bad crc", "variant us crc32 0A1B2C3D\n" + rule, "must be 8 lower case hex digits"},
		{"disc zero", "variant us disc 0\n" + rule, "disc 0 must be 1 to 255"},
		{"disc not number", "variant us disc one\n" + rule, `disc "one" in variant "us" is not a number`},
		{"unterminated", "variant us ids \"A\n" + rule, "unterminated quoted string"},
		{"no name", "variant\n" + rule, "expected variant name"},
		{"non-ASCII", "variant us ids \"T-\u00e9\"\n" + rule, "non-ASCII byte"},
		{"no value", "variant us ids\n" + rule, "expected a value after ids"},
		{"filter twice", "variant us ids A ids B\n" + rule, "duplicate ids"},
		{"unknown filter", "variant us region jp\n" + rule, `expected ids, crc32, or disc in variant "us", found "region"`},
		{"negative watch const", "const a -1\nwatch y byte a\n" + rule, `address const "a" is negative`},
		{"unknown watch const", "watch y byte nope\n" + rule, `unknown constant "nope"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.src))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestVariantDeclarationErrorsNameNoVariant(t *testing.T) {
	_, err := Parse([]byte("variant a\nvariant b\nwatch x byte 1\non x changed: pulse 1.0 100ms\n"))
	if err == nil || !strings.HasPrefix(err.Error(), "line 2: ") {
		t.Fatalf("err = %v, want it to start with the line", err)
	}
}
