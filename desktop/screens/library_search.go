// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"image"
	"strings"
	"unicode/utf8"

	eimage "github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// maxSearchRunes is the most characters the search text holds. Longer
// text, typed or pasted, is cut to this length.
const maxSearchRunes = 256

// searchFieldWidth is the logical width of the search text field
const searchFieldWidth = 320

// Focus keys of the search bar's widgets and the name of their zone
const (
	searchFieldKey = "search-field"
	searchCloseKey = "search-close"
	searchZone     = "search"
)

// gameKeyPrefix starts the focus key of every game button
const gameKeyPrefix = "game-"

// searchBar is the library's filter: a text field and a close button in a
// window floating at the bottom-left of the screen. Its widgets are made
// anew for each ebitenui UI. ebitenui never removes the event handlers a
// container or UI adds to a widget, so a widget moved into a new tree
// would keep the old tree alive.
type searchBar struct {
	window *widget.Window
	field  *widget.TextInput
	close  *widget.Button
	inputs *widgets.TextInputGroup
}

// SearchRequests are the search bar actions taken during a UI update. The
// app carries them out after the update, because they rebuild the screen
// or remove the bar's window.
type SearchRequests struct {
	Changed bool // The search text changed
	Close   bool // The close button was pressed
	Submit  bool // Enter was pressed in the text field
}

// IsSearchOpen reports whether the search bar is shown
func (s *LibraryScreen) IsSearchOpen() bool {
	return s.searchOpen
}

// OpenSearch shows the search bar, with empty text. Rebuild the screen
// afterwards so the bar's widgets join the navigation.
func (s *LibraryScreen) OpenSearch() {
	if s.searchOpen {
		return
	}
	s.searchOpen = true
	s.setSearchText("")
	s.NewSearchWidgets()
}

// CloseSearch hides the search bar and clears its text. The next build
// focuses the game focused last before the bar, or the first game, and
// scrolls it into view. Remove the bar's window from the UI first.
func (s *LibraryScreen) CloseSearch() {
	if !s.searchOpen {
		return
	}
	s.searchOpen = false
	s.search = nil
	s.searchRequests = SearchRequests{}
	s.setSearchText("")
	s.searchFocusReturn = true
	if id, ok := strings.CutPrefix(s.lastGameKey, gameKeyPrefix); ok {
		if s.config.Values().Library.ViewMode == "list" {
			s.listSelectedID = id
		} else {
			s.iconSelectedID = id
		}
	}
}

// NewSearchWidgets makes the search bar's widgets, holding the current
// search text. Call it for each new ebitenui UI while the bar is open.
func (s *LibraryScreen) NewSearchWidgets() {
	if !s.searchOpen {
		s.search = nil
		return
	}

	bar := &searchBar{inputs: widgets.NewTextInputGroup()}
	bar.field = widgets.StyledTextInput("Filter", false, style.Px(searchFieldWidth),
		widget.TextInputOpts.Validation(limitSearchText),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			if args.InputText != s.searchText {
				s.setSearchText(args.InputText)
				s.searchRequests.Changed = true
			}
		}),
		widget.TextInputOpts.SubmitHandler(func(args *widget.TextInputChangedEventArgs) {
			s.searchRequests.Submit = true
		}),
		widget.TextInputOpts.AllowDuplicateSubmit(true),
	)
	bar.field.SetText(s.searchText)
	bar.inputs.Add(bar.field)

	bar.close = widgets.TextButton("X", style.ButtonPaddingSmall, func(args *widget.ButtonClickedEventArgs) {
		s.searchRequests.Close = true
	})

	background := style.OverlayBackground
	background.A = 153 // 60% opacity, as the notification overlay
	row := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(eimage.NewNineSliceColor(background)),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
			widget.RowLayoutOpts.Padding(widget.NewInsetsSimple(style.SmallSpacing)),
		)),
	)
	row.AddChild(bar.field, bar.close)
	bar.window = widget.NewWindow(widget.WindowOpts.Contents(row))
	s.search = bar
}

// SearchWindow returns the search bar's window, or nil while the bar is
// closed
func (s *LibraryScreen) SearchWindow() *widget.Window {
	if s.search == nil {
		return nil
	}
	return s.search.window
}

// SearchField returns the search bar's text field, or nil while the bar
// is closed
func (s *LibraryScreen) SearchField() *widget.TextInput {
	if s.search == nil {
		return nil
	}
	return s.search.field
}

// UpdateSearchInput handles the clipboard shortcuts in the search field.
// Call it each frame before the UI update.
func (s *LibraryScreen) UpdateSearchInput() {
	if s.search != nil {
		s.search.inputs.Update()
	}
}

// TakeSearchRequests returns the search bar actions taken since the last
// call and clears them
func (s *LibraryScreen) TakeSearchRequests() SearchRequests {
	r := s.searchRequests
	s.searchRequests = SearchRequests{}
	return r
}

// PlaceSearch puts the search bar at the bottom-left of a screen of the
// given size
func (s *LibraryScreen) PlaceSearch(width, height int) {
	if s.search == nil {
		return
	}
	prefW, prefH := s.search.window.GetContainer().PreferredSize()
	s.search.window.SetLocation(searchBarRect(prefW, prefH, width, height, style.OverlayMargin))
}

