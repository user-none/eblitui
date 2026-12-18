// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package upgrade

import (
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/user-none/eblitui/desktop/artwork"
	"github.com/user-none/eblitui/desktop/storage"
)

// Version 3 save file names, directly in saves/<name>/
const (
	v3CartSave   = "cart.srm"
	v3ResumeName = "resume.state"
)

// v3StateName matches a version 3 save state slot file
var v3StateName = regexp.MustCompile(`^state-[0-9]+\.state$`)

// retainedPrefix starts the name of a version 3 system save kept next to
// the entry's system.srm when several were merged into one entry
const retainedPrefix = "system-v3-retained-"

// place is where the files under a version 3 folder or file name go: the
// scanned entry key and the row whose CRC-32 (cartridge) or game ID (disc)
// is that name. rank is the row's place in the entry, discs first, used to
// choose between names that map to one file.
type place struct {
	key  string
	disc bool
	row  int
	rank int
}

// places maps each version 3 name to its place in the scanned games: a
// cartridge row's CRC-32 and a disc row's game ID, the first row with it
func places(games map[string]*storage.GameEntry) map[string]place {
	keys := make([]string, 0, len(games))
	for key := range games {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := map[string]place{}
	for _, key := range keys {
		g := games[key]
		for i := range g.Discs {
			name := g.FileID(true, i)
			if _, ok := out[name]; !ok {
				out[name] = place{key: key, disc: true, row: i, rank: i}
			}
		}
		for i := range g.Carts {
			name := g.Carts[i].CRC32
			if _, ok := out[name]; !ok && name != "" {
				out[name] = place{key: key, row: i, rank: len(g.Discs) + i}
			}
		}
	}
	return out
}

// listDir returns the entries of dir; a missing dir lists nothing
func listDir(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

// exists reports whether something is at path (a link is not followed)
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// move renames src to dst, creating dst's directory. A move whose
// destination is its source does nothing.
func move(src, dst string) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("move %s: %w", src, err)
	}
	return nil
}

// moveFiles moves the per-game files on disk to their version 4 places.
// Only names listed on disk are moved, each looked up in the scanned
// games; a name no row has is left for the clean up.
func (u *Upgrader) moveFiles(games map[string]*storage.GameEntry, ix *artwork.Index) error {
	at := places(games)
	steps := []func(map[string]*storage.GameEntry, map[string]place) error{
		u.moveSaves, u.moveSettings, u.moveScreenshots,
	}
	for _, step := range steps {
		if err := step(games, at); err != nil {
			return err
		}
		if err := u.cancelled(); err != nil {
			return err
		}
	}
	return u.moveArtwork(ix)
}

// moveSaves moves saves/<name>/: a cartridge's battery save and states to
// its row's SaveLocation; a disc's states to the SaveLocation folder of
// the first row with its game ID and its battery save to that row's save
// path (system.srm). When several names map to one system save, the name
// that comes first in the entry's rows is used and the others are kept
// next to it as system-v3-retained-<name>.srm. A system save already in
// place that is no name's own file was put there by an earlier run, so the
// remaining names are all kept as retained.
func (u *Upgrader) moveSaves(games map[string]*storage.GameEntry, at map[string]place) error {
	root, err := storage.GetSavesDir()
	if err != nil {
		return err
	}
	entries, err := listDir(root)
	if err != nil {
		return err
	}
	// system save destination -> names with a battery save that go there
	systemSaves := map[string][]string{}
	for _, e := range entries {
		p, ok := at[e.Name()]
		if !e.IsDir() || !ok {
			continue
		}
		if err := u.cancelled(); err != nil {
			return err
		}
		src := filepath.Join(root, e.Name())
		loc, err := games[p.key].SaveLocation(p.disc, p.row)
		if err != nil {
			continue
		}
		files, err := listDir(src)
		if err != nil {
			return err
		}
		for _, f := range files {
			if !f.Type().IsRegular() {
				continue
			}
			switch name := f.Name(); {
			case name == v3ResumeName || v3StateName.MatchString(name):
				if err := move(filepath.Join(src, name), filepath.Join(loc.Dir, name)); err != nil {
					return err
				}
			case name == v3CartSave && p.disc:
				systemSaves[loc.SavePath] = append(systemSaves[loc.SavePath], e.Name())
			case name == v3CartSave:
				if err := move(filepath.Join(src, name), loc.SavePath); err != nil {
					return err
				}
			}
		}
	}

	dests := make([]string, 0, len(systemSaves))
	for dst := range systemSaves {
		dests = append(dests, dst)
	}
	sort.Strings(dests)
	for _, dst := range dests {
		names := systemSaves[dst]
		sort.Slice(names, func(i, j int) bool {
			if at[names[i]].rank != at[names[j]].rank {
				return at[names[i]].rank < at[names[j]].rank
			}
			return names[i] < names[j]
		})
		chosen := names[0]
		if exists(dst) && !isSource(dst, root, names) {
			chosen = ""
		}
		for _, name := range names {
			src := filepath.Join(root, name, v3CartSave)
			to := dst
			if name != chosen {
				to = filepath.Join(filepath.Dir(dst), retainedPrefix+name+".srm")
			}
			if err := move(src, to); err != nil {
				return err
			}
		}
	}
	return nil
}

// isSource reports whether dst is the battery save of one of names in
// saves/, root
func isSource(dst, root string, names []string) bool {
	for _, name := range names {
		if filepath.Clean(dst) == filepath.Join(root, name, v3CartSave) {
			return true
		}
	}
	return false
}

