package desktop

import (
	"testing"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/storage"
)

// fakeResetter counts the presses of the console's reset button, which it
// accepts when accept is set
type fakeResetter struct {
	accept bool
	resets int
}

func (f *fakeResetter) Reset() bool {
	f.resets++
	return f.accept
}

// TestReset checks that a press reaches the core once, keeps the rewind
// states, and resumes the game, and that the audio queued before it is
// dropped only when the console accepted it
func TestReset(t *testing.T) {
	for _, accept := range []bool{true, false} {
		core := &fakeResetter{accept: accept}
		gm := &GameplayManager{
			resetter:     core,
			audioPlayer:  newTestAudioPlayer(60),
			rewindBuffer: NewRewindBuffer(1, 1, 100),
			emuControl:   NewEmuControl(),
		}
		gm.pauseMenu = NewPauseMenu(screens.PauseActions{}, nil)
		gm.pauseMenu.Show(screens.PauseTabGame)
		gm.audioPlayer.QueueSamples(nil)
		if err := gm.rewindBuffer.Capture(&rewindMockSaveStater{}); err != nil {
			t.Fatal(err)
		}

		gm.reset()

		if core.resets != 1 {
			t.Errorf("accept %v: the button was pressed %d times, want 1", accept, core.resets)
		}
		if dropped := gm.audioPlayer.Buffered() == 0; dropped != accept {
			t.Errorf("accept %v: queued audio dropped = %v", accept, dropped)
		}
		if n := gm.rewindBuffer.Count(); n != 1 {
			t.Errorf("accept %v: %d rewind states, want 1", accept, n)
		}
		if gm.pauseMenu.IsVisible() || !gm.resumeInputGuard {
			t.Errorf("accept %v: menu open %v and input guard %v, want the game resumed", accept, gm.pauseMenu.IsVisible(), gm.resumeInputGuard)
		}
	}
}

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
