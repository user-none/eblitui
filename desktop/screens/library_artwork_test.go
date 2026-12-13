package screens

import (
	goimage "image"
	"testing"
	"time"

	"github.com/user-none/eblitui/desktop/storage"
)

// newTestArtLoader returns a loader configured for 100x133 card art in the
// us region, with a results channel the test feeds in place of workers
func newTestArtLoader() *artworkLoader {
	a := newArtworkLoader(nil, nil)
	a.Configure(100, 133, "us")
	a.results = make(chan artResult, 16)
	return a
}

// testArtPixels returns art of the given size with its gutter around it, as
// a worker produces
func testArtPixels(w, h int) *goimage.RGBA {
	return goimage.NewRGBA(goimage.Rect(0, 0, w+2*artSlotGutter, h+2*artSlotGutter))
}

// keepSet returns a keep set of ids
func keepSet(ids ...string) map[string]bool {
	m := make(map[string]bool)
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func TestArtSheetSize(t *testing.T) {
	tests := []struct {
		w, h, want int
	}{
		{402, 535, 2048},
		{2048, 100, 2048},
		{2049, 100, 4096},
		{100, 3000, 4096},
	}
	for _, tt := range tests {
		if got := artSheetSize(tt.w, tt.h); got != tt.want {
			t.Errorf("artSheetSize(%d, %d) = %d, want %d", tt.w, tt.h, got, tt.want)
		}
	}
}

func TestSheetSlots(t *testing.T) {
	slots := sheetSlots(2048, 402, 535)
	if len(slots) != 15 {
		t.Fatalf("got %d slots, want 15 (5 columns, 3 rows)", len(slots))
	}
	if slots[0] != goimage.Rect(0, 0, 402, 535) {
		t.Errorf("first slot = %v, want top-left", slots[0])
	}
	sheet := goimage.Rect(0, 0, 2048, 2048)
	for i, a := range slots {
		if !a.In(sheet) {
			t.Errorf("slot %v is outside the sheet", a)
		}
		for _, b := range slots[i+1:] {
			if a.Overlaps(b) {
				t.Errorf("slots %v and %v overlap", a, b)
			}
		}
	}
	if got := sheetSlots(2048, 0, 10); got != nil {
		t.Errorf("zero width slots = %v, want nil", got)
	}
}

func TestArtworkRows(t *testing.T) {
	tests := []struct {
		name                           string
		first, last, margin, totalRows int
		want                           []int
	}{
		{"middle", 3, 4, 2, 10, []int{3, 4, 5, 2, 6, 1}},
		{"top", 0, 1, 2, 10, []int{0, 1, 2, 3}},
		{"bottom", 8, 9, 2, 10, []int{8, 9, 7, 6}},
		{"no rows", 0, -1, 2, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := artworkRows(tt.first, tt.last, tt.margin, tt.totalRows)
			if len(got) != len(tt.want) {
				t.Fatalf("artworkRows = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("artworkRows = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestIconVisibleRows(t *testing.T) {
	tests := []struct {
		name                        string
		offset, viewH, pitch, total int
		wantFirst, wantLast         int
	}{
		{"top", 0, 500, 200, 10, 0, 2},
		{"scrolled", 450, 500, 200, 10, 2, 4},
		{"row edge", 400, 400, 200, 10, 2, 3},
		{"past end", 1900, 500, 200, 10, 9, 9},
		{"fewer rows than view", 0, 500, 200, 1, 0, 0},
		{"no rows", 0, 500, 200, 0, 0, -1},
		{"no pitch", 0, 500, 0, 10, 0, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first, last := iconVisibleRows(tt.offset, tt.viewH, tt.pitch, tt.total)
			if first != tt.wantFirst || last != tt.wantLast {
				t.Errorf("iconVisibleRows = %d, %d, want %d, %d", first, last, tt.wantFirst, tt.wantLast)
			}
		})
	}
}

func TestIconArtWanted(t *testing.T) {
	// 60 games in 3 columns: 20 rows, row r holds games 3r..3r+2
	games := make([]storage.GameEntry, 60)
	for i := range games {
		games[i].GameID = string(rune('A'+i/26)) + string(rune('a'+i%26))
	}

	load, keep := iconArtWanted(games, 3, 10, 11)

	// Rows 10, 11, then 12, 9, 13, 8
	wantRows := []int{10, 11, 12, 9, 13, 8}
	if len(load) != len(wantRows)*3 {
		t.Fatalf("load has %d games, want %d", len(load), len(wantRows)*3)
	}
	for i, r := range wantRows {
		for c := 0; c < 3; c++ {
			if got, want := load[i*3+c], games[r*3+c].GameID; got != want {
				t.Errorf("load[%d] = %s, want %s (row %d)", i*3+c, got, want, r)
			}
		}
	}

	// Kept: rows 6 to 15
	if len(keep) != 10*3 {
		t.Errorf("keep has %d games, want 30", len(keep))
	}
	for i, g := range games {
		row := i / 3
		if keep[g.GameID] != (row >= 6 && row <= 15) {
			t.Errorf("game in row %d: kept = %v", row, keep[g.GameID])
		}
	}
}

func TestIconArtWantedShortLastRow(t *testing.T) {
	games := make([]storage.GameEntry, 7)
	for i := range games {
		games[i].GameID = string(rune('a' + i))
	}
	load, keep := iconArtWanted(games, 3, 2, 2)
	if len(load) != 7 || len(keep) != 7 {
		t.Errorf("load %d, keep %d, want every game of the 3 rows", len(load), len(keep))
	}
	if load[0] != "g" {
		t.Errorf("load starts with %s, want the visible last row's g", load[0])
	}
}

func TestArtworkLoaderBeforeConfigure(t *testing.T) {
	a := newArtworkLoader(nil, nil)
	if img, final := a.Image("x"); img != nil || final {
		t.Error("Image before Configure should be nil and not final")
	}
	if got := a.Want([]string{"x"}, keepSet("x")); got != nil {
		t.Errorf("Want before Configure = %v, want nothing", got)
	}
	if a.started {
		t.Error("Want before Configure should not start workers")
	}
	if got := a.Poll(4); got != nil {
		t.Errorf("Poll before Configure = %v", got)
	}
}

func TestArtworkLoaderConfigure(t *testing.T) {
	a := newArtworkLoader(nil, nil)
	a.Configure(100, 133, "us")

	img, final := a.Image("x")
	if img == nil || final || img != a.loading {
		t.Error("an unloaded game should show the loading image, not final")
	}
	if a.sheetSize != 2048 {
		t.Errorf("sheetSize = %d, want 2048", a.sheetSize)
	}

	loading := a.loading
	gen := a.gen
	a.Configure(100, 133, "us")
	if a.loading != loading || a.gen != gen {
		t.Error("the same size and region should keep the loaded art")
	}

	a.entries["x"] = &artEntry{missing: true}
	a.Configure(100, 133, "eu")
	if a.gen == gen || len(a.entries) != 0 || a.region != "eu" {
		t.Error("a region change should clear the art")
	}
	a.entries["x"] = &artEntry{missing: true}
	a.Configure(120, 160, "eu")
	if len(a.entries) != 0 || a.cardWidth != 120 || a.artHeight != 160 {
		t.Error("a size change should clear the art")
	}
}

func TestArtworkLoaderPollPlacesArt(t *testing.T) {
	a := newTestArtLoader()
	a.Want(nil, keepSet("a", "b"))
	a.results <- artResult{gameID: "a", gen: a.gen, pixels: testArtPixels(100, 120)}
	a.results <- artResult{gameID: "b", gen: a.gen}

	changed := a.Poll(4)
	if len(changed) != 2 {
		t.Fatalf("Poll changed %v, want a and b", changed)
	}
	img, final := a.Image("a")
	if !final || img == a.loading || img == a.missing {
		t.Fatal("a should show its loaded art")
	}
	if got := img.Bounds().Size(); got != goimage.Pt(100, 120) {
		t.Errorf("art size = %v, want 100x120 without the gutter", got)
	}
	if len(a.sheets) != 1 {
		t.Errorf("sheets = %d, want 1", len(a.sheets))
	}
	if img, final := a.Image("b"); !final || img != a.missing {
		t.Error("b without box art should show the missing image")
	}
}

func TestArtworkLoaderPollOversizedArtIsMissing(t *testing.T) {
	a := newTestArtLoader()
	a.Want(nil, keepSet("a"))
	a.results <- artResult{gameID: "a", gen: a.gen, pixels: testArtPixels(101, 133)}

	a.Poll(4)

	if img, final := a.Image("a"); !final || img != a.missing {
		t.Error("art larger than a slot should show the missing image")
	}
	if len(a.sheets) != 0 {
		t.Error("oversized art should not take a slot")
	}
}

func TestArtworkLoaderPollLimit(t *testing.T) {
	a := newTestArtLoader()
	a.Want(nil, keepSet("a", "b", "c"))
	for _, id := range []string{"a", "b", "c"} {
		a.results <- artResult{gameID: id, gen: a.gen}
	}
	if got := a.Poll(2); len(got) != 2 {
		t.Errorf("first Poll changed %d, want 2", len(got))
	}
	if got := a.Poll(2); len(got) != 1 {
		t.Errorf("second Poll changed %d, want 1", len(got))
	}
}

func TestArtworkLoaderPollDropsStaleResults(t *testing.T) {
	a := newTestArtLoader()
	a.Want(nil, keepSet("a", "b"))
	a.entries["b"] = &artEntry{missing: true}

	a.results <- artResult{gameID: "a", gen: a.gen - 1, pixels: testArtPixels(10, 10)}
	a.results <- artResult{gameID: "c", gen: a.gen, pixels: testArtPixels(10, 10)}
	a.results <- artResult{gameID: "b", gen: a.gen, pixels: testArtPixels(10, 10)}

	if got := a.Poll(8); len(got) != 0 {
		t.Errorf("Poll changed %v, want nothing", got)
	}
	if len(a.sheets) != 0 {
		t.Error("dropped results should not take slots")
	}
	if img, _ := a.Image("b"); img != a.missing {
		t.Error("an already loaded game should keep its art")
	}
}

func TestArtworkLoaderWantReleasesAndReusesSlots(t *testing.T) {
	a := newTestArtLoader()
	a.Want(nil, keepSet("a", "b"))
	a.results <- artResult{gameID: "a", gen: a.gen, pixels: testArtPixels(100, 133)}
	a.results <- artResult{gameID: "b", gen: a.gen}
	a.Poll(4)
	freeBefore := len(a.free)

	released := a.Want(nil, keepSet("c"))
	if len(released) != 2 {
		t.Fatalf("released %v, want a and b", released)
	}
	if len(a.free) != freeBefore+1 {
		t.Errorf("free slots = %d, want %d: a's slot back, b had none", len(a.free), freeBefore+1)
	}
	if img, final := a.Image("a"); final || img != a.loading {
		t.Error("a released game should show the loading image")
	}

	a.results <- artResult{gameID: "c", gen: a.gen, pixels: testArtPixels(100, 133)}
	a.Poll(4)
	if len(a.sheets) != 1 {
		t.Errorf("sheets = %d, want the freed slot reused on 1 sheet", len(a.sheets))
	}
}

func TestArtworkLoaderWantQueuesOnlyNewGames(t *testing.T) {
	a := newArtworkLoader(nil, nil)
	a.Configure(100, 133, "us")
	a.started = true // keep workers from taking the queue
	a.wake = make(chan struct{}, 1)
	a.entries["loaded"] = &artEntry{missing: true}
	a.inFlight["running"] = a.gen
	a.inFlight["old"] = a.gen - 1

	a.Want([]string{"loaded", "running", "old", "new"}, keepSet("loaded", "running", "old", "new"))

	a.mu.Lock()
	defer a.mu.Unlock()
	var ids []string
	for _, j := range a.queue {
		ids = append(ids, j.gameID)
		if j.gen != a.gen || j.cardWidth != 100 || j.artHeight != 133 || j.region != "us" {
			t.Errorf("job %+v does not carry the current settings", j)
		}
	}
	if len(ids) != 2 || ids[0] != "old" || ids[1] != "new" {
		t.Errorf("queued %v, want old and new in order", ids)
	}
}

func TestArtworkLoaderClear(t *testing.T) {
	a := newTestArtLoader()
	a.Want(nil, keepSet("a"))
	a.results <- artResult{gameID: "a", gen: a.gen, pixels: testArtPixels(10, 10)}
	a.Poll(4)
	gen := a.gen

	a.Clear()

	if a.gen == gen || len(a.entries) != 0 || len(a.sheets) != 0 || len(a.free) != 0 || a.loading != nil {
		t.Error("Clear should drop the art, sheets and images")
	}
	if img, _ := a.Image("a"); img != nil {
		t.Error("after Clear, Image should be nil until Configure")
	}
}

func TestArtworkLoaderWorkersEndToEnd(t *testing.T) {
	a := newArtworkLoader(nil, nil)
	defer a.Halt()
	a.Configure(100, 133, "us")

	// Invalid game keys fail before any file access, so each decodes to
	// missing art
	ids := []string{"bad/1", "bad/2", "bad/3"}
	a.Want(ids, keepSet(ids...))

	deadline := time.Now().Add(5 * time.Second)
	got := 0
	for got < len(ids) && time.Now().Before(deadline) {
		got += len(a.Poll(maxArtUploadsPerFrame))
		time.Sleep(time.Millisecond)
	}
	if got != len(ids) {
		t.Fatalf("workers finished %d of %d games", got, len(ids))
	}
	for _, id := range ids {
		if img, final := a.Image(id); !final || img != a.missing {
			t.Errorf("%s should show the missing image", id)
		}
	}
	a.mu.Lock()
	inFlight := len(a.inFlight)
	a.mu.Unlock()
	if inFlight != 0 {
		t.Errorf("in flight = %d after all results, want 0", inFlight)
	}
}

func TestArtworkLoaderHalt(t *testing.T) {
	a := newArtworkLoader(nil, nil)
	a.Configure(100, 133, "us")
	a.Want([]string{"bad/1"}, keepSet("bad/1"))

	a.Halt()
	a.Halt()

	if !a.halted || a.loading != nil {
		t.Error("Halt should stop and clear the loader")
	}
	a.Configure(100, 133, "us")
	if a.loading != nil {
		t.Error("Configure after Halt should do nothing")
	}
}
