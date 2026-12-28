// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package gamecheats

import (
	"slices"

	"github.com/user-none/eblitui/desktop/content"
)

// passwordLists returns the password lists of every set that matches t,
// sorted by name, each with its rows in file order.
func passwordLists(gc content.GameCheats, t Target) []content.PasswordList {
	var out []content.PasswordList
	for _, s := range gc.Passwords {
		if matches(s.CheatFilter, t) {
			out = append(out, s.Lists...)
		}
	}
	slices.SortStableFunc(out, func(a, b content.PasswordList) int {
		return compareNames(a.Name, b.Name)
	})
	return out
}
