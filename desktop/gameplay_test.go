package desktop

import (
	"testing"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
)

func TestResolvePlayerSticks(t *testing.T) {
	prof := func(sticks string) *storage.ControllerProfile {
		return &storage.ControllerProfile{Sticks: sticks}
	}
	tests := []struct {
		name        string
		sticks      int
		hasReceiver bool
		prof        *storage.ControllerProfile
		want        playerSticks
	}{
		{"no receiver", 1, false, prof(storage.SticksLeft), playerSticks{}},
		{"core with no sticks", 0, true, prof(storage.SticksLeft), playerSticks{}},
		{"nil profile", 1, true, nil, playerSticks{}},
		{"dpad", 1, true, prof(storage.SticksDpad), playerSticks{}},
		{"empty", 1, true, prof(""), playerSticks{}},
		{"unknown", 1, true, prof("right"), playerSticks{}},
		{"left", 1, true, prof(storage.SticksLeft), playerSticks{leftAnalog: true}},
		{"left_right on 1-stick core", 1, true, prof(storage.SticksLeftRight), playerSticks{leftAnalog: true}},
		{"left on 2-stick core", 2, true, prof(storage.SticksLeft), playerSticks{leftAnalog: true}},
		{"left_right on 2-stick core", 2, true, prof(storage.SticksLeftRight), playerSticks{leftAnalog: true, rightAnalog: true}},
		{"sticks above 2 clamped", 5, true, prof(storage.SticksLeftRight), playerSticks{leftAnalog: true, rightAnalog: true}},
		{"negative sticks clamped", -1, true, prof(storage.SticksLeft), playerSticks{}},
	}
	for _, tt := range tests {
		got := resolvePlayerSticks(coreif.AnalogInfo{Sticks: tt.sticks}, tt.hasReceiver, tt.prof)
		if got != tt.want {
			t.Errorf("%s: resolvePlayerSticks = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}
