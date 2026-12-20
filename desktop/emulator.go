// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import "io/fs"

// Emulator describes the application built around a core: its identity,
// where it keeps its data, the content it supplies or downloads, and the
// keys that verify what it downloads. The core itself is described by
// coreif.SystemInfo. A nil file system or config turns that feature off.
type Emulator struct {
	Name        string // window title and RetroAchievements client name
	Version     string // running version
	DataDirName string // data directory name under the platform data folder
	Icon        []byte // PNG, JPEG, or WebP application icon; nil for none

	// RetroAchievementsConsoleID identifies the emulated console to
	// RetroAchievements; 0 turns achievements off.
	RetroAchievementsConsoleID int

	// CheatFormat names the cheats package system whose code formats the
	// emulator's cheats use, such as "saturn" or "mega drive"; "" turns
	// cheats off.
	CheatFormat string

	Update  *UpdateConfig  // where releases are published; nil or no keys turns update checks off
	Artwork *ArtworkConfig // where artwork is published; nil turns artwork downloads off

	// Metadata holds the game metadata, one <game key>.json file per
	// title (see content.GameMetadata); nil shows file names only. It is
	// read once at startup and then dropped.
	Metadata fs.FS

	// Cheats holds the database cheats, one <game key>.json file per
	// game (see content.GameCheats); nil offers custom cheats only.
	Cheats fs.FS

	// Rumble holds the rumble files, one <game key>.erumble file per game
	// (see the rumble module); nil turns rumble off.
	Rumble fs.FS
}

// ArtworkConfig is where an emulator's artwork is published.
type ArtworkConfig struct {
	// URL is the HTTPS base URL of the artwork site, which serves
	// index-v2.json, index-v2.sig, and the images the index lists.
	URL string

	// Keys are the public keys, as algorithm:base64, trusted to sign the
	// artwork index. Without them no artwork is downloaded.
	Keys []string
}
