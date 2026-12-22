// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/user-none/eblitui/desktop/region"
)

// ConfigData is the application configuration stored in config.json. The
// live configuration is a Config; ConfigData values returned by
// Config.Values are copies.
type ConfigData struct {
	Version           int                     `json:"version"`
	Theme             string                  `json:"theme"` // Theme name: "Default", "Dark", "Light", "Retro"
	Video             VideoConfig             `json:"video"`
	Audio             AudioConfig             `json:"audio"`
	Window            WindowConfig            `json:"window"`
	Library           LibraryView             `json:"library"`
	Shaders           ShaderConfig            `json:"shaders"`
	Rewind            RewindConfig            `json:"rewind"`
	Input             InputConfig             `json:"input"`
	CoreOptions       map[string]string       `json:"coreOptions,omitempty"`
	BIOS              map[string]BIOSConfig   `json:"bios,omitempty"`
	RetroAchievements RetroAchievementsConfig `json:"retroAchievements"`
	Updates           UpdatesConfig           `json:"updates"`
}

// BIOSConfig stores the user's BIOS configuration for one BIOSOption.
type BIOSConfig struct {
	Active string            `json:"active,omitempty"` // Active variant label, empty = none
	Files  map[string]string `json:"files,omitempty"`  // variant label -> file path
}

// InputConfig contains input binding overrides and controller configuration.
// Empty/nil maps mean "use adaptor defaults." Only user overrides are stored.
type InputConfig struct {
	P1Keyboard  map[string]string   `json:"p1Keyboard,omitempty"`  // button name -> key name override
	Profiles    []ControllerProfile `json:"profiles,omitempty"`    // named controller mappings, in creation order
	Players     []PlayerConfig      `json:"players,omitempty"`     // player slot -> profile assignment
	PadMappings map[string]string   `json:"padMappings,omitempty"` // SDL GUID -> generated standard-layout mapping line
}

// ControllerProfile is a named controller button mapping for a controller
// model. The model is identified by SDLID+Controller; multiple profiles can
// exist for the same model (e.g. third-party pads reported as the same
// device). ID is immutable and referenced by PlayerConfig; Name is the
// user-editable display name, unique per model.
type ControllerProfile struct {
	ID          string            `json:"id"`
	SDLID       string            `json:"sdlId"`
	Controller  string            `json:"controller"`
	Name        string            `json:"name"`
	RumbleScale float64           `json:"rumbleScale"`        // intensity multiplier 0.0-3.0 in 0.05 steps, 0=off
	Sticks      string            `json:"sticks"`             // what the sticks are used for: SticksDpad, SticksLeft or SticksLeftRight
	Bindings    map[string]string `json:"bindings,omitempty"` // button name -> pad button name override
}

// Profile Sticks values. SticksDpad, the default, uses the left stick as
// the d-pad. SticksLeft sends the left stick as analog, and
// SticksLeftRight sends both sticks as analog, to a core that accepts
// analog input.
const (
	SticksDpad      = "dpad"
	SticksLeft      = "left"
	SticksLeftRight = "left_right"
)

// ValidSticks reports whether s is a Sticks value a profile may hold. An
// empty value is accepted and acts as SticksDpad.
func ValidSticks(s string) bool {
	switch s {
	case "", SticksDpad, SticksLeft, SticksLeftRight:
		return true
	}
	return false
}

// LeftStickAnalog reports whether the profile sends the left stick as
// analog. Any value other than SticksLeft or SticksLeftRight acts as
// SticksDpad.
func (p *ControllerProfile) LeftStickAnalog() bool {
	return p.Sticks == SticksLeft || p.Sticks == SticksLeftRight
}

// RightStickAnalog reports whether the profile sends the right stick as
// analog.
func (p *ControllerProfile) RightStickAnalog() bool {
	return p.Sticks == SticksLeftRight
}

// PlayerConfig holds the controller assignment for one player slot.
// An empty Profile means no controller is assigned to that player.
type PlayerConfig struct {
	Profile string `json:"profile,omitempty"` // ControllerProfile.ID
}

