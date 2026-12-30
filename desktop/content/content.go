// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package content defines the per-game data an emulator supplies to the
// desktop UI, game metadata, cheats and rumble files, and reads it from
// the file systems the emulator supplies. Each file is named by the
// game's key, a slug made from its title; the game IDs its files carry,
// the product number read from the disc for disc systems, are in its
// metadata's releases.
//
// The types hold only the fields the desktop reads. An emulator's files
// may carry more, which decoding skips.
package content

import "strings"

// AgeRating is one age rating of a title: the rating system, such as
// "ESRB", and the rating code as printed, such as "K-A".
type AgeRating struct {
	System string `json:"system"`
	Rating string `json:"rating"`
}

// CriticRating is one critic rating of a title: the source, such as "GamePro",
// the region, a metadata region code, whose release it reviewed,
// the scale its scores are out of, and the scores as printed. Combine says
// how several scores without categories are shown, the way the source is
// known: "average" for their average, "total" for their sum, or empty to
// show each score. It does not apply to a single score or to category
// scores.
type CriticRating struct {
	Source  string        `json:"source"`
	Region  string        `json:"region"`
	Scale   float64       `json:"scale"`
	Scores  []CriticScore `json:"scores"`
	Combine string        `json:"combine,omitempty"`
}

// CriticScore is one printed score of a review: a reviewer's score, or a
// category's score for a source that scores categories, such as
// "FunFactor".
type CriticScore struct {
	Category string  `json:"category,omitempty"`
	Score    float64 `json:"score"`
}

// Media is the contents of one cartridge or disc:
//   - CRC32: the cartridge's data, lower case hex.
//   - DiscNumber, Total: the disc. DiscNumber is its number in the
//     product, from 1, as the disc's header gives it unless the header is
//     wrong; pressings of the same disc share it.
//   - Variant: what sets this data apart from the release's other media,
//     such as "Alt" for an alternate dump of the same product or "60 Hz";
//     empty for the release's main data.
type Media struct {
	CRC32      string     `json:"crc32,omitempty"`
	Variant    string     `json:"variant,omitempty"`
	DiscNumber int        `json:"disc_number,omitempty"`
	Total      *DiscTotal `json:"total,omitempty"`
}

// DiscTotal is a whole disc: all its tracks as one image. CRC32 is its
// CRC-32, lower case hex.
type DiscTotal struct {
	CRC32 string `json:"crc32"`
}

// ContentFinal is the content value of the finished game. The other
// content values, what is on a pre-production release's media, are
// BuildContents.
const ContentFinal = "final"

// BuildContents are the pre-production content values, in the order a
// game's files are listed: the one most likely to be played first.
var BuildContents = []string{"demo", "sample", "beta", "alpha", "proto"}

// BuildTypes are the display names of BuildContents, in the same order.
var BuildTypes = []string{"Demo", "Sample", "Beta", "Alpha", "Proto"}

// BuildType returns the display name of a pre-production content value,
// such as "Beta" for "beta", or "" for ContentFinal and unknown values.
func BuildType(content string) string {
	for i, c := range BuildContents {
		if c == content {
			return BuildTypes[i]
		}
	}
	return ""
}

// Distribution values: how a product reached people. A release with no
// distribution is one the sources do not say was distributed.
const (
	DistributionRetail      = "retail"
	DistributionEdition     = "edition"
	DistributionRerelease   = "rerelease"
	DistributionBundle      = "bundle"
	DistributionCompilation = "compilation"
	DistributionChannel     = "channel"
	DistributionNotForSale  = "not_for_sale"
)

// IDUse values: how a pre-production release's ID relates to the title
// listing it.
const (
	// IDUseRetail is one of the title's retail IDs: the release's file is
	// in the title's entry.
	IDUseRetail = "retail"
	// IDUseOwn is an ID only this release's game uses: its file is grouped
	// into the entry of the title listing it.
	IDUseOwn = "own"
	// IDUseReused is another game's ID: a cartridge whose CRC-32 matches the
	// release's media is placed in the title's entry, any other file with
	// the ID stays in that game's entry.
	IDUseReused = "reused"
	// IDUsePlaceholder is an ID shared by unrelated games: the release's
	// file is in the entry of that ID.
	IDUsePlaceholder = "placeholder"
	// IDUseNone means the release's file has no usable ID.
	IDUseNone = "none"
)

