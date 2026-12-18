// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package metadata

import (
	"testing"

	"github.com/user-none/eblitui/desktop/content"
)

func TestReleasesByCRC(t *testing.T) {
	md := content.GameMetadata{Releases: []content.Release{
		{Label: "Retail", Media: []content.Media{{CRC32: "AABBCCDD"}, {CRC32: "11111111"}}},
		{Label: "Rerelease", Media: []content.Media{{CRC32: "aabbccdd"}}},
		{Label: "Disc", Media: []content.Media{{CRC32: "22222222", Total: &content.DiscTotal{CRC32: "33333333"}}}},
	}}
	labels := func(rs []content.Release) []string {
		var out []string
		for _, r := range rs {
			out = append(out, r.Label)
		}
		return out
	}
	tests := []struct {
		name string
		crc  string
		disc bool
		want []string
	}{
		{"cartridge in two releases", "aabbccdd", false, []string{"Retail", "Rerelease"}},
		{"cartridge second media", "11111111", false, []string{"Retail"}},
		{"disc by total", "33333333", true, []string{"Disc"}},
		{"disc not by media crc", "22222222", true, nil},
		{"cartridge not by total", "33333333", false, nil},
		{"unknown", "deadbeef", false, nil},
		{"empty", "", false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := labels(ReleasesByCRC(md, tt.crc, tt.disc))
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}
