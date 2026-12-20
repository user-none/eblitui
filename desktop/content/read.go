// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package content

import (
	"encoding/json"
	"io/fs"
	"strings"
)

// File name extensions of the files an emulator supplies: metadata and
// cheats are JSON, rumble files .erumble (see the rumble module).
const (
	jsonExt   = ".json"
	rumbleExt = ".erumble"
)

// ReadGameMetadata decodes the metadata file of the game key,
// <key>.json in fsys, returning false when fsys is nil or the file is
// missing or does not decode.
func ReadGameMetadata(fsys fs.FS, key string) (GameMetadata, bool) {
	var m GameMetadata
	ok := readJSON(fsys, key+jsonExt, &m)
	return m, ok
}

// ReadAllGameMetadata decodes every metadata file in fsys into a new map
// keyed by game key, skipping files that do not decode. A nil fsys gives
// an empty map.
func ReadAllGameMetadata(fsys fs.FS) map[string]GameMetadata {
	all := map[string]GameMetadata{}
	if fsys == nil {
		return all
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return all
	}
	for _, e := range entries {
		key, ok := strings.CutSuffix(e.Name(), jsonExt)
		if !ok || e.IsDir() {
			continue
		}
		if m, ok := ReadGameMetadata(fsys, key); ok {
			all[key] = m
		}
	}
	return all
}

// ReadGameCheats decodes the cheats file of the game key, <key>.json in
// fsys, returning false when fsys is nil or the file is missing or does
// not decode.
func ReadGameCheats(fsys fs.FS, key string) (GameCheats, bool) {
	var c GameCheats
	ok := readJSON(fsys, key+jsonExt, &c)
	return c, ok
}

// ReadGameRumble returns the rumble file of the game key, <key>.erumble
// in fsys, returning false when fsys is nil or the file is missing.
func ReadGameRumble(fsys fs.FS, key string) ([]byte, bool) {
	if fsys == nil {
		return nil, false
	}
	data, err := fs.ReadFile(fsys, key+rumbleExt)
	if err != nil {
		return nil, false
	}
	return data, true
}

// readJSON decodes the file name in fsys into v, reporting whether it
// was read and decoded. A nil fsys reads as a missing file.
func readJSON(fsys fs.FS, name string, v any) bool {
	if fsys == nil {
		return false
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, v) == nil
}
