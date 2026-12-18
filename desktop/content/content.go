// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package content defines the per-game data an emulator supplies to the
// desktop UI: game metadata and cheats. The JSON tags define the format
// emulators store their entries in. Metadata entries are keyed by the
// game's key, a slug made from its title; the game IDs its files carry,
// the product number read from the disc for disc systems, are in its
// releases. Cheats are keyed by game ID.
package content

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

// Media is the contents of one cartridge or disc. Its fields describe the
// data itself and are the same whatever preservation project lists it:
//   - Size, CRC32, MD5, SHA1, SHA256: the cartridge's data, hashes in lower
//     case hex.
//   - DiscNumber, VolumeLabel, PVD, Tracks, Total, Rings: the disc.
//     DiscNumber is its number in the product, from 1, as the disc's
//     header gives it unless the header is wrong; pressings of the same
//     disc share it.
//   - PreservationNames: the names preservation projects give it.
//   - Variant: what sets this data apart from the release's other media,
//     such as "Alt" for an alternate dump of the same product or "60 Hz";
//     empty for the release's main data.
type Media struct {
	Size              int64              `json:"size,omitempty"`
	CRC32             string             `json:"crc32,omitempty"`
	MD5               string             `json:"md5,omitempty"`
	SHA1              string             `json:"sha1,omitempty"`
	SHA256            string             `json:"sha256,omitempty"`
	Variant           string             `json:"variant,omitempty"`
	DiscNumber        int                `json:"disc_number,omitempty"`
	VolumeLabel       string             `json:"volume_label,omitempty"`
	PVD               *DiscPVD           `json:"pvd,omitempty"`
	Tracks            []Track            `json:"tracks,omitempty"`
	Total             *DiscTotal         `json:"total,omitempty"`
	Rings             []DiscRing         `json:"rings,omitempty"`
	PreservationNames []PreservationName `json:"preservation_names,omitempty"`
}

// PreservationName is the name a preservation project, one that verifies
// dumps and names them by its own convention, gives a cartridge's or
// disc's data: Project is the project, such as "No-Intro" or "Redump",
// Filename the file name it gives, without the extension, and Name its
// title, set only when it differs from Filename.
type PreservationName struct {
	Project  string `json:"project"`
	Filename string `json:"filename"`
	Name     string `json:"name,omitempty"`
}

// DiscPVD holds the dates of a disc's ISO 9660 primary volume descriptor,
// as "YYYY-MM-DD hh:mm:ss.cc +hh:mm" with the GMT offset.
type DiscPVD struct {
	Creation     string `json:"creation,omitempty"`
	Modification string `json:"modification,omitempty"`
}

// Track is one track of a disc. Type is as the source writes it, such
// as "Data/Mode 1" or "Audio". Pregap and Length are MM:SS:FF.
type Track struct {
	Number  int    `json:"number"`
	Type    string `json:"type"`
	Pregap  string `json:"pregap"`
	Length  string `json:"length"`
	Sectors int    `json:"sectors"`
	Size    int64  `json:"size"`
	CRC32   string `json:"crc32"`
	MD5     string `json:"md5"`
	SHA1    string `json:"sha1"`
}

// DiscTotal is a whole disc: all its tracks as one image.
type DiscTotal struct {
	Length  string `json:"length"`
	Sectors int    `json:"sectors"`
	Size    int64  `json:"size"`
	CRC32   string `json:"crc32"`
}

