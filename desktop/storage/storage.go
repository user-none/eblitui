// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/user-none/eblitui/desktop/content"
)

var appName string

// Init sets the application data directory name. Must be called before
// any storage operations.
func Init(dataDirName string) {
	appName = dataDirName
}

const (
	configFile      = "config.json"
	libraryFile     = "library.json"
	removedFile     = "removed.json"
	artworkDir      = "artwork"
	gameSettingsDir = "gamesettings"
	savesDir        = "saves"
	screenshotDir   = "screenshots"
	updateDir       = "update"
)

// GetBaseDir returns the base directory for application data.
// The directory name is set by Init(). Example paths:
// - macOS: ~/Library/Application Support/<appName>
// - Linux: ~/.local/share/<appName>
// - Windows: %APPDATA%/<appName>
func GetBaseDir() (string, error) {
	var baseDir string

	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get home directory: %w", err)
		}
		baseDir = filepath.Join(home, "Library", "Application Support", appName)
	case "windows":
		appData := os.Getenv("APPDATA")
		if appData == "" {
			return "", fmt.Errorf("APPDATA environment variable not set")
		}
		baseDir = filepath.Join(appData, appName)
	default: // Linux and other Unix-like systems
		// Check XDG_DATA_HOME first
		dataHome := os.Getenv("XDG_DATA_HOME")
		if dataHome != "" {
			baseDir = filepath.Join(dataHome, appName)
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("failed to get home directory: %w", err)
			}
			baseDir = filepath.Join(home, ".local", "share", appName)
		}
	}

	return baseDir, nil
}

// EnsureDirectories creates all necessary directories for the application
func EnsureDirectories() error {
	baseDir, err := GetBaseDir()
	if err != nil {
		return err
	}

	dirs := []string{
		baseDir,
		filepath.Join(baseDir, artworkDir),
		filepath.Join(baseDir, gameSettingsDir),
		filepath.Join(baseDir, savesDir),
		filepath.Join(baseDir, screenshotDir),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	return nil
}

// GetConfigPath returns the full path to config.json
func GetConfigPath() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, configFile), nil
}

// GetLibraryPath returns the full path to library.json
func GetLibraryPath() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, libraryFile), nil
}

// GetRemovedGamesPath returns the full path to removed.json
func GetRemovedGamesPath() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, removedFile), nil
}

// GetArtworkDir returns the full path to the artwork directory
func GetArtworkDir() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, artworkDir), nil
}

// GetGameSettingsDir returns the full path to the per-game settings directory
func GetGameSettingsDir() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, gameSettingsDir), nil
}

// GetGameSettingsPath returns the path to a game's settings file. An empty
// or unclean game ID is an error.
func GetGameSettingsPath(gameID string) (string, error) {
	if err := gameKeyError(gameID); err != nil {
		return "", err
	}
	dir, err := GetGameSettingsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, gameID+".json"), nil
}

// GetSavesDir returns the full path to the saves directory
func GetSavesDir() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, savesDir), nil
}

// GetScreenshotDir returns the full path to the screenshots directory
func GetScreenshotDir() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, screenshotDir), nil
}

// GetUpdateDir returns the full path to the update state directory
func GetUpdateDir() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(baseDir, updateDir), nil
}

// GetGameScreenshotDir returns the screenshot directory for a specific game
// (by game ID). An empty or unclean game ID is an error.
func GetGameScreenshotDir(gameID string) (string, error) {
	if err := gameKeyError(gameID); err != nil {
		return "", err
	}
	dir, err := GetScreenshotDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, gameID), nil
}

// GetGameSaveDir returns the save directory for a specific game (by game
// ID). An empty or unclean game ID is an error.
func GetGameSaveDir(gameID string) (string, error) {
	if err := gameKeyError(gameID); err != nil {
		return "", err
	}
	savesDir, err := GetSavesDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(savesDir, gameID), nil
}

// Battery save file names
const (
	// cartSaveName is a cartridge's battery save, kept with the dump's
	// save states. A file without a usable CRC-32 also uses it.
	cartSaveName = "cart.srm"
	// systemSaveName is a disc system's internal backup memory, shared by
	// every disc of the entry, as the console's memory is shared by the
	// games played on it
	systemSaveName = "system.srm"
)

// SaveLocation is where the saves of one of an entry's files are kept:
// Dir holds its save states and resume state, SavePath is its battery
// save.
type SaveLocation struct {
	Dir      string
	SavePath string
}

// SaveLocation returns where the saves of the entry's file at index i of
// its discs (disc) or cartridges are kept. A save state is only valid for
// the exact dump, so a file with a CRC-32 keeps its save states in a
// folder for its CRC-32 under the entry key's save directory. A
// cartridge's battery save is kept with them; a disc's battery save is the
// system's internal memory, kept once for the entry so every disc of a game
// sees it. A file without a usable CRC-32 (8 lower case hex digits), such
// as one not scanned since its library was upgraded, keeps both in the save
// directory of its own game ID. An unclean entry key or file ID is an
// error.
func (g *GameEntry) SaveLocation(disc bool, i int) (SaveLocation, error) {
	crc := ""
	switch {
	case disc && i >= 0 && i < len(g.Discs):
		crc = g.Discs[i].CRC32
	case !disc && i >= 0 && i < len(g.Carts):
		crc = g.Carts[i].CRC32
	}
	if !validCRC32(crc) {
		dir, err := GetGameSaveDir(g.FileID(disc, i))
		if err != nil {
			return SaveLocation{}, err
		}
		return SaveLocation{Dir: dir, SavePath: filepath.Join(dir, cartSaveName)}, nil
	}
	keyDir, err := GetGameSaveDir(g.GameID)
	if err != nil {
		return SaveLocation{}, err
	}
	loc := SaveLocation{Dir: filepath.Join(keyDir, crc)}
	if disc {
		loc.SavePath = filepath.Join(keyDir, systemSaveName)
	} else {
		loc.SavePath = filepath.Join(loc.Dir, cartSaveName)
	}
	return loc, nil
}

