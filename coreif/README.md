# eblitui-coreif

Shared core interfaces for the eblitui emulator UI framework. This module
defines the contract between emulator cores and UI implementations, allowing
each to be developed independently.

Emulator cores implement these interfaces to describe their capabilities.
UI implementations consume them to drive rendering, audio, input, save
management, and settings without knowing the details of any specific system.

## Package

```
package coreif
```

```
import "github.com/user-none/eblitui/coreif"
```

## Interfaces

### CoreFactory

Entry point for the UI. Provides system metadata and creates emulator
instances.

- `SystemInfo() SystemInfo` - Returns system metadata used by the UI to
  configure screens, input mapping, settings menus, and data paths.
- `CreateEmulator() Emulator` - Creates a new emulator instance.
  Content is provided afterwards via `CartridgeSlot.SetRom` (cartridge) or
  `DiscDrive.SetDisc` (disc). Video standard detection is handled internally
  by the core.

### Emulator (required)

The core interface every emulator adapter must implement. Covers the per-frame
emulation loop: run a frame, read video and audio output, set input, and
manage region and timing.

| Method | Description |
|---|---|
| `RunFrame()` | Execute one frame of emulation |
| `GetFramebuffer() []byte` | Current frame as RGBA pixel data |
| `GetFramebufferStride() int` | Bytes per row in the framebuffer |
| `GetActiveHeight() int` | Current active display height in pixels |
| `GetAudioSamples() []int16` | Stereo 16-bit PCM audio samples for the frame |
| `SetInput(player int, buttons uint32)` | Set controller state as a button bitmask |
| `GetTiming() Timing` | FPS and scanline count for the current region |
| `SetOption(key string, value string)` | Apply a core option change by key |
| `SetBIOS(key string, data []byte) error` | Provide BIOS data; returns an error if invalid for the key |

### DiscDrive (disc cores)

The console's disc drive. A core whose `SystemInfo.Disc` is true implements
it on its emulator, and a core without a drive does not. The UI does not
launch a disc on a core without it.

- `SetDisc(disc DiscReader)` - Put in the disc the game starts from. Called
  after `CreateEmulator` and before `Start`.
- `ChangeDisc(disc DiscReader) error` - Swap the disc in the drive as the
  user does on the console. The game keeps running and sees the change.
  Called between `RunFrame` calls, after `Start`. On success the caller
  closes the old reader. On an error the old disc stays in and the caller
  closes the new one.
- `DiscChanging() bool` - Whether a change is still in progress and the game
  cannot read the new disc yet. It is true when `ChangeDisc` returns and ends
  as frames run. Called between `RunFrame` calls.

### CartridgeSlot (cartridge cores)

The console's cartridge slot. A core whose `SystemInfo.Disc` is false
implements it on its emulator.

- `SetRom(data []byte)` - Provide the cartridge ROM data. Called after
  `CreateEmulator` and before `Start`. The core owns the slice and may change
  it.

### AspectProvider (optional)

Lets a core supply its pixel aspect ratio per frame when it depends on
the video mode (e.g. consoles that switch horizontal resolution). When
implemented, the UI uses this instead of the static
`SystemInfo.PixelAspectRatio`. Must be cheap (cached; recomputed only on
a mode change).

- `PixelAspectRatio() float64` - The current pixel aspect ratio.

### RenderInfoProvider (optional)

Lets a core report how it renders, for diagnostic display such as a
performance overlay. Both methods are cheap and may be called from any
goroutine between `RunFrame` calls.

- `RenderInfo() RenderInfo` - How the core draws: the backend
  ("Software", or the GPU API in use, such as "Vulkan"), the GPU's
  name (empty for software rendering), and the internal resolution
  multiple on each axis (1 is native).
- `GameFrameCount() uint64` - Monotonic count of frames the game has
  displayed, as the core defines display. A game may display fewer
  frames than the emulator runs, so the delta over elapsed time is the
  game's frame rate as distinct from the emulator's.

### StatusProvider (optional)

Lets a core report its status for the UI to show. The UI reads each
status by calling its method; the core never calls the UI. The
interface groups the core's status reports: a core that implements it
implements every method, and returns the zero value from a method for
a status it does not report. A core moving to a coreif version that
adds a method must add it, or the core no longer satisfies the
interface and the UI shows none of its status.

- `StartProgress() Progress` - The core's progress while `Start`
  runs, for a loading screen. Must be safe to call from any goroutine
  at any time between `CreateEmulator` and `Close`, including while
  `Start` or any other method runs on another goroutine, and cheap
  enough to call every UI frame. Neither the core nor the caller
  modifies a returned `Detail`: the core returns a new slice for each
  change. What the
  core is doing: the step in progress (`Stage`, empty when none), the
  step's items in progress one per line (`Detail`, nil for none), and
  the step's items finished and total (`Done`, `Total`; `Total` is 0
  when the step is not counted). The text is the core's own and is
  shown as given.

### AnalogInputReceiver (optional)