// DiscRing is the codes on a pressing's inner ring, as the source writes
// them. A disc has one entry for each known pressing, Number counting
// them from 1; a pressing the source lists in two rows has two entries
// with the same Number, in the source's row order.
type DiscRing struct {
	Number              int    `json:"number"`
	MasteringCode       string `json:"mastering_code,omitempty"`
	MasteringSID        string `json:"mastering_sid,omitempty"`
	Toolstamp           string `json:"toolstamp,omitempty"`
	MouldSID            string `json:"mould_sid,omitempty"`
	AdditionalMouldText string `json:"additional_mould_text,omitempty"`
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
//   - ProductNumbers: the product number printed on it in each region
//     (see ProductNumber).
//   - Publishers: who published it in each region (see RegionName).
//   - Languages: the languages it uses, ISO 639-1 codes.
//   - BuildDate (YYYY-MM-DD, or YYYY-MM or YYYY when only part of the
//     date is known).
//   - ReleaseDates: the date the product was released in each of its
//     regions that has a known date (see RegionDate).
//   - Barcodes: the product's barcodes.
//   - DiscCount: the number of discs in the product; empty for
//     cartridges.
//   - Media: the contents of the product's cartridges or discs.
//   - BoxText: the text on the back of its box (see BoxText).
type Release struct {
	Label          string          `json:"label"`
	Content        string          `json:"content"`
	Distribution   string          `json:"distribution,omitempty"`
	Revision       string          `json:"revision,omitempty"`
	ID             string          `json:"id,omitempty"`
	IDUse          string          `json:"id_use,omitempty"`
	Regions        []string        `json:"regions,omitempty"`
	Titles         []ReleaseTitle  `json:"titles,omitempty"`
	ProductNumbers []ProductNumber `json:"product_numbers,omitempty"`
	Publishers     []RegionName    `json:"publishers,omitempty"`
	Languages      []string        `json:"languages,omitempty"`
	BuildDate      string          `json:"build_date,omitempty"`
	ReleaseDates   []RegionDate    `json:"release_dates,omitempty"`
	Barcodes       []string        `json:"barcodes,omitempty"`
	DiscCount      int             `json:"disc_count,omitempty"`
	Media          []Media         `json:"media,omitempty"`
	BoxText        []BoxText       `json:"box_text,omitempty"`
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

// ProductNumber is the product number printed on a release in one region
type ProductNumber struct {
	Region string `json:"region"`
	Number string `json:"number"`
}

// RegionName is a name given for one region, such as a release's
// publisher there
type RegionName struct {
	Region string `json:"region"`
	Name   string `json:"name"`
}

// BoxText is the text on the back of a release's box for one region, in
// one language (ISO 639-1). TranslatedFrom names the language of the box
// text it was translated from, empty when it is printed on the box.
type BoxText struct {
	Region         string `json:"region"`
	Language       string `json:"language"`
	TranslatedFrom string `json:"translated_from,omitempty"`
	Text           string `json:"text"`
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
// (Release.ReleaseDates); the title has no date of its own.
// UnassignedBarcodes lists the title's barcodes not known to belong to
// one of its releases. Regions, publishers, languages and the text on
// the box are kept per release; regions are lower case region codes (see
// package region) and languages ISO 639-1 codes, such as "en" and "ja".
// Overview is a written description of the game, empty for most titles;
// the box text of the releases stands in for it.
type GameMetadata struct {
	Title              string         `json:"title"`
	Category           string         `json:"category"`
	Developer          string         `json:"developer"`
	Genres             []string       `json:"genres"`
	MaxPlayers         int            `json:"max_players"`
	Cooperative        bool           `json:"cooperative"`
	AgeRatings         []AgeRating    `json:"age_ratings"`
	CriticRatings      []CriticRating `json:"critic_ratings"`
	Releases           []Release      `json:"releases"`
	UnassignedBarcodes []string       `json:"unassigned_barcodes"`
	Overview           string         `json:"overview"`
}

// MetadataSource supplies game metadata.
type MetadataSource interface {
	// GameMetadata returns the metadata for a game key and true, or false
	// when there is no entry for it.
	GameMetadata(key string) (GameMetadata, bool)

	// AllGameMetadata returns every entry keyed by game key. Each call
	// returns a new map that the caller owns.
	AllGameMetadata() map[string]GameMetadata
}

// GameCheat is one cheat: its name and its code string, in a cheat code
// format the desktop decodes.
type GameCheat struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

// GameCheats holds the cheats for one game, named by its game key.
// MasterCodes are the codes a cheat cartridge needs to hook the game and
// Sets the cheats, each with the builds it applies to.
type GameCheats struct {
	MasterCodes []MasterCode `json:"master_codes,omitempty"`
	Sets        []CheatSet   `json:"sets"`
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

// CheatsSource supplies database cheats.
type CheatsSource interface {
	// GameCheats returns the cheats for a game key and true, or false
	// when there is no entry for it.
	GameCheats(key string) (GameCheats, bool)
}

// RumbleSource supplies .erumble rumble files (see the rumble module).
type RumbleSource interface {
	// GameRumble returns the rumble file of the game key name and true,
	// or false when there is none.
	GameRumble(name string) ([]byte, bool)
}
