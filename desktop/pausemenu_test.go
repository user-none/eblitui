package desktop

import (
	goimage "image"
	"slices"
	"strconv"
	"testing"

	ebitenuiInput "github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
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
		SaveState: do("save"), LoadState: do("load"), Reset: do("reset"),
		ChangeDisc: func(index int) { m.did = append(m.did, "disc "+strconv.Itoa(index)) },
	}, nil)
	m.SetGame(screens.PauseGame{
		Reset:     true,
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

// TestPauseMenuReset presses Reset with the gamepad: moving the focus away
// after the first press cancels it, and two presses in a row reset
func TestPauseMenuReset(t *testing.T) {
	down, activate := UINavigation{Direction: types.DirDown}, UINavigation{Activate: true}
	left, right := UINavigation{Direction: types.DirLeft}, UINavigation{Direction: types.DirRight}
	m := newPauseMenuTest()
	m.open(screens.PauseTabGame)
	for _, nav := range []UINavigation{down, down, right, activate, left, right, activate} {
		m.step(nav)
	}
	if len(m.did) != 0 {
		t.Fatalf("did %v before two presses in a row", m.did)
	}
	m.step(activate)
	if want := []string{"reset"}; !slices.Equal(m.did, want) {
		t.Errorf("actions = %v, want %v", m.did, want)
	}
}

// fakeMouse is the mouse the UI reads. The left button is down while pressed
// is set.
type fakeMouse struct {
	at            goimage.Point
	pressed, last bool
}

func (f *fakeMouse) Update()                    {}
func (f *fakeMouse) AfterUpdate()               { f.last = f.pressed }
func (f *fakeMouse) Draw(*ebiten.Image)         {}
func (f *fakeMouse) AfterDraw(*ebiten.Image)    {}
func (f *fakeMouse) CursorPosition() (int, int) { return f.at.X, f.at.Y }
func (f *fakeMouse) MouseButtonPressed(b ebiten.MouseButton) bool {
	return b == ebiten.MouseButtonLeft && f.pressed
}
func (f *fakeMouse) MouseButtonJustPressed(b ebiten.MouseButton) bool {
	return b == ebiten.MouseButtonLeft && f.pressed && !f.last
}
func (f *fakeMouse) MouseButtonJustReleased(b ebiten.MouseButton) bool {
	return b == ebiten.MouseButtonLeft && !f.pressed && f.last
}
func (f *fakeMouse) GetCursorImage(string) *ebiten.Image  { return nil }
func (f *fakeMouse) GetCursorOffset(string) goimage.Point { return goimage.Point{} }

// TestPauseMenuResetMouse presses Reset with the mouse, held for some
// frames as a real click is: a click on another button after the first
// press cancels the reset and still does what that button does, and two
// clicks on Reset reset
func TestPauseMenuResetMouse(t *testing.T) {
	mouse := &fakeMouse{}
	ebitenuiInput.SetCursorUpdater(mouse)
	defer ebitenuiInput.SetCursorUpdater(nil)

	m := newPauseMenuTest()
	m.open(screens.PauseTabGame)
	middle := func(f widget.Focuser) goimage.Point {
		r := f.GetWidget().Rect
		return r.Min.Add(r.Size().Div(2))
	}
	first := m.screen.FirstFocus()
	resume := middle(first)
	f := first
	for _, dir := range []int{types.DirDown, types.DirDown, types.DirRight} {
		f = m.screen.FindFocusInDirection(f, dir)
	}
	reset := middle(f)
	click := func(at goimage.Point) {
		mouse.at = at
		for _, pressed := range []bool{false, true, true, true, false, false} {
			mouse.pressed = pressed
			m.step(UINavigation{})
		}
	}

	click(reset)
	click(resume)
	if want := []string{"resume"}; !slices.Equal(m.did, want) {
		t.Fatalf("Reset then Resume: actions = %v, want %v", m.did, want)
	}
	click(reset)
	if len(m.did) != 1 {
		t.Fatalf("actions = %v after one click on Reset", m.did)
	}
	click(reset)
	if want := []string{"resume", "reset"}; !slices.Equal(m.did, want) {
		t.Errorf("Reset twice: actions = %v, want %v", m.did, want)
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

// TestPauseMenuDiscs changes the disc with the gamepad: a disc takes two
// presses in a row, and moving down a long list scrolls to the focused disc
func TestPauseMenuDiscs(t *testing.T) {
	up, down := UINavigation{Direction: types.DirUp}, UINavigation{Direction: types.DirDown}
	activate := UINavigation{Activate: true}
	discs := make([]screens.PauseDisc, 30)
	for i := range discs {
		discs[i] = screens.PauseDisc{Index: i + 2, Label: "Disc " + strconv.Itoa(i+1)}
	}
	m := newPauseMenuTest()
	m.SetGame(screens.PauseGame{Discs: discs})
	m.open(screens.PauseTabDiscs)
	for _, nav := range []UINavigation{activate, down, activate, up, down, activate} {
		m.step(nav)
	}
	if len(m.did) != 0 {
		t.Fatalf("did %v before two presses in a row", m.did)
	}
	m.step(activate)
	if want := []string{"disc 3"}; !slices.Equal(m.did, want) {
		t.Fatalf("actions = %v, want %v", m.did, want)
	}
	for range len(discs) {
		m.step(down)
	}
	last := m.ui.GetFocusedWidget().GetWidget().Rect
	if view := goimage.Rect(0, 0, 900, 650); !last.In(view) {
		t.Errorf("the focused disc is at %v, outside the window", last)
	}
	m.step(activate)
	m.step(activate)
	if want := []string{"disc 3", "disc 31"}; !slices.Equal(m.did, want) {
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