Accepts analog stick and trigger input. A core declares what it takes in
`SystemInfo.Analog` (`AnalogInfo`) and implements this interface.

- `SetAnalog(player int, state AnalogState)` - Called every frame for every
  player, after `SetInput`.

`AnalogState` carries:

- `Sticks [2]AnalogStick` - Stick 0 is the host's left stick, stick 1 the
  right. Each has `X` and `Y` (-1..1, negative is left / up) and `Present`,
  true when the stick is sent as analog.
- `StickDpad uint32` - The button bits stick 0 presses through the player's
  d-pad bindings, in the `SetInput` bit layout. In practice these are the
  d-pad bits, but a d-pad direction bound to another button sets that
  button's bit. Set only when stick 0 is present.
- `Triggers [MaxAnalogTriggers]float32` - The analog value, 0..1, of each
  button listed in `AnalogInfo.Triggers`, in that order. Filled only when a
  stick is sent as analog.

Contract:

- When stick 0 is present, `SetInput` carries no bits from the stick. A
  core not using stick 0 as analog for the current game ORs `StickDpad`
  into its buttons.
- When stick 0 is not present, the UI has already mirrored the stick into
  the `SetInput` buttons, as for a core without this interface, and
  `StickDpad` is 0.

### Resetter (optional)

Presses the console's reset button. A core implements it when its console
has one; without it the UI offers no reset.

- `Reset() bool` - Press and release the reset button. It does what the
  button does on the console, which is not a power cycle: memory and any
  hardware the button does not reach keep their contents, and games may
  depend on that. Returns whether the console accepted the press. On some
  consoles a game can disable the button, for example while it writes a
  save. The press then resets nothing, though the game may still see it.
  Called between `RunFrame` calls, after `Start`.

### SaveStater (optional)

Enables save states, rewind, and auto-save. Implement on the Emulator struct
to opt in.

- `Serialize() ([]byte, error)` - Capture the complete emulator state.
- `Deserialize(data []byte) error` - Restore from previously serialized data.
- `SerializeSize() int` - Size of a serialized state in bytes.

### BatterySaver (optional)

Enables SRAM persistence for battery-backed saves.

- `HasSRAM() bool` - Whether the loaded ROM uses battery-backed save.
- `GetSRAM() []byte` - Copy of the current SRAM contents.
- `SetSRAM(data []byte)` - Load SRAM contents into the emulator.

### Memory (optional)

Canonical native bus address based access to the console's emulated
RAM. The region table is the access boundary: only the listed
canonical ranges are reachable, and accesses outside them transfer
nothing. Bus decode detail (mirrors, CPU partitions) is the core's
alone and never surfaces here. Calls happen between `RunFrame`
invocations.

- `ReadMemory(addr uint32, buf []byte) uint32` - Read from a native bus
  address into buf. Returns the number of bytes actually read.
- `WriteMemory(addr uint32, data []byte) uint32` - Write data to a
  native bus address. Returns the number of bytes actually written.
- `Regions() []BusRegion` - The accessible bus regions in canonical
  addresses. Static per machine.
- `ReadMemoryFlat(off uint32, buf []byte) uint32` - Read from the
  console's flat memory convention (the RetroAchievements layout).
  Reads are contiguous across region boundaries within the flat
  space. The layout is the core's alone; consumers needing the flat
  view (RetroAchievements, cht files) read through this and hold no
  layout knowledge.
- `WriteMemoryFlat(off uint32, data []byte) uint32` - Write data to
  the console's flat memory convention, matching `ReadMemoryFlat`'s
  layout and boundary behavior.

`BusRegion` carries the region's name, canonical native start, and
size.

### GameROM (optional)

Native bus address based access to the loaded game ROM: the ROM
counterpart of `Memory`, used for cheats that change ROM such as Game
Genie codes. Writes change the ROM image the core runs from and last
until the game is closed; they are not part of save states. The UI makes
ROM writes after `CartridgeSlot.SetRom` and before `Start`, so a core can finish
anything that reads ROM at power on (such as reset vectors) in `Start`.

- `ReadROM(addr uint32, buf []byte) uint32` - Read from a cartridge ROM
  bus address into buf. Stops at the first address outside the loaded
  ROM and returns the number of bytes actually read.
- `WriteROM(addr uint32, data []byte) uint32` - Write data to a
  cartridge ROM bus address. Stops at the first address outside the
  loaded ROM and returns the number of bytes actually written.

### DiscReader

A streaming reader over a CD/disc image, passed to `DiscDrive` by
disc-based cores. Every signature uses only stdlib types, so a concrete
reader satisfies it structurally without importing this package.

- `ReadSector(lba int) ([]byte, error)` - Raw 2352-byte sector at the LBA.
- `NumTracks() int` - Number of tracks on the disc.
- `Track(i int) (number int, typ string, frames int, pregap int, startLBA int, control uint8)`
  - TOC fields for track index i in [0, NumTracks).
- `Close() error` - Release the underlying resources.

### DiscIdentifier (optional)

