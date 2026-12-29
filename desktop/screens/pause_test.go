// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	goimage "image"
	"slices"
	"strings"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/go-rcheevos"
)

// fakeAchievements serves a list of achievements and records the badges
// asked for. Badges in badges are loaded.
type fakeAchievements struct {
	list   []*rcheevos.Achievement
	badges map[uint32]*ebiten.Image
	asked  []uint32
}

func (f *fakeAchievements) GetCachedAchievements() []*rcheevos.Achievement { return f.list }
func (f *fakeAchievements) GetCachedGameTitle() string                     { return "Game" }
func (f *fakeAchievements) IsSpectatorMode() bool                          { return false }
func (f *fakeAchievements) GetBadgeImage(id uint32) *ebiten.Image          { return f.badges[id] }
func (f *fakeAchievements) GetBadgeImageAsync(id uint32, _ func(*ebiten.Image)) {
	f.asked = append(f.asked, id)
}

// pauseTest is a pause screen with everything to show, and what its buttons
// did
type pauseTest struct {
	*PauseScreen
	slot     int
	did      []string
	rebuilds int
}

const pauseTestW, pauseTestH = 900, 650

func newPauseTest(achievements PauseAchievements, game PauseGame) *pauseTest {
	p := &pauseTest{slot: 3}
	do := func(name string) func() { return func() { p.did = append(p.did, name) } }
	p.PauseScreen = NewPauseScreen(PauseActions{
		Resume: do("resume"), Library: do("library"), Exit: do("exit"),
		Slot: func() int { return p.slot }, SelectSlot: func(slot int) { p.slot = slot },
		SaveState: do("save"), LoadState: do("load"),
	}, achievements, func() { p.rebuilds++ })
	p.SetGame(game)
	return p
}

// fullPauseGame has something for every tab
func fullPauseGame() PauseGame {
	return PauseGame{
		SaveSlots: 10,
		Buttons:   []content.ButtonCode{{EntryText: content.EntryText{Name: "Level Select"}, Input: "Up, Down"}},
		Passwords: []content.PasswordList{{EntryText: content.EntryText{Name: "Levels"}, Rows: []content.PasswordRow{{Password: "ABCD", Effect: "Level 2"}}}},
	}
}

// draw builds the menu and lays it out: containers place their children
// when they are drawn
func (p *pauseTest) draw() *widget.Container {
	p.SaveScrollPosition()
	root := p.Build(pauseTestW, pauseTestH)
	root.SetLocation(goimage.Rect(0, 0, pauseTestW, pauseTestH))
	root.Render(ebiten.NewImage(pauseTestW, pauseTestH))
	return root
}

// press clicks the button registered under key
func (p *pauseTest) press(t *testing.T, key string) {
	t.Helper()
	btn, ok := p.focusTargets[key].(*widget.Button)
	if !ok {
		t.Fatalf("%s is not a registered button", key)
	}
	btn.Click()
	event.ExecuteDeferred()
}

// pauseTexts returns every text in the containers of w
func pauseTexts(w widget.PreferredSizeLocateableWidget) []string {
	switch w := w.(type) {
	case *widget.Text:
		return []string{w.Label}
	case *widget.Container:
		var out []string
		for _, c := range w.Children() {
			out = append(out, pauseTexts(c)...)
		}
		return out
	}
	return nil
}

