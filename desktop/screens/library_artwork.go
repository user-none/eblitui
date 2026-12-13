// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"bytes"
	goimage "image"
	"runtime"
	"sync"

	_ "image/png"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/artwork"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	_ "golang.org/x/image/webp"
)

// artSheetMinSize is the smallest side of an artwork sheet. Sheet sides are
// powers of two, the size the GPU texture is given anyway, so no texture
// memory is lost to rounding.
const artSheetMinSize = 2048

// artSlotGutter is the transparent border around each card's art in its
// slot. Linear filtering of the slightly shrunk unfocused card samples one
// pixel past the art's edge, which must not reach the next slot's art.
const artSlotGutter = 1

// maxArtUploadsPerFrame bounds the decoded artwork written to sheets in
// one frame, so a burst of finished decodes does not stall a frame
const maxArtUploadsPerFrame = 16

// maxArtWorkers bounds the decoding goroutines
const maxArtWorkers = 8

// artworkLoader holds the icon view's card artwork for the games near the
// visible rows. Worker goroutines decode and scale box art; the UI thread
// writes each result into a free slot of a sheet, a large unmanaged texture
// the loader owns, and a card draws its art as a sub-image of the sheet.
// Games that move away from the visible rows give their slots back for
// reuse, so memory is bounded by the window rather than the library.
//
// Every method runs on the UI thread except the workers', which share only
// the queue and the in-flight set, under mu, and the results channel.
type artworkLoader struct {
	placeholderData []byte
	missingArtData  []byte

	// The card art size and the box art region, and a generation that
	// changes with them, so results decoded for an earlier size or region
	// are dropped
	cardWidth int
	artHeight int
	region    string
	gen       uint64

	loading *ebiten.Image // shown while a card's art is not loaded
	missing *ebiten.Image // shown for a game without box art

	sheets    []*ebiten.Image
	sheetSize int
	free      []artSlot
	entries   map[string]*artEntry
	keep      map[string]bool // games whose art is kept, from the last Want

	halted  bool
	started bool
	quit    chan struct{}
	wake    chan struct{}
	results chan artResult
	wg      sync.WaitGroup

	mu       sync.Mutex
	queue    []artJob
	inFlight map[string]uint64 // game ID -> generation of its running job
}

// artSlot is a region of a sheet holding one card's art and its gutter
type artSlot struct {
	sheet int
	rect  goimage.Rectangle
}

// artEntry is a game's loaded art: a sub-image of its slot, or the missing
// art when the game has no box art
type artEntry struct {
	missing bool
	slot    artSlot
	image   *ebiten.Image
}

// artJob asks a worker to decode a game's box art at a card art size
type artJob struct {
	gameID    string
	gen       uint64
	cardWidth int
	artHeight int
	region    string
}

// artResult is a decoded, scaled box art with its gutter, or nil pixels
// when the game has no usable box art
type artResult struct {
	gameID string
	gen    uint64
	pixels *goimage.RGBA
}

// newArtworkLoader creates a loader. placeholderData is the loading
// indicator PNG; missingArtData is the missing-art PNG.
func newArtworkLoader(placeholderData, missingArtData []byte) *artworkLoader {
	return &artworkLoader{
		placeholderData: placeholderData,
		missingArtData:  missingArtData,
		entries:         make(map[string]*artEntry),
		keep:            make(map[string]bool),
		inFlight:        make(map[string]uint64),
	}
}

// Configure sets the card art size and the box art region, a
// storage.BoxArtRegion* setting. A change clears all loaded art.
func (a *artworkLoader) Configure(cardWidth, artHeight int, region string) {
	if a.halted || (a.loading != nil && cardWidth == a.cardWidth && artHeight == a.artHeight && region == a.region) {
		return
	}
	a.Clear()
	a.cardWidth = cardWidth
	a.artHeight = artHeight
	a.region = region
	a.sheetSize = artSheetSize(cardWidth+2*artSlotGutter, artHeight+2*artSlotGutter)
	a.loading = buildArtImage(a.placeholderData, cardWidth, artHeight)
	a.missing = buildArtImage(a.missingArtData, cardWidth, artHeight)
}

// Image returns the art to draw for a game, and whether it is final: the
// loaded art or the missing art. Not yet loaded, it is the loading image.
// Before Configure it is nil.
func (a *artworkLoader) Image(gameID string) (*ebiten.Image, bool) {
	e := a.entries[gameID]
	switch {
	case e == nil:
		return a.loading, false
	case e.missing:
		return a.missing, true
	}
	return e.image, true
}

