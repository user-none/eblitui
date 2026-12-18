// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"log"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/gamecheats"
	"github.com/user-none/eblitui/desktop/storage"
)

// CheatEngine applies the RAM ops of a game's enabled cheats to memory.
// Apply runs once per emulated frame, between frames, while the emulation
// is stopped. ROM ops are written once before the game starts
// (writeROMCheats) and are not kept.
type CheatEngine struct {
	ops [][]cheats.Op // RAM ops of each enabled cheat that has any
}

// NewCheatEngine creates an engine for the given cheats' RAM ops, or
// returns nil when none of them has a RAM op.
func NewCheatEngine(list []cheats.Cheat) *CheatEngine {
	e := &CheatEngine{}
	for _, c := range list {
		var ram []cheats.Op
		for _, op := range c.Ops {
			if op.Space != cheats.SpaceROM {
				ram = append(ram, op)
			}
		}
		if len(ram) > 0 {
			e.ops = append(e.ops, ram)
		}
	}
	if len(e.ops) == 0 {
		return nil
	}
	return e
}

// writeROMCheats writes the ROM ops of the given cheats through rom, in
// order, so a later cheat that patches the same address wins. A write the
// core does not complete is logged.
func writeROMCheats(rom coreif.GameROM, list []cheats.Cheat) {
	for _, c := range list {
		for _, op := range c.Ops {
			if op.Space != cheats.SpaceROM || op.Kind != cheats.OpSet {
				continue
			}
			var buf [4]byte
			b := cheatValueBytes(&buf, op, op.Value)
			if n := rom.WriteROM(op.Addr, b); n != uint32(len(b)) {
				log.Printf("Cheat %q: ROM write at %06X wrote %d of %d bytes", c.Name, op.Addr, n, len(b))
			}
		}
	}
}

// Apply runs every cheat's ops in order. A compare op that fails skips
// the next op of the same cheat.
func (e *CheatEngine) Apply(mem coreif.Memory) {
	for _, ops := range e.ops {
		skip := false
		for _, op := range ops {
			if skip {
				skip = false
				continue
			}
			switch op.Kind {
			case cheats.OpSet:
				writeCheatValue(mem, op, op.Value)
			case cheats.OpAdd:
				writeCheatValue(mem, op, readCheatValue(mem, op)+op.Value)
			case cheats.OpSub:
				writeCheatValue(mem, op, readCheatValue(mem, op)-op.Value)
			case cheats.OpIfEqual:
				skip = readCheatValue(mem, op) != maskedValue(op, op.Value)
			case cheats.OpIfNotEqual:
				skip = readCheatValue(mem, op) == maskedValue(op, op.Value)
			case cheats.OpIfGreater:
				skip = readCheatValue(mem, op) <= maskedValue(op, op.Value)
			case cheats.OpIfLess:
				skip = readCheatValue(mem, op) >= maskedValue(op, op.Value)
			}
		}
	}
}

// maskedValue limits a 1-byte op's value to its mask bits.
func maskedValue(op cheats.Op, v uint32) uint32 {
	if op.Size == 1 {
		return v & uint32(op.Mask)
	}
	return v
}

// readCheatValue reads the op's value from memory: op.Size bytes in the
// op's byte order, limited to the mask bits for 1-byte ops.
func readCheatValue(mem coreif.Memory, op cheats.Op) uint32 {
	var buf [4]byte
	b := buf[:op.Size]
	if op.Space == cheats.SpaceFlat {
		mem.ReadMemoryFlat(op.Addr, b)
	} else {
		mem.ReadMemory(op.Addr, b)
	}

	var v uint32
	for i := range b {
		if op.BigEndian {
			v = v<<8 | uint32(b[i])
		} else {
			v |= uint32(b[i]) << (8 * i)
		}
	}
	return maskedValue(op, v)
}

// cheatValueBytes returns v as op.Size bytes of buf in the op's byte order.
func cheatValueBytes(buf *[4]byte, op cheats.Op, v uint32) []byte {
	b := buf[:op.Size]
	for i := range b {
		if op.BigEndian {
			b[i] = byte(v >> (8 * (op.Size - 1 - i)))
		} else {
			b[i] = byte(v >> (8 * i))
		}
	}
	return b
}

// writeCheatValue writes v to memory as op.Size bytes in the op's byte
// order. For a 1-byte op only the mask bits change.
func writeCheatValue(mem coreif.Memory, op cheats.Op, v uint32) {
	var buf [4]byte
	b := cheatValueBytes(&buf, op, v)

	if op.Size == 1 && op.Mask != 0xFF {
		var cur [1]byte
		if op.Space == cheats.SpaceFlat {
			mem.ReadMemoryFlat(op.Addr, cur[:])
		} else {
			mem.ReadMemory(op.Addr, cur[:])
		}
		b[0] = cur[0]&^op.Mask | b[0]&op.Mask
	}

	if op.Space == cheats.SpaceFlat {
		mem.WriteMemoryFlat(op.Addr, b)
	} else {
		mem.WriteMemory(op.Addr, b)
	}
}

// loadCheats loads a game's enabled cheats, custom and database, writes
// their ROM ops to emu, and returns the engine for their RAM ops, or nil
// when there are none. The database cheats and master code are those for
// the launched cartridge or disc; the master code is added when it is
// required and any enabled cheat changes ROM. Cheats are parsed in the
// core's byte order and only those the core can apply are used. It runs
// after SetRom and the core options and before Start, so ROM cheats are
// in place at power on.
func (gm *GameplayManager) loadCheats(l *gameLaunch, emu coreif.Emulator) *CheatEngine {
	if gm.cheatSystem == 0 {
		return nil
	}
	gameID := l.gameID

	settings, err := storage.LoadGameSettings(gameID)
	if err != nil {
		log.Printf("Failed to load game settings for %s: %v", gameID, err)
		return nil
	}
	if len(settings.Cheats.Enabled) == 0 {
		return nil
	}

	t := l.fileTarget(gm.systemInfo.Disc)
	var md content.GameMetadata
	if gm.gameMetadata != nil {
		md, _ = gm.gameMetadata(t.Key)
	}
	set := gamecheats.Load(t, md, gm.cheatsSource, settings, gm.cheatSystem, gm.systemInfo.BigEndianMemory, gm.cheatSpaces)
	enabled := set.Enabled(settings)
	if len(enabled) == 0 {
		return nil
	}
	applied := set.Applied(enabled)
	if rom, ok := emu.(coreif.GameROM); ok {
		writeROMCheats(rom, applied)
	}
	return NewCheatEngine(applied)
}
