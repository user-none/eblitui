// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package region

import (
	"slices"
	"testing"
)

func TestCode(t *testing.T) {
	for code, want := range map[string]string{
		"us": US, "de": EU, "uk": EU, "au": EU, "eu": EU, "jp": JP,
		"kr": "", "tw": "", "br": "", "asia": "", World: "",
		"USA": "", "Germany": "", "": "",
	} {
		if got := Code(code); got != want {
			t.Errorf("Code(%q) = %q, want %q", code, got, want)
		}
	}
}

func TestCodes(t *testing.T) {
	for _, tc := range []struct {
		regions []string
		want    []string
	}{
		{[]string{"jp"}, []string{JP}},
		{[]string{"de", "us", "eu"}, []string{EU, US}},
		{[]string{"jp", "fr"}, []string{JP, EU}},
		{[]string{"jp", "us", "eu"}, []string{JP, US, EU}},
		{[]string{"us", "br", "eu"}, []string{US, EU}},
		{[]string{"us", "br", "kr"}, []string{US}},
		{[]string{"kr", "tw"}, nil},
		{[]string{World}, nil},
		{nil, nil},
	} {
		if got := Codes(tc.regions); !slices.Equal(got, tc.want) {
			t.Errorf("Codes(%v) = %v, want %v", tc.regions, got, tc.want)
		}
	}
}

func TestFromName(t *testing.T) {
	for name, want := range map[string]string{
		"USA": US, "Europe": EU, "Japan": JP, "World": World,
		"Germany": "de", "UK": "uk", "Australia": "au", "Korea": "kr",
		"Brazil": "br", "Asia": "asia",
		"Atlantis": "", "usa": "", "us": "", "": "",
	} {
		if got := FromName(name); got != want {
			t.Errorf("FromName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMetadataNames(t *testing.T) {
	for _, tc := range []struct {
		codes []string
		want  string
	}{
		{[]string{US, EU}, "USA, Europe"},
		{[]string{World}, "World"},
		{[]string{JP, "de", "br", "asia"}, "Japan, Germany, Brazil, Asia"},
		{[]string{"xx"}, "xx"},
		{nil, ""},
	} {
		if got := MetadataNames(tc.codes); got != tc.want {
			t.Errorf("MetadataNames(%v) = %q, want %q", tc.codes, got, tc.want)
		}
	}
	for code, name := range regionNames {
		if got := FromName(name); got != code {
			t.Errorf("FromName(MetadataName(%q)) = %q, want %q", code, got, code)
		}
	}
}

func TestAbbreviationsAndNames(t *testing.T) {
	for _, tc := range []struct {
		codes       []string
		abbr, names string
	}{
		{[]string{US, EU}, "US, EU", "USA, Europe"},
		{[]string{JP}, "JP", "Japan"},
		{[]string{JP, US, EU}, "JP, US, EU", "Japan, USA, Europe"},
		{nil, "", ""},
	} {
		if got := Abbreviations(tc.codes); got != tc.abbr {
			t.Errorf("Abbreviations(%v) = %q, want %q", tc.codes, got, tc.abbr)
		}
		if got := Names(tc.codes); got != tc.names {
			t.Errorf("Names(%v) = %q, want %q", tc.codes, got, tc.names)
		}
	}
}

func TestSupported(t *testing.T) {
	for _, c := range All {
		if !Supported(c) {
			t.Errorf("Supported(%q) = false, want true", c)
		}
	}
	for _, c := range []string{"kr", "tw", "br", "", "US"} {
		if Supported(c) {
			t.Errorf("Supported(%q) = true, want false", c)
		}
	}
}

func TestDisplayName(t *testing.T) {
	for code, want := range map[string]string{US: "USA", EU: "Europe", JP: "Japan", "kr": "", "": ""} {
		if got := DisplayName(code); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", code, got, want)
		}
	}
}
