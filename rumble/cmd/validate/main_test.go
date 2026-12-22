// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"strings"
	"testing"

	"github.com/user-none/eblitui/rumble"
)

func TestParseRegion(t *testing.T) {
	r, err := parseRegion("wramh:0x06000000:0x100000")
	if err != nil {
		t.Fatalf("parseRegion: %v", err)
	}
	if r.Name != "wramh" || r.Start != 0x06000000 || r.Size != 0x100000 {
		t.Fatalf("region = %+v", r)
	}

	r, err = parseRegion("ram:1024:4096")
	if err != nil {
		t.Fatalf("parseRegion decimal: %v", err)
	}
	if r.Name != "ram" || r.Start != 1024 || r.Size != 4096 {
		t.Fatalf("region = %+v", r)
	}

	// A leading zero is decimal, not an octal prefix.
	r, err = parseRegion("ram:010:0x20")
	if err != nil {
		t.Fatalf("parseRegion leading zero: %v", err)
	}
	if r.Start != 10 || r.Size != 0x20 {
		t.Fatalf("region = %+v", r)
	}
}

func TestParseRegionRejects(t *testing.T) {
	bad := []string{
		"",
		"wramh",
		"wramh:0x06000000",
		"wramh:0x06000000:0x100000:extra",
		":0x06000000:0x100000",
		"wramh:nothex:0x100000",
		"wramh:0x06000000:nothex",
		"wramh:0x06000000:0",
		"wramh:0xFFFFFF00:0x200",
	}
	for _, s := range bad {
		if _, err := parseRegion(s); err == nil {
			t.Errorf("parseRegion(%q) accepted", s)
		}
	}
}

const goodSource = `
watch health byte 0x06000010
on health decreased: pulse 0.75 200ms
`

// variantSource places the watch per variant: us inside wramh, jp
// inside wraml.
const variantSource = `
variant us ids T-1219H
variant jp ids T-1210G
const hp_addr us 0x06000010 jp 0x00200010
watch health byte hp_addr
on health decreased: pulse 0.75 200ms
`

func mustRegion(t *testing.T, s string) rumble.Region {
	t.Helper()
	r, err := parseRegion(s)
	if err != nil {
		t.Fatalf("parseRegion: %v", err)
	}
	return r
}

func TestValidateSourceParseOnly(t *testing.T) {
	if err := validateSource([]byte(goodSource), nil, false); err != nil {
		t.Fatalf("validateSource: %v", err)
	}
	if err := validateSource([]byte("watch health byte"), nil, false); err == nil {
		t.Fatal("malformed source accepted")
	}
}

func TestValidateSourceStrict(t *testing.T) {
	complete := "game: Sky Runner\nsystem: saturn\n---\n" + goodSource
	if err := validateSource([]byte(complete), nil, true); err != nil {
		t.Fatalf("complete metadata rejected: %v", err)
	}
	if err := validateSource([]byte(goodSource), nil, true); err == nil {
		t.Fatal("missing metadata accepted under -strict")
	} else if !strings.Contains(err.Error(), "missing game, system") {
		t.Fatalf("err = %v, want the missing fields named", err)
	}
	partial := "game: Sky Runner\n---\n" + goodSource
	if err := validateSource([]byte(partial), nil, true); err == nil {
		t.Fatal("partial metadata accepted under -strict")
	} else if !strings.Contains(err.Error(), "missing system") {
		t.Fatalf("err = %v, want only the absent field named", err)
	}
	if err := validateSource([]byte(goodSource), nil, false); err != nil {
		t.Fatalf("missing metadata rejected without -strict: %v", err)
	}
}

func TestValidateSourceRegions(t *testing.T) {
	wramh := mustRegion(t, "wramh:0x06000000:0x100000")
	wraml := mustRegion(t, "wraml:0x00200000:0x100000")

	if err := validateSource([]byte(goodSource), []rumble.Region{wramh}, false); err != nil {
		t.Fatalf("address inside region rejected: %v", err)
	}
	err := validateSource([]byte(goodSource), []rumble.Region{wraml}, false)
	if err == nil || !strings.Contains(err.Error(), "not in a known memory region") {
		t.Fatalf("err = %v, want address rejection", err)
	}
}

func TestValidateSourceVariantRegions(t *testing.T) {
	wramh := mustRegion(t, "wramh:0x06000000:0x100000")
	wraml := mustRegion(t, "wraml:0x00200000:0x100000")

	if err := validateSource([]byte(variantSource), []rumble.Region{wraml, wramh}, false); err != nil {
		t.Fatalf("every variant inside a region rejected: %v", err)
	}

	// The first variant passes, so only checking it would miss jp.
	err := validateSource([]byte(variantSource), []rumble.Region{wramh}, false)
	if err == nil || !strings.Contains(err.Error(), "variant jp") ||
		!strings.Contains(err.Error(), "not in a known memory region") {
		t.Fatalf("err = %v, want jp's address rejected and named", err)
	}

	err = validateSource([]byte(variantSource), []rumble.Region{wraml}, false)
	if err == nil || !strings.Contains(err.Error(), "variant us") {
		t.Fatalf("err = %v, want us's address rejected and named", err)
	}
}

func TestValidateSourceSingleVariantRegions(t *testing.T) {
	src := `
variant us ids T-1219H
watch health byte 0x06000010
on health decreased: pulse 0.75 200ms
`
	wramh := mustRegion(t, "wramh:0x06000000:0x100000")
	wraml := mustRegion(t, "wraml:0x00200000:0x100000")

	if err := validateSource([]byte(src), []rumble.Region{wramh}, false); err != nil {
		t.Fatalf("single variant inside region rejected: %v", err)
	}
	err := validateSource([]byte(src), []rumble.Region{wraml}, false)
	if err == nil || !strings.Contains(err.Error(), "not in a known memory region") {
		t.Fatalf("err = %v, want address rejection", err)
	}
}