// DefaultRumbleScale is the rumble intensity assigned to new profiles.
const DefaultRumbleScale = 1.0

// UnmarshalJSON decodes a profile with RumbleScale and Sticks pre-set to
// their defaults, so a profile saved without the keys loads at the
// default intensity instead of 0 (off) and with the left stick as the
// d-pad. An explicit 0 rumble scale in the file is preserved.
func (p *ControllerProfile) UnmarshalJSON(data []byte) error {
	type profileAlias ControllerProfile
	a := profileAlias{RumbleScale: DefaultRumbleScale, Sticks: SticksDpad}
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*p = ControllerProfile(a)
	return nil
}

// MatchesPad reports whether this profile's controller model matches the
// given pad identity (SDL ID and name).
func (p *ControllerProfile) MatchesPad(sdlID, name string) bool {
	return p.SDLID == sdlID && p.Controller == name
}

// ValidPadMapping reports whether guid and line form a well-formed pad
// mapping entry: the GUID is 32 lowercase hex characters, the line starts
// with the GUID, and the line is a single line.
func ValidPadMapping(guid, line string) bool {
	if len(guid) != 32 {
		return false
	}
	for _, c := range guid {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	if !strings.HasPrefix(line, guid+",") {
		return false
	}
	return !strings.ContainsAny(line, "\n\r")
}

// ProfileByID returns the profile with the given ID, or nil if not found.
func (c *InputConfig) ProfileByID(id string) *ControllerProfile {
	if id == "" {
		return nil
	}
	for i := range c.Profiles {
		if c.Profiles[i].ID == id {
			return &c.Profiles[i]
		}
	}
	return nil
}

// PlayerProfile returns the profile assigned to the given player slot,
// or nil if the slot is unassigned or the reference is dangling.
func (c *InputConfig) PlayerProfile(player int) *ControllerProfile {
	if player < 0 || player >= len(c.Players) {
		return nil
	}
	return c.ProfileByID(c.Players[player].Profile)
}

// PlayerRumbleScale returns the rumble intensity for the given player slot
// from the assigned profile, or 0 (off) when the slot has no profile.
func (c *InputConfig) PlayerRumbleScale(player int) float64 {
	prof := c.PlayerProfile(player)
	if prof == nil {
		return 0
	}
	return prof.RumbleScale
}

// RumbleEnabled reports whether any player slot has a profile with a
// non-zero rumble intensity.
func (c *InputConfig) RumbleEnabled() bool {
	for i := range c.Players {
		if c.PlayerRumbleScale(i) > 0 {
			return true
		}
	}
	return false
}

// NewProfileID returns a random 8-hex-char profile ID unique within this
// input config.
func (c *InputConfig) NewProfileID() string {
	for {
		var b [4]byte
		rand.Read(b[:])
		id := hex.EncodeToString(b[:])
		if c.ProfileByID(id) == nil {
			return id
		}
	}
}

// RetroAchievementsConfig contains RetroAchievements integration settings
type RetroAchievementsConfig struct {
	Enabled          bool   `json:"enabled"`
	EncoreMode       bool   `json:"encoreMode"`       // Allow re-triggering unlocked achievements
	UnlockSound      bool   `json:"unlockSound"`      // Play sound on achievement unlock
	ShowNotification bool   `json:"showNotification"` // Show popup notification on achievement unlock
	AutoScreenshot   bool   `json:"autoScreenshot"`   // Take screenshot on achievement unlock
	SpectatorMode    bool   `json:"spectatorMode"`    // Watch achievements without submitting unlocks
	Username         string `json:"username,omitempty"`
	Token            string `json:"token,omitempty"` // Auth token (password is never stored)
}

// VideoConfig contains video-related settings
type VideoConfig struct {
	AspectRatio string `json:"aspectRatio"`
}

// ValidAspectRatios lists the allowed aspect ratio mode values
var ValidAspectRatios = []string{"dar", "4:3", "1:1", "stretch"}

// AspectRatioDisplayName returns a user-facing label for the given mode.
func AspectRatioDisplayName(mode string) string {
	switch mode {
	case "dar":
		return "Standard (DAR)"
	case "4:3":
		return "4:3"
	case "1:1":
		return "1:1 (PAR)"
	case "stretch":
		return "Stretch"
	default:
		return "Standard (DAR)"
	}
}

// ShaderConfig contains shader effect settings
type ShaderConfig struct {
	UIShaders   []string `json:"uiShaders"`   // Ordered list of shader IDs for UI context
	GameShaders []string `json:"gameShaders"` // Ordered list of shader IDs for Game context
}

// RewindConfig contains rewind feature settings
type RewindConfig struct {
	Enabled      bool `json:"enabled"`      // Default: false (off due to RAM usage)
	BufferSizeMB int  `json:"bufferSizeMB"` // Default: 40
	FrameStep    int  `json:"frameStep"`    // Default: 1 (capture every frame)
}

// UpdatesConfig contains update check settings
type UpdatesConfig struct {
	AutoCheck bool `json:"autoCheck"` // Check for updates at startup (default: true)
}

// AudioConfig contains audio-related settings
type AudioConfig struct {
	Volume          float64 `json:"volume"`
	Muted           bool    `json:"muted"`
	FastForwardMute bool    `json:"fastForwardMute"` // Mute audio during fast-forward (default: true)
}

// WindowConfig contains window position and size
type WindowConfig struct {
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	X          *int `json:"x,omitempty"` // nil = OS decides position
	Y          *int `json:"y,omitempty"`
	Fullscreen bool `json:"fullscreen"`
}

// LibraryView contains library display preferences
type LibraryView struct {
	ViewMode        string `json:"viewMode"`        // "icon" or "list"
	SortBy          string `json:"sortBy"`          // "title", "lastPlayed", "playTime"
	FavoritesFilter bool   `json:"favoritesFilter"` // Show only favorites
	ArtworkDownload string `json:"artworkDownload"` // which artwork a scan downloads: one of ValidArtworkDownloads
	BoxArtRegion    string `json:"boxArtRegion"`    // region whose artwork is shown first for a game released in more than one region: one of region.All
}

// Artwork download settings: which images a library scan downloads. They
// only limit downloads; artwork already on disk is kept and shown.
const (
	ArtworkDownloadAll    = "all"    // the covers, discs, carts, flyers and posters
	ArtworkDownloadFront  = "front"  // the front cover
	ArtworkDownloadCovers = "covers" // the front and back covers
	ArtworkDownloadNone   = "none"   // nothing
)

// ValidArtworkDownloads lists the artwork download settings in the order
// they are offered
var ValidArtworkDownloads = []string{ArtworkDownloadAll, ArtworkDownloadFront, ArtworkDownloadCovers, ArtworkDownloadNone}

// ArtworkDownloadDisplayName returns a user-facing label for an artwork
// download setting
func ArtworkDownloadDisplayName(setting string) string {
	switch setting {
	case ArtworkDownloadNone:
		return "None"
	case ArtworkDownloadFront:
		return "Front Cover"
	case ArtworkDownloadCovers:
		return "Both Covers"
	default:
		return "All Artwork"
	}
}

// ScanDirectory represents a directory to scan for ROMs
type ScanDirectory struct {
	Path      string `json:"path"`
	Recursive bool   `json:"recursive"`
}

// GameEntry represents a single game in the library. It holds the game's
// identity, file locations, and user data. Descriptive metadata such as
// the title comes from the core's metadata provider, not the library.
type GameEntry struct {
	GameID          string `json:"gameId"`          // Library key: product number for discs and for cartridges whose core identifies them, else CRC32 hex
	Favorite        bool   `json:"favorite"`        // User marked as favorite
	PlayTimeSeconds int64  `json:"playTimeSeconds"` // Total play time
	LastPlayed      int64  `json:"lastPlayed"`      // Unix timestamp
	Added           int64  `json:"added"`           // Unix timestamp when added to library

	// Carts lists the cartridge files of the game, one per ROM file found
	// with the game key (one entry even for a single-file game), ordered
	// by file name. Empty for a game with no cartridge.
	Carts []GameCart `json:"carts,omitempty"`
	// SelectedCart is the 0-based slice index into Carts to launch.
	// Persisted so the chosen file is remembered. Ignored when Carts is
	// empty.
	SelectedCart int `json:"selectedCart,omitempty"`

	// Discs lists the discs of a disc-based game (one entry even for a
	// single-disc game), ordered by Index. Empty for a game with no disc.
	Discs []GameDisc `json:"discs,omitempty"`
	// SelectedDisc is the 0-based slice index into Discs to launch.
	// Persisted so the chosen disc is remembered. Ignored when Discs is
	// empty.
	SelectedDisc int `json:"selectedDisc,omitempty"`
}

// RemovedGames represents the games removed from the library, stored in
// removed.json. Each entry keeps its user data without its files so a
// scan that finds the game again restores it.
type RemovedGames struct {
	Version int                   `json:"version"`
	Games   map[string]*GameEntry `json:"games"` // Library key -> entry without Carts, Discs, and Added
}

// UpdateState is the update check state stored in update/update.json.
type UpdateState struct {
	Version        int    `json:"version"`
	LastCheck      int64  `json:"lastCheck"`      // Unix time of the last check, 0 = never
	IgnoredVersion string `json:"ignoredVersion"` // Version the update bar is not shown for
}

// GameCart is one cartridge file of a game. Files sharing a game key are
// alternatives, such as revisions, compilation builds and prototypes, so
// a cart has no index.
type GameCart struct {
	File  string `json:"file"`            // Path to the ROM or archive on disk
	ID    string `json:"id,omitempty"`    // Game ID the file carries; differs from the entry key for a grouped build
	CRC32 string `json:"crc32,omitempty"` // Whole-file CRC-32 (lower case hex); places a file whose ID Grouping.CRCTargets lists and finds its release in the metadata
}

// Name returns the cart's display name: its file name without the
// extension. The whole name is used because files sharing a game key can
// be different games, such as prototypes of a sequel.
func (c GameCart) Name() string {
	name := filepath.Base(c.File)
	return strings.TrimSuffix(name, filepath.Ext(name))
}

// GameDisc is one disc of a multi-disc disc-based game.
type GameDisc struct {
	Index int    `json:"index"`        // 0-based disc index (DiscNumber-1)
	File  string `json:"file"`         // Path to this disc's image on disk
	Name  string `json:"name"`         // Per-disc display name
	ID    string `json:"id,omitempty"` // Game ID the disc carries; differs from the entry key for a grouped build
	// CRC32 is the CRC-32 (lower case hex) of the disc's data: every
	// track's raw sectors in track order, the whole disc as one image. It
	// places a disc whose ID Grouping.CRCTargets lists and finds the disc's
	// release in the metadata. A scan takes it once, for a file without
	// one; a file that has one is not read again.
	CRC32 string `json:"crc32,omitempty"`
}

// defaultConfigData returns the default configuration values.
func defaultConfigData() ConfigData {
	return ConfigData{
		Version: configVersion,
		Theme:   "Default",
		Video: VideoConfig{
			AspectRatio: "dar",
		},
		Audio: AudioConfig{
			Volume:          1.0,
			Muted:           false,
			FastForwardMute: true,
		},
		Window: WindowConfig{
			Width:  900,
			Height: 650,
			X:      nil,
			Y:      nil,
		},
		Library: LibraryView{
			ViewMode:        "icon",
			SortBy:          "title",
			FavoritesFilter: false,
			ArtworkDownload: ArtworkDownloadAll,
			BoxArtRegion:    region.US,
		},
		Shaders: ShaderConfig{
			UIShaders:   []string{},
			GameShaders: []string{},
		},
		Rewind: RewindConfig{
			Enabled:      false,
			BufferSizeMB: 40,
			FrameStep:    1,
		},
		RetroAchievements: RetroAchievementsConfig{
			Enabled:          false,
			EncoreMode:       false,
			UnlockSound:      true, // Default ON
			ShowNotification: true, // Default ON
			AutoScreenshot:   true, // Default ON
		},
		Updates: UpdatesConfig{
			AutoCheck: true,
		},
	}
}