// ChangeDiscs returns the indexes of the discs the running disc at index
// current can be changed to: the other discs of its release in md, the entry's
// metadata (see otherDisc), the first file of each. They have its game ID,
// since a grouped build is another game to its saves and cheats, and the same
// internal memory file, since the memory in use is saved to it after the
// change.
func (g *GameEntry) ChangeDiscs(md content.GameMetadata, current int) []int {
	loc, err := g.SaveLocation(true, current)
	if err != nil {
		return nil
	}
	var out []int
	listed := map[int]bool{} // by disc number
	for i := range g.Discs {
		if i == current || g.FileID(true, i) != g.FileID(true, current) {
			continue
		}
		number, ok := otherDisc(md, g.Discs[current], g.Discs[i])
		if !ok || listed[number] {
			continue
		}
		if l, err := g.SaveLocation(true, i); err == nil && l.SavePath == loc.SavePath {
			listed[number] = true
			out = append(out, i)
		}
	}
	return out
}

// otherDisc returns the disc number of d and true when it is another disc of
// the game running is a disc of: a release in md has both with different
// numbers, so they have the same regions and version. When md has neither,
// such as the discs of a translation, their own numbers have to differ. A disc
// md has and one it does not have are not of the same version.
func otherDisc(md content.GameMetadata, running, d GameDisc) (int, bool) {
	known := false
	for _, r := range md.Releases {
		from, fromOK := r.Disc(running.CRC32, running.Index+1)
		to, toOK := r.Disc(d.CRC32, d.Index+1)
		if fromOK && toOK && from.DiscNumber != to.DiscNumber {
			return to.DiscNumber, true
		}
		known = known || fromOK || toOK
	}
	return d.Index + 1, !known && d.Index != running.Index
}

// SelectedSaveLocation returns where the saves of the entry's selected
// file are kept: its selected disc when it has discs, otherwise its
// selected cartridge (see SaveLocation).
func (g *GameEntry) SelectedSaveLocation() (SaveLocation, error) {
	if len(g.Discs) > 0 {
		return g.SaveLocation(true, g.SelectedDiscIndex())
	}
	return g.SaveLocation(false, g.SelectedCartIndex())
}

// validCRC32 reports whether crc is a CRC-32 as the scanner stores it, 8
// lower case hex digits, and so safe to use as a folder name
func validCRC32(crc string) bool {
	if len(crc) != 8 {
		return false
	}
	for _, c := range crc {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// GetGameArtworkDir returns the directory holding a game's artwork images.
// An empty or unclean game ID is an error.
func GetGameArtworkDir(gameID string) (string, error) {
	if err := gameKeyError(gameID); err != nil {
		return "", err
	}
	artworkDir, err := GetArtworkDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(artworkDir, gameID), nil
}

// AtomicWriteJSON writes data to a JSON file atomically.
// It writes to a temporary file first, then renames to the target path.
// This ensures the file is never in a partially-written state.
func AtomicWriteJSON(path string, data interface{}) error {
	return atomicWriteJSON(path, data, 0644)
}

// atomicWriteJSON is AtomicWriteJSON writing the file with mode perm.
func atomicWriteJSON(path string, data interface{}, perm os.FileMode) error {
	// Marshal JSON with indentation for readability
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	return atomicWriteFile(path, jsonData, perm)
}

// AtomicWriteFile writes data to a file atomically.
// It writes to a temporary file first, then renames to the target path.
// This ensures the file is never in a partially-written state.
func AtomicWriteFile(path string, data []byte) error {
	return atomicWriteFile(path, data, 0644)
}

// writeLocks serialize writes to the same file. A path always maps to the
// same lock, so writers to one file take turns with its temp file, while
// writes to different files almost always proceed in parallel.
var writeLocks [64]sync.Mutex

// writeLock returns the lock for writes to path.
func writeLock(path string) *sync.Mutex {
	h := fnv.New32a()
	h.Write([]byte(path))
	return &writeLocks[h.Sum32()%uint32(len(writeLocks))]
}

// atomicWriteFile is AtomicWriteFile writing the file with mode perm. The
// data is written to path.tmp and flushed to disk, then renamed over path,
// so path holds either its old or its new contents, even after a crash or
// power loss.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	lock := writeLock(path)
	lock.Lock()
	defer lock.Unlock()

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	tempFile := path + ".tmp"
	if err := writeSynced(tempFile, data, perm); err != nil {
		os.Remove(tempFile)
		return err
	}

	// Rename temp file to target (atomic on most filesystems)
	if err := os.Rename(tempFile, path); err != nil {
		os.Remove(tempFile)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	syncDir(dir)
	return nil
}

// writeSynced writes data to path with mode perm and flushes it to disk
// before returning. A file left at path by an earlier failed write keeps its
// mode when opened, so the mode is set explicitly.
func writeSynced(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return fmt.Errorf("failed to set temp file mode: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("failed to flush temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}
	return nil
}

// syncDir flushes a directory so a rename in it is on disk. It is best
// effort: the rename has already taken effect, and some filesystems do not
// support flushing a directory. Windows cannot flush a directory at all.
func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	d.Sync()
	d.Close()
}

// ReadJSON reads and unmarshals a JSON file
func ReadJSON(path string, data interface{}) error {
	jsonData, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(jsonData, data); err != nil {
		return fmt.Errorf("failed to parse JSON: %w", err)
	}

	return nil
}
