// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/types"
)

// newSearchNavScreen returns a library screen with the toolbar, games
// game-g0 to game-g<games-1> laid out in columns, and, when open, the
// search bar, with navigation set up as Build sets it up
func newSearchNavScreen(games, columns int, view string, open bool) *LibraryScreen {
	s := &LibraryScreen{config: storage.DefaultConfig()}
	s.InitBase()
	s.config.SetViewMode(view)
	for _, key := range []string{"toolbar-icon", "toolbar-list", "toolbar-sort", "toolbar-favorites", "toolbar-settings"} {
		s.RegisterFocusButton(key, testButton())
	}
	for i := 0; i < games; i++ {
		id := fmt.Sprintf("g%d", i)
		s.games = append(s.games, storage.GameEntry{GameID: id})
		s.RegisterFocusButton(gameKeyPrefix+id, testButton())
	}
	if open {
		s.searchOpen = true
		s.search = &searchBar{field: widget.NewTextInput(), close: testButton()}
	}
	s.setupNavigation(columns, false)
	return s
}

// assertMove checks that direction from the target under from moves to
// the target under want
func assertMove(t *testing.T, s *LibraryScreen, from string, direction int, want string) {
	t.Helper()
	got := s.FindFocusInDirection(s.target(from), direction)
	if got == nil {
		t.Fatalf("move %d from %s: got nil, want %s", direction, from, want)
	}
	if key := s.focusKey(got); key != want {
		t.Errorf("move %d from %s: got %s, want %s", direction, from, key, want)
	}
}

func TestSearchNavDownFromBottomRowReachesClose(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	assertMove(t, s, "game-g4", types.DirDown, searchCloseKey)
}

func TestSearchNavDownFromLastListRowReachesClose(t *testing.T) {
	s := newSearchNavScreen(4, 1, "list", true)
	assertMove(t, s, "game-g3", types.DirDown, searchCloseKey)
}

func TestSearchNavDownAboveShortLastRowGoesToNextGame(t *testing.T) {
	// g2 ends the first row; the last row holds only g3 and g4
	s := newSearchNavScreen(5, 3, "icon", true)
	assertMove(t, s, "game-g2", types.DirDown, "game-g3")
}

func TestSearchNavDownWithinGridStays(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	assertMove(t, s, "game-g1", types.DirDown, "game-g4")
}

func TestSearchNavToolbarUpReachesClose(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	assertMove(t, s, "toolbar-sort", types.DirUp, searchCloseKey)
}

func TestSearchNavCloseDownWrapsToToolbar(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	assertMove(t, s, searchCloseKey, types.DirDown, "toolbar-icon")
}

func TestSearchNavCloseLeftReachesField(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	assertMove(t, s, searchCloseKey, types.DirLeft, searchFieldKey)
}

func TestSearchNavReturnsToLastGame(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	s.NoteFocus(s.target("game-g4"))
	s.NoteFocus(s.target(searchFieldKey))

	assertMove(t, s, searchFieldKey, types.DirUp, "game-g4")
	assertMove(t, s, searchFieldKey, types.DirDown, "game-g4")
	assertMove(t, s, searchCloseKey, types.DirUp, "game-g4")
}

func TestSearchNavReturnsToFirstGameWhenLastGameNotListed(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	s.lastGameKey = "game-filtered-out"

	assertMove(t, s, searchFieldKey, types.DirUp, "game-g0")
}

func TestSearchNavNoGames(t *testing.T) {
	s := newSearchNavScreen(0, 3, "icon", true)

	assertMove(t, s, "toolbar-list", types.DirDown, searchCloseKey)
	assertMove(t, s, "toolbar-list", types.DirUp, searchCloseKey)
	assertMove(t, s, searchFieldKey, types.DirUp, "toolbar-icon")
	assertMove(t, s, searchCloseKey, types.DirDown, "toolbar-icon")
}

func TestSearchNavClosedKeepsGameNavigation(t *testing.T) {
	s := newSearchNavScreen(5, 3, "icon", false)

	// Up from the toolbar wraps to the games, not to a search zone
	got := s.FindFocusInDirection(s.target("toolbar-icon"), types.DirUp)
	if got == nil || !strings.HasPrefix(s.focusKey(got), gameKeyPrefix) {
		t.Error("Up from the toolbar should wrap to a game")
	}
	// No game below and no bar: the linear fallback in the app moves on
	if got := s.FindFocusInDirection(s.target("game-g4"), types.DirDown); got != nil {
		t.Errorf("Down from the last row with the bar closed = %s, want nil", s.focusKey(got))
	}
}

func TestNoteFocusKeepsLastGame(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)

	s.NoteFocus(s.target("game-g2"))
	s.NoteFocus(s.target("toolbar-sort"))
	s.NoteFocus(nil)

	if s.lastGameKey != "game-g2" {
		t.Errorf("lastGameKey = %q, want game-g2", s.lastGameKey)
	}
}

