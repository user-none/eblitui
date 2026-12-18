// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package region defines the game regions the desktop supports: USA,
// Europe and Japan. Each has a lower case code used by the library, the
// artwork and the settings. Every other region is not supported and is
// ignored wherever regions are shown or chosen.
//
// Metadata records regions as lower case codes: ISO 3166-1 alpha-2
// country codes ("us", "jp", "de", ...) plus "eu" for Europe as a whole,
// "uk", "asia" and "world".
package region

import (
	"slices"
	"strings"
)

// The supported regions
const (
	US = "us" // USA
	EU = "eu" // Europe
	JP = "jp" // Japan
)

// World is the metadata region code of a release made once for every
// region. It is not a supported region of its own.
const World = "world"

// All lists the supported regions in the order they are shown and
// preferred
var All = []string{US, EU, JP}

// codes maps a metadata region code to its supported region. The European
// countries and Australia, the PAL releases, belong to EU.
var codes = map[string]string{
	US:   US,
	JP:   JP,
	EU:   EU,
	"uk": EU,
	"de": EU,
	"fr": EU,
	"es": EU,
	"it": EU,
	"fi": EU,
	"se": EU,
	"au": EU,
}

// regionNames maps each metadata region code to the name shown for it,
// which is also how dump file names write the region ("(USA, Europe)")
var regionNames = map[string]string{
	US:     "USA",
	JP:     "Japan",
	EU:     "Europe",
	World:  "World",
	"asia": "Asia",
	"uk":   "UK",
	"de":   "Germany",
	"fr":   "France",
	"es":   "Spain",
	"it":   "Italy",
	"fi":   "Finland",
	"se":   "Sweden",
	"au":   "Australia",
	"br":   "Brazil",
	"kr":   "Korea",
	"tw":   "Taiwan",
	"mx":   "Mexico",
}

// nameCodes maps a region name to its metadata region code, the reverse
// of regionNames
var nameCodes = func() map[string]string {
	m := make(map[string]string, len(regionNames))
	for code, name := range regionNames {
		m[name] = code
	}
	return m
}()

// Code returns the supported region of a metadata region code, such as EU
// for "de", or "" when the region is not supported.
func Code(code string) string {
	return codes[code]
}

// Codes returns the supported regions that a list of metadata region codes
// belongs to, each once, in the order the codes first reach them. "us",
// "de" and "fr" give US, EU.
func Codes(regions []string) []string {
	var out []string
	for _, r := range regions {
		if c := codes[r]; c != "" && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// FromName returns the metadata region code of a region name as written
// in a dump's file name tag, such as "de" for "Germany" or World for
// "World", or "" for a name it does not know.
func FromName(name string) string {
	return nameCodes[name]
}

// MetadataName returns the name shown for a metadata region code, such as
// "Germany" for "de" or "World" for World, or the code itself when it has
// no name.
func MetadataName(code string) string {
	if n, ok := regionNames[code]; ok {
		return n
	}
	return code
}

// MetadataNames returns the names of metadata region codes, in order and
// comma separated, such as "USA, Germany", or "" when there are none
func MetadataNames(codes []string) string {
	names := make([]string, 0, len(codes))
	for _, c := range codes {
		names = append(names, MetadataName(c))
	}
	return strings.Join(names, ", ")
}

// Abbreviations returns region codes upper case and comma separated, such
// as "US, EU", or "" when there are none
func Abbreviations(codes []string) string {
	return strings.ToUpper(strings.Join(codes, ", "))
}

// Names returns the display names of region codes, comma separated, such
// as "USA, Europe", or "" when there are none
func Names(codes []string) string {
	names := make([]string, 0, len(codes))
	for _, c := range codes {
		names = append(names, DisplayName(c))
	}
	return strings.Join(names, ", ")
}

// Supported reports whether code is one of All
func Supported(code string) bool {
	return slices.Contains(All, code)
}

// DisplayName returns the user-facing name of a supported region, such as
// "Europe" for EU, or "" for any other code.
func DisplayName(code string) string {
	switch code {
	case US:
		return "USA"
	case EU:
		return "Europe"
	case JP:
		return "Japan"
	}
	return ""
}