// Release is one product of a title: one label, one revision, one set of
// regions:
//   - Label: the product's name as the source writes it, such as
//     "Retail", "Satakore", "Sega Channel", "Beta 2" or "Taikenban".
//   - Content: what is on its media: ContentFinal or one of
//     BuildContents.
//   - Distribution: how it reached people, one of the Distribution
//     values, empty when the sources do not say.
//   - Revision: the version, such as "Original", "Rev A" or "1.002".
//   - ID: the game ID its files carry, empty when they carry none: a
//     product of the finished game (no IDUse), whose files are in the
//     title's entry, or a pre-production release's ID.
//   - IDUse: for a pre-production release, how its ID relates to the
//     title, one of the IDUse values.
//   - Regions: the regions it was released in, metadata region codes;
//     region.World for a product released once for every region.
//   - Titles: its titles where they differ from the title's own (see
//     ReleaseTitle).
//   - Publishers: who published it in each region (see RegionName).
//   - BuildDate (YYYY-MM-DD, or YYYY-MM or YYYY when only part of the
//     date is known).
//   - ReleaseDates: the date the product was released in each of its
//     regions that has a known date (see RegionDate).
//   - DiscCount: the number of discs in the product; empty for
//     cartridges.
//   - Media: the contents of the product's cartridges or discs.
//   - BoxText: the text on the back of its box (see BoxText).
type Release struct {
	Label        string         `json:"label"`
	Content      string         `json:"content"`
	Distribution string         `json:"distribution,omitempty"`
	Revision     string         `json:"revision,omitempty"`
	ID           string         `json:"id,omitempty"`
	IDUse        string         `json:"id_use,omitempty"`
	Regions      []string       `json:"regions,omitempty"`
	Titles       []ReleaseTitle `json:"titles,omitempty"`
	Publishers   []RegionName   `json:"publishers,omitempty"`
	BuildDate    string         `json:"build_date,omitempty"`
	ReleaseDates []RegionDate   `json:"release_dates,omitempty"`
	DiscCount    int            `json:"disc_count,omitempty"`
	Media        []Media        `json:"media,omitempty"`
	BoxText      []BoxText      `json:"box_text,omitempty"`
}

// Disc returns the release's disc whose data has the CRC-32 crc. Its
// DiscNumber is disc when the release does not give it. ok is false when crc
// is empty or the release has no such disc.
func (r Release) Disc(crc string, disc int) (m Media, ok bool) {
	if crc == "" {
		return Media{}, false
	}
	for _, m := range r.Media {
		if m.Total == nil || !strings.EqualFold(m.Total.CRC32, crc) {
			continue
		}
		if m.DiscNumber == 0 {
			m.DiscNumber = disc
		}
		return m, true
	}
	return Media{}, false
}

// ReleaseTitle is a release's title in one region and language: Language
// an ISO 639-1 code, with a script subtag for a romanized title, such as
// "ja-Latn" for a Japanese title in Latin letters and "ja" for one in
// Japanese script.
type ReleaseTitle struct {
	Region   string `json:"region"`
	Language string `json:"language"`
	Title    string `json:"title"`
}

// RegionName is a name given for one region, such as a release's
// publisher there
type RegionName struct {
	Region string `json:"region"`
	Name   string `json:"name"`
}

// BoxText is the text on the back of a release's box for one region, in
// one language (ISO 639-1).
type BoxText struct {
	Region   string `json:"region"`
	Language string `json:"language"`
	Text     string `json:"text"`
}

// RegionDate is the date a release came out in one region: Region a
// metadata region code such as "us" or "de", Date YYYY-MM-DD, or
// YYYY-MM or YYYY when only part of the date is known.
type RegionDate struct {
	Region string `json:"region"`
	Date   string `json:"date"`
}

