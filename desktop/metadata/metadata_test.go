package metadata

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
)

// fakeProvider is a content.MetadataSource over a fixed set of entries.
type fakeProvider struct {
	games map[string]content.GameMetadata
	calls int
}

func (p *fakeProvider) GameMetadata(serial string) (content.GameMetadata, bool) {
	g, ok := p.games[serial]
	return g, ok
}

func (p *fakeProvider) AllGameMetadata() map[string]content.GameMetadata {
	p.calls++
	all := make(map[string]content.GameMetadata, len(p.games))
	for k, v := range p.games {
		all[k] = v
	}
	return all
}

func TestManagerGameAndTitle(t *testing.T) {
	p := &fakeProvider{games: map[string]content.GameMetadata{
		"GS-9001": {Title: "Virtua Fighter", Releases: []content.Release{{Content: content.ContentFinal, Regions: []string{"jp"}}}},
		"NOTITLE": {Releases: []content.Release{{Content: content.ContentFinal, Regions: []string{"us"}}}},
	}}
	m := NewMetadataManager(p)
	if p.calls != 1 {
		t.Fatalf("AllGameMetadata called %d times, want 1", p.calls)
	}

	if g, ok := m.Game("GS-9001"); !ok || g.Title != "Virtua Fighter" {
		t.Errorf("Game(GS-9001) = %+v, %v", g, ok)
	}
	if _, ok := m.Game("MISSING"); ok {
		t.Error("Game(MISSING) found an entry")
	}

	vf := &storage.GameEntry{GameID: "GS-9001", Discs: []storage.GameDisc{{File: "/roms/Virtua Fighter (Japan).chd"}}}
	if got := m.Title(vf); got != "Virtua Fighter" {
		t.Errorf("Title(matched) = %q", got)
	}
	if got := m.Info(vf); got.Title != "Virtua Fighter" || !slices.Equal(got.Regions, []string{"jp"}) {
		t.Errorf("Info(matched) = %+v", got)
	}

	// An entry with no metadata, or metadata without a title, falls back to
	// its file name
	unknown := &storage.GameEntry{GameID: "MISSING", Discs: []storage.GameDisc{{File: "/roms/Some Game (USA) (Disc 1).chd"}}}
	if got := m.Info(unknown); got.Title != "Some Game" || got.Regions != nil {
		t.Errorf("Info(unmatched) = %+v", got)
	}
	noTitle := &storage.GameEntry{GameID: "NOTITLE", Carts: []storage.GameCart{{File: "/roms/Other (Europe).zip"}}}
	if got := m.Title(noTitle); got != "Other" {
		t.Errorf("Title(no metadata title) = %q", got)
	}
}

func TestManagerTitleBuildType(t *testing.T) {
	p := &fakeProvider{games: map[string]content.GameMetadata{
		"MK-10044-00": {Title: "Comix Zone",
			Releases: []content.Release{{Label: "Beta 2", Content: "beta", BuildDate: "1995-05-26"}}},
		"MK-1569-00": {Title: "Comix Zone",
			Releases: []content.Release{{Label: "Retail", Content: content.ContentFinal, Revision: "Original"}}},
		"NOTITLE": {Releases: []content.Release{{Label: "Demo", Content: "demo"}}},
	}}
	m := NewMetadataManager(p)

	beta := &storage.GameEntry{GameID: "MK-10044-00", Carts: []storage.GameCart{{File: "/roms/Comix Zone (USA) (Beta).zip"}}}
	if got := m.Title(beta); got != "Comix Zone (Beta)" {
		t.Errorf("Title(build type) = %q", got)
	}
	if got := m.Info(beta); got.Title != "Comix Zone (Beta)" {
		t.Errorf("Info(build type).Title = %q", got.Title)
	}

	// Only the build type is added: releases and build labels are not
	retail := &storage.GameEntry{GameID: "MK-1569-00", Carts: []storage.GameCart{{File: "/roms/Comix Zone (USA).zip"}}}
	if got := m.Title(retail); got != "Comix Zone" {
		t.Errorf("Title(releases) = %q", got)
	}

	// The file name fallback is used as is, without the build type
	noTitle := &storage.GameEntry{GameID: "NOTITLE", Carts: []storage.GameCart{{File: "/roms/Other (Japan) (Demo).zip"}}}
	if got := m.Title(noTitle); got != "Other" {
		t.Errorf("Title(no metadata title) = %q", got)
	}
}

func TestManagerWithoutProvider(t *testing.T) {
	m := NewMetadataManager(nil)
	if _, ok := m.Game("GS-9001"); ok {
		t.Error("Game found an entry without a provider")
	}
	g := &storage.GameEntry{GameID: "abcd1234", Carts: []storage.GameCart{{File: "/roms/Sonic (USA).sms"}}}
	if got := m.Info(g); got.Title != "Sonic" || got.Regions != nil {
		t.Errorf("Info = %+v", got)
	}
}

