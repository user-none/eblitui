package desktop

import (
	"testing"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/gamecheats"
	"github.com/user-none/eblitui/desktop/storage"
)

// mapRumbleSource is a content.RumbleSource over a map of file names to
// contents
type mapRumbleSource map[string]string

func (m mapRumbleSource) GameRumble(name string) ([]byte, bool) {
	s, ok := m[name]
	return []byte(s), ok
}

// rumbleMemory is a coreif.Memory with one region and no contents
type rumbleMemory struct{}

func (rumbleMemory) ReadMemory(addr uint32, buf []byte) uint32      { return 0 }
func (rumbleMemory) WriteMemory(addr uint32, data []byte) uint32    { return 0 }
func (rumbleMemory) ReadMemoryFlat(off uint32, buf []byte) uint32   { return 0 }
func (rumbleMemory) WriteMemoryFlat(off uint32, data []byte) uint32 { return 0 }
func (rumbleMemory) Regions() []coreif.BusRegion {
	return []coreif.BusRegion{{Name: "ram", Start: 0x06000000, Size: 0x100}}
}

func TestRumbleTarget(t *testing.T) {
	game := &storage.GameEntry{
		GameID: "mega-man-x4",
		Discs:  []storage.GameDisc{{Index: 0, ID: "T-1219H", CRC32: "0000000a"}, {Index: 1, ID: "T-1219H", CRC32: "0000000b"}},
		Carts:  []storage.GameCart{{ID: "C-1", CRC32: "0000000c"}, {}},
	}
	tests := []struct {
		name      string
		disc      bool
		discIndex int
		cartIndex int
		want      rumbleTarget
	}{
		{"cartridge", false, 0, 0, rumbleTarget{Target: gamecheats.Target{Key: "mega-man-x4", ID: "C-1", CRC32: "0000000c"}}},
		{"cartridge with no ID or CRC", false, 0, 1, rumbleTarget{Target: gamecheats.Target{Key: "mega-man-x4"}}},
		{"first disc", true, 0, 0, rumbleTarget{Target: gamecheats.Target{Key: "mega-man-x4", ID: "T-1219H", CRC32: "0000000a", Disc: true}, disc: 1}},
		{"second disc", true, 1, 0, rumbleTarget{Target: gamecheats.Target{Key: "mega-man-x4", ID: "T-1219H", CRC32: "0000000b", Disc: true}, disc: 2}},
		{"disc out of range", true, 5, 0, rumbleTarget{Target: gamecheats.Target{Key: "mega-man-x4", Disc: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := &gameLaunch{game: game, discIndex: tt.discIndex, cartIndex: tt.cartIndex}
			if got := l.rumbleTarget(tt.disc); got != tt.want {
				t.Errorf("rumbleTarget = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRumbleAllowed(t *testing.T) {
	rel := func(c, d string) content.Release { return content.Release{Content: c, Distribution: d} }
	tests := []struct {
		name     string
		releases []content.Release
		want     bool
	}{
		{"no releases", nil, true},
		{"retail", []content.Release{rel("final", "retail")}, true},
		{"not for sale", []content.Release{rel("final", "not_for_sale")}, true},
		{"retail and rerelease", []content.Release{rel("final", "rerelease"), rel("final", "retail")}, true},
		{"rerelease", []content.Release{rel("final", "rerelease")}, false},
		{"edition", []content.Release{rel("final", "edition")}, false},
		{"bundle", []content.Release{rel("final", "bundle")}, false},
		{"compilation", []content.Release{rel("final", "compilation")}, false},
		{"channel", []content.Release{rel("final", "channel")}, false},
		{"final with no distribution", []content.Release{rel("final", "")}, false},
		{"demo", []content.Release{rel("demo", "retail")}, false},
		{"sample", []content.Release{rel("sample", "retail")}, false},
		{"beta", []content.Release{rel("beta", "retail")}, false},
		{"alpha", []content.Release{rel("alpha", "retail")}, false},
		{"proto", []content.Release{rel("proto", "")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rumbleAllowed(tt.releases); got != tt.want {
				t.Errorf("rumbleAllowed = %v, want %v", got, tt.want)
			}
		})
	}
}

const variantRumble = `variant us ids T-1219H
variant jp ids T-1210G
const hp us 0x06000010 jp 0x06001000
watch health byte hp
on health decreased: pulse 1.0 100ms
`

func TestLoadRumbleRuleset(t *testing.T) {
	md := content.GameMetadata{Releases: []content.Release{
		{Content: "final", Distribution: "retail", ID: "T-1219H", Media: []content.Media{{CRC32: "0000000a"}}},
		{Content: "beta", ID: "T-1219H", Media: []content.Media{{CRC32: "0000000b"}}},
	}}
	cart := func(key, id, crc string) rumbleTarget {
		return rumbleTarget{Target: gamecheats.Target{Key: key, ID: id, CRC32: crc}}
	}
	tests := []struct {
		name   string
		source content.RumbleSource
		target rumbleTarget
		want   bool
	}{
		{"variant inside the regions", mapRumbleSource{"mega-man-x4": variantRumble}, cart("mega-man-x4", "T-1219H", "0000000a"), true},
		{"other variant binds its own address", mapRumbleSource{"mega-man-x4": variantRumble}, cart("mega-man-x4", "T-1210G", ""), false},
		{"no matching variant", mapRumbleSource{"mega-man-x4": variantRumble}, cart("mega-man-x4", "T-9999G", ""), false},
		{"translation not in metadata", mapRumbleSource{"mega-man-x4": variantRumble}, cart("mega-man-x4", "T-1219H", "0000ffff"), true},
		{"pre-production build", mapRumbleSource{"mega-man-x4": variantRumble}, cart("mega-man-x4", "T-1219H", "0000000b"), false},
		{"looked up by game key", mapRumbleSource{"T-1219H": variantRumble}, cart("mega-man-x4", "T-1219H", "0000000a"), false},
		{"file with no variants", mapRumbleSource{"mega-man-x4": "watch health byte 0x06000010\non health decreased: pulse 1.0 100ms\n"}, cart("mega-man-x4", "", ""), true},
		{"malformed file", mapRumbleSource{"mega-man-x4": "watch health"}, cart("mega-man-x4", "T-1219H", ""), false},
		{"no source", nil, cart("mega-man-x4", "T-1219H", ""), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gm := &GameplayManager{
				systemInfo:   coreif.SystemInfo{BigEndianMemory: true, Players: 1},
				rumbleSource: tt.source,
				gameMetadata: func(key string) (content.GameMetadata, bool) { return md, key == "mega-man-x4" },
			}
			if got := gm.loadRumbleRuleset(tt.target, rumbleMemory{}) != nil; got != tt.want {
				t.Errorf("engine loaded = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestScaleMotor(t *testing.T) {
	tests := []struct {
		name  string
		v     float64
		scale float64
		want  float64
	}{
		{"zero value", 0, 1.0, 0},
		{"negative value", -0.5, 1.0, 0},
		{"zero scale", 0.6, 0, 0},
		{"negative scale", 0.6, -1.0, 0},
		{"identity", 0.6, 1.0, 0.6},
		{"fractional scale", 0.6, 1.25, 0.75},
		{"reduced scale", 0.6, 0.5, 0.3},
		{"clamped to max", 0.6, 3.0, 1.0},
		{"exactly at max", 0.5, 2.0, 1.0},
		{"small step scale", 1.0, 0.05, 0.05},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scaleMotor(tt.v, tt.scale)
			if diff := got - tt.want; diff > 1e-9 || diff < -1e-9 {
				t.Errorf("scaleMotor(%v, %v) = %v, want %v", tt.v, tt.scale, got, tt.want)
			}
		})
	}
}
