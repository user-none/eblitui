// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package metadata

import (
	"strings"

	"github.com/user-none/eblitui/desktop/content"
)

// ReleasesByCRC returns the releases in md with a media whose CRC-32 is
// crc: the media's whole-disc CRC-32 (media.total.crc32) for a disc, the
// media's CRC-32 (media.crc32) for a cartridge. A release is listed once
// even when several of its media match. It returns none when crc is empty
// or md lists no such media, such as for a translation or a dump the
// metadata does not know.
func ReleasesByCRC(md content.GameMetadata, crc string, disc bool) []content.Release {
	if crc == "" {
		return nil
	}
	var out []content.Release
	for _, r := range md.Releases {
		for _, m := range r.Media {
			got := m.CRC32
			if disc {
				got = ""
				if m.Total != nil {
					got = m.Total.CRC32
				}
			}
			if got != "" && strings.EqualFold(got, crc) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}