// GameMetadata describes one title. Releases lists its products, finished
// and pre-production; a title with no ContentFinal release was never
// released. Release dates are kept per release and region
// (Release.ReleaseDates); the title has no date of its own. Regions,
// publishers and the text on the box are kept per release; regions are
// lower case region codes (see package region) and languages ISO 639-1
// codes, such as "en" and "ja". Overview is a written description of the
// game, empty for most titles; the box text of the releases stands in
// for it.
type GameMetadata struct {
	Title         string         `json:"title"`
	Developer     string         `json:"developer"`
	Genres        []string       `json:"genres"`
	MaxPlayers    int            `json:"max_players"`
	Cooperative   bool           `json:"cooperative"`
	AgeRatings    []AgeRating    `json:"age_ratings"`
	CriticRatings []CriticRating `json:"critic_ratings"`
	Releases      []Release      `json:"releases"`
	Overview      string         `json:"overview"`
}

// GameCheat is one cheat: its name and its code string, in a cheat code
// format the desktop decodes.
type GameCheat struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// GameCheats holds the cheats for one game, named by its game key.
// MasterCodes are the codes a cheat cartridge needs to hook the game,
// Sets the device cheats, and Buttons and Passwords the button codes and
// passwords the game itself accepts, each with the builds it applies to.
type GameCheats struct {
	MasterCodes []MasterCode  `json:"master_codes,omitempty"`
	Sets        []CheatSet    `json:"sets"`
	Buttons     []ButtonSet   `json:"buttons,omitempty"`
	Passwords   []PasswordSet `json:"passwords,omitempty"`
}

// CheatFilter picks the builds of a game an entry applies to. A build
// matches when IDs is empty or lists the game ID it carries, and CRC32 is
// empty or lists its CRC-32 (lower case hex): the whole file for a
// cartridge, the disc data for a disc. No filter matches every build.
type CheatFilter struct {
	IDs   []string `json:"ids,omitempty"`
	CRC32 []string `json:"crc32,omitempty"`
}

// MasterCode is a master code and the builds it is for. The desktop
// applies Code only when Required is set, and then only with cheats that
// change ROM: the game rejects a changed ROM without it, for example with
// a boot checksum check the master code turns off.
type MasterCode struct {
	CheatFilter
	Code     string `json:"code"`
	Required bool   `json:"required,omitempty"`
}

// CheatSet is a group of cheats that apply to the same builds, one list
// per code type. Notes says why the builds were chosen and is not shown.
type CheatSet struct {
	CheatFilter
	Notes        string      `json:"notes,omitempty"`
	GameGenie    []GameCheat `json:"game_genie,omitempty"`
	ActionReplay []GameCheat `json:"action_replay,omitempty"`
}

// ButtonSet is a group of button codes for the same builds.
type ButtonSet struct {
	CheatFilter
	Codes []ButtonCode `json:"codes"`
}

// PasswordSet is a group of password lists for the same builds.
type PasswordSet struct {
	CheatFilter
	Lists []PasswordList `json:"lists"`
}

// EntryText describes a button code or a password list. Where is the
// screen or moment it is entered at, Effect what it does, Note a
// condition or further step, and Warning a harmful effect, such as
// erasing saved games. All but Name can be empty.
type EntryText struct {
	Name    string `json:"name"`
	Where   string `json:"where,omitempty"`
	Effect  string `json:"effect,omitempty"`
	Note    string `json:"note,omitempty"`
	Warning string `json:"warning,omitempty"`
}

// ButtonCode is a button code. Input is what to press, such as
// "Up, Down, Left, Right".
type ButtonCode struct {
	EntryText
	Input string `json:"input"`
}

// PasswordList is a list of passwords entered at the same place, in the
// order they are shown.
type PasswordList struct {
	EntryText
	Rows []PasswordRow `json:"rows"`
}

// PasswordRow is one password and what it does.
type PasswordRow struct {
	Password string `json:"password"`
	Effect   string `json:"effect,omitempty"`
}
