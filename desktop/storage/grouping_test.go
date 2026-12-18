// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"fmt"
	"testing"
)

// testGrouping groups the beta ID BETA and the demo ID DEMO into RETAIL
var testGrouping = Grouping{
	Targets: map[string]string{"BETA": "RETAIL", "DEMO": "RETAIL"},
	Types:   map[string]string{"BETA": "Beta", "DEMO": "Demo"},
}

func cartNames(carts []GameCart) string {
	names := make([]string, len(carts))
	for i, c := range carts {
		names[i] = c.Name()
	}
	return fmt.Sprint(names)
}

func TestGroupingTarget(t *testing.T) {
	if got := testGrouping.Target("BETA"); got != "RETAIL" {
		t.Errorf("Target(BETA) = %q, want RETAIL", got)
	}
	if got := testGrouping.Target("OTHER"); got != "OTHER" {
		t.Errorf("Target(OTHER) = %q, want OTHER", got)
	}
	if got := (Grouping{}).Target("X"); got != "X" {
		t.Errorf("empty grouping Target(X) = %q, want X", got)
	}
}

func TestFileID(t *testing.T) {
	g := GameEntry{GameID: "RETAIL", SelectedCart: 1,
		Carts: []GameCart{{File: "/r/a.md"}, {File: "/r/b.md", ID: "BETA"}}}
	if got := g.FileID(false, 0); got != "RETAIL" {
		t.Errorf("FileID(cart 0) = %q, want the entry key for a row without ID", got)
	}
	if got := g.FileID(false, 1); got != "BETA" {
		t.Errorf("FileID(cart 1) = %q, want BETA", got)
	}
	if got := g.FileID(false, 5); got != "RETAIL" {
		t.Errorf("FileID(out of range) = %q, want the entry key", got)
	}
	if got := g.SelectedFileID(); got != "BETA" {
		t.Errorf("SelectedFileID = %q, want BETA", got)
	}
	d := GameEntry{GameID: "D", Discs: []GameDisc{{File: "/d/1.chd", ID: "DEMO"}}}
	if got := d.SelectedFileID(); got != "DEMO" {
		t.Errorf("disc SelectedFileID = %q, want DEMO", got)
	}
	if got := fmt.Sprint(g.FileIDs()); got != "[RETAIL BETA]" {
		t.Errorf("FileIDs = %s", got)
	}
}

func TestTypeRank(t *testing.T) {
	order := []string{"", "Demo", "Sample", "Beta", "Alpha", "Proto", "Unknown"}
	for i := 1; i < len(order); i++ {
		if TypeRank(order[i-1]) >= TypeRank(order[i]) {
			t.Errorf("TypeRank(%q) = %d not before TypeRank(%q) = %d", order[i-1], TypeRank(order[i-1]), order[i], TypeRank(order[i]))
		}
	}
}

func TestCartLess(t *testing.T) {
	carts := []GameCart{
		{File: "/r/Game (USA) (Proto).md", ID: "RETAIL"},
		{File: "/r/Game Beta Build.md", ID: "BETA"}, // ranked by its metadata type, no tag
		{File: "/r/Game (USA).md", ID: "RETAIL"},
		{File: "/r/Game (USA) (Rev A).md"}, // no ID: the entry key
		{File: "/r/Game Demo Disc.md", ID: "DEMO"},
		{File: "/r/Game (USA) (Beta 2).md", ID: "RETAIL"},
	}
	sorted, sel := sortRows(carts, 0, CartLess("RETAIL", testGrouping))
	want := "[Game (USA) Game (USA) (Rev A) Game Demo Disc Game (USA) (Beta 2) Game Beta Build Game (USA) (Proto)]"
	if got := cartNames(sorted); got != want {
		t.Errorf("order = %s\nwant    %s", got, want)
	}
	if sorted[sel].File != "/r/Game (USA) (Proto).md" {
		t.Errorf("selection moved to %q, want it kept on the proto", sorted[sel].File)
	}
}