func TestCloseSearchClearsAndReturnsFocus(t *testing.T) {
	for _, view := range []string{"icon", "list"} {
		t.Run(view, func(t *testing.T) {
			s := newSearchNavScreen(6, 3, view, true)
			s.searchText = "son"
			s.iconScrollTop = 0.5
			s.listScrollTop = 0.5
			s.lastGameKey = "game-g4"
			s.searchRequests = SearchRequests{Changed: true}

			s.CloseSearch()

			if s.IsSearchOpen() || s.search != nil {
				t.Error("search should be closed with no widgets")
			}
			if s.searchText != "" {
				t.Errorf("searchText = %q, want empty", s.searchText)
			}
			if s.iconScrollTop != 0 || s.listScrollTop != 0 {
				t.Error("scroll positions should reset")
			}
			if s.TakeSearchRequests() != (SearchRequests{}) {
				t.Error("pending requests should be dropped")
			}
			selected := s.iconSelectedID
			if view == "list" {
				selected = s.listSelectedID
			}
			if selected != "g4" {
				t.Errorf("selected ID = %q, want g4", selected)
			}

			s.resolveSearchFocus()
			if got := s.GetPendingFocus(); got == nil || s.focusKey(got) != "game-g4" {
				t.Error("pending focus should be game-g4")
			}
			if s.searchFocusReturn {
				t.Error("searchFocusReturn should clear once resolved")
			}
		})
	}
}

func TestResolveSearchFocusOnlyAfterClose(t *testing.T) {
	s := newSearchNavScreen(6, 3, "icon", true)
	s.resolveSearchFocus()
	if s.GetPendingFocus() != nil {
		t.Error("no focus should be pending without a close")
	}
}

func TestOpenSearchStartsEmpty(t *testing.T) {
	s := &LibraryScreen{config: storage.DefaultConfig()}
	s.InitBase()
	s.iconScrollTop = 0.5

	s.OpenSearch()

	if !s.IsSearchOpen() {
		t.Fatal("search should be open")
	}
	if s.SearchWindow() == nil || s.SearchField() == nil {
		t.Fatal("open search should have its widgets")
	}
	if got := s.SearchField().GetText(); got != "" {
		t.Errorf("field text = %q, want empty", got)
	}
	if s.iconScrollTop != 0 {
		t.Error("scroll position should reset")
	}
}

func TestNewSearchWidgetsKeepText(t *testing.T) {
	s := &LibraryScreen{config: storage.DefaultConfig()}
	s.InitBase()
	s.OpenSearch()
	s.searchText = "sonic"
	old := s.SearchField()

	s.NewSearchWidgets()

	if s.SearchField() == old {
		t.Error("NewSearchWidgets should make a new field")
	}
	if got := s.SearchField().GetText(); got != "sonic" {
		t.Errorf("field text = %q, want sonic", got)
	}
	if s.TakeSearchRequests().Changed {
		t.Error("restoring the text is not a change")
	}
}

func TestNewSearchWidgetsClosed(t *testing.T) {
	s := &LibraryScreen{config: storage.DefaultConfig()}
	s.InitBase()

	s.NewSearchWidgets()

	if s.SearchWindow() != nil || s.SearchField() != nil {
		t.Error("closed search should have no widgets")
	}
}

func TestTakeSearchRequestsClears(t *testing.T) {
	s := &LibraryScreen{}
	s.searchRequests = SearchRequests{Changed: true, Close: true, Submit: true}

	if got := s.TakeSearchRequests(); got != (SearchRequests{Changed: true, Close: true, Submit: true}) {
		t.Errorf("TakeSearchRequests = %+v", got)
	}
	if got := s.TakeSearchRequests(); got != (SearchRequests{}) {
		t.Errorf("second TakeSearchRequests = %+v, want none", got)
	}
}

func TestLimitSearchText(t *testing.T) {
	if ok, repl := limitSearchText("sonic"); !ok || repl != nil {
		t.Errorf("short text: ok=%v repl=%v, want accepted", ok, repl)
	}

	atLimit := strings.Repeat("a", maxSearchRunes)
	if ok, _ := limitSearchText(atLimit); !ok {
		t.Error("text at the limit should be accepted")
	}

	// Multi-byte characters count as one each
	wide := strings.Repeat(string(rune(0x65E5)), maxSearchRunes+3)
	ok, repl := limitSearchText(wide)
	if ok || repl == nil {
		t.Fatal("text over the limit should be replaced")
	}
	if n := utf8.RuneCountInString(*repl); n != maxSearchRunes {
		t.Errorf("replacement has %d characters, want %d", n, maxSearchRunes)
	}
	if !utf8.ValidString(*repl) {
		t.Error("replacement should be valid UTF-8")
	}
}

func TestSearchBarRect(t *testing.T) {
	tests := []struct {
		name                        string
		prefW, prefH, screenW, scrH int
		want                        image.Rectangle
	}{
		{"fits", 300, 40, 1000, 800, image.Rect(8, 752, 308, 792)},
		{"narrow screen", 300, 40, 200, 800, image.Rect(8, 752, 192, 792)},
		{"no room", 300, 40, 10, 800, image.Rect(8, 752, 8, 792)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := searchBarRect(tt.prefW, tt.prefH, tt.screenW, tt.scrH, 8); got != tt.want {
				t.Errorf("searchBarRect = %v, want %v", got, tt.want)
			}
		})
	}
}
