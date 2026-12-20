// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"encoding/json"
	"testing"
	"testing/fstest"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
)

// cheatMemory implements coreif.Memory with separate bus and flat byte
// spaces.
type cheatMemory struct {
	bus  map[uint32]byte
	flat map[uint32]byte
}

func newCheatMemory() *cheatMemory {
	return &cheatMemory{bus: make(map[uint32]byte), flat: make(map[uint32]byte)}
}

func (m *cheatMemory) ReadMemory(addr uint32, buf []byte) uint32 {
	for i := range buf {
		buf[i] = m.bus[addr+uint32(i)]
	}
	return uint32(len(buf))
}

func (m *cheatMemory) WriteMemory(addr uint32, data []byte) uint32 {
	for i := range data {
		m.bus[addr+uint32(i)] = data[i]
	}
	return uint32(len(data))
}

func (m *cheatMemory) ReadMemoryFlat(off uint32, buf []byte) uint32 {
	for i := range buf {
		buf[i] = m.flat[off+uint32(i)]
	}
	return uint32(len(buf))
}

func (m *cheatMemory) WriteMemoryFlat(off uint32, data []byte) uint32 {
	for i := range data {
		m.flat[off+uint32(i)] = data[i]
	}
	return uint32(len(data))
}

func (m *cheatMemory) Regions() []coreif.BusRegion { return nil }

func busOp(kind cheats.OpKind, addr uint32, size int, value uint32) cheats.Op {
	return cheats.Op{Kind: kind, Space: cheats.SpaceBus, Addr: addr, Size: size, Mask: 0xFF, Value: value, BigEndian: true}
}

func TestCheatEngineSetBigEndian(t *testing.T) {
	mem := newCheatMemory()
	e := NewCheatEngine([]cheats.Cheat{{Ops: []cheats.Op{
		busOp(cheats.OpSet, 0x060FFE68, 2, 0x0063),
		busOp(cheats.OpSet, 0x060DBD38, 1, 0x05),
	}}})

	e.Apply(mem)

	if mem.bus[0x060FFE68] != 0x00 || mem.bus[0x060FFE69] != 0x63 {
		t.Errorf("16-bit write = %02X %02X, want 00 63", mem.bus[0x060FFE68], mem.bus[0x060FFE69])
	}
	if mem.bus[0x060DBD38] != 0x05 {
		t.Errorf("8-bit write = %02X, want 05", mem.bus[0x060DBD38])
	}
}

func TestCheatEngineCompareGatesNextOpOnly(t *testing.T) {
	cheat := cheats.Cheat{Ops: []cheats.Op{
		busOp(cheats.OpIfEqual, 0x0604A8C4, 2, 0x0001),
		busOp(cheats.OpSet, 0x0604A8C6, 2, 0x0063),
		busOp(cheats.OpSet, 0x0604A8C8, 2, 0x0007),
	}}

	// Compare fails: the gated op is skipped, the one after still runs
	mem := newCheatMemory()
	NewCheatEngine([]cheats.Cheat{cheat}).Apply(mem)
	if mem.bus[0x0604A8C7] != 0 {
		t.Errorf("gated op ran with failed compare: %02X", mem.bus[0x0604A8C7])
	}
	if mem.bus[0x0604A8C9] != 0x07 {
		t.Errorf("op after the gated op = %02X, want 07", mem.bus[0x0604A8C9])
	}

	// Compare passes: the gated op runs
	mem = newCheatMemory()
	mem.bus[0x0604A8C5] = 0x01
	NewCheatEngine([]cheats.Cheat{cheat}).Apply(mem)
	if mem.bus[0x0604A8C7] != 0x63 {
		t.Errorf("gated op with passing compare = %02X, want 63", mem.bus[0x0604A8C7])
	}
}

func TestCheatEngineCompareDoesNotCrossCheats(t *testing.T) {
	// A failed compare that ends one cheat's ops does not skip the
	// next cheat's first op
	mem := newCheatMemory()
	NewCheatEngine([]cheats.Cheat{
		{Ops: []cheats.Op{busOp(cheats.OpSet, 0x100, 1, 1), busOp(cheats.OpIfEqual, 0x200, 2, 0xFFFF)}},
		{Ops: []cheats.Op{busOp(cheats.OpSet, 0x300, 1, 3)}},
	}).Apply(mem)

	if mem.bus[0x300] != 3 {
		t.Errorf("next cheat's op was skipped: %02X", mem.bus[0x300])
	}
}

func TestCheatEngineMaskChangesOnlyMaskedBits(t *testing.T) {
	mem := newCheatMemory()
	mem.flat[0x10] = 0xA5
	NewCheatEngine([]cheats.Cheat{{Ops: []cheats.Op{
		{Kind: cheats.OpSet, Space: cheats.SpaceFlat, Addr: 0x10, Size: 1, Mask: 0x0F, Value: 0x03},
	}}}).Apply(mem)

	if mem.flat[0x10] != 0xA3 {
		t.Errorf("masked write = %02X, want A3", mem.flat[0x10])
	}
}

