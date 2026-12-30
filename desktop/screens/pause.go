// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"slices"
	"strconv"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/screens/detail"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// Logical sizes of the pause menu
const (
	pausePanelWidth  = 720
	pausePanelHeight = 480
	pauseButtonWidth = 320 // the full width buttons of the Game tab
	pauseStateWidth  = 120 // Save and Load
	pauseSlotWidth   = 40  // a slot number
)

// pauseDimAlpha is how strongly the game behind the pause menu is dimmed
const pauseDimAlpha = 128

// Navigation zones of the pause menu
const (
	pauseTabsZone   = "pause-tabs"
	pauseGameZone   = "pause-game"      // the full width buttons of the Game tab
	pauseResetZone  = "pause-reset-row" // Exit and Reset, for a core that has a reset
	pauseSlotsZone  = "pause-slots"     // the slot numbers
	pauseStatesZone = "pause-states"    // Save and Load
	pauseDiscsZone  = "pause-discs"     // the discs
	pauseBarZone    = "pause-scrollbar" // the scroll bar of a list with nothing to select
)

// Focus keys of the pause menu
const (
	pauseResumeKey    = "pause-resume"
	pauseLibraryKey   = "pause-library"
	pauseExitKey      = "pause-exit"
	pauseResetKey     = "pause-reset"
	pauseSaveKey      = "pause-save"
	pauseLoadKey      = "pause-load"
	pauseScrollBarKey = "pause-bar"
)

// PauseTab is a tab of the pause menu
type PauseTab int

const (
	PauseTabGame         PauseTab = iota // resume, leaving the game, and reset
	PauseTabStates                       // the save state slots
	PauseTabDiscs                        // the discs the game can be changed to
	PauseTabAchievements                 // the game's achievements
	PauseTabCheats                       // the game's own button codes and passwords
)

// PauseActions are what the pause menu's buttons do
type PauseActions struct {
	Resume     func()
	Library    func()
	Exit       func()
	Slot       func() int      // the current save state slot
	SelectSlot func(slot int)  // makes slot the current one
	SaveState  func()          // saves to the current slot
	LoadState  func()          // loads the current slot
	Reset      func()          // presses the console's reset button
	ChangeDisc func(index int) // changes to the PauseDisc with index
}

// PauseDisc is a disc on the Discs tab
type PauseDisc struct {
	Index int // the disc's place in the game's library entry
	Label string
}

// PauseGame is what the pause menu shows for the running game
type PauseGame struct {
	Reset     bool        // the core has a reset button
	SaveSlots int         // save state slots, 0 when the core has no save states
	Discs     []PauseDisc // the discs the game can be changed to
	Buttons   []content.ButtonCode
	Passwords []content.PasswordList
}

// PauseScreen is the menu shown over a paused game: a window with a tab
// bar. A plain action is a button on the Game tab, and anything with
// choices has a tab of its own, shown only when the running game has
// something for it.
type PauseScreen struct {
	BaseScreen // Embedded for navigation and focus restoration

	actions      PauseActions
	achievements PauseAchievements // nil when there are none
	rebuild      func()            // asks for a Build after a change
	game         PauseGame
	tab          PauseTab             // the open tab
	confirm      widgets.ConfirmPress // the two-press Reset and discs
	badges       badgeImages
}

// pauseTab is a tab shown in the menu: its focus key and label, the key of
// the widget under the tab bar that is focused when the menu opens on it,
// and what creates its content
type pauseTab struct {
	tab        PauseTab
	key, label string
	first      string
	build      func(open, width int) widget.PreferredSizeLocateableWidget
}

// NewPauseScreen creates the pause menu. achievements is nil when the
// application has none. rebuild is called when the menu has to be built
// again.
func NewPauseScreen(actions PauseActions, achievements PauseAchievements, rebuild func()) *PauseScreen {
	s := &PauseScreen{actions: actions, achievements: achievements, rebuild: rebuild}
	s.InitBase()
	return s
}

// SetGame sets what the menu shows for the game that is now running
func (s *PauseScreen) SetGame(game PauseGame) {
	s.game = game
}