func TestCartLessRegionAndRevision(t *testing.T) {
	g := Grouping{
		Targets:   map[string]string{"S2-01": "S2-00", "S2-02": "S2-00"},
		Regions:   map[string][]string{"S2-01": {"world"}, "S2-02": {"world"}},
		Revisions: map[string]int{"S2-01": 1, "S2-02": 2},
	}
	carts := []GameCart{
		{File: "/r/Game (Japan).md", ID: "S2-00"},
		{File: "/r/Game (World) (Rev B).md", ID: "S2-02"},
		{File: "/r/Game (Europe).md", ID: "S2-00"},
		{File: "/r/Game (World) (Rev A).md", ID: "S2-01"},
		{File: "/r/Game (USA).md", ID: "S2-00"},
		{File: "/r/Game (USA) (Beta).md", ID: "S2-00"},
		{File: "/r/Game.md", ID: "S2-00"},
	}
	sorted, _ := sortRows(carts, 0, CartLess("S2-00", g))
	// Retail by region (USA, Europe, Japan, then World), the original
	// before its revisions; a file without a region tag after the regions;
	// builds last
	want := "[Game (USA) Game (Europe) Game (Japan) Game (World) (Rev A) Game (World) (Rev B) Game Game (USA) (Beta)]"
	if got := cartNames(sorted); got != want {
		t.Errorf("order = %s\nwant    %s", got, want)
	}
}

// TestCartLessMetadataOrder tests that cartridges the metadata lists by
// CRC-32 sort by their release: betas whose reused ID belongs to another
// title's revision sort as betas, in metadata order, whatever their file
// names. A cartridge with an unknown or no CRC-32 sorts by the ID and
// file name rules, after listed cartridges it otherwise ties with.
func TestCartLessMetadataOrder(t *testing.T) {
	g := Grouping{
		Targets:    map[string]string{"S2-01": "S2-00", "S2-02": "S2-00", "S1-01": "S1-00"},
		Regions:    map[string][]string{"S2-01": {"world"}, "S2-02": {"world"}, "S1-01": {"world"}},
		Revisions:  map[string]int{"S2-01": 1, "S2-02": 2, "S1-01": 1},
		CRCTargets: map[string]map[string]string{"S1-01": {"b1": "S2-00", "b2": "S2-00", "b3": "S2-00"}},
		CartOrders: map[string]CartOrder{
			"c0": {Distribution: "retail", Regions: []string{"world"}, Position: 0},
			"c1": {Distribution: "retail", Regions: []string{"world"}, Revision: 1, Position: 1},
			"c2": {Distribution: "retail", Regions: []string{"world"}, Revision: 1, Position: 2},
			"c3": {Distribution: "retail", Regions: []string{"world"}, Revision: 2, Position: 3},
			"b1": {Type: "Beta", Regions: []string{"world"}, Position: 4},
			"b2": {Type: "Beta", Regions: []string{"world"}, Position: 5},
			"b3": {Type: "Beta", Regions: []string{"world"}, Position: 6},
			"b4": {Type: "Beta", Regions: []string{"world"}, Position: 7},
		},
	}
	carts := []GameCart{
		{File: "/r/Game (USA) (Beta 9).md", ID: "S2-00"},
		{File: "/r/Game (World) (Beta) (1992-09-21).md", ID: "S2-00", CRC32: "b4"},
		{File: "/r/Game (World) (Beta A).md", ID: "S1-01", CRC32: "b3"},
		{File: "/r/Game (World) (Beta B).md", ID: "S1-01", CRC32: "b1"},
		{File: "/r/Game (World) (Beta C).md", ID: "S1-01", CRC32: "b2"},
		{File: "/r/Game (World) (Rev B) (Classics).md", ID: "S2-02", CRC32: "c3"},
		{File: "/r/Game (World) (Rev A) (Classic).md", ID: "S2-01", CRC32: "c2"},
		{File: "/r/Game (World) (Rev A).md", ID: "S2-01", CRC32: "c1"},
		{File: "/r/Game (World) (Hack).md", ID: "S2-00", CRC32: "ffffffff"},
		{File: "/r/Game (World).md", ID: "S2-00", CRC32: "c0"},
	}
	sorted, _ := sortRows(carts, 0, CartLess("S2-00", g))
	want := "[Game (World) Game (World) (Hack) Game (World) (Rev A) Game (World) (Rev A) (Classic) " +
		"Game (World) (Rev B) (Classics) Game (USA) (Beta 9) Game (World) (Beta B) Game (World) (Beta C) " +
		"Game (World) (Beta A) Game (World) (Beta) (1992-09-21)]"
	if got := cartNames(sorted); got != want {
		t.Errorf("order = %s\nwant    %s", got, want)
	}
}

