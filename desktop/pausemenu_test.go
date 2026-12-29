package desktop

import (
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/types"
)

// pauseMenuTest is a pause menu for a game with save states and a button
// code, and what its buttons did
type pauseMenuTest struct {
	*PauseMenu
	target *ebiten.Image
	slot   int
	did    []string
}

func newPauseMenuTest() *pauseMenuTest {
	m := &pauseMenuTest{target: ebiten.NewImage(900, 650)}
	do := func(name string) func() { return func() { m.did = append(m.did, name) } }
	m.PauseMenu = NewPauseMenu(screens.PauseActions{
		Resume: do("resume"), Library: do("library"), Exit: do("exit"),
		Slot: func() int { return m.slot }, SelectSlot: func(slot int) { m.slot = slot },
		SaveState: do("save"), LoadState: do("load"),
	}, nil)
	m.SetGame(screens.PauseGame{
		SaveSlots: saveSlots,
		Buttons:   []content.ButtonCode{{EntryText: content.EntryText{Name: "Code"}, Input: "A"}},
	})
	return m
}

// open shows the menu and runs the frames until it takes input
func (m *pauseMenuTest) open(tab screens.PauseTab) {
	m.Show(tab)
	m.step(UINavigation{})
	m.step(UINavigation{})
}

// step runs a frame of the menu with the input nav
func (m *pauseMenuTest) step(nav UINavigation) {
	m.Update(nav)
	m.Draw(m.target)
}

func TestPauseMenuShowHide(t *testing.T) {
	m := newPauseMenuTest()
	if m.IsVisible() {
		t.Error("open before Show")
	}
	m.Update(UINavigation{Back: true})
	m.Draw(m.target)
	if len(m.did) != 0 || m.ui != nil {
		t.Errorf("a closed menu did %v", m.did)
	}
	m.open(screens.PauseTabGame)
	if !m.IsVisible() || m.ui == nil || m.inputGuard {
		t.Errorf("after Show: visible %v, UI %v, guard %v", m.IsVisible(), m.ui != nil, m.inputGuard)
	}
	m.Hide()
	if m.IsVisible() || m.ui != nil {
		t.Error("open after Hide")
	}
}

func TestPauseMenuActivate(t *testing.T) {
	down, activate := UINavigation{Direction: types.DirDown}, UINavigation{Activate: true}
	m := newPauseMenuTest()
	m.open(screens.PauseTabGame)
	for _, nav := range []UINavigation{activate, down, activate, down, down, activate} {
		m.step(nav)
	}
	if want := []string{"resume", "library", "exit"}; !slices.Equal(m.did, want) {
		t.Errorf("actions = %v, want %v", m.did, want)
	}
}

// TestPauseMenuSaveStates goes from the Game tab to Save States with the
// gamepad, changes slot, then saves
func TestPauseMenuSaveStates(t *testing.T) {
	up, down := UINavigation{Direction: types.DirUp}, UINavigation{Direction: types.DirDown}
	right, activate := UINavigation{Direction: types.DirRight}, UINavigation{Activate: true}
	m := newPauseMenuTest()
	m.open(screens.PauseTabGame)
	for _, nav := range []UINavigation{up, right, activate, down, right, right, activate} {
		m.step(nav)
	}
	if m.Tab() != screens.PauseTabStates || m.slot != 2 {
		t.Fatalf("tab %d and slot %d, want Save States and slot 2", m.Tab(), m.slot)
	}
	for _, nav := range []UINavigation{down, activate, right, activate} {
		m.step(nav)
	}
	if want := []string{"save", "load"}; !slices.Equal(m.did, want) {
		t.Errorf("actions = %v, want %v", m.did, want)
	}
}

func TestPauseMenuBackResumes(t *testing.T) {
	for _, nav := range []UINavigation{{Back: true}, {OpenSettings: true}} {
		for _, tab := range []screens.PauseTab{screens.PauseTabGame, screens.PauseTabStates, screens.PauseTabCheats} {
			m := newPauseMenuTest()
			m.Show(tab)
			m.Update(nav)
			if want := []string{"resume"}; !slices.Equal(m.did, want) {
				t.Errorf("%+v on tab %d: actions = %v, want %v", nav, tab, m.did, want)
			}
		}
	}
}

// TestPauseMenuFocus checks that the focus survives a change of the screen
// size, and that a direction brings it back after a click took it away
func TestPauseMenuFocus(t *testing.T) {
	m := newPauseMenuTest()
	m.open(screens.PauseTabGame)
	m.step(UINavigation{Direction: types.DirDown})
	before := m.ui
	m.target = ebiten.NewImage(1200, 800)
	m.step(UINavigation{})
	if m.ui == before {
		t.Fatal("the menu was not made again for the new size")
	}
	m.step(UINavigation{Activate: true})
	m.ui.ClearFocus()
	m.step(UINavigation{Activate: true})
	m.step(UINavigation{Direction: types.DirDown})
	m.step(UINavigation{Activate: true})
	if want := []string{"library", "resume"}; !slices.Equal(m.did, want) {
		t.Errorf("actions = %v, want %v", m.did, want)
	}
}

// TestPauseMenuClosedByAction checks that an action may close the menu
// while the menu handles the press
func TestPauseMenuClosedByAction(t *testing.T) {
	var m *PauseMenu
	m = NewPauseMenu(screens.PauseActions{Resume: func() { m.Hide() }}, nil)
	target := ebiten.NewImage(900, 650)
	m.Show(screens.PauseTabGame)
	for range 2 {
		m.Update(UINavigation{})
		m.Draw(target)
	}
	m.Update(UINavigation{Activate: true})
	m.Draw(target)
	if m.IsVisible() || m.ui != nil {
		t.Error("open after Resume")
	}
}