// OnEnter opens the menu on tab, at the top, with the tab's first widget
// focused. A tab the game does not have opens the Game tab.
func (s *PauseScreen) OnEnter(tab PauseTab) {
	tabs := s.tabs()
	i := max(0, tabIndex(tabs, tab))
	s.tab = tabs[i].tab
	s.confirm.Disarm()
	s.ResetScrollPosition()
	s.SetPendingFocus(tabs[i].first)
}

// OnExit releases what the menu holds for display
func (s *PauseScreen) OnExit() {
	s.badges = badgeImages{}
	s.confirm.Disarm()
	s.ResetScrollPosition()
	s.ClearFocusButtons()
}

// Tab returns the open tab
func (s *PauseScreen) Tab() PauseTab {
	return s.tab
}

// HasTab reports whether the running game has something for tab
func (s *PauseScreen) HasTab(tab PauseTab) bool {
	return tabIndex(s.tabs(), tab) >= 0
}

// tabs returns the tabs to show, in order
func (s *PauseScreen) tabs() []pauseTab {
	tabs := []pauseTab{{PauseTabGame, "pause-tab-game", "Game", pauseResumeKey, s.buildGame}}
	if s.game.SaveSlots > 0 {
		tabs = append(tabs, pauseTab{PauseTabStates, "pause-tab-states", "Save States", slotKey(s.actions.Slot()), s.buildStates})
	}
	if len(s.game.Discs) > 0 {
		tabs = append(tabs, pauseTab{PauseTabDiscs, "pause-tab-discs", "Discs", discKey(s.game.Discs[0].Index), s.buildDiscs})
	}
	if s.achievements != nil && len(s.achievements.GetCachedAchievements()) > 0 {
		tabs = append(tabs, pauseTab{PauseTabAchievements, "pause-tab-achievements", "Achievements", pauseScrollBarKey, s.buildAchievements})
	}
	if len(s.game.Buttons) > 0 || len(s.game.Passwords) > 0 {
		tabs = append(tabs, pauseTab{PauseTabCheats, "pause-tab-cheats", "Cheats", pauseScrollBarKey, s.buildCheats})
	}
	return tabs
}

// tabIndex returns the index of tab in tabs, -1 when it is not there
func tabIndex(tabs []pauseTab, tab PauseTab) int {
	return slices.IndexFunc(tabs, func(t pauseTab) bool { return t.tab == tab })
}

// openTab returns the open tab
func (s *PauseScreen) openTab() pauseTab {
	tabs := s.tabs()
	return tabs[max(0, tabIndex(tabs, s.tab))]
}

// FirstFocus returns the widget to focus when nothing in the menu is
func (s *PauseScreen) FirstFocus() widget.Focuser {
	return s.target(s.openTab().first)
}

// FindFocusInDirection returns the widget to focus from current in
// direction, nil when there is nowhere to go. From the scroll bar of a list
// with nothing to select, Left goes to the open tab.
func (s *PauseScreen) FindFocusInDirection(current widget.Focuser, direction int) widget.Focuser {
	if tab := s.openTab(); direction == types.DirLeft && tab.first == pauseScrollBarKey && s.scrollBarOf(current) != nil {
		return s.target(tab.key)
	}
	return s.BaseScreen.FindFocusInDirection(current, direction)
}

// EnsureFocusedVisible scrolls the open tab's list to show focused when it is
// a button of the list
func (s *PauseScreen) EnsureFocusedVisible(focused widget.Focuser) {
	if focused == nil || s.scrollContainer == nil || !s.scrollContainer.Contains(focused.GetWidget()) {
		return
	}
	s.BaseScreen.EnsureFocusedVisible(focused, nil)
}

// ScrollPage scrolls the open tab's list a page, down for a positive dir
// and up for a negative one
func (s *PauseScreen) ScrollPage(dir int) {
	if s.scrollContainer == nil {
		return
	}
	// A step is a quarter of the view
	for range 4 {
		s.scrollContainer.ScrollStep(dir)
	}
}