func TestDistributionRank(t *testing.T) {
	order := []string{"retail", "edition", "bundle", "not_for_sale", "rerelease", "compilation", "channel", ""}
	for i := 1; i < len(order); i++ {
		if DistributionRank(order[i-1]) >= DistributionRank(order[i]) {
			t.Errorf("DistributionRank(%q) = %d not before DistributionRank(%q) = %d",
				order[i-1], DistributionRank(order[i-1]), order[i], DistributionRank(order[i]))
		}
	}
	if DistributionRank("unknown") != DistributionRank("") {
		t.Errorf("DistributionRank(unknown) = %d, want %d", DistributionRank("unknown"), DistributionRank(""))
	}
}

// TestCartLessDistribution tests that listed finished cartridges sort by
// distribution before region, so every retail cartridge comes before a
// rerelease whatever its region, and that builds still come after every
// finished release.
func TestCartLessDistribution(t *testing.T) {
	g := Grouping{
		CartOrders: map[string]CartOrder{
			"e1": {Distribution: "retail", Regions: []string{"eu"}, Position: 0},
			"j1": {Distribution: "retail", Regions: []string{"jp"}, Position: 1},
			"w1": {Distribution: "rerelease", Regions: []string{"world"}, Position: 2},
			"u1": {Distribution: "rerelease", Regions: []string{"us"}, Position: 3},
			"n1": {Distribution: "not_for_sale", Regions: []string{"us"}, Position: 4},
			"x1": {Regions: []string{"us"}, Position: 5},
			"b1": {Type: "Beta", Regions: []string{"us"}, Position: 6},
			"p1": {Type: "Proto", Regions: []string{"us"}, Position: 7},
		},
	}
	carts := []GameCart{
		{File: "/r/Game (USA) (Proto).md", ID: "G", CRC32: "p1"},
		{File: "/r/Game (USA) (Beta).md", ID: "G", CRC32: "b1"},
		{File: "/r/Game (USA) (Unknown).md", ID: "G", CRC32: "x1"},
		{File: "/r/Game (USA) (Promo).md", ID: "G", CRC32: "n1"},
		{File: "/r/Game (USA) (Rerelease).md", ID: "G", CRC32: "u1"},
		{File: "/r/Game (World) (Rerelease).md", ID: "G", CRC32: "w1"},
		{File: "/r/Game (Japan).md", ID: "G", CRC32: "j1"},
		{File: "/r/Game (Europe).md", ID: "G", CRC32: "e1"},
	}
	sorted, _ := sortRows(carts, 0, CartLess("G", g))
	want := "[Game (Europe) Game (Japan) Game (USA) (Promo) Game (USA) (Rerelease) Game (World) (Rerelease) " +
		"Game (USA) (Unknown) Game (USA) (Beta) Game (USA) (Proto)]"
	if got := cartNames(sorted); got != want {
		t.Errorf("order = %s\nwant    %s", got, want)
	}
}

func TestNameRegionsAndRank(t *testing.T) {
	tests := []struct {
		name string
		rank int
	}{
		{"Game (USA, Europe) (Beta)", 0},
		{"Game (Europe) (En,Fr)", 1},
		{"Game (Japan) (Disc 1)", 2},
		{"Game (World)", 3},
		{"Game (Brazil)", 4},
		{"Game", 4},
	}
	for _, tt := range tests {
		if got := RegionRank(nameRegions(tt.name)); got != tt.rank {
			t.Errorf("RegionRank(nameRegions(%q)) = %d, want %d", tt.name, got, tt.rank)
		}
	}
}

func TestDiscLess(t *testing.T) {
	discs := []GameDisc{
		{Index: 0, File: "/d/demo.chd", Name: "(Japan)", ID: "DEMO"},
		{Index: 1, File: "/d/g2.chd", Name: "(Japan) (Disc 2)", ID: "RETAIL"},
		{Index: 0, File: "/d/g1.chd", Name: "(Japan) (Disc 1)", ID: "RETAIL"},
	}
	sorted, _ := sortRows(discs, 0, DiscLess("RETAIL", testGrouping))
	if sorted[0].File != "/d/g1.chd" || sorted[1].File != "/d/g2.chd" || sorted[2].File != "/d/demo.chd" {
		t.Errorf("order = %+v, want the game's discs by number, then the demo", sorted)
	}
}

