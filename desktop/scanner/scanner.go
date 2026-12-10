// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package scanner

import (
	"fmt"
	"hash/crc32"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/artwork"
	"github.com/user-none/eblitui/desktop/signing"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/romloader"
)

// ScanPhase represents the current scanning phase
type ScanPhase int

const (
	ScanPhaseDiscovery ScanPhase = iota
	ScanPhaseArtwork
)

// ScanProgress represents progress updates from the scanner
type ScanProgress struct {
	Phase            ScanPhase
	Progress         float64 // 0.0 to 1.0
	GamesFound       int
	DownloadTotal    int
	DownloadComplete int
	StatusText       string
}

// ScanResult represents the final scan result
type ScanResult struct {
	Errors    []error
	Cancelled bool
}

// Sources are where a scan downloads artwork from, and which artwork. An
// empty URL turns artwork downloads off; the app leaves it empty when the
// emulator does not publish artwork.
type Sources struct {
	ArtworkURL      string   // HTTPS base URL of the artwork site
	ArtworkKeys     []string // keys trusted to sign the artwork index, as algorithm:base64
	ArtworkDownload string   // which images to download: a storage.ArtworkDownload* setting
}

// Scanner handles ROM scanning in the background
type Scanner struct {
	// Configuration
	directories   []storage.ScanDirectory
	excludedPaths map[string]bool
	existingGames map[string]*storage.GameEntry // Full existing entries to preserve user data
	extensions    []string                      // Supported ROM file extensions

	// Disc-based systems identify and group games by the on-disc
	// product number instead of a whole-file CRC32. discID
	// reads the disc info from an opened disc.
	disc   bool
	discID coreif.DiscIdentifier

	// Cartridge systems whose core implements a cartridge identifier key
	// games by the ROM's product number; without one (nil) the key is the
	// whole-file CRC32.
	cartID coreif.CartridgeIdentifier

	// Where artwork is downloaded from
	sources Sources

	defaultConsoleID int

	// Channels
	progress chan ScanProgress
	done     chan ScanResult

	// Internal state
	mu          sync.Mutex
	games       map[string]*storage.GameEntry
	errors      []error
	cancelled   bool
	downloadSem chan struct{} // Semaphore for concurrent downloads
}

// resolvedJob is a download whose source and destination are known.
// download fetches and writes it; a failed download writes nothing and is
// retried by a later scan. url is the source, logged when it fails.
type resolvedJob struct {
	url      string
	download func() error
}

// NewScanner creates a new scanner instance. existing holds the entries
// whose user data a scan keeps when it finds their game: the library and
// the removed games.
func NewScanner(dirs []storage.ScanDirectory, excluded []string, existing map[string]*storage.GameEntry, extensions []string, defaultConsoleID int, disc bool, discID coreif.DiscIdentifier, cartID coreif.CartridgeIdentifier, sources Sources) *Scanner {
	excludedMap := make(map[string]bool)
	for _, p := range excluded {
		excludedMap[p] = true
	}

	return &Scanner{
		directories:      dirs,
		excludedPaths:    excludedMap,
		existingGames:    existing, // Keep full map to preserve user data
		extensions:       extensions,
		disc:             disc,
		discID:           discID,
		cartID:           cartID,
		sources:          sources,
		defaultConsoleID: defaultConsoleID,
		progress:         make(chan ScanProgress, 10),
		done:             make(chan ScanResult, 1),
		games:            make(map[string]*storage.GameEntry),
		downloadSem:      make(chan struct{}, 4), // Limit to 4 concurrent downloads
	}
}

// Progress returns the progress channel
func (s *Scanner) Progress() <-chan ScanProgress {
	return s.progress
}

// Done returns the done channel
func (s *Scanner) Done() <-chan ScanResult {
	return s.done
}

// Cancel signals the scanner to stop
func (s *Scanner) Cancel() {
	s.mu.Lock()
	s.cancelled = true
	s.mu.Unlock()
}

