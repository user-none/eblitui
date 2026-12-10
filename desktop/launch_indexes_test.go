// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"testing"

	"github.com/user-none/eblitui/desktop/storage"
)

func TestLaunchIndexes(t *testing.T) {
	carts := []storage.GameCart{{File: "a.md"}, {File: "b.md"}, {File: "c.md"}}
	discs := []storage.GameDisc{{Index: 0, File: "d1.chd"}, {Index: 1, File: "d2.chd"}}
	tests := []struct {
		name        string
		entry       storage.GameEntry
		disc        bool
		discIndex   int
		wantDisc    int
		wantCart    int
		wantFailure string
	}{
		{"selected cart", storage.GameEntry{Carts: carts, SelectedCart: 2}, false, -1, 0, 2, ""},
		{"cart out of range", storage.GameEntry{Carts: carts, SelectedCart: 5}, false, -1, 0, 0, ""},
		{"cart system ignores disc index", storage.GameEntry{Carts: carts, SelectedCart: 1}, false, 0, 0, 1, ""},
		{"no carts", storage.GameEntry{}, false, -1, 0, 0, "Failed to load ROM"},
		{"remembered disc", storage.GameEntry{Discs: discs, SelectedDisc: 1}, true, -1, 1, 0, ""},
		{"asked disc", storage.GameEntry{Discs: discs, SelectedDisc: 1}, true, 0, 0, 0, ""},
		{"asked disc out of range", storage.GameEntry{Discs: discs, SelectedDisc: 1}, true, 7, 1, 0, ""},
		{"no discs", storage.GameEntry{Carts: carts}, true, -1, 0, 0, "Failed to load disc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, c, failure := launchIndexes(&tt.entry, tt.disc, tt.discIndex)
			if d != tt.wantDisc || c != tt.wantCart || failure != tt.wantFailure {
				t.Errorf("launchIndexes = %d, %d, %q, want %d, %d, %q", d, c, failure, tt.wantDisc, tt.wantCart, tt.wantFailure)
			}
		})
	}
}