func TestCheatEngineAddSubLittleEndian(t *testing.T) {
	mem := newCheatMemory()
	mem.flat[0x20] = 0xFE // 0x00FE little-endian
	mem.flat[0x30] = 0x05
	NewCheatEngine([]cheats.Cheat{{Ops: []cheats.Op{
		{Kind: cheats.OpAdd, Space: cheats.SpaceFlat, Addr: 0x20, Size: 2, Mask: 0xFF, Value: 3},
		{Kind: cheats.OpSub, Space: cheats.SpaceFlat, Addr: 0x30, Size: 1, Mask: 0xFF, Value: 2},
	}}}).Apply(mem)

	if mem.flat[0x20] != 0x01 || mem.flat[0x21] != 0x01 {
		t.Errorf("16-bit add = %02X %02X, want 01 01", mem.flat[0x20], mem.flat[0x21])
	}
	if mem.flat[0x30] != 0x03 {
		t.Errorf("8-bit subtract = %02X, want 03", mem.flat[0x30])
	}
}

// cheatROM implements coreif.GameROM over a byte slice
type cheatROM struct {
	rom []byte
}

func (r *cheatROM) ReadROM(addr uint32, buf []byte) uint32 {
	n := uint32(0)
	for i := range buf {
		if addr+uint32(i) >= uint32(len(r.rom)) {
			break
		}
		buf[i] = r.rom[addr+uint32(i)]
		n++
	}
	return n
}

func (r *cheatROM) WriteROM(addr uint32, data []byte) uint32 {
	n := uint32(0)
	for i := range data {
		if addr+uint32(i) >= uint32(len(r.rom)) {
			break
		}
		r.rom[addr+uint32(i)] = data[i]
		n++
	}
	return n
}

func romOp(addr, value uint32) cheats.Op {
	return cheats.Op{Kind: cheats.OpSet, Space: cheats.SpaceROM, Addr: addr, Size: 2, Mask: 0xFF, Value: value, BigEndian: true}
}

func TestCheatEngineKeepsOnlyRAMOps(t *testing.T) {
	if e := NewCheatEngine([]cheats.Cheat{{Ops: []cheats.Op{romOp(0x200, 0x4E71)}}}); e != nil {
		t.Errorf("ROM only cheats: engine %+v, want nil", e)
	}

	e := NewCheatEngine([]cheats.Cheat{
		{Ops: []cheats.Op{romOp(0x200, 0x4E71), busOp(cheats.OpSet, 0xFFFE5E, 1, 1)}},
		{Ops: []cheats.Op{romOp(0x300, 0x4E75)}},
	})
	if e == nil || len(e.ops) != 1 || len(e.ops[0]) != 1 || e.ops[0][0].Space != cheats.SpaceBus {
		t.Fatalf("mixed cheat: engine ops %+v, want the one RAM op", e)
	}
	mem := newCheatMemory()
	e.Apply(mem)
	if mem.bus[0xFFFE5E] != 1 || mem.bus[0x200] != 0 || mem.bus[0x201] != 0 {
		t.Errorf("Apply wrote %v, want only the RAM byte", mem.bus)
	}
}

func TestWriteROMCheats(t *testing.T) {
	rom := &cheatROM{rom: make([]byte, 0x400)}
	writeROMCheats(rom, []cheats.Cheat{
		{Name: "First", Ops: []cheats.Op{romOp(0x200, 0x1111), busOp(cheats.OpSet, 0x210, 1, 0x22)}},
		{Name: "Second", Ops: []cheats.Op{romOp(0x200, 0x4E71), romOp(0x204, 0x6002)}},
	})
	// Big endian words, the later cheat wins at the same address, and RAM
	// ops are not written to ROM
	if rom.rom[0x200] != 0x4E || rom.rom[0x201] != 0x71 {
		t.Errorf("ROM at 0x200 = %02X %02X, want 4E 71", rom.rom[0x200], rom.rom[0x201])
	}
	if rom.rom[0x204] != 0x60 || rom.rom[0x205] != 0x02 {
		t.Errorf("ROM at 0x204 = %02X %02X, want 60 02", rom.rom[0x204], rom.rom[0x205])
	}
	if rom.rom[0x210] != 0 {
		t.Errorf("RAM op written to ROM: %02X", rom.rom[0x210])
	}
}

func TestWriteROMCheatsPastEnd(t *testing.T) {
	rom := &cheatROM{rom: make([]byte, 0x201)}
	writeROMCheats(rom, []cheats.Cheat{{Name: "Past end", Ops: []cheats.Op{romOp(0x200, 0x4E71), romOp(0x300, 0x4E75)}}})
	if rom.rom[0x200] != 0x4E {
		t.Errorf("partial write = %02X, want 4E", rom.rom[0x200])
	}
}