// FocusSearchResults sets the pending focus to the game to move to from
// the search bar
func (s *LibraryScreen) FocusSearchResults() {
	s.SetPendingFocus(s.searchReturnKey())
}

// NoteFocus records f as the game to return to from the search bar when
// it is a game. Call it each frame with the focused widget.
func (s *LibraryScreen) NoteFocus(f widget.Focuser) {
	if f == nil || f == s.lastFocused {
		return
	}
	s.lastFocused = f
	if key := s.focusKey(f); strings.HasPrefix(key, gameKeyPrefix) {
		s.lastGameKey = key
	}
}

// FindFocusInDirection adds the search bar's moves to the zone navigation.
// Up and Down from the text field, and Up from the close button, go to
// the game focused last. Down from a game with no game below it but a row
// below it goes on to the next game, as it does without the bar, instead
// of out to the bar.
func (s *LibraryScreen) FindFocusInDirection(current widget.Focuser, direction int) widget.Focuser {
	if s.searchOpen && current != nil {
		key := s.focusKey(current)
		switch {
		case key == searchFieldKey && (direction == types.DirUp || direction == types.DirDown),
			key == searchCloseKey && direction == types.DirUp:
			return s.target(s.searchReturnKey())
		case direction == types.DirDown && s.aboveShortLastRow(key):
			return s.FindFocusLinear(current, true)
		}
	}
	return s.BaseScreen.FindFocusInDirection(current, direction)
}

// setupSearchNavigation adds the search bar's zone below the games. Down
// from the bottom of the games and Up from the toolbar reach its close
// button, and Down from it wraps to the toolbar. above is the zone above
// the games, the toolbar or the update bar.
func (s *LibraryScreen) setupSearchNavigation(above string) {
	if s.search == nil {
		return
	}
	s.RegisterFocusWidget(searchFieldKey, s.search.field)
	s.RegisterFocusButton(searchCloseKey, s.search.close)
	s.RegisterNavZone(searchZone, types.NavZoneHorizontal, []string{searchFieldKey, searchCloseKey}, 0)
	s.SetNavTransition("toolbar", types.DirUp, searchZone, types.NavIndexLast)
	s.SetNavTransition(searchZone, types.DirDown, "toolbar", types.NavIndexFirst)
	if len(s.games) > 0 {
		s.SetNavTransition("content", types.DirDown, searchZone, types.NavIndexLast)
	} else {
		s.SetNavTransition(above, types.DirDown, searchZone, types.NavIndexLast)
	}
}

// resolveSearchFocus sets the pending focus once a build after closing
// the search bar has registered the games
func (s *LibraryScreen) resolveSearchFocus() {
	if s.searchFocusReturn {
		s.searchFocusReturn = false
		s.SetPendingFocus(s.searchReturnKey())
	}
}

// searchReturnKey is the focus key to move to from the search bar: the
// game focused last when it is still listed, else the first game, else
// the first toolbar button
func (s *LibraryScreen) searchReturnKey() string {
	if s.target(s.lastGameKey) != nil {
		return s.lastGameKey
	}
	if zone := s.navZones["content"]; zone != nil && len(zone.Keys) > 0 {
		return zone.Keys[0]
	}
	return "toolbar-icon"
}

// aboveShortLastRow reports whether key is a game in a grid with no game
// straight below it but with a row below it: the last row is short of it
func (s *LibraryScreen) aboveShortLastRow(key string) bool {
	if s.buttonToZone[key] != "content" {
		return false
	}
	zone := s.navZones["content"]
	if zone == nil || zone.Type != types.NavZoneGrid || zone.Columns <= 0 {
		return false
	}
	idx := -1
	for i, k := range zone.Keys {
		if k == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	total := len(zone.Keys)
	lastRow := (total - 1) / zone.Columns
	return idx/zone.Columns < lastRow && idx+zone.Columns >= total
}

// focusKey returns the key f is registered under, or "" when f is not a
// focus target
func (s *LibraryScreen) focusKey(f widget.Focuser) string {
	w := f.GetWidget()
	for key, t := range s.focusTargets {
		if t.GetWidget() == w {
			return key
		}
	}
	return ""
}

// setSearchText sets the search filter text and resets the scroll
// positions
func (s *LibraryScreen) setSearchText(text string) {
	s.searchText = text
	s.iconScrollTop = 0
	s.listScrollTop = 0
}

// limitSearchText is the search field's validation: it cuts text to
// maxSearchRunes characters
func limitSearchText(text string) (bool, *string) {
	if utf8.RuneCountInString(text) <= maxSearchRunes {
		return true, nil
	}
	cut := string([]rune(text)[:maxSearchRunes])
	return false, &cut
}

// searchBarRect places a search bar of preferred size prefW by prefH at
// the bottom-left of a screen, inset by margin and no wider than the
// screen less its margins
func searchBarRect(prefW, prefH, screenW, screenH, margin int) image.Rectangle {
	w := min(prefW, screenW-2*margin)
	if w < 0 {
		w = 0
	}
	bottom := screenH - margin
	return image.Rect(margin, bottom-prefH, margin+w, bottom)
}
