# eblitui-desktop

Full-featured desktop application UI for eblitui emulator cores. Built
on [Ebiten](https://ebitengine.org) and
[ebitenui](https://github.com/ebitenui/ebitenui), it provides a
complete desktop experience with a game library, settings, shader
effects, save states, rewind, cheats, RetroAchievements, and gamepad
navigation.

## Usage

```go
package main

import (
    "log"

    "github.com/user-none/eblitui/coreif"
    "github.com/user-none/eblitui/desktop"
)

func main() {
    var factory coreif.CoreFactory = myFactory()
    emu := desktop.Emulator{
        Name:        "myemu",
        Version:     "1.0.0",
        DataDirName: "myemu",
    }
    if err := desktop.Run(factory, emu); err != nil {
        log.Fatal(err)
    }
}
```

`Run` is the single entry point. It initializes storage, configures the
Ebiten window, and starts the application loop. The `CoreFactory`
supplies the core: the emulation and the facts about it in
`coreif.SystemInfo`. The `Emulator` describes the application built
around the core:

| Field | Description |
|---|---|
| `Name`, `Version` | Window title, About, and the RetroAchievements client name |
| `DataDirName` | Data directory name (see Data Storage) |
| `Icon` | PNG, JPEG, or WebP icon for the window and About |
| `RetroAchievementsConsoleID` | The console's RetroAchievements ID; 0 turns achievements off |
| `CheatFormat` | The `cheats` system whose code formats the emulator's cheats use (e.g. `"saturn"`, `"mega drive"`); empty turns cheats off |
| `Update` | Where releases are published, the running version, and the update signing public keys (`algorithm:base64`); nil or no keys turns update checks off |
| `Artwork` | The artwork site's HTTPS base URL and the public keys (`algorithm:base64`) trusted to sign its index; nil turns artwork downloads off |
| `Metadata` | `fs.FS` of game metadata, one `<game key>.json` per title (`content.GameMetadata`), read once at startup; nil shows file names only |
| `Cheats` | `fs.FS` of database cheats, one `<game key>.json` per game (`content.GameCheats`); nil offers custom cheats only |
| `Rumble` | `fs.FS` of .erumble rumble files, one `<game key>.erumble` per game; nil turns rumble off |


## Application States

The app is a state machine that transitions between screens:

| State | Screen | Description |
|---|---|---|
| `StateLibrary` | Library | Game grid/list with artwork, search, and sorting |
| `StateDetail` | Detail | Box art over the page sidebar: Overview (game info, discs, achievement progress), Artwork (covers, discs, flyers and posters on disk), Cheats, Settings, and Screenshots |
| `StateSettings` | Settings | Tabbed configuration (Library, Appearance, Video, Audio, Rewind, RetroAchievements) |
| `StateScanProgress` | Scan Progress | ROM scanning with discovery and artwork phases |
| `StateError` | Error | Startup error handling (corrupted config recovery) |
| `StatePlaying` | Gameplay | Active emulation with pause menu overlay |
| `StateFilePicker` | File Picker | Full-screen file and folder selection |


## Features

### Game Library

- Scan directories for ROMs, keyed by the product number for disc games
    and cartridges if they have product numbers. Otherwise, cartridges by
    CRC32.
- Every file with the same key belongs to one library entry: the discs of
    a disc game, or the cartridge files of a cartridge game (such as
    revisions, compilation builds, and prototypes that share a product
    number). The detail Overview page lists them when there is more than
    one, and the selected disc or cartridge file is the one launched and
    remembered.
- Files with another product number join a game's entry when the
  metadata groups that number into the game: a pre-production build with
  its own ID (`builds` entry with `id_use` "own"), or a revision released
  under its own ID (`releases` entry with an `id`). Each row keeps the
  game ID its file carries. Grouping comes only from the metadata; file
  names are never used to group. Files whose ID is shared with other
  games or is a placeholder stay in the entry of that ID.
- An entry's files are listed most likely to be played first: retail
  before builds (demo, sample, beta, alpha, proto), then by region (USA,
  Europe, Japan), then revisions oldest first, then by name or disc
  number. A grouped file takes its build type, region and revision from
  the metadata; any other file from the tags in its name, as a best
  effort. The top file is selected for a game without a selection; a
  selection stays on its file when the list is reordered.
- Saves and save states are kept per file, under the game ID the file
  carries, so a grouped build or revision has its own saves. Per-game
  settings (including cheats) and screenshots belong to the entry and are
  shared by all its files; enabled cheats apply to whichever file is
  launched.
- A scan only adds files to entries; it never removes an entry or a file.
  Clean Library removes files that no longer exist, and a file listed in
  an entry it no longer belongs in by the current metadata (such as after
  a metadata update groups it into another game); an entry left with no
  file has its play time, last played time and favorite merged into the
  entry that holds the file.
- A version 3 library is upgraded to version 4 at startup on an
  "Upgrading library" screen: the scan folders are scanned again into a
  new library, each row's CRC-32 (cartridge) or game ID (disc) is looked
  up in the version 3 library and removed games to carry favorites, play
  time, last played, added time and the selected file, and the saves,
  states, screenshots, settings and artwork on disk are moved to their
  version 4 places. Artwork is kept when its size and CRC-32 match an
  image in the artwork index. Files the new library does not use and
  removed.json are deleted. library.json is written last, so a cancelled
  or interrupted upgrade runs again on the next launch.
- Game metadata (title, region, developer, and more) from the emulator's
  `Metadata` source, looked up when shown; the library stores none of it,
  and a game without metadata shows its file name. A game whose files are
  all grouped builds shows their build type after its title ("Comix Zone
  (Beta)").
- The detail Overview page lists a game's versions (each with its
  variants and regions) and its pre-production builds (label and date).
  A build whose file is in another entry is marked: "(in <game>)" for a
  build carrying another game's ID, "(shared ID)", "(no ID)", or
  "(separate entry)" for a build from a region the game was not released
  in. "Also Contains" names the other products whose files carry the
  game's ID.
- The detail Overview page shows the Game ID: the metadata serial, or for
  a game without one its library key when that key is a product number
  (disc games, and cartridges the core identifies). A CRC32 key is not
  shown.
- Artwork downloaded during library scans from the emulator's artwork site
  (`Emulator.Artwork`): the site's `index-v2.json` lists each game's
  images by game key (front and back covers, discs, carts, flyers,
  posters) with the values that tell images of one type apart (disc
  number, region, label, variant letter), and their size, CRC-32, and
  SHA-256. A label marks an alternative image of a type and region, such
  as a not-for-sale box. The index is used only when `index-v2.sig` holds
  a valid signature by one of the artwork `Keys`; otherwise no artwork is
  downloaded. A scan downloads the images that are missing or whose size
  or CRC-32 differs from the index, and keeps a download only when its
  size and SHA-256 match. The Library setting "Artwork Download" limits
  which images a scan downloads (all artwork, front cover, both covers, or
  none); with none the index is not fetched. It never removes artwork
  already on disk. Images are stored under names built from the index
  values, such as `disc_2_eu.webp`, `boxart_jp_seganet.webp` or
  `flyer_b.webp`. Images larger than 4096x4096 are not decoded
- The library and the detail sidebar show the front cover without a
  label: the preferred region's first, then USA, Europe, Japan, any other
  region, and one without a region. A labeled front is shown only when
  the game has no other front. The detail Artwork page shows every image
  on disk, in order front and back, discs, carts, flyers, posters, by
  region (images without a label before labeled ones), disc number and
  variant, with the region's name and the label's caption
- Grid (icon) and list view modes
- Sort by title, last played, or play time
- Favorites filter
- Title filter bar: `/` opens it; its X, Esc or controller B closes it
  and clears the filter

### Gameplay

- Dedicated emulation goroutine with audio-driven timing (ADT)
- Double-buffered framebuffer for thread-safe rendering
- Aspect-ratio-correct scaling with optional display cropping
- Keyboard input: WASD for D-pad, JKL/UIO for buttons
- Gamepad input: standard layout with 2-player support
- Analog stick and trigger input for cores that accept it
- Gamepad rumble/haptic feedback via .erumble rumble files
- Pause menu, a window over the game with tabs: Game (resume, return to
  library, exit, reset), Save States, Discs, Achievements, and Cheats
- Reset presses the console's reset button. It takes a second press to
  confirm, and is shown for a core that implements `coreif.Resetter`
- A pause menu tab is shown only when the running game has something for
  it: a core with save states, another disc of the game, loaded
  achievements, and button codes or passwords
- Play time tracking per game

### Changing Discs

- The pause menu's Discs tab changes the disc while the game runs, as the
  user does on the console. A disc takes a second press to confirm
- The core has the drive open for a moment. A notification says so, and
  nothing can be rewound until the disc is in
- Some games go on with the new disc and some restart, as on the console
- The new disc becomes the game's selected disc, and the save state slots and
  the resume state are the new disc's. Rewind starts again
- The tab lists the other discs of the running disc's release, so of the same
  regions and version, one file for each disc. It is not shown for a game with
  one disc. Discs the metadata does not have are told apart by game ID and disc
  number. Discs added before the library stored CRC-32s may need a scan first
- Achievements go on with the new disc and are not reset

Requires the core to implement `coreif.DiscDrive`, as every disc core does.

### Save States

- 10 save slots per game, chosen, saved and loaded with keys or on the
  pause menu's Save States tab
- Auto-save on exit, auto-resume on launch
- SRAM battery save persistence
- Resume state (separate from manual slots)

### Rewind

- Configurable buffer size and frame step
- Hold-to-rewind with acceleration curve
- Requires `SaveStater` interface from the core

### Fast Forward

- 1x / 2x / 3x speed toggle
- Audio averaging for downsampled playback
- Optional mute during fast forward

### Analog Input

Each controller profile has a Sticks setting: Left stick as D-pad (the
default), Left analog, or Left + Right analog. It is shown only for a core
that declares analog sticks (`SystemInfo.Analog`), and Left + Right analog
only for a core with 2 sticks. Analog input is sent only to a core that
implements `coreif.AnalogInputReceiver`.

- Left stick as D-pad: the left stick presses the buttons the D-pad is
  bound to, as for any core. Controllers whose D-pad is reported as the
  left stick need this setting.
- Left analog / Left + Right analog: the stick values are sent to the
  core through `SetAnalog`, along with the buttons the left stick presses
  through the D-pad bindings, and the analog values of the core's trigger
  buttons. The core decides per game whether to use the stick as analog
  or as the D-pad.

A core without analog input always gets the left stick as the D-pad.

### Rumble

Gamepad rumble support using .erumble rumble files (see the `rumble`
module), supplied by the emulator's `Rumble` source and looked up by the
game's library entry key when a game starts. One file covers a game: its
variants name the builds it supports, and the variant for the launched
file's game ID, CRC-32 and disc number is bound. A build that matches no
variant gets no rumble. Rumble applies only to builds of the finished
game sold at retail or given away (not for sale), and to files the
metadata does not list, such as translations. Rumble needs the core to
expose memory.

Rumble files define memory addresses to monitor and the conditions that
trigger haptic feedback. The rumble engine evaluates these conditions
each frame and drives the gamepad motors.

Rumble intensity is set per controller profile as a multiplier from 0
(off) to 3x in 0.05 steps. The authored motor levels are multiplied by
it and clamped to the gamepad maximum.

Requires the core to implement `coreif.Memory`.

**Note**
The number of games with rumble support is severely limited. Very few games
have rumble files and the number of events that trigger a rumble is also
sparse. The intensity and duration of rumble can be inconsistent between games.

### Cheats

The detail screen's Cheats page lists a game's cheats with an On/Off
toggle each, with the format of each cheat's codes (such as "Game Genie")
next to its code. RAM cheats are applied between emulated frames through
the core's memory interface. ROM cheats, such as Game Genie codes, are
written once through `coreif.GameROM` after `CartridgeSlot.SetRom` and before `Start`,
so they are in place when the game starts.

Database cheats come from the emulator's `Cheats` source, looked up by
the game's ID: a name and a code string per cheat, decoded the same way
as custom cheats. Cheats whose code cannot be decoded or converted to the
core's memory byte order, or that need ROM access the core does not
have, are hidden. The master code is not listed. It is applied only when
the source marks it required (`master_code_required`), and then only
when an enabled cheat changes ROM, for games that reject a changed ROM
without it; the Cheats page then notes that it is applied. Every cheat
starts off.

Custom cheats are added on the Cheats page with a name and a code
string. Codes can be pasted with several codes separated by spaces, "+",
or new lines. The format of each code is detected from the code itself.
Mega Drive codes are stored and shown in the form they are written in,
whatever separators and case they were entered with: Game Genie as
`XXXX-XXXX` and Pro Action Replay as `AAAAAA:VVVV`, separated by spaces.
Duplicate codes are rejected, and a custom cheat whose code no longer
parses, or that needs ROM access the core does not have, shows why in
place of its code.

A cheat file can also hold what the game itself accepts: button codes in
`buttons` (`content.ButtonSet`) and passwords in `passwords`
(`content.PasswordSet`). They are shown for the player to enter by hand;
nothing applies them. Each set lists the builds it is for, with the same
ID and CRC-32 filter as the database cheats. When the selected file has
any, the Cheats page gets tabs: Cheat Codes, the cheats above, and Button
Codes and Passwords for those that have entries. The pause menu's Cheats
tab lists both for the file being run.

Cheat support is available when the core implements `coreif.Memory` and
the emulator's `CheatFormat` names a system the `cheats` package knows:

| `CheatFormat` | Code formats |
|---|---|
| `"saturn"` | Action Replay |
| `"mega drive"` | Game Genie (needs `coreif.GameROM`), Pro Action Replay (RAM, and ROM with `coreif.GameROM`) |

### Per-Game Settings

The detail screen's Settings page overrides global settings for one game.
It lists the core options the core marks `PerGame` (Bool and Select
options) under the name of the settings page each is on, and the
preprocessing shader effects under Video. Each setting cycles through
Inherit, which uses the global setting, then the setting's values. Reset
All to Global removes every override of the game.

Overrides are stored in the game's settings file and apply when the game
launches.

### Shader Effects

Shader effects can be enabled independently for the UI and gameplay
contexts. Multiple shaders can be active simultaneously and are applied
in weight-based order.

Preprocessing effects:
- **xBR** - Pixel art edge smoothing
- **Phosphor Persistence** - CRT phosphor decay ghosting

Post-processing shaders:
- **CRT** - Curved screen with RGB separation and vignette
- **Scanlines** - Horizontal scanline effect
- **Phosphor Glow** - Bright pixel bloom
- **LCD Grid** - Visible pixel grid with RGB subpixels
- **Color Bleed** - Composite video color bleeding
- **Dot Matrix** - Circular CRT phosphor dots
- **NTSC** - NTSC composite signal artifacts
- **Rainbow** - Rainbow banding interference
- **Gamma** - Gamma correction
- **Halation** - CRT internal light scattering
- **RF Noise** - RF signal noise
- **Rolling Band** - CRT rolling band interference
- **VHS** - VHS tape distortion
- **Interlace** - Interlaced display simulation
- **Horizontal Soften** - Horizontal blur
- **Vertical Blur** - Vertical blur
- **Monochrome** - Grayscale conversion
- **Sepia** - Sepia tone

Shaders are written in Ebiten's Kage shading language.

### RetroAchievements

- Login with RetroAchievements account
- Achievement tracking and unlock notifications with sound
- Badge and image caching
- Auto-screenshot on achievement unlock
- Encore mode (re-trigger unlocked achievements)
- Spectator mode (track without submitting)
- Achievement list on the pause menu, which Tab opens and closes
- Per-game and library-wide progress tracking

Requires the core to implement `coreif.Memory`.

### Themes

Supports a variety of built-in themes. The UI, font included, scales with
the window size so it stays readable from a desktop window up to a TV.

### Settings

Organized in tabbed sections:

- **Library** - Add/remove folders, scan, clean missing games
- **Appearance** - Theme
- **Video** - Shader effects for UI and gameplay
- **Audio** - Volume, mute, fast-forward mute
- **Input** - Button bindings, rumble level, analog sticks
- **Rewind** - Enable/disable, buffer size, frame step
- **RetroAchievements** - Login, notification preferences, modes


## Data Storage

Application data is stored per-emulator using `Emulator.DataDirName`:

| Platform | Path |
|---|---|
| macOS | `~/Library/Application Support/<DataDirName>/` |
| Linux | `~/.local/share/<DataDirName>/` (or `$XDG_DATA_HOME`) |
| Windows | `%APPDATA%/<DataDirName>/` |

Directory structure:

```
<DataDirName>/
    config.json      - Application settings
    library.json     - Game library and scan state
    removed.json     - User data of games removed from the library
    gamesettings/    - Per-game settings (save state slot, cheat choices, setting overrides)
    artwork/         - Game artwork images, a directory per game (<type>[_<disc>][_<region>][_<variant>].webp)
    saves/           - SRAM and save state files
    screenshots/     - Screenshot captures
```

Per-game settings live in one JSON file per game under `gamesettings/`,
with a section per feature. The library file holds no per-game settings;
a version 1 library's save slots are moved there on first load. Library
entries hold a game's ID, files, and user data only; a version 2
library's metadata fields are dropped on first load.

Scanning never removes games. The detail screen offers Remove Disc or
Remove Cartridge when the selected disc's or cartridge's file is missing
and Remove from Library when every file of the game is missing. Clean Library in settings does both for the
whole library. A removed game's entry, without its file locations and
added time, moves to `removed.json`, and a scan that finds the game again
restores its play time, favorite, and other user data. An unreadable
`removed.json` is treated as empty and overwritten on the next removal.

All JSON writes are atomic (write to temp, rename) to prevent
corruption.


## Sub-packages

| Package | Description |
|---|---|
| `screens` | UI screens (library, detail, settings, scan, error, file picker, pause menu) |
| `screens/detail` | Detail screen pages: Overview, Cheats, Settings, and Screenshots |
| `screens/settings` | Settings screen sections |
| `cheats` | Cheat code string decoding into memory operations (standard library only) |
| `gamecheats` | A game's database and custom cheats, shared by the Cheats page and the cheat engine |
| `storage` | Config, library, and per-game settings persistence with validation |
| `widgets` | Shared ebitenui widget builders, the scroll view, sidebar, and multi-line text input |
| `widgets/textedit` | Text, caret, and selection model behind the multi-line text input |
| `shader` | Shader registry, compilation, and effect pipeline |
| `style` | Themes, DPI-aware layout constants, widget builders |
| `types` | Shared interfaces for cross-package use |
| `achievements` | RetroAchievements manager and unlock sounds |
| `filebrowser` | Directory listing, path input parsing and sidebar places for the file picker |
| `scanner` | Background ROM scanning and artwork downloads |
| `artwork` | The artwork index format, which artwork files to download, local artwork listing and captions, and box art lookup |
| `signing` | Signing key parsing and detached signature verification for the update manifest and the artwork index |
| `metadata` | The emulator's game metadata, and title and region resolution |
| `content` | The game metadata and cheat types, and the source interfaces an emulator supplies metadata, cheats, and rumble files through |
| `netutil` | HTTP download helpers |
| `display` | Aspect ratio sizing, scaling, and DPI helpers for the game image |


## Dependencies

Key external dependencies:

- `github.com/hajimehoshi/ebiten/v2` - Game engine and rendering
- `github.com/ebitenui/ebitenui` - UI widget framework
- `github.com/ebitengine/oto/v3` - Audio output
- `github.com/user-none/eblitui/coreif` - Core interfaces
- `github.com/user-none/eblitui/romloader` - ROM loading
- `github.com/user-none/go-rcheevos` - RetroAchievements client
- `golang.design/x/clipboard` - Clipboard access
- `golang.org/x/image` - Font rendering
- `golang.org/x/sys` - Windows drive and known folder lookup for the file picker


## Testing

```
go test ./...
```

Test coverage includes state management, audio buffering, save states,
rewind, turbo, pause menu, search, scanning,
storage validation, shader ordering, themes, rumble engine, cheat
decoding and the cheat engine, the Cheats page, the text edit model, and
game metadata resolution.
