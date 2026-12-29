package desktop

import (
	"testing"

	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/storage"
)

// fakeResetter counts the presses of the console's reset button
type fakeResetter struct{ resets int }

func (f *fakeResetter) Reset() { f.resets++ }

// TestReset checks that a reset reaches the core once, drops the audio
// queued before it, keeps the rewind states, and resumes the game
func TestReset(t *testing.T) {
	core := &fakeResetter{}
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
		t.Errorf("the core was reset %d times, want 1", core.resets)
	}
	if n := gm.audioPlayer.Buffered(); n != 0 {
		t.Errorf("%d bytes of audio queued after the reset, want 0", n)
	}
	if n := gm.rewindBuffer.Count(); n != 1 {
		t.Errorf("%d rewind states after the reset, want 1", n)
	}
	if gm.pauseMenu.IsVisible() || !gm.resumeInputGuard {
		t.Errorf("menu open %v and input guard %v, want the game resumed", gm.pauseMenu.IsVisible(), gm.resumeInputGuard)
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