// TestDiscLessSlugKey tests an entry keyed by a slug, where every disc's
// game ID is one the grouping lists: retail discs sort by region, and a
// beta disc carrying a retail ID sorts as the beta its name says.
func TestDiscLessSlugKey(t *testing.T) {
	g := Grouping{
		Targets:   map[string]string{"US-1": "game", "JP-1": "game"},
		Regions:   map[string][]string{"US-1": {"us"}, "JP-1": {"jp"}},
		Revisions: map[string]int{"JP-1": 1, "US-1": 2},
	}
	discs := []GameDisc{
		{File: "/d/beta.chd", Name: "Game (USA) (Beta)", ID: "US-1"},
		{File: "/d/jp.chd", Name: "Game (Japan)", ID: "JP-1"},
		{File: "/d/us.chd", Name: "Game (USA)", ID: "US-1"},
	}
	sorted, _ := sortRows(discs, 0, DiscLess("game", g))
	if sorted[0].File != "/d/us.chd" || sorted[1].File != "/d/jp.chd" || sorted[2].File != "/d/beta.chd" {
		t.Errorf("order = %+v, want USA, Japan, then the beta", sorted)
	}
}

func TestSortRowsSelectionOutOfRange(t *testing.T) {
	_, sel := sortRows([]GameCart{{File: "b"}, {File: "a"}}, 7, CartLess("K", Grouping{}))
	if sel != 0 {
		t.Errorf("sel = %d, want 0", sel)
	}
	rows, sel := sortRows([]GameCart(nil), 3, CartLess("K", Grouping{}))
	if len(rows) != 0 || sel != 0 {
		t.Errorf("empty rows = %v, sel %d", rows, sel)
	}
}

func TestRemoveMisgrouped(t *testing.T) {
	lib := DefaultLibrary()
	// A metadata update grouped BETA into RETAIL after a scan put the
	// beta's file into RETAIL; the old BETA entry still lists it
	lib.AddGame(GameEntry{GameID: "RETAIL", PlayTimeSeconds: 10,
		Carts: []GameCart{{File: "/r/game.md", ID: "RETAIL"}, {File: "/r/beta.md", ID: "BETA"}}})
	lib.AddGame(GameEntry{GameID: "BETA", PlayTimeSeconds: 5, Favorite: true,
		Carts: []GameCart{{File: "/r/beta.md", ID: "BETA"}}})
	// Grouping no longer groups OLD into RETAIL: its file was found under
	// its own entry too, so RETAIL loses it but keeps its other file
	lib.AddGame(GameEntry{GameID: "OLD", Carts: []GameCart{{File: "/r/old.md", ID: "OLD"}}})
	lib.AddGame(GameEntry{GameID: "SOLO", Carts: []GameCart{{File: "/r/solo.md", ID: "BETA"}}})
	g, _ := lib.Game("RETAIL")
	g.Carts = append(g.Carts, GameCart{File: "/r/old.md", ID: "OLD"})
	lib.AddGame(g)

	if n := lib.RemoveMisgrouped(testGrouping); n != 2 {
		t.Errorf("changed = %d, want 2 (BETA deleted, RETAIL lost old.md)", n)
	}
	if lib.HasGame("BETA") {
		t.Error("emptied BETA entry kept")
	}
	r, _ := lib.Game("RETAIL")
	if r.PlayTimeSeconds != 15 || !r.Favorite {
		t.Errorf("RETAIL user data = %+v, want BETA's merged", r)
	}
	if got := cartNames(r.Carts); got != "[game beta]" {
		t.Errorf("RETAIL carts = %s, want game and beta only", got)
	}
	if o, ok := lib.Game("OLD"); !ok || len(o.Carts) != 1 {
		t.Errorf("OLD = %+v, want its file kept", o)
	}
	// A file listed once is left alone, even in an entry it would not be
	// grouped into
	if s, ok := lib.Game("SOLO"); !ok || len(s.Carts) != 1 {
		t.Errorf("SOLO = %+v, want it untouched", s)
	}
	if n := lib.RemoveMisgrouped(testGrouping); n != 0 {
		t.Errorf("second clean changed %d entries", n)
	}
}