// ScrollToEnd scrolls the open tab's list to its end for a positive dir
// and to its top for a negative one
func (s *PauseScreen) ScrollToEnd(dir int) {
	if s.scrollContainer == nil {
		return
	}
	for s.scrollContainer.ScrollStep(dir) {
	}
}

// pausePanelSize returns the size of the menu's window on a screen width by
// height pixels. It is the same for every tab.
func pausePanelSize(width, height int) (int, int) {
	margin := style.DefaultPadding * 2
	return min(style.Px(pausePanelWidth), width-margin), min(style.Px(pausePanelHeight), height-margin)
}

// Build creates the menu for a screen width by height pixels: the window
// in the middle and everything around it dimmed
func (s *PauseScreen) Build(width, height int) *widget.Container {
	s.ClearFocusButtons()
	tabs := s.tabs()
	open := max(0, tabIndex(tabs, s.tab))
	s.tab = tabs[open].tab

	// The space around the window sets its size, so a long list cannot
	// make it taller
	panelW, panelH := pausePanelSize(width, height)
	left, top := (width-panelW)/2, (height-panelH)/2
	dim := style.DimOverlay
	dim.A = pauseDimAlpha
	root := fillWith(image.NewNineSliceColor(dim), &widget.Insets{
		Left: left, Right: width - panelW - left, Top: top, Bottom: height - panelH - top,
	})
	line := max(1, style.Px(1))
	border := fillWith(image.NewNineSliceColor(style.Border), widget.NewInsetsSimple(line))
	root.AddChild(border)

	panel := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Background)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(style.DefaultPadding)),
			widget.GridLayoutOpts.Spacing(0, style.DefaultSpacing),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
		)),
	)
	border.AddChild(panel)
	panel.AddChild(s.buildTabs(tabs, open))
	panel.AddChild(tabs[open].build(open, panelW-2*(line+style.DefaultPadding)))
	return root
}

// fillWith creates a container with the background bg whose child fills it
// inside padding
func fillWith(bg *image.NineSlice, padding *widget.Insets) *widget.Container {
	return widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(bg),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Padding(padding),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		)),
	)
}

// buildTabs creates the tab bar and registers its zone
func (s *PauseScreen) buildTabs(tabs []pauseTab, open int) *widget.Container {
	bar := widgets.NewTabBar()
	var keys []string
	for i, t := range tabs {
		btn := bar.AddTab(t.label, i == open, func(*widget.ButtonClickedEventArgs) {
			if s.tab != t.tab {
				s.tab = t.tab
				s.confirm.Disarm()
				s.ResetScrollPosition()
			}
			s.SetPendingFocus(t.key)
			s.rebuild()
		})
		s.RegisterFocusButton(t.key, btn)
		keys = append(keys, t.key)
	}
	s.RegisterNavZone(pauseTabsZone, types.NavZoneHorizontal, keys, 0)
	return bar.Container
}

// linkTabs joins the tab bar to the zone under it: Down from a tab goes to
// index in zone, and Up from zone to the open tab
func (s *PauseScreen) linkTabs(open int, zone string, index int) {
	s.SetNavTransition(pauseTabsZone, types.DirDown, zone, index)
	s.SetNavTransition(zone, types.DirUp, pauseTabsZone, open)
}

// pauseButton is a button of the menu: its focus key, label, and action,
// and whether it takes a second press to act
type pauseButton struct {
	key, label string
	action     func()
	confirm    bool
}

// pauseRow creates an empty row for buttons, spacing pixels apart, in the
// middle of the column it is added to
func pauseRow(spacing int) *widget.Container {
	return widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(widget.RowLayoutOpts.Spacing(spacing))),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{
			Position: widget.RowLayoutPositionCenter,
		})),
	)
}