// Games returns the discovered games
func (s *Scanner) Games() map[string]*storage.GameEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.games
}

// Run starts the scanning process
func (s *Scanner) Run() {
	defer close(s.done)
	defer close(s.progress)

	// Phase 1: Discovery - find ROM files
	s.sendProgress(ScanProgress{
		Phase:      ScanPhaseDiscovery,
		StatusText: "Scanning for games...",
	})

	var romFiles []string
	for _, dir := range s.directories {
		if s.isCancelled() {
			s.done <- ScanResult{Cancelled: true}
			return
		}

		files, err := s.scanDirectory(dir)
		if err != nil {
			s.mu.Lock()
			s.errors = append(s.errors, err)
			s.mu.Unlock()
			continue
		}
		romFiles = append(romFiles, files...)
	}

	// Phase 2: Process ROMs
	totalFiles := len(romFiles)
	for i, path := range romFiles {
		if s.isCancelled() {
			break
		}

		s.processROM(path)

		s.sendProgress(ScanProgress{
			Phase:      ScanPhaseDiscovery,
			Progress:   float64(i+1) / float64(totalFiles),
			GamesFound: s.gamesCount(),
			StatusText: "Scanning for games...",
		})
	}

	if s.isCancelled() {
		s.done <- ScanResult{
			Errors:    s.getErrors(),
			Cancelled: true,
		}
		return
	}

	// Phase 3: Check the games' artwork against the artwork index and
	// download what is missing or changed
	s.sendProgress(ScanProgress{
		Phase:      ScanPhaseArtwork,
		StatusText: "Checking artwork...",
	})
	artworkJobs := s.resolveArtwork()
	s.downloadAssets(artworkJobs, ScanPhaseArtwork, "Downloading artwork...")

	// Send final result
	s.done <- ScanResult{
		Errors:    s.getErrors(),
		Cancelled: s.isCancelled(),
	}
}

// scanDirectory walks a directory looking for ROM files
func (s *Scanner) scanDirectory(dir storage.ScanDirectory) ([]string, error) {
	var files []string

	walkFn := func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip symlinks
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}

		// Check if excluded
		if s.isPathExcluded(path) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip directories (except for non-recursive case)
		if info.IsDir() {
			if path != dir.Path && !dir.Recursive {
				return filepath.SkipDir
			}
			return nil
		}

		// Check extension
		ext := strings.ToLower(filepath.Ext(path))
		if s.isSupportedExtension(ext) {
			files = append(files, path)
		}

		return nil
	}

	err := filepath.Walk(dir.Path, walkFn)
	if err != nil {
		return nil, fmt.Errorf("error scanning %s: %w", dir.Path, err)
	}

	return files, nil
}

// processROM loads and processes a single ROM file. Disc-based systems
// and cartridge systems take different identity/grouping paths.
func (s *Scanner) processROM(path string) {
	if s.disc {
		s.processDisc(path)
		return
	}
	s.processCartridge(path)
}

// processCartridge handles a cartridge ROM: load via romloader (handles
// archives) and key by the core's product number when it identifies
// cartridges, otherwise by whole-file CRC32. Every file with the same key
// merges into one library entry as a row of Carts, ordered by file name.
func (s *Scanner) processCartridge(path string) {
	romData, _, err := romloader.Load(path, s.extensions)
	if err != nil {
		// Skip unsupported formats silently
		return
	}
	gameID, ok := s.cartridgeKey(romData)
	if !ok {
		return
	}

	// Find-or-merge keyed by game key: an in-progress entry from another
	// file this scan takes precedence over the library or removed entry.
	s.mu.Lock()
	entry := s.games[gameID]
	s.mu.Unlock()

	existingEntry := s.existingGames[gameID]
	if entry == nil {
		entry = scanEntry(gameID, existingEntry)
	}

	entry.Carts, entry.SelectedCart = upsertRow(entry.Carts, entry.SelectedCart,
		storage.GameCart{File: path}, cartFile, cartBefore)
	// A game without files from before this scan launches its first file
	if existingEntry == nil || len(existingEntry.Carts) == 0 {
		entry.SelectedCart = 0
	}
	entry.ConsoleID = s.defaultConsoleID

	s.mu.Lock()
	s.games[gameID] = entry
	s.mu.Unlock()
}