// romEmulator is a coreif.Emulator with ROM access; loadCheats calls only
// the ROM methods
type romEmulator struct {
	coreif.Emulator
	cheatROM
}

// cartLaunch returns a launch of the one cartridge of the game key
func cartLaunch(key string) *gameLaunch {
	return &gameLaunch{gameID: key, game: &storage.GameEntry{GameID: key, Carts: []storage.GameCart{{File: "game.bin"}}}}
}

// cheatFile returns a file system holding gc as the cheat file of the
// game key
func cheatFile(t *testing.T, key string, gc content.GameCheats) fstest.MapFS {
	t.Helper()
	data, err := json.Marshal(gc)
	if err != nil {
		t.Fatalf("marshal cheats: %v", err)
	}
	return fstest.MapFS{key + ".json": {Data: data}}
}

func TestLoadCheatsWritesROMAndKeepsRAM(t *testing.T) {
	useTempDataDir(t)
	settings := &storage.GameSettingsFile{Cheats: storage.CheatSettings{Custom: []storage.CustomCheat{
		{Name: "Custom", Code: "000200:1111 FFFE5E:0001"},
	}}}
	settings.SetCheatEnabled("000200:1111+FFFE5E:0001", true)
	settings.SetCheatEnabled("000200:4E71", true)
	if err := storage.SaveGameSettings("MK-1079-00", settings); err != nil {
		t.Fatalf("SaveGameSettings: %v", err)
	}
	gm := &GameplayManager{
		cheatSystem: cheats.SystemMegaDrive,
		cheatSpaces: cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat, cheats.SpaceROM),
		cheatFiles:  cheatFile(t, "MK-1079-00", content.GameCheats{Sets: []content.CheatSet{{GameGenie: []content.GameCheat{{Name: "Database", Code: "000200:4E71"}}}}}),
		systemInfo:  coreif.SystemInfo{BigEndianMemory: true},
	}
	emu := &romEmulator{cheatROM: cheatROM{rom: make([]byte, 0x400)}}

	engine := gm.loadCheats(cartLaunch("MK-1079-00"), emu)

	// Custom cheats are written first, so the database cheat wins
	if emu.rom[0x200] != 0x4E || emu.rom[0x201] != 0x71 {
		t.Errorf("ROM at 0x200 = %02X %02X, want 4E 71", emu.rom[0x200], emu.rom[0x201])
	}
	if engine == nil || len(engine.ops) != 1 || engine.ops[0][0].Addr != 0xFFFE5E {
		t.Fatalf("engine = %+v, want the custom cheat's RAM op", engine)
	}
}

func TestLoadCheatsAppliesRequiredMasterCode(t *testing.T) {
	useTempDataDir(t)
	settings := &storage.GameSettingsFile{}
	settings.SetCheatEnabled("000300:4E71", true)
	if err := storage.SaveGameSettings("T-83096-00", settings); err != nil {
		t.Fatalf("SaveGameSettings: %v", err)
	}
	gm := &GameplayManager{
		cheatSystem: cheats.SystemMegaDrive,
		cheatSpaces: cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat, cheats.SpaceROM),
		cheatFiles: cheatFile(t, "T-83096-00", content.GameCheats{
			MasterCodes: []content.MasterCode{{Code: "000200:6002", Required: true}},
			Sets: []content.CheatSet{{ActionReplay: []content.GameCheat{
				{Name: "ROM", Code: "000300:4E71"},
				{Name: "RAM", Code: "FFFE5E:0001"},
			}}},
		}),
		systemInfo: coreif.SystemInfo{BigEndianMemory: true},
	}

	emu := &romEmulator{cheatROM: cheatROM{rom: make([]byte, 0x400)}}
	gm.loadCheats(cartLaunch("T-83096-00"), emu)
	if emu.rom[0x200] != 0x60 || emu.rom[0x201] != 0x02 || emu.rom[0x300] != 0x4E {
		t.Errorf("ROM cheat on: master %02X%02X, cheat %02X; want 6002 and 4E", emu.rom[0x200], emu.rom[0x201], emu.rom[0x300])
	}

	settings.Cheats.Enabled = nil
	settings.SetCheatEnabled("FFFE5E:0001", true)
	if err := storage.SaveGameSettings("T-83096-00", settings); err != nil {
		t.Fatalf("SaveGameSettings: %v", err)
	}
	emu = &romEmulator{cheatROM: cheatROM{rom: make([]byte, 0x400)}}
	if e := gm.loadCheats(cartLaunch("T-83096-00"), emu); e == nil {
		t.Fatal("RAM cheat on: no engine")
	}
	if emu.rom[0x200] != 0 || emu.rom[0x201] != 0 {
		t.Errorf("RAM cheat only: master code written (%02X%02X)", emu.rom[0x200], emu.rom[0x201])
	}
}
