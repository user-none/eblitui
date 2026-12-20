// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package content

import (
	"testing"
	"testing/fstest"
)

func TestReadGameMetadata(t *testing.T) {
	fsys := fstest.MapFS{
		"virtua-fighter.json": {Data: []byte(`{"title":"Virtua Fighter","releases":[{"label":"Retail","content":"final"}]}`)},
		"broken.json":         {Data: []byte(`{"title":`)},
	}
	m, ok := ReadGameMetadata(fsys, "virtua-fighter")
	if !ok || m.Title != "Virtua Fighter" || len(m.Releases) != 1 || m.Releases[0].Content != ContentFinal {
		t.Errorf("virtua-fighter = %+v, %v", m, ok)
	}
	for _, key := range []string{"broken", "missing", "../virtua-fighter"} {
		if _, ok := ReadGameMetadata(fsys, key); ok {
			t.Errorf("%q read, want no entry", key)
		}
	}
	if _, ok := ReadGameMetadata(nil, "virtua-fighter"); ok {
		t.Error("nil file system read, want no entry")
	}
}

func TestReadGameMetadataSkipsUnreadFields(t *testing.T) {
	fsys := fstest.MapFS{"g.json": {Data: []byte(`{"title":"G","unassigned_barcodes":["1"],` +
		`"releases":[{"content":"final","barcodes":["2"],"languages":["ja"],` +
		`"media":[{"crc32":"0000000a","tracks":[{"number":1}],"total":{"crc32":"0000000b","sectors":10}}]}]}`)}}
	m, ok := ReadGameMetadata(fsys, "g")
	if !ok {
		t.Fatal("g not read")
	}
	media := m.Releases[0].Media[0]
	if media.CRC32 != "0000000a" || media.Total == nil || media.Total.CRC32 != "0000000b" {
		t.Errorf("media = %+v", media)
	}
}

func TestReadAllGameMetadata(t *testing.T) {
	fsys := fstest.MapFS{
		"a.json":       {Data: []byte(`{"title":"A"}`)},
		"b.json":       {Data: []byte(`{"title":"B"}`)},
		"broken.json":  {Data: []byte(`[`)},
		"notes.txt":    {Data: []byte(`{"title":"N"}`)},
		"sub/c.json":   {Data: []byte(`{"title":"C"}`)},
		"dir.json/d.x": {Data: []byte(`x`)},
	}
	all := ReadAllGameMetadata(fsys)
	if len(all) != 2 || all["a"].Title != "A" || all["b"].Title != "B" {
		t.Errorf("all = %+v, want a and b", all)
	}
	if all := ReadAllGameMetadata(nil); all == nil || len(all) != 0 {
		t.Errorf("nil file system = %+v, want an empty map", all)
	}
}

func TestReadGameCheats(t *testing.T) {
	fsys := fstest.MapFS{
		"game.json":   {Data: []byte(`{"sets":[{"ids":["T-1"],"action_replay":[{"name":"Lives","code":"1"}]}]}`)},
		"broken.json": {Data: []byte(`{"sets":`)},
	}
	c, ok := ReadGameCheats(fsys, "game")
	if !ok || len(c.Sets) != 1 || len(c.Sets[0].ActionReplay) != 1 || c.Sets[0].ActionReplay[0].Name != "Lives" || c.Sets[0].IDs[0] != "T-1" {
		t.Errorf("game = %+v, %v", c, ok)
	}
	for _, key := range []string{"broken", "missing"} {
		if _, ok := ReadGameCheats(fsys, key); ok {
			t.Errorf("%q read, want no entry", key)
		}
	}
	if _, ok := ReadGameCheats(nil, "game"); ok {
		t.Error("nil file system read, want no entry")
	}
}

func TestReadGameRumble(t *testing.T) {
	fsys := fstest.MapFS{"game.erumble": {Data: []byte("watch")}}
	if data, ok := ReadGameRumble(fsys, "game"); !ok || string(data) != "watch" {
		t.Errorf("game = %q, %v", data, ok)
	}
	if _, ok := ReadGameRumble(fsys, "missing"); ok {
		t.Error("missing read, want none")
	}
	if _, ok := ReadGameRumble(nil, "game"); ok {
		t.Error("nil file system read, want none")
	}
}
