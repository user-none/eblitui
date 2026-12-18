// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package rating

import (
	"slices"
	"testing"

	"github.com/user-none/eblitui/desktop/content"
)

// scores returns reviewer scores without categories
func scores(v ...float64) []content.CriticScore {
	out := make([]content.CriticScore, len(v))
	for i, s := range v {
		out[i] = content.CriticScore{Score: s}
	}
	return out
}

var (
	gamepro = content.CriticRating{Source: "GamePro", Region: "us", Scale: 5, Scores: []content.CriticScore{
		{Category: "Graphics", Score: 4}, {Category: "Sound", Score: 4.5},
		{Category: "Control", Score: 4}, {Category: "FunFactor", Score: 4.5},
	}}
	egm     = content.CriticRating{Source: "EGM", Region: "us", Scale: 10, Scores: scores(8.5, 8, 7, 8), Combine: "average"}
	ssmUK   = content.CriticRating{Source: "SSM UK", Region: "eu", Scale: 100, Scores: scores(90)}
	maniac  = content.CriticRating{Source: "MAN!AC", Region: "eu", Scale: 100, Scores: scores(73)}
	famitsu = content.CriticRating{Source: "Famitsu", Region: "jp", Scale: 10, Scores: scores(8, 7, 7, 9), Combine: "total"}
	ssmJP   = content.CriticRating{Source: "SSM JP Readers", Region: "jp", Scale: 10, Scores: scores(8.6614)}
)

// gameproText is how the gamepro review is shown
const gameproText = "Graphics: 4 / 5, Sound: 4.5 / 5, Control: 4 / 5, FunFactor: 4.5 / 5"

// rating returns a review with the given source, region, scale, combine
// and scores
func rating(source, region string, scale float64, combine string, s ...float64) content.CriticRating {
	return content.CriticRating{Source: source, Region: region, Scale: scale, Scores: scores(s...), Combine: combine}
}

func TestCritic(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ratings []content.CriticRating
		regions []string
		want    []CriticRow
	}{
		// Display rules
		{"categories", []content.CriticRating{gamepro}, []string{"us"},
			[]CriticRow{{"GamePro", gameproText}}},
		{"average", []content.CriticRating{egm}, []string{"us"},
			[]CriticRow{{"EGM", "7.9 / 10"}}},
		{"average of five", []content.CriticRating{rating("EGM", "us", 10, "average", 8, 8, 8, 8, 9)}, []string{"us"},
			[]CriticRow{{"EGM", "8.2 / 10"}}},
		{"average to one decimal", []content.CriticRating{rating("EGM", "us", 10, "average", 8, 8, 8, 8)}, []string{"us"},
			[]CriticRow{{"EGM", "8.0 / 10"}}},
		{"total", []content.CriticRating{famitsu}, []string{"jp"},
			[]CriticRow{{"Famitsu", "31 / 40"}}},
		{"single at scale 100", []content.CriticRating{ssmUK}, []string{"eu"},
			[]CriticRow{{"SSM UK", "90%"}}},
		{"single at another scale", []content.CriticRating{ssmJP}, []string{"jp"},
			[]CriticRow{{"SSM JP Readers", "8.6614 / 10"}}},
		{"single stars", []content.CriticRating{rating("Sega Power", "eu", 5, "", 4)}, []string{"eu"},
			[]CriticRow{{"Sega Power", "4 / 5"}}},
		{"several listed at scale 100", []content.CriticRating{rating("GameFan", "us", 100, "", 79, 81, 77, 89)}, []string{"us"},
			[]CriticRow{{"GameFan", "79%, 81%, 77%, 89%"}}},
		{"several listed at another scale", []content.CriticRating{rating("Game Informer", "us", 10, "", 8, 7.5)}, []string{"us"},
			[]CriticRow{{"Game Informer", "8 / 10, 7.5 / 10"}}},
		{"unknown combine lists each score", []content.CriticRating{rating("EGM", "us", 10, "median", 8, 7)}, []string{"us"},
			[]CriticRow{{"EGM", "8 / 10, 7 / 10"}}},
		{"combine ignored for a single score", []content.CriticRating{rating("EGM", "us", 10, "total", 8)}, []string{"us"},
			[]CriticRow{{"EGM", "8 / 10"}}},
		{"combine ignored with categories", []content.CriticRating{{Source: "GamePro", Region: "us", Scale: 5, Combine: "average",
			Scores: []content.CriticScore{{Category: "Graphics", Score: 4}, {Category: "Sound", Score: 3}}}}, []string{"us"},
			[]CriticRow{{"GamePro", "Graphics: 4 / 5, Sound: 3 / 5"}}},
		{"any source is shown", []content.CriticRating{rating("Saturn Fan", "jp", 10, "", 7)}, []string{"jp"},
			[]CriticRow{{"Saturn Fan", "7 / 10"}}},

		// Ratings left out
		{"no scores", []content.CriticRating{{Source: "GamePro", Region: "us", Scale: 5}}, []string{"us"}, nil},
		{"zero scale", []content.CriticRating{rating("Sega Pro", "eu", 0, "", 80)}, []string{"eu"}, nil},
		{"negative scale", []content.CriticRating{rating("Sega Pro", "eu", -100, "", 80)}, []string{"eu"}, nil},
		{"mixed categories", []content.CriticRating{{Source: "GamePro", Region: "us", Scale: 5,
			Scores: []content.CriticScore{{Category: "Graphics", Score: 4}, {Score: 3}}}}, []string{"us"}, nil},
		{"left out rating does not hide a later one", []content.CriticRating{rating("Sega Pro", "eu", 0, "", 80), rating("Sega Pro", "eu", 100, "", 82)}, []string{"eu"},
			[]CriticRow{{"Sega Pro", "82%"}}},

		// Order and regions
		{"metadata order within a region", []content.CriticRating{egm, gamepro}, []string{"us"},
			[]CriticRow{{"EGM", "7.9 / 10"}, {"GamePro", gameproText}}},
		{"grouped by region in region order", []content.CriticRating{gamepro, ssmUK, maniac, famitsu, ssmJP}, []string{"eu", "us", "jp"},
			[]CriticRow{{"SSM UK", "90%"}, {"MAN!AC", "73%"}, {"GamePro", gameproText}, {"Famitsu", "31 / 40"}, {"SSM JP Readers", "8.6614 / 10"}}},
		{"european country groups under Europe", []content.CriticRating{ssmUK}, []string{"de"},
			[]CriticRow{{"SSM UK", "90%"}}},
		{"first of a source in a region", []content.CriticRating{rating("Sega Pro", "eu", 100, "", 80), rating("Sega Pro", "eu", 100, "", 70)}, []string{"eu"},
			[]CriticRow{{"Sega Pro", "80%"}}},
		{"same source in two regions", []content.CriticRating{rating("Mean Machines Sega", "jp", 100, "", 77), rating("Mean Machines Sega", "eu", 100, "", 85)}, []string{"jp", "eu"},
			[]CriticRow{{"Mean Machines Sega", "77%"}, {"Mean Machines Sega", "85%"}}},
		{"review for a region the game lacks", []content.CriticRating{ssmUK}, []string{"us"}, nil},
		{"unsupported region", []content.CriticRating{gamepro}, []string{"br"}, nil},
		{"none", nil, []string{"jp"}, nil},
	} {
		if got := Critic(tc.ratings, tc.regions); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Critic = %q, want %q", tc.name, got, tc.want)
		}
	}
}