func TestPauseTabsShown(t *testing.T) {
	ach := &fakeAchievements{list: []*rcheevos.Achievement{{ID: 1, Points: 5}}}
	full := fullPauseGame()
	game, states, achievements, cheats := "pause-tab-game", "pause-tab-states", "pause-tab-achievements", "pause-tab-cheats"
	tests := []struct {
		name string
		ach  PauseAchievements
		game PauseGame
		want []string
	}{
		{"everything", ach, full, []string{game, states, achievements, cheats}},
		{"nothing", nil, PauseGame{}, []string{game}},
		{"no achievements in the game", &fakeAchievements{}, PauseGame{SaveSlots: 10}, []string{game, states}},
		{"only passwords", nil, PauseGame{Passwords: full.Passwords}, []string{game, cheats}},
		{"only button codes", nil, PauseGame{Buttons: full.Buttons}, []string{game, cheats}},
	}
	for _, tt := range tests {
		p := newPauseTest(tt.ach, tt.game)
		p.OnEnter(PauseTabGame)
		p.draw()
		if got := p.navZones[pauseTabsZone].Keys; !slices.Equal(got, tt.want) {
			t.Errorf("%s: tabs = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestPauseWindow checks that the window is the same size on every tab, in
// the middle of the screen, however long the list on the tab is
func TestPauseWindow(t *testing.T) {
	game := fullPauseGame()
	game.Passwords[0].Rows = slices.Repeat(game.Passwords[0].Rows, 200)
	ach := &fakeAchievements{}
	for i := range 100 {
		ach.list = append(ach.list, &rcheevos.Achievement{ID: uint32(i + 1), Title: "Title", Description: strings.Repeat("words ", 60), Points: 5})
	}
	w, h := pausePanelSize(pauseTestW, pauseTestH)
	want := goimage.Rect(0, 0, w, h).Add(goimage.Pt((pauseTestW-w)/2, (pauseTestH-h)/2))
	p := newPauseTest(ach, game)
	for _, tab := range []PauseTab{PauseTabGame, PauseTabStates, PauseTabAchievements, PauseTabCheats} {
		p.OnEnter(tab)
		root := p.draw()
		if got := root.Children()[0].GetWidget().Rect; got != want {
			t.Errorf("tab %d: window at %v, want %v", tab, got, want)
		}
		if p.Tab() != tab {
			t.Errorf("open tab = %d, want %d", p.Tab(), tab)
		}
		for key, f := range p.focusTargets {
			if r := f.GetWidget().Rect; !r.In(want) || r.Empty() {
				t.Errorf("tab %d: %s at %v, want it inside %v", tab, key, r, want)
			}
		}
		if tab == PauseTabAchievements || tab == PauseTabCheats {
			if view, list := p.scrollContainer.ViewRect(), p.scrollContainer.ContentRect(); list.Dx() > view.Dx() {
				t.Errorf("tab %d: the list is %d wide in a view %d wide", tab, list.Dx(), view.Dx())
			}
		}
	}
}

func TestPauseOpensOnFirstWidget(t *testing.T) {
	p := newPauseTest(&fakeAchievements{list: []*rcheevos.Achievement{{ID: 1, Points: 5}}}, fullPauseGame())
	for tab, want := range map[PauseTab]string{
		PauseTabGame:         pauseResumeKey,
		PauseTabStates:       "pause-slot-3",
		PauseTabAchievements: pauseScrollBarKey,
		PauseTabCheats:       pauseScrollBarKey,
	} {
		p.OnEnter(tab)
		p.draw()
		if got := p.GetPendingFocus(); got == nil || got != p.focusTargets[want] {
			t.Errorf("tab %d opens with focus on %v, want %s", tab, got, want)
		}
		if got := p.FirstFocus(); got != p.focusTargets[want] {
			t.Errorf("tab %d: first focus is %v, want %s", tab, got, want)
		}
	}

	// A tab the game does not have opens Game
	p.SetGame(PauseGame{})
	p.OnEnter(PauseTabCheats)
	if p.Tab() != PauseTabGame {
		t.Errorf("tab = %d for a game without cheats, want Game", p.Tab())
	}
}

func TestPauseButtons(t *testing.T) {
	p := newPauseTest(nil, fullPauseGame())
	p.OnEnter(PauseTabGame)
	p.draw()
	for _, key := range []string{pauseResumeKey, pauseLibraryKey, pauseExitKey} {
		p.press(t, key)
	}
	p.press(t, "pause-tab-states")
	if p.rebuilds != 1 {
		t.Fatalf("%d rebuilds after changing tab, want 1", p.rebuilds)
	}
	p.draw()
	if got := p.GetPendingFocus(); got != p.focusTargets["pause-tab-states"] {
		t.Errorf("focus after changing tab = %v, want the tab", got)
	}
	p.press(t, "pause-slot-7")
	if p.slot != 7 || p.rebuilds != 2 {
		t.Errorf("slot %d and %d rebuilds after pressing 7, want 7 and 2", p.slot, p.rebuilds)
	}
	p.draw()
	if got := p.GetPendingFocus(); got != p.focusTargets["pause-slot-7"] {
		t.Errorf("focus after choosing a slot = %v, want the slot", got)
	}
	p.press(t, pauseSaveKey)
	p.press(t, pauseLoadKey)
	if want := []string{"resume", "library", "exit", "save", "load"}; !slices.Equal(p.did, want) {
		t.Errorf("actions = %v, want %v", p.did, want)
	}
}

func TestPauseNavigation(t *testing.T) {
	game := fullPauseGame()
	game.Passwords[0].Rows = slices.Repeat(game.Passwords[0].Rows, 100)
	p := newPauseTest(&fakeAchievements{list: []*rcheevos.Achievement{{ID: 1, Points: 5}}}, game)
	tests := []struct {
		tab  PauseTab
		from string
		dir  int
		want string // "" when there is nowhere to go
	}{
		{PauseTabGame, pauseResumeKey, types.DirDown, pauseLibraryKey},
		{PauseTabGame, pauseResumeKey, types.DirUp, "pause-tab-game"},
		{PauseTabGame, "pause-tab-game", types.DirDown, pauseResumeKey},
		{PauseTabGame, "pause-tab-game", types.DirRight, "pause-tab-states"},
		{PauseTabGame, pauseExitKey, types.DirDown, ""},
		{PauseTabGame, pauseResumeKey, types.DirRight, ""},
		{PauseTabStates, "pause-tab-states", types.DirDown, "pause-slot-3"},
		{PauseTabStates, "pause-slot-3", types.DirRight, "pause-slot-4"},
		{PauseTabStates, "pause-slot-9", types.DirRight, ""},
		{PauseTabStates, "pause-slot-5", types.DirUp, "pause-tab-states"},
		{PauseTabStates, "pause-slot-5", types.DirDown, pauseSaveKey},
		{PauseTabStates, pauseSaveKey, types.DirRight, pauseLoadKey},
		{PauseTabStates, pauseLoadKey, types.DirUp, "pause-slot-3"},
		{PauseTabCheats, "pause-tab-cheats", types.DirDown, pauseScrollBarKey},
		{PauseTabCheats, pauseScrollBarKey, types.DirUp, "pause-tab-cheats"},
		{PauseTabCheats, pauseScrollBarKey, types.DirLeft, "pause-tab-cheats"},
		// After the Cheats list, and with the Cheats tab nearer to the bar
		{PauseTabAchievements, pauseScrollBarKey, types.DirLeft, "pause-tab-achievements"},
		{PauseTabAchievements, pauseScrollBarKey, types.DirRight, ""},
	}
	for _, tt := range tests {
		p.OnEnter(tt.tab)
		p.draw()
		var want widget.Focuser
		if tt.want != "" {
			want = p.focusTargets[tt.want]
		}
		if got := p.FindFocusInDirection(p.focusTargets[tt.from], tt.dir); got != want {
			t.Errorf("direction %d from %s = %v, want %q", tt.dir, tt.from, got, tt.want)
		}
	}
}

func TestPauseScroll(t *testing.T) {
	game := fullPauseGame()
	game.Passwords[0].Rows = slices.Repeat(game.Passwords[0].Rows, 100)
	p := newPauseTest(nil, game)
	// Nothing to scroll on the Game tab
	p.OnEnter(PauseTabGame)
	p.draw()
	p.ScrollPage(1)
	p.ScrollToEnd(1)

	p.OnEnter(PauseTabCheats)
	p.draw()
	p.ScrollPage(1)
	page := p.scrollContainer.ScrollTop
	if page <= 0 || page >= 1 {
		t.Errorf("a page down is at %v, want part of the list", page)
	}
	p.draw()
	if got := p.scrollContainer.ScrollTop; got != page {
		t.Errorf("at %v after a rebuild, want %v", got, page)
	}
	p.ScrollToEnd(1)
	if got := p.scrollContainer.ScrollTop; got != 1 {
		t.Errorf("the end is at %v, want 1", got)
	}
	p.ScrollToEnd(-1)
	if got := p.scrollContainer.ScrollTop; got != 0 {
		t.Errorf("the top is at %v, want 0", got)
	}

	// The menu opens at the top again
	p.ScrollToEnd(1)
	p.OnExit()
	p.OnEnter(PauseTabCheats)
	p.draw()
	if got := p.scrollContainer.ScrollTop; got != 0 {
		t.Errorf("opened again at %v, want 0", got)
	}
}

func TestPauseCheatTexts(t *testing.T) {
	full := fullPauseGame()
	codes := []string{"Button Codes", "Level Select", "Buttons", "Up, Down"}
	passwords := []string{"Levels", "Level 2", "ABCD"}
	tests := []struct {
		name string
		game PauseGame
		want []string
	}{
		{"both", full, append(slices.Clone(codes), passwords...)},
		{"button codes", PauseGame{Buttons: full.Buttons}, codes},
		{"passwords", PauseGame{Passwords: full.Passwords}, passwords},
	}
	for _, tt := range tests {
		if got := pauseTexts(newPauseTest(nil, tt.game).cheatRows(700)); !slices.Equal(got, tt.want) {
			t.Errorf("%s: texts = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestAchievementSummary(t *testing.T) {
	tests := []struct {
		name string
		list []*rcheevos.Achievement
		want string
	}{
		{"none", nil, "Progress: 0/0 (0%)    Points: 0/0"},
		{"some", []*rcheevos.Achievement{
			{Points: 10, Unlocked: rcheevos.AchievementUnlockedSoftcore},
			{Points: 25, Unlocked: rcheevos.AchievementUnlockedNone},
			{Points: 50, Unlocked: rcheevos.AchievementUnlockedHardcore},
			{Points: 15, Unlocked: rcheevos.AchievementUnlockedNone},
		}, "Progress: 2/4 (50%)    Points: 60/100"},
		{"all", []*rcheevos.Achievement{{Points: 5, Unlocked: rcheevos.AchievementUnlockedBoth}}, "Progress: 1/1 (100%)    Points: 5/5"},
	}
	for _, tt := range tests {
		if got := achievementSummary(tt.list); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

// TestBadgesLoadedInView checks that opening a long list asks for the
// badges in view only, once each
func TestBadgesLoadedInView(t *testing.T) {
	ach := &fakeAchievements{badges: map[uint32]*ebiten.Image{2: ebiten.NewImage(64, 64)}}
	for i := range 100 {
		ach.list = append(ach.list, &rcheevos.Achievement{ID: uint32(i + 1), Title: "Title", Description: "Text", Points: 5, Unlocked: rcheevos.AchievementUnlockedBoth})
	}
	p := newPauseTest(ach, PauseGame{})
	p.OnEnter(PauseTabAchievements)
	p.draw()
	p.draw()
	if n := len(ach.asked); n == 0 || n > 20 {
		t.Errorf("%d badges asked for, want those in view", n)
	}
	if ach.asked[0] != 1 || slices.Contains(ach.asked, 2) {
		t.Errorf("asked for %v, want 1 first and not 2, which is loaded", ach.asked)
	}
	sorted := slices.Compact(slices.Sorted(slices.Values(ach.asked)))
	if len(sorted) != len(ach.asked) {
		t.Errorf("asked for %v, want each once", ach.asked)
	}
	if p.badges.shown[2] != ach.badges[2] {
		t.Error("the loaded badge of an unlocked achievement is not shown as it is")
	}
	p.OnExit()
	if p.badges.shown != nil {
		t.Error("badges kept after the menu closed")
	}
}

func TestPausePanelSize(t *testing.T) {
	margin := style.DefaultPadding * 2
	if w, h := pausePanelSize(4000, 3000); w != pausePanelWidth || h != pausePanelHeight {
		t.Errorf("on a large screen %dx%d, want %dx%d", w, h, pausePanelWidth, pausePanelHeight)
	}
	if w, h := pausePanelSize(500, 300); w != 500-margin || h != 300-margin {
		t.Errorf("on a small screen %dx%d, want it to fit", w, h)
	}
}
