// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package rating

import (
	"strconv"
	"strings"

	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/region"
)

// Values of content.CriticRating.Combine
const (
	combineAverage = "average"
	combineTotal   = "total"
)

// number returns v without trailing zeros, such as "4.5" or "90"
func number(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// outOf shows a score out of a maximum, such as "4.5 / 5"
func outOf(score, max string) string {
	return score + " / " + max
}

// categories shows every category's score out of the scale, in the order
// printed, such as "Graphics: 4 / 5, Sound: 4.5 / 5"
func categories(r content.CriticRating) string {
	parts := make([]string, 0, len(r.Scores))
	for _, s := range r.Scores {
		parts = append(parts, s.Category+": "+outOf(number(s.Score), number(r.Scale)))
	}
	return strings.Join(parts, ", ")
}

// single shows one score: as a percentage when the scale is 100, such as
// "90%", otherwise out of the scale, such as "8.6614 / 10"
func single(score, scale float64) string {
	if scale == 100 {
		return number(score) + "%"
	}
	return outOf(number(score), number(scale))
}

// sum returns the sum of the scores
func sum(r content.CriticRating) float64 {
	var total float64
	for _, s := range r.Scores {
		total += s.Score
	}
	return total
}

// average shows the average of the scores to one decimal out of the scale,
// such as "7.9 / 10"
func average(r content.CriticRating) string {
	avg := sum(r) / float64(len(r.Scores))
	return outOf(strconv.FormatFloat(avg, 'f', 1, 64), number(r.Scale))
}

// total shows the sum of the scores out of the scale times the number of
// scores, such as "31 / 40"
func total(r content.CriticRating) string {
	return outOf(number(sum(r)), number(r.Scale*float64(len(r.Scores))))
}

// each shows every score with single, in the order printed, such as
// "79%, 81%, 77%"
func each(r content.CriticRating) string {
	parts := make([]string, 0, len(r.Scores))
	for _, s := range r.Scores {
		parts = append(parts, single(s.Score, r.Scale))
	}
	return strings.Join(parts, ", ")
}

// format returns a rating's score text from its shape, or false when it has
// no scores, a scale that is not above zero, or scores where only some name
// a category. Category scores are listed by category, a single score is
// shown alone, and several scores are combined as r.Combine says or listed.
func format(r content.CriticRating) (string, bool) {
	if len(r.Scores) == 0 || !(r.Scale > 0) {
		return "", false
	}
	named := 0
	for _, s := range r.Scores {
		if s.Category != "" {
			named++
		}
	}
	switch {
	case named == len(r.Scores):
		return categories(r), true
	case named != 0:
		return "", false
	case len(r.Scores) == 1:
		return single(r.Scores[0].Score, r.Scale), true
	case r.Combine == combineAverage:
		return average(r), true
	case r.Combine == combineTotal:
		return total(r), true
	}
	return each(r), true
}

// CriticRow is one shown critic rating: its source and its score text
type CriticRow struct {
	Source string
	Score  string
}

// Critic returns a game's critic ratings, grouped by supported region in
// the order of the game's metadata regions and in metadata order within a
// region, such as Famitsu "31 / 40" then SSM JP Readers "8.6614 / 10". Each
// source is shown once per region, from its first rating that can be shown.
// A rating for a region the game does not have, or one format rejects, is
// left out.
func Critic(ratings []content.CriticRating, regions []string) []CriticRow {
	var rows []CriticRow
	for _, code := range region.Codes(regions) {
		shown := make(map[string]bool)
		for _, r := range ratings {
			if shown[r.Source] || region.Code(r.Region) != code {
				continue
			}
			if t, ok := format(r); ok {
				rows = append(rows, CriticRow{Source: r.Source, Score: t})
				shown[r.Source] = true
			}
		}
	}
	return rows
}
