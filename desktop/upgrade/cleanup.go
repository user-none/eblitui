// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package upgrade

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/user-none/eblitui/desktop/artwork"
	"github.com/user-none/eblitui/desktop/storage"
)

// kept is what the new library references under the per-game folders:
// files, and folders kept whole
type kept struct {
	files map[string]bool
	dirs  map[string]bool
}

// referenced returns what the scanned games reference: for each key its
// settings file, the files named as screenshots in its screenshot folder,
// its index images (none without an index), its system save and retained
// system saves, and the SaveLocation folder and battery save of each row
func referenced(games map[string]*storage.GameEntry, ix *artwork.Index) kept {
	k := kept{files: map[string]bool{}, dirs: map[string]bool{}}
	all := artwork.DownloadTypes(storage.ArtworkDownloadAll)
	keys := make([]string, 0, len(games))
	for key := range games {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		g := games[key]
		if p, err := storage.GetGameSettingsPath(key); err == nil {
			k.files[p] = true
		}
		if dir, err := storage.GetGameScreenshotDir(key); err == nil {
			entries, _ := listDir(dir)
			for _, e := range entries {
				if _, _, ok := storage.ParseScreenshotName(e.Name()); ok && e.Type().IsRegular() {
					k.files[filepath.Join(dir, e.Name())] = true
				}
			}
		}
		if dir, err := storage.GetGameArtworkDir(key); err == nil && ix != nil {
			for _, f := range ix.Files(key, all) {
				k.files[filepath.Join(dir, artwork.LocalName(f))] = true
			}
		}
		if dir, err := storage.GetGameSaveDir(key); err == nil {
			k.files[filepath.Join(dir, "system.srm")] = true
			entries, _ := listDir(dir)
			for _, e := range entries {
				name := e.Name()
				if e.Type().IsRegular() && strings.HasPrefix(name, retainedPrefix) && strings.HasSuffix(name, ".srm") {
					k.files[filepath.Join(dir, name)] = true
				}
			}
		}
		for i := range g.Discs {
			k.addSaveLocation(g, true, i)
		}
		for i := range g.Carts {
			k.addSaveLocation(g, false, i)
		}
	}
	return k
}

// addSaveLocation keeps the save folder and battery save of g's row
func (k kept) addSaveLocation(g *storage.GameEntry, disc bool, i int) {
	loc, err := g.SaveLocation(disc, i)
	if err != nil {
		return
	}
	k.dirs[filepath.Clean(loc.Dir)] = true
	k.files[filepath.Clean(loc.SavePath)] = true
}

// cleanUp deletes everything under saves/, screenshots/, gamesettings/ and
// artwork/ that the new library does not reference, then the folders left
// empty, and removed.json, which is not carried
func (u *Upgrader) cleanUp(games map[string]*storage.GameEntry, ix *artwork.Index) error {
	k := referenced(games, ix)
	for _, root := range []func() (string, error){
		storage.GetSavesDir, storage.GetScreenshotDir, storage.GetGameSettingsDir, storage.GetArtworkDir,
	} {
		dir, err := root()
		if err != nil {
			return err
		}
		if err := u.prune(dir, k); err != nil {
			return err
		}
	}
	path, err := storage.GetRemovedGamesPath()
	if err != nil {
		return err
	}
	return removeIfExists(path)
}

// prune deletes what is in dir and not kept: files and links not kept, and
// folders not kept whole once pruned and empty. dir itself is not deleted.
func (u *Upgrader) prune(dir string, k kept) error {
	entries, err := listDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := u.cancelled(); err != nil {
			return err
		}
		p := filepath.Join(dir, e.Name())
		if k.dirs[p] {
			continue
		}
		if e.IsDir() {
			if err := u.prune(p, k); err != nil {
				return err
			}
			if rest, err := listDir(p); err == nil && len(rest) == 0 {
				if err := os.Remove(p); err != nil {
					return err
				}
			}
			continue
		}
		if k.files[p] {
			continue
		}
		if err := removeIfExists(p); err != nil {
			return err
		}
	}
	return nil
}
