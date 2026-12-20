// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/gamecheats"
	"github.com/user-none/eblitui/desktop/metadata"
	"github.com/user-none/eblitui/rumble"
)

// rumbleTarget is the launched file for the rumble loader: the entry key,
// which names the rumble file, the row's game ID and CRC-32, which with
// the disc number select the file's variant
type rumbleTarget struct {
	gamecheats.Target
	disc int // 1-based disc number, 0 for a cartridge
}

// rumbleTarget returns the launched file for the rumble loader: its disc
// for a disc system, with the header-reported disc number the scanner
// stored, else its cartridge
func (l *gameLaunch) rumbleTarget(disc bool) rumbleTarget {
	t := rumbleTarget{Target: l.fileTarget(disc)}
	if disc && l.discIndex >= 0 && l.discIndex < len(l.game.Discs) {
		t.disc = l.game.Discs[l.discIndex].Index + 1
	}
	return t
}

// rumbleAllowed reports whether rumble applies to a build whose releases,
// from metadata.ReleasesByCRC, are releases: true when there are none (a
// translation or a dump the metadata does not list), or when any is the
// finished game distributed retail or not for sale. Rumble scripts cannot
// be checked on every build, so other distributions and pre-production
// builds get none.
func rumbleAllowed(releases []content.Release) bool {
	if len(releases) == 0 {
		return true
	}
	for _, r := range releases {
		if r.Content == content.ContentFinal &&
			(r.Distribution == content.DistributionRetail || r.Distribution == content.DistributionNotForSale) {
			return true
		}
	}
	return false
}

// loadRumbleRuleset loads and binds the rumble file for the launched file
// t, returning nil when it has none. The file is named by the entry key,
// and the variant for t's game ID, CRC-32 and disc number is bound. A
// build rumble does not apply to (see rumbleAllowed), or that matches no
// variant of the file, gets none. A file that fails to parse or bind is
// logged and treated as absent.
func (gm *GameplayManager) loadRumbleRuleset(t rumbleTarget, mem coreif.Memory) *rumble.Engine {
	if gm.rumbleFiles == nil {
		return nil
	}
	var md content.GameMetadata
	if gm.gameMetadata != nil {
		md, _ = gm.gameMetadata(t.Key)
	}
	if !rumbleAllowed(metadata.ReleasesByCRC(md, t.CRC32, t.Disc)) {
		return nil
	}
	src, ok := content.ReadGameRumble(gm.rumbleFiles, t.Key)
	if !ok {
		return nil
	}
	all, err := rumble.Parse(src)
	if err != nil {
		log.Printf("Rumble file %s: %v", t.Key, err)
		return nil
	}
	variant, ok := all.SelectVariant(t.ID, t.CRC32, t.disc)
	if !ok {
		return nil
	}
	rs, err := rumble.ParseVariant(src, variant)
	if err != nil {
		log.Printf("Rumble file %s variant %q: %v", t.Key, variant, err)
		return nil
	}
	sys := rumble.System{BigEndian: gm.systemInfo.BigEndianMemory}
	for _, r := range mem.Regions() {
		sys.Regions = append(sys.Regions, rumble.Region{
			Name: r.Name, Start: r.Start, Size: r.Size})
	}
	eng, err := rumble.NewEngine(rs, sys, gm.systemInfo.Players)
	if err != nil {
		log.Printf("Rumble file %s variant %q: %v", t.Key, variant, err)
		return nil
	}
	return eng
}

// motorRefresh is how long each per-frame motor level plays. It
// outlasts the frame gap so held levels stay seamless, and bounds the
// tail after the engine goes silent for a player.
const motorRefresh = 50 * time.Millisecond

// playerRumbleScales returns the per-player rumble intensity from each
// player slot's assigned controller profile, indexed by 0-based player.
func (gm *GameplayManager) playerRumbleScales() [maxPlayers]float64 {
	var scales [maxPlayers]float64
	input := gm.config.Input()
	for p := 0; p < maxPlayers; p++ {
		scales[p] = input.PlayerRumbleScale(p)
	}
	return scales
}

// FireMotorStates applies the rumble engine's per-frame motor levels
// to the gamepads, scaled by each player's profile rumble scale. Levels
// are applied as authored with no minimum floors. A player whose scale
// is 0 (or who has no profile) gets no rumble. active is the set of
// players vibrating from the previous frame; players absent from states
// are stopped. Returns the new active set. Must run on the Ebiten thread.
func FireMotorStates(states []rumble.MotorState, scales [maxPlayers]float64, active map[int]bool) map[int]bool {
	gamepadIDs := ebiten.AppendGamepadIDs(nil)
	next := make(map[int]bool)
	for _, ms := range states {
		if ms.Player < 1 || ms.Player > len(gamepadIDs) || ms.Player > maxPlayers {
			continue
		}
		scale := scales[ms.Player-1]
		if scale <= 0 {
			continue
		}
		ebiten.VibrateGamepad(gamepadIDs[ms.Player-1], &ebiten.VibrateGamepadOptions{
			Duration:        motorRefresh,
			StrongMagnitude: scaleMotor(ms.Strong, scale),
			WeakMagnitude:   scaleMotor(ms.Weak, scale),
		})
		next[ms.Player] = true
	}
	for p := range active {
		if next[p] || p < 1 || p > len(gamepadIDs) {
			continue
		}
		ebiten.VibrateGamepad(gamepadIDs[p-1], &ebiten.VibrateGamepadOptions{
			Duration: time.Millisecond,
		})
	}
	return next
}

// scaleMotor multiplies the authored motor value by the user rumble
// scale, clamped to 1.0, the maximum magnitude the gamepad API accepts.
func scaleMotor(v, scale float64) float64 {
	if v <= 0 || scale <= 0 {
		return 0
	}
	v *= scale
	if v > 1 {
		return 1
	}
	return v
}