// cartridgeKey returns the library key for a cartridge ROM. With a
// cartridge identifier it is the ROM's product number, cleaned for use in
// file paths; a ROM without a usable product number is skipped, as a disc
// without one is. Without an identifier it is the whole-file CRC32.
func (s *Scanner) cartridgeKey(rom []byte) (string, bool) {
	if s.cartID == nil {
		return fmt.Sprintf("%08x", crc32.ChecksumIEEE(rom)), true
	}
	ci, ok := s.cartID.CartridgeInfo(rom)
	// The product number comes from the ROM header and becomes the game
	// key used in file paths, so clean it before any use.
	key := storage.CleanGameKey(ci.ProductNumber)
	if !ok || key == "" {
		return "", false
	}
	return key, true
}

// processDisc handles a disc-based game. Identity and grouping use the
// on-disc product number (identical across every disc of a game); the
// disc number/total come from the IP device-info field. All discs of a
// game merge into one library entry keyed by the product number, which is
// also the key of the game's metadata.
func (s *Scanner) processDisc(path string) {
	if s.discID == nil {
		return
	}
	// Identifying a disc reads little of it, so it is opened without
	// preparing the whole image.
	d, derr := romloader.OpenDiscLazy(path)
	if derr != nil {
		return
	}
	di, ok := s.discID.DiscInfo(d)
	d.Close()
	// The product number comes from the disc header and becomes the game
	// key used in file paths, so clean it before any use.
	di.ProductNumber = storage.CleanGameKey(di.ProductNumber)
	if !ok || di.ProductNumber == "" {
		return
	}

	productNumber := di.ProductNumber
	filename := filepath.Base(path)
	idx0 := di.DiscNumber - 1
	if idx0 < 0 {
		idx0 = 0
	}

	// Per-disc name: the filename's trailing metadata (everything from
	// the first " (" - region, disc, and variant tags), else the full
	// extension-stripped filename when it carries no metadata. The game
	// title is shown from the game's metadata; this label only has to keep
	// each disc - including a same-serial variant such as a translation -
	// distinguishable in the disc list.
	perDiscName := discLabelFromFilename(filename)

	// Find-or-merge keyed by product number: an in-progress entry from another
	// disc this scan takes precedence over the library or removed entry.
	s.mu.Lock()
	entry := s.games[productNumber]
	s.mu.Unlock()

	existingEntry := s.existingGames[productNumber]
	if entry == nil {
		entry = scanEntry(productNumber, existingEntry)
	}

	entry.Discs, entry.SelectedDisc = upsertRow(entry.Discs, entry.SelectedDisc,
		storage.GameDisc{Index: idx0, File: path, Name: perDiscName}, discFile, discBefore)
	// A game without discs from before this scan launches its first disc
	if existingEntry == nil || len(existingEntry.Discs) == 0 {
		entry.SelectedDisc = 0
	}
	entry.ConsoleID = s.defaultConsoleID

	s.mu.Lock()
	s.games[productNumber] = entry
	s.mu.Unlock()
}

// scanEntry returns a new entry for a game found by this scan: one keeping
// the user data, files and selections of the library or removed entry
// existing, or an empty one added now when existing is nil.
func scanEntry(gameID string, existing *storage.GameEntry) *storage.GameEntry {
	if existing == nil {
		return &storage.GameEntry{
			GameID: gameID,
			Added:  time.Now().Unix(),
		}
	}
	return &storage.GameEntry{
		GameID:          gameID,
		Favorite:        existing.Favorite,
		PlayTimeSeconds: existing.PlayTimeSeconds,
		LastPlayed:      existing.LastPlayed,
		Added:           addedTime(existing),
		Carts:           append([]storage.GameCart(nil), existing.Carts...),
		SelectedCart:    existing.SelectedCart,
		Discs:           append([]storage.GameDisc(nil), existing.Discs...),
		SelectedDisc:    existing.SelectedDisc,
	}
}