An optional interface a `CoreFactory` may implement so the UI can derive a
disc's identifying information without instantiating an emulator. Used to
group multi-disc games and resolve metadata for disc-based systems.

- `DiscInfo(disc DiscReader) (info DiscInfo, ok bool)` - The disc's derived
  information and true when it can be read.

`DiscInfo` carries only disc-derived facts; it has no knowledge of any
external catalog serial conventions.

| Field | Type | Description |
|-------|------|-------------|
| `ProductNumber` | `string` | The disc's product number; identical across a game's discs, so also used as the library/grouping key. |
| `DiscNumber` | `int` | 1-based position of this disc within the game. |
| `DiscTotal` | `int` | Total number of discs the game spans. |
| `Title` | `string` | On-disc game title, used as a display-name fallback. |

### CartridgeIdentifier (optional)

An optional interface a `CoreFactory` may implement so the UI can derive a
cartridge's identifying information from its ROM data without
instantiating an emulator. Used to key cartridge games and resolve
metadata by product number instead of a whole-file CRC32.

- `CartridgeInfo(rom []byte) (info CartridgeInfo, ok bool)` - The
  cartridge's derived information and true when it can be read.

`CartridgeInfo` carries only values read from the ROM. Making the product
number safe for use in file paths is the UI's job.

| Field | Type | Description |
|-------|------|-------------|
| `ProductNumber` | `string` | The cartridge's product number (serial) from the ROM header; used as the library and metadata key. |

## Types

### Timing

Frame rate and scanline configuration returned by `Emulator.GetTiming()`.

| Field | Type | Description |
|---|---|---|
| `FPS` | `int` | Frames per second |
| `Scanlines` | `int` | Scanlines per frame |

CPU clocks are core-internal and not exposed through this type.

### Button

Describes a system-specific button for input mapping.

| Field | Type | Description |
|---|---|---|
| `Name` | `string` | Display name (e.g. "A", "Start") |
| `ID` | `int` | Bit position in the uint32 bitmask |

D-pad directions always occupy bits 0-3 via the constants `ButtonUp`,
`ButtonDown`, `ButtonLeft`, and `ButtonRight`. System-specific buttons
start at bit 4.

### CoreOption

Describes a configurable core setting for use in settings menus.

| Field | Type | Description |
|---|---|---|
| `Key` | `string` | Unique identifier passed to `SetOption` |
| `Label` | `string` | UI display name |
| `Description` | `string` | Help text |
| `Type` | `CoreOptionType` | `CoreOptionBool`, `CoreOptionSelect`, or `CoreOptionRange` |
| `Default` | `string` | Default value |
| `Values` | `[]string` | Choices (Select type only) |
| `Min` | `int` | Minimum (Range type only) |
| `Max` | `int` | Maximum (Range type only) |
| `Step` | `int` | Step size (Range type only) |
| `Category` | `CoreOptionCategory` | Settings section: `CoreOptionCategoryAudio`, `CoreOptionCategoryVideo`, `CoreOptionCategoryInput`, `CoreOptionCategoryCore` |
| `Group` | `string` | Heading the option is listed under within its section; empty for none |
| `PerGame` | `bool` | Whether the option can be overridden per game |

### SystemInfo

Facts about the core returned by `CoreFactory.SystemInfo()`. The UI uses
this to configure display, input, audio, and settings. What belongs to the
application built around the core (its name, data directory, content, and
download sources) is not part of the core and is supplied to the UI
separately.

| Field | Type | Description |
|---|---|---|
| `ConsoleName` | `string` | The console the core emulates (e.g. "Sega Genesis") |
| `Extensions` | `[]string` | Supported ROM file extensions |
| `ScreenWidth` | `int` | Native frame width the UI assumes before the first frame; a hint for the initial window and any preallocation, not a bound |
| `ScreenHeight` | `int` | Native frame height the UI assumes before the first frame; a hint, not a bound. Each frame's size comes from `GetFramebufferStride` and `GetActiveHeight` and may exceed both hints |
| `AspectRatio` | `float64` | Display aspect ratio |
| `SampleRate` | `int` | Audio sample rate in Hz |
| `Buttons` | `[]Button` | System-specific buttons |
| `Players` | `int` | Number of supported players |
| `CoreOptions` | `[]CoreOption` | Configurable core settings |
| `CoreName` | `string` | Core implementation name |
| `CoreVersion` | `string` | Core version string |
| `Disc` | `bool` | True if content is a disc image (provided via `DiscDrive`), false for a cartridge (`CartridgeSlot`) |
| `Analog` | `AnalogInfo` | Analog input the core accepts: `Sticks` (0-2) and `Triggers` (button bit IDs that also carry an analog value, at most `MaxAnalogTriggers`). Zero for none |

## Implementing a Core

A core implementation consists of two parts:

1. A factory that implements `CoreFactory` to provide system metadata and
   create emulator instances.
2. An emulator struct that implements `Emulator` and whichever optional
   interfaces the core supports.

Optional interfaces are detected at runtime via type assertion, so cores
only need to implement what they support.
