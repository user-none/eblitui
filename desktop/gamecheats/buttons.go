// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package gamecheats

import (
	"slices"

	"github.com/user-none/eblitui/desktop/content"
)

// buttonCodes returns the button codes of every set that matches t, sorted
// by name.
func buttonCodes(gc content.GameCheats, t Target) []content.ButtonCode {
	var out []content.ButtonCode
	for _, s := range gc.Buttons {
		if matches(s.CheatFilter, t) {
			out = append(out, s.Codes...)
		}
	}
	slices.SortStableFunc(out, func(a, b content.ButtonCode) int {
		return compareNames(a.Name, b.Name)
	})
	return out
}
