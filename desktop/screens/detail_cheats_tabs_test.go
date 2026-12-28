// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"fmt"
	goimage "image"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/types"
)

// noMetadataCallback is pagesCallback for a library with no metadata
type noMetadataCallback struct {
	pagesCallback
}

func (c *noMetadataCallback) GameMetadata(string) (content.GameMetadata, bool) {
	return content.GameMetadata{}, false
}

// TestDetailCheatsTabNavigation moves through the Button Codes tab, between
// the other two, with a list longer than the page: down from the tabs to
// the scroll bar and back up to the open tab, and each tab starting at the
// top.
func TestDetailCheatsTabNavigation(t *testing.T) {
	useTempDataDir(t)
	codes := make([]string, 100)
	for i := range codes {
		codes[i] = fmt.Sprintf(`{"name": "Code %d", "input": "A, B"}`, i)
	}
	files := fstest.MapFS{"aaaa.json": {Data: []byte(`{"buttons": [{"crc32": ["11111111"], "codes": [` + strings.Join(codes, ",") + `]}],
		"passwords": [{"crc32": ["11111111"], "lists": [{"name": "Levels", "rows": [{"password": "ABCD", "effect": "Level 1"}]}]}]}`)}}
	lib := storage.DefaultLibrary()
	lib.AddGame(storage.GameEntry{GameID: "aaaa", Carts: []storage.GameCart{{File: "a.bin", CRC32: "11111111"}}})
	s := NewDetailScreen(&noMetadataCallback{}, lib, storage.DefaultConfig(), nil, 0, false, cheats.SystemSaturn, cheats.SpaceSet(cheats.SpaceBus, cheats.SpaceFlat), files, true, nil)
	s.SetGame("aaaa")

	screen := ebiten.NewImage(1200, 720)
	build := func() {
		s.SaveScrollPosition()
		s.ClearFocusButtons()
		page := s.cheatsPage.Build(&s.BaseScreen)
		s.setupCheatsNav()
		page.SetLocation(goimage.Rect(300, 60, 300+s.contentWidth(), 700))
		// Containers place their children when they are drawn
		page.Render(screen)
	}
	build()
	if got := s.FindFocusInDirection(s.focusTargets["cheat-add"], types.DirUp); got != s.focusTargets["cheats-tab-device"] {
		t.Errorf("Up from Add Cheat = %v, want the Cheat Codes tab", got)
	}
	if got := s.FindFocusInDirection(s.focusTargets["scrollbar"], types.DirUp); got != s.focusTargets["cheats-tab-device"] {
		t.Errorf("Up from the scroll bar of Cheat Codes = %v, want its tab", got)
	}
	pressFocusTarget(t, s, "cheats-tab-buttons")
	build()

	tab, bar := s.focusTargets["cheats-tab-buttons"], s.focusTargets["scrollbar"]
	if view, list := s.scrollContainer.ViewRect(), s.scrollContainer.ContentRect(); list.Dx() > view.Dx() {
		t.Errorf("the list is %d wide in a view %d wide", list.Dx(), view.Dx())
	}
	if got := s.FindFocusInDirection(tab, types.DirDown); got != bar {
		t.Fatalf("Down from the tab = %v, want the scroll bar", got)
	}
	if !s.ScrollBy(bar, types.DirDown) {
		t.Error("Down on the scroll bar did not scroll")
	}
	if !s.ScrollBy(bar, types.DirUp) || s.ScrollBy(bar, types.DirUp) {
		t.Error("Up on the scroll bar did not scroll to the top and stop there")
	}
	if got := s.FindFocusInDirection(bar, types.DirUp); got != tab {
		t.Errorf("Up from the scroll bar = %v, want the open tab", got)
	}
	if got := s.FindFocusInDirection(bar, types.DirLeft); got != tab {
		t.Errorf("Left from the scroll bar = %v, want the tab it was entered from", got)
	}
	if got := s.FindFocusInDirection(tab, types.DirLeft); got != s.focusTargets["cheats-tab-device"] {
		t.Errorf("Left from the second tab = %v, want the first", got)
	}
	if got := s.FindFocusInDirection(tab, types.DirRight); got != s.focusTargets["cheats-tab-passwords"] {
		t.Errorf("Right from the second tab = %v, want the third", got)
	}

	// A rebuild keeps the place in the list; the other tab starts at the top
	s.scrollContainer.SetScrollTop(0.5)
	build()
	if s.scrollContainer.ScrollTop != 0.5 {
		t.Errorf("scroll after a rebuild = %v, want 0.5", s.scrollContainer.ScrollTop)
	}
	pressFocusTarget(t, s, "cheats-tab-device")
	build()
	if s.scrollContainer.ScrollTop != 0 {
		t.Errorf("scroll after changing tab = %v, want 0", s.scrollContainer.ScrollTop)
	}
	if _, ok := s.focusTargets["cheat-add"].(*widget.Button); !ok {
		t.Error("Cheat Codes not shown after pressing its tab")
	}
}