// TestRemoveMisgroupedCRC tests Clean Library for cartridges placed by
// CRC-32: a file in both its ID's entry and the entry its CRC-32 gives is
// removed from its ID's entry, using the CRC-32 from any row of the file;
// a file with no row carrying a CRC-32 is not judged.
func TestRemoveMisgroupedCRC(t *testing.T) {
	grouping := Grouping{CRCTargets: map[string]map[string]string{"FIRST": {"0000beef": "SEQUEL"}}}
	lib := DefaultLibrary()
	// An earlier scan put the sequel's beta under the ID it carries; a scan
	// with the CRC-32 placement added it to the sequel
	lib.AddGame(GameEntry{GameID: "FIRST",
		Carts: []GameCart{{File: "/r/first.md", ID: "FIRST"}, {File: "/r/beta.md", ID: "FIRST"}, {File: "/r/unhashed.md", ID: "FIRST"}}})
	lib.AddGame(GameEntry{GameID: "SEQUEL",
		Carts: []GameCart{{File: "/r/beta.md", ID: "FIRST", CRC32: "0000beef"}, {File: "/r/unhashed.md", ID: "FIRST"}}})

	if n := lib.RemoveMisgrouped(grouping); n != 1 {
		t.Errorf("changed = %d, want 1 (FIRST lost beta.md)", n)
	}
	f, _ := lib.Game("FIRST")
	if got := cartNames(f.Carts); got != "[first unhashed]" {
		t.Errorf("FIRST carts = %s, want first and unhashed", got)
	}
	s, _ := lib.Game("SEQUEL")
	if got := cartNames(s.Carts); got != "[beta unhashed]" {
		t.Errorf("SEQUEL carts = %s, want beta and unhashed", got)
	}
}

// TestRemoveMisgroupedCRCDisc tests Clean Library for discs placed by
// CRC-32 the same way as cartridges: a disc in both its ID's entry and the
// entry its CRC-32 gives is removed from its ID's entry, and the emptied
// entry is deleted with its user data merged.
func TestRemoveMisgroupedCRCDisc(t *testing.T) {
	grouping := Grouping{CRCTargets: map[string]map[string]string{"GS-9001": {"4fbb0112": "sequel"}}}
	lib := DefaultLibrary()
	lib.AddGame(GameEntry{GameID: "GS-9001", PlayTimeSeconds: 7,
		Discs: []GameDisc{{File: "/d/beta.cue", ID: "GS-9001"}}})
	lib.AddGame(GameEntry{GameID: "sequel",
		Discs: []GameDisc{{File: "/d/beta.cue", ID: "GS-9001", CRC32: "4fbb0112"}}})

	if n := lib.RemoveMisgrouped(grouping); n != 1 {
		t.Errorf("changed = %d, want 1 (GS-9001 deleted)", n)
	}
	if lib.HasGame("GS-9001") {
		t.Error("emptied GS-9001 entry kept")
	}
	s, _ := lib.Game("sequel")
	if len(s.Discs) != 1 || s.PlayTimeSeconds != 7 {
		t.Errorf("sequel = %+v, want the beta and the merged play time", s)
	}
}

func TestGroupingFileTarget(t *testing.T) {
	g := Grouping{
		Targets:    map[string]string{"BETA": "RETAIL", "SHARED": "OWNER"},
		CRCTargets: map[string]map[string]string{"FIRST": {"0000beef": "SEQUEL"}, "SHARED": {"0000cafe": "GAME"}},
	}
	for _, tc := range []struct{ id, crc, want string }{
		{"FIRST", "0000beef", "SEQUEL"},
		{"FIRST", "12345678", "FIRST"},
		{"FIRST", "", "FIRST"},
		{"SHARED", "0000cafe", "GAME"},
		{"SHARED", "12345678", "OWNER"},
		{"BETA", "0000beef", "RETAIL"},
		{"OTHER", "", "OTHER"},
	} {
		if got := g.FileTarget(tc.id, tc.crc); got != tc.want {
			t.Errorf("FileTarget(%s, %s) = %s, want %s", tc.id, tc.crc, got, tc.want)
		}
	}
	if !g.PlacedByCRC("FIRST") || g.PlacedByCRC("BETA") {
		t.Error("PlacedByCRC wrong")
	}
}