// Want sets the games to load, in priority order, and the games whose art
// is kept. Every other game's art is released and its slot freed for reuse.
// The released games are returned; their cards must stop drawing the
// released art before the next Poll. Games already loaded or being decoded
// are not queued again.
func (a *artworkLoader) Want(load []string, keep map[string]bool) []string {
	if a.halted || a.loading == nil {
		return nil
	}
	var released []string
	for id, e := range a.entries {
		if keep[id] {
			continue
		}
		if !e.missing {
			a.free = append(a.free, e.slot)
		}
		delete(a.entries, id)
		released = append(released, id)
	}
	a.keep = keep

	a.mu.Lock()
	a.queue = nil
	for _, id := range load {
		if a.entries[id] != nil || a.inFlight[id] == a.gen {
			continue
		}
		a.queue = append(a.queue, artJob{gameID: id, gen: a.gen, cardWidth: a.cardWidth, artHeight: a.artHeight, region: a.region})
	}
	queued := len(a.queue) > 0
	a.mu.Unlock()

	if queued {
		a.startWorkers()
		a.signal()
	}
	return released
}

// Poll writes up to limit decoded results into sheet slots and returns the
// games whose art changed. Results for an earlier size or region, or for
// games no longer kept, are dropped.
func (a *artworkLoader) Poll(limit int) []string {
	if a.results == nil {
		return nil
	}
	var changed []string
	for len(changed) < limit {
		var r artResult
		select {
		case r = <-a.results:
		default:
			return changed
		}

		a.mu.Lock()
		if gen, ok := a.inFlight[r.gameID]; ok && gen == r.gen {
			delete(a.inFlight, r.gameID)
		}
		a.mu.Unlock()

		if r.gen != a.gen || !a.keep[r.gameID] || a.entries[r.gameID] != nil {
			continue
		}
		size := goimage.Point{}
		if r.pixels != nil {
			size = r.pixels.Bounds().Size()
		}
		if r.pixels == nil || size.X > a.cardWidth+2*artSlotGutter || size.Y > a.artHeight+2*artSlotGutter {
			// No art, or art too large for a slot, which a write into
			// the slot could not hold
			a.entries[r.gameID] = &artEntry{missing: true}
		} else {
			a.entries[r.gameID] = a.place(r.pixels)
		}
		changed = append(changed, r.gameID)
	}
	return changed
}

// Clear releases all art, the sheets and the loading and missing images,
// and drops queued and running work. The next Configure starts afresh.
func (a *artworkLoader) Clear() {
	a.gen++
	a.mu.Lock()
	a.queue = nil
	a.mu.Unlock()

	for _, sheet := range a.sheets {
		sheet.Deallocate()
	}
	if a.loading != nil {
		a.loading.Deallocate()
	}
	if a.missing != nil {
		a.missing.Deallocate()
	}
	a.sheets = nil
	a.free = nil
	a.entries = make(map[string]*artEntry)
	a.keep = make(map[string]bool)
	a.loading = nil
	a.missing = nil
	a.cardWidth = 0
	a.artHeight = 0
	a.region = ""
}

// Halt stops the workers for good and clears all art. Later calls do
// nothing.
func (a *artworkLoader) Halt() {
	if a.halted {
		return
	}
	a.halted = true
	if a.started {
		close(a.quit)
		a.wg.Wait()
	}
	a.Clear()
}

// place writes pixels, art with its gutter, into a free slot and returns
// the entry for the art without its gutter
func (a *artworkLoader) place(pixels *goimage.RGBA) *artEntry {
	slot := a.takeSlot()
	sheet := a.sheets[slot.sheet]
	written := goimage.Rectangle{Min: slot.rect.Min, Max: slot.rect.Min.Add(pixels.Bounds().Size())}
	sheet.SubImage(written).(*ebiten.Image).WritePixels(pixels.Pix)
	return &artEntry{slot: slot, image: sheet.SubImage(written.Inset(artSlotGutter)).(*ebiten.Image)}
}

// takeSlot returns a free slot, adding a sheet when none is free
func (a *artworkLoader) takeSlot() artSlot {
	if len(a.free) == 0 {
		a.addSheet()
	}
	slot := a.free[len(a.free)-1]
	a.free = a.free[:len(a.free)-1]
	return slot
}