// addButtons adds buttons to parent, each at least minWidth pixels wide,
// and registers them as a zone of zoneType
func (s *PauseScreen) addButtons(parent *widget.Container, zone, zoneType string, minWidth int, buttons []pauseButton) {
	var keys []string
	for _, b := range buttons {
		var btn *widget.Button
		if b.confirm {
			btn = s.confirm.Button(b.key, b.label, style.ButtonPaddingMedium, s, s.rebuild, b.action)
		} else {
			btn = widgets.TextButton(b.label, style.ButtonPaddingMedium, func(*widget.ButtonClickedEventArgs) { b.action() })
		}
		btn.GetWidget().MinWidth = minWidth
		parent.AddChild(btn)
		s.RegisterFocusButton(b.key, btn)
		keys = append(keys, b.key)
	}
	s.RegisterNavZone(zone, zoneType, keys, 0)
}

// buildGame creates the Game tab. A core without a reset has a list of full
// width buttons. With one, Exit and Reset, the less used, share a row under
// the others. Down goes to Exit, so Reset is not passed on the way, and it
// takes two presses.
func (s *PauseScreen) buildGame(open, _ int) widget.PreferredSizeLocateableWidget {
	// The full width is two halves and the space between them, so the row
	// lines up with the buttons over it
	half := (style.Px(pauseButtonWidth) - style.DefaultSpacing) / 2
	full := 2*half + style.DefaultSpacing

	buttons := []pauseButton{
		{key: pauseResumeKey, label: "Resume", action: s.actions.Resume},
		{key: pauseLibraryKey, label: "Library", action: s.actions.Library},
	}
	exit := pauseButton{key: pauseExitKey, label: "Exit", action: s.actions.Exit}
	if !s.game.Reset {
		buttons = append(buttons, exit)
	}
	list := widgets.CenteredContainer(style.DefaultSpacing)
	s.addButtons(list, pauseGameZone, types.NavZoneVertical, full, buttons)
	s.linkTabs(open, pauseGameZone, types.NavIndexFirst)
	if !s.game.Reset {
		return centered(list)
	}

	row := pauseRow(style.DefaultSpacing)
	s.addButtons(row, pauseResetZone, types.NavZoneHorizontal, half, []pauseButton{
		exit,
		{key: pauseResetKey, label: "Reset", action: s.actions.Reset, confirm: true},
	})
	s.SetNavTransition(pauseGameZone, types.DirDown, pauseResetZone, types.NavIndexFirst)
	s.SetNavTransition(pauseResetZone, types.DirUp, pauseGameZone, types.NavIndexLast)

	column := widgets.CenteredContainer(style.LargeSpacing)
	column.AddChild(list)
	column.AddChild(row)
	return centered(column)
}

// centered creates a container with child in its middle
func centered(child *widget.Container) *widget.Container {
	page := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewAnchorLayout()))
	page.AddChild(child)
	return page
}

// slotKey returns the focus key of a slot number
func slotKey(slot int) string {
	return "pause-slot-" + strconv.Itoa(slot)
}

// buildStates creates the Save States tab: the slot numbers with the
// current one active, over Save and Load for that slot
func (s *PauseScreen) buildStates(open, _ int) widget.PreferredSizeLocateableWidget {
	current := s.actions.Slot()
	slots := pauseRow(style.SmallSpacing)
	var keys []string
	for slot := range s.game.SaveSlots {
		btn := widgets.ToggleButton(strconv.Itoa(slot), slot == current, func(*widget.ButtonClickedEventArgs) {
			s.actions.SelectSlot(slot)
			s.SetPendingFocus(slotKey(slot))
			s.rebuild()
		})
		btn.GetWidget().MinWidth = style.Px(pauseSlotWidth)
		slots.AddChild(btn)
		s.RegisterFocusButton(slotKey(slot), btn)
		keys = append(keys, slotKey(slot))
	}
	s.RegisterNavZone(pauseSlotsZone, types.NavZoneHorizontal, keys, 0)

	states := pauseRow(style.DefaultSpacing)
	s.addButtons(states, pauseStatesZone, types.NavZoneHorizontal, style.Px(pauseStateWidth), []pauseButton{
		{key: pauseSaveKey, label: "Save", action: s.actions.SaveState},
		{key: pauseLoadKey, label: "Load", action: s.actions.LoadState},
	})
	s.linkTabs(open, pauseSlotsZone, current)
	s.SetNavTransition(pauseSlotsZone, types.DirDown, pauseStatesZone, types.NavIndexFirst)
	s.SetNavTransition(pauseStatesZone, types.DirUp, pauseSlotsZone, current)

	column := widgets.CenteredContainer(style.LargeSpacing)
	column.AddChild(slots)
	column.AddChild(states)
	return centered(column)
}