// moveSettings moves gamesettings/<name>.json to the entry's settings
// file. When several names map to one entry, the name that comes first in
// the entry's rows is moved; the others are left for the clean up. A
// settings file already in place that is no name's own file was put there
// by an earlier run and is kept. When the entry's settings file is the own
// file of a name that is not chosen, the names not chosen are deleted
// before the move, so a run after a stop cannot choose another one.
func (u *Upgrader) moveSettings(games map[string]*storage.GameEntry, at map[string]place) error {
	root, err := storage.GetGameSettingsDir()
	if err != nil {
		return err
	}
	entries, err := listDir(root)
	if err != nil {
		return err
	}
	byKey := map[string][]string{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		p, known := at[name]
		if !ok || !known || !e.Type().IsRegular() {
			continue
		}
		byKey[p.key] = append(byKey[p.key], name)
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		names := byKey[key]
		dst, err := storage.GetGameSettingsPath(key)
		if err != nil {
			continue
		}
		owner := ""
		for _, name := range names {
			if filepath.Join(root, name+".json") == dst {
				owner = name
			}
		}
		if exists(dst) && owner == "" {
			continue
		}
		chosen := names[0]
		for _, name := range names[1:] {
			if at[name].rank < at[chosen].rank || (at[name].rank == at[chosen].rank && name < chosen) {
				chosen = name
			}
		}
		if owner != "" && owner != chosen {
			for _, name := range names {
				if name == chosen || name == owner {
					continue
				}
				if err := removeIfExists(filepath.Join(root, name+".json")); err != nil {
					return err
				}
			}
		}
		if err := move(filepath.Join(root, chosen+".json"), dst); err != nil {
			return err
		}
	}
	return nil
}

// moveScreenshots moves the files named as screenshots in
// screenshots/<name>/ to the entry's screenshot folder, a taken name
// getting the next free number
func (u *Upgrader) moveScreenshots(games map[string]*storage.GameEntry, at map[string]place) error {
	root, err := storage.GetScreenshotDir()
	if err != nil {
		return err
	}
	entries, err := listDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p, ok := at[e.Name()]
		if !e.IsDir() || !ok {
			continue
		}
		if err := u.cancelled(); err != nil {
			return err
		}
		src := filepath.Join(root, e.Name())
		dstDir, err := storage.GetGameScreenshotDir(p.key)
		if err != nil || filepath.Clean(dstDir) == filepath.Clean(src) {
			continue
		}
		files, err := listDir(src)
		if err != nil {
			return err
		}
		for _, f := range files {
			if !f.Type().IsRegular() {
				continue
			}
			if _, _, ok := storage.ParseScreenshotName(f.Name()); !ok {
				continue
			}
			if err := move(filepath.Join(src, f.Name()), freeScreenshotPath(dstDir, f.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// freeScreenshotPath returns the path in dir for the screenshot named
// name: name itself when it is free, else name with the next free
// collision number after its timestamp ("123-1_tag.png")
func freeScreenshotPath(dir, name string) string {
	p := filepath.Join(dir, name)
	if !exists(p) {
		return p
	}
	i := 0
	for i < len(name) && name[i] >= '0' && name[i] <= '9' {
		i++
	}
	digits, rest := name[:i], name[i:]
	if after, ok := strings.CutPrefix(rest, "-"); ok {
		j := 0
		for j < len(after) && after[j] >= '0' && after[j] <= '9' {
			j++
		}
		rest = after[j:]
	}
	for n := 1; ; n++ {
		p = filepath.Join(dir, digits+"-"+strconv.Itoa(n)+rest)
		if !exists(p) {
			return p
		}
	}
}

// hashKey is an image's size and CRC-32
type hashKey struct {
	size int64
	crc  string
}

// target is an index image's place: its game key and entry
type target struct {
	key  string
	file artwork.File
}

// moveArtwork hashes every file under artwork/ and moves each one whose
// size and CRC-32 are an index image's to that image's place,
// artwork/<game key>/<LocalName>. Without an index nothing is moved.
func (u *Upgrader) moveArtwork(ix *artwork.Index) error {
	if ix == nil {
		return nil
	}
	root, err := storage.GetArtworkDir()
	if err != nil {
		return err
	}
	all := artwork.DownloadTypes(storage.ArtworkDownloadAll)
	keys := make([]string, 0, len(ix.Games))
	for key := range ix.Games {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	byHash := map[hashKey]target{}
	sizes := map[int64]bool{}
	for _, key := range keys {
		for _, f := range ix.Files(key, all) {
			h := hashKey{f.Size, f.CRC32}
			if _, ok := byHash[h]; !ok {
				byHash[h] = target{key, f}
			}
			sizes[f.Size] = true
		}
	}

	var files []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && p == root {
				return filepath.SkipAll
			}
			return err
		}
		if d.Type().IsRegular() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return err
	}

	for i, p := range files {
		if err := u.cancelled(); err != nil {
			return err
		}
		u.report("Moving artwork...", float64(i+1)/float64(len(files)))
		info, err := os.Lstat(p)
		if err != nil || !sizes[info.Size()] {
			continue
		}
		crc, err := fileCRC32(p)
		if err != nil {
			return err
		}
		t, ok := byHash[hashKey{info.Size(), crc}]
		if !ok {
			continue
		}
		dir, err := storage.GetGameArtworkDir(t.key)
		if err != nil {
			continue
		}
		if err := move(p, filepath.Join(dir, artwork.LocalName(t.file))); err != nil {
			return err
		}
	}
	return nil
}

// fileCRC32 returns the CRC-32 (lower case hex) of the file at p, reading
// at most one byte more than the largest artwork image
func fileCRC32(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, io.LimitReader(f, artwork.MaxImageSize+1)); err != nil {
		return "", err
	}
	return fmt.Sprintf("%08x", h.Sum32()), nil
}