// addedTime returns when an existing entry was added to the library, or
// now when it has no added time: a removed game being restored is added
// again when it is found.
func addedTime(existing *storage.GameEntry) int64 {
	if existing.Added == 0 {
		return time.Now().Unix()
	}
	return existing.Added
}

// upsertRow puts r into rows and returns the rows and the index of the
// selected row sel among them. A row whose file has the same base name as
// r's, such as the same file found in another directory, is replaced;
// otherwise r is added at the end. The new row is then moved to its place
// so rows stay in order, which also moves a replaced row whose sort value
// changed, such as a disc whose number changed. Rows that sort the same
// keep their order. The selection stays on the same row; a sel out of
// range selects the first row.
func upsertRow[T any](rows []T, sel int, r T, file func(T) string, before func(a, b T) bool) ([]T, int) {
	if sel < 0 || sel >= len(rows) {
		sel = 0
	}
	name := filepath.Base(file(r))
	at := slices.IndexFunc(rows, func(row T) bool { return filepath.Base(file(row)) == name })
	if at < 0 {
		rows = append(rows, r)
		at = len(rows) - 1
	} else {
		rows[at] = r
	}

	// swap exchanges rows i and i+1, keeping sel on its row
	swap := func(i int) {
		rows[i], rows[i+1] = rows[i+1], rows[i]
		switch sel {
		case i:
			sel = i + 1
		case i + 1:
			sel = i
		}
	}
	for ; at > 0 && before(rows[at], rows[at-1]); at-- {
		swap(at - 1)
	}
	for ; at+1 < len(rows) && before(rows[at+1], rows[at]); at++ {
		swap(at)
	}
	return rows, sel
}

// cartFile returns a cartridge row's file
func cartFile(c storage.GameCart) string { return c.File }

// cartBefore orders cartridge rows by name, the file name without the
// extension, so a name sorts before longer names it starts
func cartBefore(a, b storage.GameCart) bool {
	return a.Name() < b.Name()
}

// discFile returns a disc row's file
func discFile(d storage.GameDisc) string { return d.File }

// discBefore orders disc rows by disc number, so a same-serial variant
// such as a translation that reports the same disc number sorts directly
// after the disc it shadows
func discBefore(a, b storage.GameDisc) bool { return a.Index < b.Index }

// discLabelFromFilename derives a disc's list label from its filename:
// the trailing metadata starting at the first " (" (region, disc, and
// variant tags such as "(En. Trans)"), or the full extension-stripped
// name when the filename carries no metadata. Two files sharing a
// product number and disc number - an original and a variant - stay
// distinguishable by their tags.
func discLabelFromFilename(filename string) string {
	stem := strings.TrimSuffix(filename, filepath.Ext(filename))
	if i := strings.Index(stem, " ("); i >= 0 {
		return strings.TrimSpace(stem[i+1:])
	}
	return stem
}