// discKey returns the focus key of a disc
func discKey(index int) string {
	return "pause-disc-" + strconv.Itoa(index)
}

// buildDiscs creates the Discs tab: a button for each disc, under a line
// saying what a change can do. A disc takes two presses.
func (s *PauseScreen) buildDiscs(open, width int) widget.PreferredSizeLocateableWidget {
	rowWidth := widgets.PageRowWidth(width)
	// Room for the text of the first press
	labelWidth := float64(rowWidth-style.ButtonPaddingMedium*2) - style.MeasureWidth("Confirm ")

	rows := listRows()
	var keys []string
	for _, d := range s.game.Discs {
		label, _ := style.TruncateToWidth(d.Label, *style.FontFace(), labelWidth)
		key := discKey(d.Index)
		btn := s.confirm.Button(key, label, style.ButtonPaddingMedium, s, s.rebuild, func() { s.actions.ChangeDisc(d.Index) })
		btn.GetWidget().MinWidth = rowWidth
		rows.AddChild(btn)
		s.RegisterFocusButton(key, btn)
		keys = append(keys, key)
	}
	s.RegisterNavZone(pauseDiscsZone, types.NavZoneVertical, keys, 0)
	view := s.scrollView(rows)
	s.linkTabs(open, pauseDiscsZone, types.NavIndexFirst)

	note := widgets.WrappedText("Some games restart when the disc is changed. Save first.", style.TextSecondary, width, 0)
	return pageUnder(note, view)
}

// pageUnder creates a page of view, which takes the height left under header
func pageUnder(header, view widget.PreferredSizeLocateableWidget) *widget.Container {
	page := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Spacing(0, style.DefaultSpacing),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
	)))
	page.AddChild(header)
	page.AddChild(view)
	return page
}

// scrollView creates a column of rows that scrolls
func (s *PauseScreen) scrollView(rows *widget.Container) widget.PreferredSizeLocateableWidget {
	view, bar, wrapper := widgets.ScrollableContainer(widgets.PageScrollOpts(rows))
	s.SetScrollContainer(view)
	s.RegisterScrollBar(pauseScrollBarKey, view, bar)
	s.RestoreScrollPosition()
	return wrapper
}

// list creates a column of rows with nothing to select that scrolls
func (s *PauseScreen) list(open int, rows *widget.Container) widget.PreferredSizeLocateableWidget {
	wrapper := s.scrollView(rows)
	s.RegisterNavZone(pauseBarZone, types.NavZoneVertical, []string{pauseScrollBarKey}, 0)
	s.linkTabs(open, pauseBarZone, types.NavIndexFirst)
	return wrapper
}

// listRows creates an empty column for the rows of a list
func listRows() *widget.Container {
	return widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		widget.RowLayoutOpts.Spacing(style.SmallSpacing),
	)))
}

// buildCheats creates the Cheats tab
func (s *PauseScreen) buildCheats(open, width int) widget.PreferredSizeLocateableWidget {
	return s.list(open, s.cheatRows(widgets.PageRowWidth(width)))
}

// cheatRows creates the list of the Cheats tab, width pixels wide: the
// button codes under a heading, then each password list under its own
func (s *PauseScreen) cheatRows(width int) *widget.Container {
	rows := listRows()
	if len(s.game.Buttons) > 0 {
		rows.AddChild(widgets.SectionHeader("Button Codes"))
		detail.AddButtonCodes(rows, s.game.Buttons, width)
	}
	detail.AddPasswords(rows, s.game.Passwords, width)
	return rows
}
