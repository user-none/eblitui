// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package rating defines the game ratings the desktop shows: age ratings
// from rating boards and critic ratings from publications.
//
// The age rating systems are ESRB for USA, ELSPA for Europe and Sega's own
// ratings: its Japanese marks and the Videogame Rating Council codes it
// used in the USA before the ESRB. Each rating code belongs to one
// supported region and has a display text. Any other system or code is
// not shown.
//
// Critic ratings from any source are shown as the source printed them,
// from the shape of the data: category scores by category, a single score
// alone, and several reviewers' scores combined as the rating says (the
// average for EGM, the total for Famitsu) or each listed.
package rating

import (
	"strings"

	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/region"
)

// ageCode is one rating code of an age rating system: the region it is
// used in and its display text
type ageCode struct {
	region string
	text   string
}

// ageSystems maps a metadata system name to its rating codes. ESRB and
// ELSPA show the code as printed on the box; Sega's codes are shown as
// text.
var ageSystems = map[string]map[string]ageCode{
	"ESRB": {
		"EC": {region.US, "EC"}, "K-A": {region.US, "K-A"}, "E": {region.US, "E"},
		"T": {region.US, "T"}, "M": {region.US, "M"}, "AO": {region.US, "AO"},
	},
	"ELSPA": {
		"3+": {region.EU, "3+"}, "11+": {region.EU, "11+"}, "15+": {region.EU, "15+"}, "18+": {region.EU, "18+"},
	},
	"Sega": {
		"All": {region.JP, "All Ages"}, "18": {region.JP, "18+ Recommended"},
		"X": {region.JP, "Adults Only (18+)"}, "V": {region.JP, "Violent Content"},
		"GA": {region.US, "General Audiences"}, "MA-13": {region.US, "Mature Audiences (13+)"},
		"MA-17": {region.US, "Mature Audiences (17+)"},
	},
}

// Age returns a game's age ratings, comma separated, such as
// "ESRB: K-A, ELSPA: 15+", in the order of the game's metadata regions:
// each rating is listed at the first region its code belongs to, and
// once. Only codes of supported regions the game has are listed, and a
// rating with an unknown system or code is left out. Returns "" when none
// is left.
func Age(ratings []content.AgeRating, regions []string) string {
	var out []string
	listed := make([]bool, len(ratings))
	for _, code := range region.Codes(regions) {
		for i, r := range ratings {
			c, ok := ageSystems[r.System][r.Rating]
			if listed[i] || !ok || c.region != code {
				continue
			}
			listed[i] = true
			out = append(out, r.System+": "+c.text)
		}
	}
	return strings.Join(out, ", ")
}