// resolveArtwork checks the artwork of every game found by this scan against
// the artwork index and returns downloads for the images of the types the
// artwork download setting includes that are missing locally or differ
// from the index. No local file is removed. An index that cannot be
// fetched, does not verify against the artwork keys, or cannot be read is
// logged; no local file is changed then. With the setting at none the
// index is not fetched.
func (s *Scanner) resolveArtwork() []resolvedJob {
	baseURL := s.sources.ArtworkURL
	if baseURL == "" || s.sources.ArtworkDownload == storage.ArtworkDownloadNone || s.isCancelled() {
		return nil
	}
	keys, keyErrs := signing.ParseKeys(s.sources.ArtworkKeys)
	for _, e := range keyErrs {
		log.Printf("Artwork key: %v", e)
	}
	ix, err := artwork.FetchIndex(baseURL, keys)
	if err != nil {
		log.Printf("Artwork index %s: %v", baseURL, err)
		return nil
	}

	types := artwork.DownloadTypes(s.sources.ArtworkDownload)

	s.mu.Lock()
	gameIDs := make([]string, 0, len(s.games))
	for id := range s.games {
		gameIDs = append(gameIDs, id)
	}
	s.mu.Unlock()
	sort.Strings(gameIDs)

	var resolved []resolvedJob
	for _, gameID := range gameIDs {
		if s.isCancelled() {
			return nil
		}
		dir, err := storage.GetGameArtworkDir(gameID)
		if err != nil {
			continue
		}
		for _, f := range ix.Files(gameID, types) {
			if !artwork.NeedsDownload(dir, f) {
				continue
			}
			u, err := artwork.FileURL(baseURL, f.Path)
			if err != nil {
				log.Printf("Artwork %s: %v", gameID, err)
				continue
			}
			f := f
			resolved = append(resolved, resolvedJob{url: u, download: func() error {
				return artwork.Download(baseURL, dir, f)
			}})
		}
	}
	return resolved
}

// downloadAssets downloads resolved asset jobs in parallel with a semaphore.
func (s *Scanner) downloadAssets(jobs []resolvedJob, phase ScanPhase, statusText string) {
	total := len(jobs)
	if total == 0 {
		return
	}

	s.sendProgress(ScanProgress{
		Phase:            phase,
		Progress:         0,
		GamesFound:       s.gamesCount(),
		DownloadTotal:    total,
		DownloadComplete: 0,
		StatusText:       statusText,
	})

	var wg sync.WaitGroup
	var complete int

	for _, job := range jobs {
		if s.isCancelled() {
			break
		}

		wg.Add(1)
		go func(j resolvedJob) {
			defer wg.Done()

			s.downloadSem <- struct{}{}
			defer func() { <-s.downloadSem }()

			if s.isCancelled() {
				return
			}

			if err := j.download(); err != nil {
				log.Printf("Download failed: %s: %v", j.url, err)
			}

			s.mu.Lock()
			complete++
			c := complete
			s.mu.Unlock()

			s.sendProgress(ScanProgress{
				Phase:            phase,
				Progress:         float64(c) / float64(total),
				GamesFound:       s.gamesCount(),
				DownloadTotal:    total,
				DownloadComplete: c,
				StatusText:       statusText,
			})
		}(job)
	}

	wg.Wait()
}

// isPathExcluded checks if a path is excluded
func (s *Scanner) isPathExcluded(path string) bool {
	if s.excludedPaths[path] {
		return true
	}
	// Check parent paths
	for excluded := range s.excludedPaths {
		if strings.HasPrefix(path, excluded+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// isCancelled checks if the scanner was cancelled
func (s *Scanner) isCancelled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancelled
}

// gamesCount returns the number of discovered games (thread-safe)
func (s *Scanner) gamesCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.games)
}

// getErrors returns a copy of the errors slice (thread-safe)
func (s *Scanner) getErrors() []error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Return a copy to avoid race on the slice
	errs := make([]error, len(s.errors))
	copy(errs, s.errors)
	return errs
}

// sendProgress sends a progress update (non-blocking)
func (s *Scanner) sendProgress(p ScanProgress) {
	select {
	case s.progress <- p:
	default:
		// Progress channel full, skip this update
	}
}

// archiveExtensions are always supported for scanning regardless of system
var archiveExtensions = []string{".zip", ".7z", ".gz", ".tar.gz", ".rar"}

// isSupportedExtension checks if a file extension is supported
func (s *Scanner) isSupportedExtension(ext string) bool {
	for _, a := range archiveExtensions {
		if ext == a {
			return true
		}
	}
	for _, e := range s.extensions {
		if ext == strings.ToLower(e) {
			return true
		}
	}
	return false
}
