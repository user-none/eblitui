// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package coreif

// Emulator is the core interface that every emulator adapter must implement.
type Emulator interface {
	// RunFrame executes one frame of emulation.
	RunFrame()

	// GetFramebuffer returns the current frame as RGBA pixel data.
	GetFramebuffer() []byte

	// GetFramebufferStride returns bytes per row in the framebuffer.
	GetFramebufferStride() int

	// GetActiveHeight returns the current active display height in pixels.
	GetActiveHeight() int

	// GetAudioSamples returns stereo 16-bit PCM audio samples for the frame.
	GetAudioSamples() []int16

	// SetInput sets controller state as a button bitmask for the given player.
	// For a core implementing AnalogInputReceiver, the stick arrives in
	// AnalogState when stick 0 is present there, and is then not in the
	// buttons. When stick 0 is not present, the stick is already in the
	// buttons, as for any other core.
	SetInput(player int, buttons uint32)

	// GetTiming returns FPS and scanline count for the current region.
	GetTiming() Timing

	// SetOption applies a core option change identified by key.
	SetOption(key string, value string)

	// SetRom provides cartridge ROM data. Called after CreateEmulator and
	// before Start(). The core owns data from then on and may change it
	// (see GameROM); the caller keeps its own copy if it needs the original.
	// Disc-based cores ignore this and receive content via SetDisc instead.
	SetRom(data []byte)

	// SetDisc provides a streaming disc reader for disc-based cores. Called
	// after CreateEmulator and before Start(). Cartridge cores ignore this.
	SetDisc(disc DiscReader)

	// SetBIOS provides BIOS data for the given key. Called after
	// CreateEmulator and before Start(). Cores without BIOS ignore this.
	// Returns an error if the data is invalid for the given key.
	SetBIOS(key string, data []byte) error

	// Start finalizes emulator state after all options are applied.
	// Must be called after SetOption and before the first RunFrame.
	Start()

	// Close releases any resources held by the emulator.
	Close()
}

// AspectProvider is an optional interface a core may implement when its
// pixel aspect ratio depends on the video mode (e.g. consoles that
// switch horizontal resolution). When implemented, the UI uses this
// per-frame value instead of the static SystemInfo.PixelAspectRatio.
// Implementations must be cheap to call: the value should be cached and
// recomputed only on a mode change, not derived per call.
type AspectProvider interface {
	// PixelAspectRatio returns the current pixel aspect ratio.
	PixelAspectRatio() float64
}

// RenderInfo describes how a core is drawing.
type RenderInfo struct {
	Backend string // what draws the frame: "Software", or the GPU API in use, such as "Vulkan"
	Device  string // the GPU's name; empty for software rendering
	Scale   int    // internal resolution multiple on each axis; 1 is native
}

// RenderInfoProvider is an optional interface a core may implement to
// report how it renders, for diagnostic display. Both methods are
// cheap and may be called from any goroutine between RunFrame calls.
type RenderInfoProvider interface {
	// RenderInfo returns the active renderer's description.
	RenderInfo() RenderInfo

	// GameFrameCount returns the monotonic count of frames the game
	// has displayed, as the core defines display. A game may display
	// fewer frames than the emulator runs, so the delta over elapsed
	// time is the game's frame rate as distinct from the emulator's.
	GameFrameCount() uint64
}

// Progress is what a core is doing during a step it reports. The text
// is the core's own and is shown as given.
type Progress struct {
	Stage  string   // the step in progress; empty when none
	Detail []string // the step's items in progress, one per line; nil for none
	Done   int      // the step's items finished
	Total  int      // the step's items; 0 when the step is not counted
}

// StatusProvider is an optional interface a core implements to report
// its status for the UI to show. It groups the core's status reports:
// a core that implements it implements every method, and returns the
// zero value from a method for a status it does not report.
type StatusProvider interface {
	// StartProgress returns the core's progress while Start runs. It
	// must be safe to call from any goroutine at any time between
	// CreateEmulator and Close, including while Start or any other
	// method runs on another goroutine, and cheap enough to call every
	// UI frame. Neither the core nor the caller modifies a returned
	// Detail: the core returns a new slice for each change.
	StartProgress() Progress
}

// Resetter is an optional interface a core implements when its console has
// a reset button. A core for a console without one does not implement it,
// and the UI then offers no reset.
type Resetter interface {
	// Reset presses and releases the console's reset button. It does what
	// the button does on the console, which is not a power cycle: memory
	// and any hardware the button does not reach keep their contents, and
	// games may depend on that. It is called between RunFrame calls, after
	// Start.
	//
	// It reports whether the console accepted the press. On some consoles
	// a game can disable the button, for example while it writes a save.
	// The press then resets nothing, though the game may still see it.
	Reset() bool
}

// SaveStater enables save states, rewind, and auto-save.
type SaveStater interface {
	// Serialize captures the complete emulator state.
	Serialize() ([]byte, error)

	// Deserialize restores emulator state from previously serialized data.
	Deserialize(data []byte) error
}

// BatterySaver enables SRAM persistence for battery-backed saves.
type BatterySaver interface {
	// HasSRAM reports whether the loaded ROM uses battery-backed save.
	HasSRAM() bool

	// GetSRAM returns a copy of the current SRAM contents.
	GetSRAM() []byte

	// SetSRAM loads SRAM contents into the emulator.
	SetSRAM(data []byte)
}

// Memory provides canonical native bus address based access to the
// console's emulated RAM.
type Memory interface {
	// ReadMemory reads from a native bus address into buf and returns
	// the number of bytes read.
	ReadMemory(addr uint32, buf []byte) uint32

	// WriteMemory writes data to a native bus address and returns the
	// number of bytes written.
	WriteMemory(addr uint32, data []byte) uint32

	// Regions describes the accessible bus regions in canonical
	// addresses. The table is static per machine.
	Regions() []BusRegion

	// ReadMemoryFlat reads from the console's flat memory convention
	// (the RetroAchievements layout) into buf and returns the number
	// of bytes read. Reads are contiguous across region boundaries
	// within the flat space.
	ReadMemoryFlat(off uint32, buf []byte) uint32

	// WriteMemoryFlat writes data to the console's flat memory
	// convention and returns the number of bytes written, matching
	// ReadMemoryFlat's layout and boundary behavior.
	WriteMemoryFlat(off uint32, data []byte) uint32
}

// GameROM provides access to the loaded game ROM by native bus address.
// It is the ROM counterpart of Memory, used for cheats that change ROM
// such as Game Genie codes. Writes change the ROM image the core runs from
// and last until the game is closed; they are not part of save states.
// ROM writes are made after SetRom and before Start, so a core can finish
// anything that reads ROM at power on (such as reset vectors) in Start.
type GameROM interface {
	// ReadROM reads from a cartridge ROM bus address into buf and returns
	// the number of bytes read. Reading stops at the first address
	// outside the loaded ROM.
	ReadROM(addr uint32, buf []byte) uint32

	// WriteROM writes data to a cartridge ROM bus address and returns the
	// number of bytes written. Writing stops at the first address outside
	// the loaded ROM.
	WriteROM(addr uint32, data []byte) uint32
}

// BusRegion describes one region of the console's native address bus in
// canonical addresses.
type BusRegion struct {
	Name  string
	Start uint32 // native bus address of the region's first byte
	Size  uint32 // region size in bytes
}