// addSheet allocates a sheet and frees all its slots
func (a *artworkLoader) addSheet() {
	idx := len(a.sheets)
	a.sheets = append(a.sheets, ebiten.NewImageWithOptions(
		goimage.Rect(0, 0, a.sheetSize, a.sheetSize), &ebiten.NewImageOptions{Unmanaged: true}))
	slots := sheetSlots(a.sheetSize, a.cardWidth+2*artSlotGutter, a.artHeight+2*artSlotGutter)
	// Reversed, so slots are taken from the top-left
	for i := len(slots) - 1; i >= 0; i-- {
		a.free = append(a.free, artSlot{sheet: idx, rect: slots[i]})
	}
}

// startWorkers starts the decoding goroutines the first time work is queued
func (a *artworkLoader) startWorkers() {
	if a.started {
		return
	}
	a.started = true
	n := max(1, min(runtime.NumCPU()-1, maxArtWorkers))
	a.quit = make(chan struct{})
	a.wake = make(chan struct{}, 1)
	a.results = make(chan artResult, 2*n)
	a.wg.Add(n)
	for range n {
		go a.work()
	}
}

// signal wakes one waiting worker
func (a *artworkLoader) signal() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// work decodes queued jobs until the loader halts
func (a *artworkLoader) work() {
	defer a.wg.Done()
	for {
		job, ok := a.nextJob()
		if !ok {
			return
		}
		r := artResult{gameID: job.gameID, gen: job.gen, pixels: decodeArt(job)}
		select {
		case a.results <- r:
		case <-a.quit:
			return
		}
	}
}

// nextJob takes the first queued job, waiting for one, and marks it in
// flight. It reports false once the loader halts.
func (a *artworkLoader) nextJob() (artJob, bool) {
	for {
		a.mu.Lock()
		if len(a.queue) > 0 {
			job := a.queue[0]
			a.queue = a.queue[1:]
			a.inFlight[job.gameID] = job.gen
			more := len(a.queue) > 0
			a.mu.Unlock()
			if more {
				a.signal()
			}
			return job, true
		}
		a.mu.Unlock()
		select {
		case <-a.wake:
		case <-a.quit:
			return artJob{}, false
		}
	}
}

// decodeArt loads a game's box art for a region and scales it to fit the
// card art size, with the slot gutter around it. It returns nil when the
// game has no usable box art.
func decodeArt(job artJob) *goimage.RGBA {
	dir, err := storage.GetGameArtworkDir(job.gameID)
	if err != nil {
		return nil
	}
	img, err := artwork.Load(artwork.BoxArtPath(dir, job.region))
	if err != nil {
		return nil
	}
	return style.ScaleToRGBAPadded(img, job.cardWidth, job.artHeight, artSlotGutter)
}

// buildArtImage decodes imageData and scales it to fit the card art size.
// When imageData is nil or does not decode, a solid image is used.
func buildArtImage(imageData []byte, cardWidth, artHeight int) *ebiten.Image {
	if imageData != nil {
		if img, _, err := goimage.Decode(bytes.NewReader(imageData)); err == nil {
			return style.ScaleImageUnmanaged(img, cardWidth, artHeight)
		}
	}
	img := ebiten.NewImageWithOptions(goimage.Rect(0, 0, cardWidth, artHeight), &ebiten.NewImageOptions{Unmanaged: true})
	img.Fill(style.Surface)
	return img
}

// artSheetSize returns the side of a square sheet for slots of the given
// size: the smallest power of two, at least artSheetMinSize, that holds one
// slot
func artSheetSize(slotWidth, slotHeight int) int {
	size := artSheetMinSize
	for size < slotWidth || size < slotHeight {
		size <<= 1
	}
	return size
}

// sheetSlots divides a square sheet of the given side into slots of the
// given size, in rows from the top-left
func sheetSlots(sheetSize, slotWidth, slotHeight int) []goimage.Rectangle {
	if slotWidth <= 0 || slotHeight <= 0 {
		return nil
	}
	var slots []goimage.Rectangle
	for y := 0; y+slotHeight <= sheetSize; y += slotHeight {
		for x := 0; x+slotWidth <= sheetSize; x += slotWidth {
			slots = append(slots, goimage.Rect(x, y, x+slotWidth, y+slotHeight))
		}
	}
	return slots
}

// artworkRows returns the rows to load art for, in priority order: the
// visible rows first..last top to bottom, then margin rows on each side,
// alternating below and above, moving outward. Rows outside
// 0..totalRows-1 are left out.
func artworkRows(first, last, margin, totalRows int) []int {
	var rows []int
	add := func(r int) {
		if r >= 0 && r < totalRows {
			rows = append(rows, r)
		}
	}
	for r := first; r <= last; r++ {
		add(r)
	}
	for d := 1; d <= margin; d++ {
		add(last + d)
		add(first - d)
	}
	return rows
}