func TestFallbackName(t *testing.T) {
	tests := []struct {
		name string
		game storage.GameEntry
		want string
	}{
		{"cartridge with tags", storage.GameEntry{Carts: []storage.GameCart{{File: "/roms/Alex Kidd (Europe) (Rev 1).sms"}}}, "Alex Kidd"},
		{"disc uses first disc", storage.GameEntry{Discs: []storage.GameDisc{{File: "/a/Game (Japan) (Disc 1).cue"}, {File: "/a/Other.cue"}}}, "Game"},
		{"no tags", storage.GameEntry{Carts: []storage.GameCart{{File: "/roms/Plain.sms"}}}, "Plain"},
		{"dots in name", storage.GameEntry{Carts: []storage.GameCart{{File: "/roms/Vol. 1 (Japan).chd"}}}, "Vol. 1"},
		{"no file", storage.GameEntry{}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FallbackName(&tc.game); got != tc.want {
				t.Errorf("FallbackName = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestManagerInfoRegions(t *testing.T) {
	for _, tc := range []struct {
		regions []string
		want    []string
	}{
		{[]string{"jp"}, []string{"jp"}},
		{[]string{"de", "us", "eu"}, []string{"eu", "us"}},
		{[]string{"us", "br", "eu"}, []string{"us", "eu"}},
		{[]string{"kr"}, nil},
		{[]string{"world"}, []string{"us", "eu", "jp"}},
		{nil, nil},
	} {
		rel := content.Release{Content: content.ContentFinal, Distribution: content.DistributionRetail, Regions: tc.regions}
		m := NewMetadataManager(&fakeProvider{games: map[string]content.GameMetadata{"G": {Releases: []content.Release{rel}}}})
		if got := m.Info(&storage.GameEntry{GameID: "G"}).Regions; !slices.Equal(got, tc.want) {
			t.Errorf("Info(%v).Regions = %v, want %v", tc.regions, got, tc.want)
		}
	}
}

func TestFormatReleaseDate(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"1996-04-19", "April 1996"},
		{"1994-12-02", "December 1994"},
		{"1996-09", "September 1996"},
		{"1997", "1997"},
		{"1996-13", "1996-13"},
		{"1996-9", "1996-9"},
		{"", ""},
		{"1996-13-01", "1996-13-01"},
		{"not a date", "not a date"},
	}
	for _, tc := range tests {
		if got := FormatReleaseDate(tc.in); got != tc.want {
			t.Errorf("FormatReleaseDate(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFirstReleaseDate(t *testing.T) {
	dates := func(pairs ...string) []content.RegionDate {
		var out []content.RegionDate
		for i := 0; i+1 < len(pairs); i += 2 {
			out = append(out, content.RegionDate{Region: pairs[i], Date: pairs[i+1]})
		}
		return out
	}
	retail := func(rd []content.RegionDate) content.Release {
		return content.Release{Content: content.ContentFinal, Distribution: content.DistributionRetail, ReleaseDates: rd}
	}
	tests := []struct {
		name string
		rs   []content.Release
		want string
	}{
		{"earliest across releases and regions", []content.Release{
			retail(dates("us", "1991-12", "eu", "1992-02")),
			retail(dates("jp", "1991-10-04")),
		}, "1991-10-04"},
		{"world date counts", []content.Release{
			retail(dates("kr", "1990-01-01")),
			retail(dates("world", "2019-09-19")),
		}, "2019-09-19"},
		{"unsupported region ignored", []content.Release{
			retail(dates("kr", "1990-01-01", "us", "1991-06-23")),
		}, "1991-06-23"},
		{"European country counts as Europe", []content.Release{
			retail(dates("de", "1993-02-01", "us", "1993-05")),
		}, "1993-02-01"},
		{"partial date after full dates it could be", []content.Release{
			retail(dates("us", "1991", "eu", "1991-05-03", "jp", "1991-05")),
		}, "1991-05-03"},
		{"month before a later year", []content.Release{
			retail(dates("us", "1992", "jp", "1991-12")),
		}, "1991-12"},
		{"sales releases before other finished releases", []content.Release{
			{Content: content.ContentFinal, Distribution: content.DistributionChannel, ReleaseDates: dates("us", "1990-01-01")},
			retail(dates("us", "1991-06-23")),
		}, "1991-06-23"},
		{"other finished releases when no sales release has a date", []content.Release{
			retail(nil),
			{Content: content.ContentFinal, Distribution: content.DistributionRerelease, ReleaseDates: dates("jp", "2019-10-17")},
			{Content: "demo", ReleaseDates: dates("jp", "2019-01")},
		}, "2019-10-17"},
		{"any release when no finished release has a date", []content.Release{
			{Content: "demo", Distribution: content.DistributionNotForSale, ReleaseDates: dates("jp", "1997-04")},
		}, "1997-04"},
		{"no supported date", []content.Release{
			retail(dates("kr", "1990")),
		}, ""},
		{"no releases", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FirstReleaseDate(content.GameMetadata{Releases: tt.rs}); got != tt.want {
				t.Errorf("FirstReleaseDate = %q, want %q", got, tt.want)
			}
		})
	}
}

// groupingProvider has a retail game, keyed by its slug, with its retail
// ID, an own-ID beta and demo, a retail-ID beta and two reused builds (one
// with known cartridge media, one without), and an unreleased game with
// two own IDs
func groupingProvider() *fakeProvider {
	return &fakeProvider{games: map[string]content.GameMetadata{
		"comix-zone": {Title: "Comix Zone", Releases: []content.Release{
			{Label: "Retail", Content: content.ContentFinal, Revision: "Original", ID: "MK-1569-00"},
			{Label: "Beta 2", Content: "beta", ID: "MK-10044-00", IDUse: content.IDUseOwn},
			{Label: "Demo", Content: "demo", ID: "MK-DEMO", IDUse: content.IDUseOwn},
			{Label: "Beta 1", Content: "beta", ID: "MK-1569-00", IDUse: content.IDUseRetail},
			{Label: "Beta 3", Content: "beta", ID: "OTHER-1", IDUse: content.IDUseReused,
				Media: []content.Media{{CRC32: "0A1B2C3D"}, {CRC32: "11111111"}}},
			{Label: "Beta 4", Content: "beta", ID: "OTHER-2", IDUse: content.IDUseReused},
		}},
		"flux": {Title: "Flux", Releases: []content.Release{
			{Label: "Proto", Content: "proto", ID: "FLUX-A", IDUse: content.IDUseOwn},
			{Label: "Proto 2", Content: "proto", ID: "FLUX-B", IDUse: content.IDUseOwn},
		}},
	}}
}

func TestManagerGrouping(t *testing.T) {
	m := NewMetadataManager(groupingProvider())
	g := m.Grouping()
	want := map[string]string{"MK-1569-00": "comix-zone", "MK-10044-00": "comix-zone", "MK-DEMO": "comix-zone",
		"FLUX-A": "flux", "FLUX-B": "flux"}
	if !reflect.DeepEqual(g.Targets, want) {
		t.Errorf("targets = %v, want %v", g.Targets, want)
	}
	if g.Types["MK-10044-00"] != "Beta" || g.Types["MK-DEMO"] != "Demo" {
		t.Errorf("types = %v", g.Types)
	}
	if _, ok := g.Types["MK-1569-00"]; ok {
		t.Error("retail ID given a build type")
	}
	// A reused ID with known cartridge media is placed by CRC-32 (lower
	// case); one without media is not
	if len(g.CRCTargets) != 1 || g.CRCTargets["OTHER-1"]["0a1b2c3d"] != "comix-zone" || g.CRCTargets["OTHER-1"]["11111111"] != "comix-zone" {
		t.Errorf("crc targets = %v", g.CRCTargets)
	}
	// Every ID a title lists as its own finds the title; a reused ID does
	// not
	for _, id := range []string{"MK-1569-00", "MK-10044-00", "FLUX-B"} {
		if _, ok := m.Game(id); !ok {
			t.Errorf("Game(%s) found no title", id)
		}
	}
	if _, ok := m.Game("OTHER-1"); ok {
		t.Error("Game(reused ID) found the title listing it")
	}

	revs := NewMetadataManager(&fakeProvider{games: map[string]content.GameMetadata{
		"sonic-the-hedgehog-2": {Title: "Sonic The Hedgehog 2", Releases: []content.Release{
			{Label: "Retail", Content: content.ContentFinal, Revision: "Original", ID: "S2-00", Regions: []string{"world"}},
			{Label: "Retail", Content: content.ContentFinal, Revision: "Rev A", ID: "S2-01", Regions: []string{"world"}},
			{Label: "Sonic Mega Collection", Content: content.ContentFinal, ID: "S2-01", Regions: []string{"world"}},
			{Label: "Sonic Classics", Content: content.ContentFinal, Revision: "Rev B", ID: "S2-02", Regions: []string{"world"}},
		}},
	}}).Grouping()
	key := "sonic-the-hedgehog-2"
	if revs.Targets["S2-00"] != key || revs.Targets["S2-01"] != key || revs.Targets["S2-02"] != key || len(revs.Targets) != 3 {
		t.Errorf("product targets = %v", revs.Targets)
	}
	if revs.Revisions["S2-00"] != 1 || revs.Revisions["S2-01"] != 2 || revs.Revisions["S2-02"] != 3 {
		t.Errorf("product order = %v, want Original 1, Rev A 2, Rev B 3", revs.Revisions)
	}
	if _, ok := revs.Types["S2-01"]; ok {
		t.Error("product given a build type")
	}
	// A build carrying a retail ID the title lists only for it still
	// groups into the title
	only := NewMetadataManager(&fakeProvider{games: map[string]content.GameMetadata{
		"game": {Title: "Game", Releases: []content.Release{
			{Label: "Beta", Content: "beta", ID: "G-1", IDUse: content.IDUseRetail}}},
	}}).Grouping()
	if only.Targets["G-1"] != "game" {
		t.Errorf("retail-ID build target = %q, want game", only.Targets["G-1"])
	}
	if empty := NewMetadataManager(nil).Grouping(); len(empty.Targets) != 0 {
		t.Errorf("no metadata grouping = %v", empty.Targets)
	}
}

// TestManagerGroupingCRCTargets tests that placeholder IDs are placed by
// CRC-32 like reused IDs, that a disc is placed by its whole-disc CRC-32,
// and that a placeholder ID another game owns still groups into the owner.
func TestManagerGroupingCRCTargets(t *testing.T) {
	m := NewMetadataManager(&fakeProvider{games: map[string]content.GameMetadata{
		"virtua-fighter": {Title: "Virtua Fighter", Releases: []content.Release{
			{Label: "Retail", Content: content.ContentFinal, ID: "GS-9001",
				Media: []content.Media{{Total: &content.DiscTotal{CRC32: "11111111"}}}},
		}},
		"virtua-fighter-2": {Title: "Virtua Fighter 2", Releases: []content.Release{
			{Label: "Beta", Content: "beta", ID: "GS-9001", IDUse: content.IDUseReused,
				Media: []content.Media{{Total: &content.DiscTotal{CRC32: "4FBB0112"}}}},
		}},
		"alien-trilogy": {Title: "Alien Trilogy", Releases: []content.Release{
			{Label: "Beta", Content: "beta", ID: "T-99901G", IDUse: content.IDUsePlaceholder,
				Media: []content.Media{{Total: &content.DiscTotal{CRC32: "8965bc12"}}}},
		}},
		"fifa-97": {Title: "FIFA 97", Releases: []content.Release{
			{Label: "Demo", Content: "demo", ID: "T-99901G", IDUse: content.IDUsePlaceholder,
				Media: []content.Media{{Total: &content.DiscTotal{CRC32: "e8dff0c3"}}}},
		}},
		"sonic-the-hedgehog": {Title: "Sonic The Hedgehog", Releases: []content.Release{
			{Label: "Proto", Content: "proto", ID: "00000000-00", IDUse: content.IDUsePlaceholder,
				Media: []content.Media{{CRC32: "917C9CA9"}}},
			{Label: "Soviet", Content: "demo", ID: "NO-CRC", IDUse: content.IDUsePlaceholder,
				Media: []content.Media{{Total: &content.DiscTotal{}}}},
		}},
	}})
	g := m.Grouping()
	want := map[string]map[string]string{
		"GS-9001":     {"4fbb0112": "virtua-fighter-2"},
		"T-99901G":    {"8965bc12": "alien-trilogy", "e8dff0c3": "fifa-97"},
		"00000000-00": {"917c9ca9": "sonic-the-hedgehog"},
	}
	if !reflect.DeepEqual(g.CRCTargets, want) {
		t.Errorf("crc targets = %v, want %v", g.CRCTargets, want)
	}
	if g.Target("GS-9001") != "virtua-fighter" || g.Target("T-99901G") != "T-99901G" {
		t.Errorf("targets = %v, want GS-9001 in its owner and T-99901G unowned", g.Targets)
	}
	if _, ok := m.Game("T-99901G"); ok {
		t.Error("Game(placeholder ID) found a title")
	}
}

// TestManagerGroupingCartOrders tests that every listed cartridge CRC-32
// (lower case) gets its release's build type, distribution, regions and
// place among the title's IDs and its position among the title's media.
func TestManagerGroupingCartOrders(t *testing.T) {
	g := NewMetadataManager(&fakeProvider{games: map[string]content.GameMetadata{
		"sonic-the-hedgehog-2": {Title: "Sonic The Hedgehog 2", Releases: []content.Release{
			{Label: "Retail", Content: content.ContentFinal, Distribution: content.DistributionRetail, Revision: "Original",
				ID: "S2-00", Regions: []string{"world"}, Media: []content.Media{{CRC32: "AAAAAAAA"}}},
			{Label: "Retail", Content: content.ContentFinal, Distribution: content.DistributionRerelease, Revision: "Rev A",
				ID: "S2-01", Regions: []string{"world"},
				Media: []content.Media{{CRC32: "bbbbbbbb"}, {CRC32: "cccccccc", Variant: "Alt"}}},
			{Label: "Beta 1", Content: "beta", ID: "S1-01", IDUse: content.IDUseReused, Regions: []string{"world"},
				Media: []content.Media{{CRC32: "dddddddd"}}},
			{Label: "Beta 8", Content: "beta", ID: "S2-0", IDUse: content.IDUseOwn, Regions: []string{"us"},
				Media: []content.Media{{CRC32: "eeeeeeee"}}},
			{Label: "Sega Channel", Content: content.ContentFinal, Regions: []string{"us"}},
		}},
	}}).Grouping()
	want := map[string]storage.CartOrder{
		"aaaaaaaa": {Distribution: "retail", Regions: []string{"world"}, Revision: 1, Position: 0},
		"bbbbbbbb": {Distribution: "rerelease", Regions: []string{"world"}, Revision: 2, Position: 1},
		"cccccccc": {Distribution: "rerelease", Regions: []string{"world"}, Revision: 2, Position: 2},
		"dddddddd": {Type: "Beta", Regions: []string{"world"}, Position: 3},
		"eeeeeeee": {Type: "Beta", Regions: []string{"us"}, Position: 4},
	}
	if !reflect.DeepEqual(g.CartOrders, want) {
		t.Errorf("cart orders = %+v\nwant %+v", g.CartOrders, want)
	}
	if empty := NewMetadataManager(nil).Grouping(); len(empty.CartOrders) != 0 {
		t.Errorf("no metadata cart orders = %v", empty.CartOrders)
	}
}

func TestBuildType(t *testing.T) {
	md := groupingProvider().games["comix-zone"]
	tests := []struct {
		name string
		ids  []string
		want string
	}{
		{"only an own-ID beta", []string{"MK-10044-00"}, "Beta"},
		{"beta and demo: the demo ranks first", []string{"MK-10044-00", "MK-DEMO"}, "Demo"},
		{"a retail file", []string{"MK-1569-00", "MK-10044-00"}, ""},
		{"a file of an ID not listed as own", []string{"OTHER-1"}, ""},
		{"no file", nil, ""},
	}
	for _, tt := range tests {
		game := &storage.GameEntry{GameID: "comix-zone"}
		for _, id := range tt.ids {
			game.Carts = append(game.Carts, storage.GameCart{File: "/r/" + id + ".md", ID: id})
		}
		if got := BuildType(md, game); got != tt.want {
			t.Errorf("%s: BuildType = %q, want %q", tt.name, got, tt.want)
		}
	}
	// An unreleased game's own build type always shows
	flux := groupingProvider().games["flux"]
	if got := BuildType(flux, &storage.GameEntry{GameID: "flux"}); got != "Proto" {
		t.Errorf("unreleased BuildType = %q, want Proto", got)
	}
}

func TestManagerTitleGroupedBuilds(t *testing.T) {
	m := NewMetadataManager(groupingProvider())
	betaOnly := &storage.GameEntry{GameID: "comix-zone", Carts: []storage.GameCart{{File: "/r/b.md", ID: "MK-10044-00"}}}
	if got := m.Title(betaOnly); got != "Comix Zone (Beta)" {
		t.Errorf("Title(only the grouped beta) = %q, want Comix Zone (Beta)", got)
	}
	withRetail := &storage.GameEntry{GameID: "comix-zone", Carts: []storage.GameCart{
		{File: "/r/c.md", ID: "MK-1569-00"}, {File: "/r/b.md", ID: "MK-10044-00"}}}
	if got := m.Title(withRetail); got != "Comix Zone" {
		t.Errorf("Title(retail and beta) = %q, want Comix Zone", got)
	}
}

func TestReleaseFieldsDecode(t *testing.T) {
	data := []byte(`{"title": "Virtua Fighter 2", "releases": [
		{"label": "Satakore", "content": "final", "distribution": "rerelease", "revision": "1.002",
			"regions": ["jp"], "barcodes": ["4 974365 091460"]},
		{"label": "Taikenban", "content": "demo", "distribution": "not_for_sale", "revision": "1.000",
			"id": "610-6000", "id_use": "own", "regions": ["jp"], "build_date": "1995-11-02",
			"release_dates": [{"region": "jp", "date": "1995-11"}], "barcodes": ["4 535506 000026"]}],
		"unassigned_barcodes": ["4 974365 090791"]}`)
	var md content.GameMetadata
	if err := json.Unmarshal(data, &md); err != nil {
		t.Fatal(err)
	}
	want := []content.Release{
		{Label: "Satakore", Content: content.ContentFinal, Distribution: content.DistributionRerelease,
			Revision: "1.002", Regions: []string{"jp"}, Barcodes: []string{"4 974365 091460"}},
		{Label: "Taikenban", Content: "demo", Distribution: content.DistributionNotForSale, Revision: "1.000",
			ID: "610-6000", IDUse: content.IDUseOwn, Regions: []string{"jp"}, BuildDate: "1995-11-02",
			ReleaseDates: []content.RegionDate{{Region: "jp", Date: "1995-11"}}, Barcodes: []string{"4 535506 000026"}},
	}
	if !reflect.DeepEqual(md.Releases, want) {
		t.Errorf("releases = %+v, want %+v", md.Releases, want)
	}
	if !slices.Equal(md.UnassignedBarcodes, []string{"4 974365 090791"}) {
		t.Errorf("unassigned barcodes = %v", md.UnassignedBarcodes)
	}
}

func TestReleaseRegionalFieldsDecode(t *testing.T) {
	data := []byte(`{"title": "Astal", "overview": "", "releases": [
		{"label": "Retail", "content": "final", "distribution": "retail", "regions": ["jp"],
			"titles": [{"region": "jp", "language": "ja-Latn", "title": "Kisuishou Densetsu Astal"},
				{"region": "jp", "language": "ja", "title": "JT"}],
			"product_numbers": [{"region": "jp", "number": "GS-9019"}],
			"publishers": [{"region": "jp", "name": "Sega Enterprises"}],
			"languages": ["ja"],
			"box_text": [{"region": "jp", "language": "ja", "text": "J"},
				{"region": "jp", "language": "en", "translated_from": "ja", "text": "E"}]}]}`)
	var md content.GameMetadata
	if err := json.Unmarshal(data, &md); err != nil {
		t.Fatal(err)
	}
	want := content.Release{Label: "Retail", Content: content.ContentFinal, Distribution: content.DistributionRetail,
		Regions: []string{"jp"},
		Titles: []content.ReleaseTitle{{Region: "jp", Language: "ja-Latn", Title: "Kisuishou Densetsu Astal"},
			{Region: "jp", Language: "ja", Title: "JT"}},
		ProductNumbers: []content.ProductNumber{{Region: "jp", Number: "GS-9019"}},
		Publishers:     []content.RegionName{{Region: "jp", Name: "Sega Enterprises"}},
		Languages:      []string{"ja"},
		BoxText: []content.BoxText{{Region: "jp", Language: "ja", Text: "J"},
			{Region: "jp", Language: "en", TranslatedFrom: "ja", Text: "E"}}}
	if len(md.Releases) != 1 || !reflect.DeepEqual(md.Releases[0], want) {
		t.Errorf("releases = %+v, want %+v", md.Releases, want)
	}
}

func TestRegions(t *testing.T) {
	final := func(dist string, regions ...string) content.Release {
		return content.Release{Content: content.ContentFinal, Distribution: dist, Regions: regions}
	}
	for _, tc := range []struct {
		name string
		rs   []content.Release
		want []string
	}{
		{"sales releases in order", []content.Release{
			final(content.DistributionRetail, "us", "eu"), final(content.DistributionRetail, "jp", "us")},
			[]string{"us", "eu", "jp"}},
		{"re-release regions left out when sold", []content.Release{
			final(content.DistributionRetail, "jp"), final(content.DistributionRerelease, "us")},
			[]string{"jp"}},
		{"world is every supported region", []content.Release{
			final(content.DistributionRetail, "world", "asia")}, []string{"us", "eu", "jp", "asia"}},
		{"next tier when sales regions are unsupported", []content.Release{
			final(content.DistributionRetail, "kr"), final(content.DistributionNotForSale, "jp")},
			[]string{"kr", "jp"}},
		{"unsupported regions kept when nothing else", []content.Release{
			final(content.DistributionRetail, "kr")}, []string{"kr"}},
		{"pre-production only", []content.Release{
			{Content: "beta", Regions: []string{"us"}}}, []string{"us"}},
		{"none", nil, nil},
	} {
		if got := Regions(content.GameMetadata{Releases: tc.rs}); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Regions = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPublisherNames(t *testing.T) {
	rel := func(dist string, regions []string, pubs ...string) content.Release {
		r := content.Release{Content: content.ContentFinal, Distribution: dist, Regions: regions}
		for i := 0; i+1 < len(pubs); i += 2 {
			r.Publishers = append(r.Publishers, content.RegionName{Region: pubs[i], Name: pubs[i+1]})
		}
		return r
	}
	retail := content.DistributionRetail
	for _, tc := range []struct {
		name string
		rs   []content.Release
		want []string
	}{
		{"region order, each once", []content.Release{
			rel(retail, []string{"us", "eu"}, "us", "Sega of America", "eu", "Sega Europe"),
			rel(retail, []string{"jp"}, "jp", "Sega Enterprises"),
			rel(retail, []string{"de"}, "de", "Sega Europe")},
			[]string{"Sega of America", "Sega Europe", "Sega Enterprises"}},
		{"re-release publisher left out when sold", []content.Release{
			rel(retail, []string{"us"}, "us", "Sega of America"),
			rel(content.DistributionRerelease, []string{"us"}, "us", "Retro-Bit")},
			[]string{"Sega of America"}},
		{"re-release publisher when nothing was sold", []content.Release{
			rel(content.DistributionRerelease, []string{"world"}, "world", "Piko Interactive")},
			[]string{"Piko Interactive"}},
		{"unsupported region left out", []content.Release{
			rel(retail, []string{"us", "br"}, "us", "Sega of America", "br", "Tec Toy")},
			[]string{"Sega of America"}},
		{"none", []content.Release{rel(retail, []string{"us"})}, nil},
	} {
		if got := PublisherNames(content.GameMetadata{Releases: tc.rs}); !slices.Equal(got, tc.want) {
			t.Errorf("%s: PublisherNames = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestJapaneseTitle(t *testing.T) {
	jp := content.Release{Content: content.ContentFinal, Distribution: content.DistributionRetail, Regions: []string{"jp"},
		Titles: []content.ReleaseTitle{{Region: "jp", Language: "ja-Latn", Title: "Romaji"}, {Region: "jp", Language: "ja", Title: "Script"}}}
	demo := content.Release{Content: "demo", Regions: []string{"jp"},
		Titles: []content.ReleaseTitle{{Region: "jp", Language: "ja", Title: "Demo Script"}}}
	if got := JapaneseTitle(content.GameMetadata{Releases: []content.Release{demo, jp}}); got != "Script" {
		t.Errorf("JapaneseTitle = %q, want Script", got)
	}
	if got := JapaneseTitle(content.GameMetadata{Releases: []content.Release{demo}}); got != "Demo Script" {
		t.Errorf("JapaneseTitle(demo only) = %q, want Demo Script", got)
	}
	if got := JapaneseTitle(content.GameMetadata{}); got != "" {
		t.Errorf("JapaneseTitle(none) = %q", got)
	}
}

func TestOverviewText(t *testing.T) {
	box := func(dist string, entries ...string) content.Release {
		r := content.Release{Content: content.ContentFinal, Distribution: dist}
		for i := 0; i+2 < len(entries)+1; i += 3 {
			r.BoxText = append(r.BoxText, content.BoxText{Region: entries[i], Language: entries[i+1], Text: entries[i+2]})
		}
		return r
	}
	retail := content.DistributionRetail
	for _, tc := range []struct {
		name     string
		overview string
		rs       []content.Release
		want     string
	}{
		{"written overview first", "Written", []content.Release{box(retail, "us", "en", "US")}, "Written"},
		{"usa before europe and japan", "", []content.Release{
			box(retail, "jp", "en", "JP"), box(retail, "eu", "en", "EU"), box(retail, "us", "en", "US")}, "US"},
		{"europe before japan", "", []content.Release{
			box(retail, "jp", "ja", "J", "jp", "en", "JP"), box(retail, "de", "en", "DE")}, "DE"},
		{"japanese translation", "", []content.Release{box(retail, "jp", "ja", "J", "jp", "en", "JP")}, "JP"},
		{"english only", "", []content.Release{box(retail, "jp", "ja", "J", "eu", "de", "D")}, ""},
		{"sales release first", "", []content.Release{
			box(content.DistributionRerelease, "us", "en", "Rerelease"), box(retail, "us", "en", "Retail")}, "Retail"},
		{"none", "", nil, ""},
	} {
		if got := OverviewText(content.GameMetadata{Overview: tc.overview, Releases: tc.rs}); got != tc.want {
			t.Errorf("%s: OverviewText = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestContentBuildType(t *testing.T) {
	for in, want := range map[string]string{"beta": "Beta", "sample": "Sample", "proto": "Proto", content.ContentFinal: "", "": "", "other": ""} {
		if got := content.BuildType(in); got != want {
			t.Errorf("BuildType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMediaFieldsDecode(t *testing.T) {
	data := []byte(`{"title": "Sonic The Hedgehog 3", "releases": [
		{"label": "Beta", "content": "beta", "media": [{"size": 2097152, "crc32": "aaaaaaaa", "md5": "bb", "sha1": "cc",
			"sha256": "dd", "variant": "Alt", "preservation_names": [{"project": "No-Intro", "filename": "Sonic The Hedgehog 3 (USA) (Beta)"}]}]},
		{"label": "Not for Resale", "content": "demo", "revision": "1.006", "disc_count": 2, "media": [{
			"disc_number": 2, "volume_label": "SAMPLER",
			"pvd": {"creation": "1995-10-26 13:25:54.00 +05:00", "modification": "1995-10-26 13:25:54.00 +05:00"},
			"tracks": [{"number": 1, "type": "Data/Mode 1",
				"pregap": "00:00:00", "length": "31:01:27", "sectors": 139602, "size": 328343904,
				"crc32": "8491571e", "md5": "ee", "sha1": "ff"}],
			"total": {"length": "40:31:23", "sectors": 182348, "size": 428882496, "crc32": "a29b39c0"},
			"rings": [{"number": 1, "mastering_code": "*10S*", "mastering_sid": "IFPI L433", "toolstamp": "A2, A3",
				"mould_sid": "IFPI 7457"}, {"number": 1, "additional_mould_text": "5K27QC5"}],
			"preservation_names": [{"project": "Redump", "filename": "Bootleg Sampler (USA)", "name": "Bootleg Sampler"}]}]}]}`)
	var md content.GameMetadata
	if err := json.Unmarshal(data, &md); err != nil {
		t.Fatal(err)
	}
	b := md.Releases[0].Media
	wantBuildName := content.PreservationName{Project: "No-Intro", Filename: "Sonic The Hedgehog 3 (USA) (Beta)"}
	if len(b) != 1 || b[0].Size != 2097152 || b[0].SHA256 != "dd" || b[0].Variant != "Alt" || !slices.Equal(b[0].PreservationNames, []content.PreservationName{wantBuildName}) {
		t.Errorf("build media = %+v", b)
	}
	r := md.Releases[1].Media
	if len(r) != 1 {
		t.Fatalf("release media = %+v", r)
	}
	d := r[0]
	if md.Releases[1].DiscCount != 2 || md.Releases[0].DiscCount != 0 || b[0].DiscNumber != 0 {
		t.Errorf("disc count = %d, %d, build disc number = %d", md.Releases[1].DiscCount, md.Releases[0].DiscCount, b[0].DiscNumber)
	}
	if d.DiscNumber != 2 || d.VolumeLabel != "SAMPLER" {
		t.Errorf("release media = %+v", d)
	}
	wantName := content.PreservationName{Project: "Redump", Filename: "Bootleg Sampler (USA)", Name: "Bootleg Sampler"}
	if !slices.Equal(d.PreservationNames, []content.PreservationName{wantName}) {
		t.Errorf("preservation names = %+v", d.PreservationNames)
	}
	if d.PVD == nil || d.PVD.Creation != "1995-10-26 13:25:54.00 +05:00" {
		t.Errorf("pvd = %+v", d.PVD)
	}
	wantTrack := content.Track{Number: 1, Type: "Data/Mode 1",
		Pregap: "00:00:00", Length: "31:01:27", Sectors: 139602, Size: 328343904,
		CRC32: "8491571e", MD5: "ee", SHA1: "ff"}
	if !slices.Equal(d.Tracks, []content.Track{wantTrack}) {
		t.Errorf("tracks = %+v", d.Tracks)
	}
	wantTotal := content.DiscTotal{Length: "40:31:23", Sectors: 182348, Size: 428882496, CRC32: "a29b39c0"}
	if d.Total == nil || *d.Total != wantTotal {
		t.Errorf("total = %+v", d.Total)
	}
	wantRings := []content.DiscRing{
		{Number: 1, MasteringCode: "*10S*", MasteringSID: "IFPI L433", Toolstamp: "A2, A3", MouldSID: "IFPI 7457"},
		{Number: 1, AdditionalMouldText: "5K27QC5"},
	}
	if !slices.Equal(d.Rings, wantRings) {
		t.Errorf("rings = %+v", d.Rings)
	}
}

func TestCartLabel(t *testing.T) {
	md := content.GameMetadata{Title: "Game", Releases: []content.Release{
		{Label: "Retail", Content: content.ContentFinal, Revision: "Original", Regions: []string{"world"},
			Media: []content.Media{{CRC32: "11111111"}}},
		{Label: "Retail", Content: content.ContentFinal, Revision: "Rev A", Regions: []string{"us", "eu"},
			Media: []content.Media{{CRC32: "22222222"}, {CRC32: "33333333", Variant: "Alt"}}},
		{Label: "Sega Channel", Content: content.ContentFinal, Regions: []string{"us"},
			Media: []content.Media{{CRC32: "44444444"}}},
		{Label: "Beta 2", Content: "beta", Regions: []string{"jp"},
			Media: []content.Media{{CRC32: "abcdef01", Variant: "60 Hz"}}},
	}}
	tests := []struct {
		name string
		crc  string
		want string
		ok   bool
	}{
		{"original revision left out", "11111111", "Retail (World)", true},
		{"revision", "22222222", "Retail - Rev A (USA, Europe)", true},
		{"variant", "33333333", "Retail - Rev A (USA, Europe) (Alt)", true},
		{"no revision", "44444444", "Sega Channel (USA)", true},
		{"upper case CRC", "ABCDEF01", "Beta 2 (Japan) (60 Hz)", true},
		{"unknown CRC", "99999999", "", false},
		{"no CRC", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CartLabel(md, tt.crc)
			if got != tt.want || ok != tt.ok {
				t.Errorf("CartLabel(%q) = %q, %v, want %q, %v", tt.crc, got, ok, tt.want, tt.ok)
			}
		})
	}
	if got, ok := CartLabel(content.GameMetadata{}, "11111111"); got != "" || ok {
		t.Errorf("CartLabel without metadata = %q, %v", got, ok)
	}
}

func TestDiscLabelCRC(t *testing.T) {
	total := func(crc string) *content.DiscTotal { return &content.DiscTotal{CRC32: crc} }
	md := content.GameMetadata{Title: "Game", Releases: []content.Release{
		{Label: "Genteiban", Content: content.ContentFinal, Distribution: content.DistributionEdition, Revision: "1.000", ID: "JP-1", Regions: []string{"jp"},
			Media: []content.Media{{Total: total("aaaaaaaa")}, {Total: total("bbbbbbbb")}}},
		{Label: "Retail", Content: content.ContentFinal, Distribution: content.DistributionRetail, Revision: "1.000", ID: "JP-1", Regions: []string{"jp"},
			Media: []content.Media{{Total: total("aaaaaaaa")}, {Total: total("eeeeeeee"), Variant: "Alt"}}},
		{Label: "Retail", Content: content.ContentFinal, Distribution: content.DistributionRetail, Revision: "Original", ID: "US-1", Regions: []string{"us"}, DiscCount: 2,
			Media: []content.Media{{DiscNumber: 1, Total: total("11111111")}, {DiscNumber: 2, Total: total("22222222")}, {Total: total("33333333")}}},
		{Label: "Beta", Content: "beta", ID: "JP-1", IDUse: content.IDUseRetail, Regions: []string{"jp"},
			Media: []content.Media{{Total: total("dddddddd")}}},
	}}
	tests := []struct {
		name string
		crc  string
		disc int
		want string
		ok   bool
	}{
		{"same disc in two products: retail first", "aaaaaaaa", 1, "Retail - 1.000 (Japan)", true},
		{"a pressing only one product has", "bbbbbbbb", 1, "Genteiban - 1.000 (Japan)", true},
		{"variant", "EEEEEEEE", 1, "Retail - 1.000 (Japan) (Alt)", true},
		{"disc number of the media, original revision left out", "22222222", 1, "Retail (USA) (Disc 2)", true},
		{"media without a disc number takes the row's", "33333333", 2, "Retail (USA) (Disc 2)", true},
		{"one-disc release has no disc number", "aaaaaaaa", 3, "Retail - 1.000 (Japan)", true},
		{"a build found by its data despite a retail ID", "dddddddd", 1, "Beta (Japan)", true},
		{"unknown data keeps the file name", "99999999", 1, "", false},
		{"no CRC-32 keeps the file name", "", 1, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DiscLabel(md, tt.crc, tt.disc)
			if got != tt.want || ok != tt.ok {
				t.Errorf("DiscLabel(%q, %d) = %q, %v, want %q, %v", tt.crc, tt.disc, got, ok, tt.want, tt.ok)
			}
		})
	}
}
