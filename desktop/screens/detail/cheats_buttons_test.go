// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"slices"
	"strings"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/content"
)

func TestButtonCodeTexts(t *testing.T) {
	c, focus := newTabbedSection(twoCarts("game"))
	page := widget.NewContainer()
	c.buildButtons(focus, page)
	want := []string{"Test", "Buttons", "Hold(A+B)", "Where", "Power on", "Warning", "Erases saved games"}
	got := texts(page)
	// The file label is the cartridge's own name
	if len(got) == 0 || !strings.HasPrefix(got[0], "For ") {
		t.Fatalf("texts = %q, want a file label first", got)
	}
	if !slices.Equal(got[1:], want) {
		t.Errorf("texts = %q, want %q", got[1:], want)
	}
}

// TestButtonCodeRowWidth checks that a row with texts too wide for one
// line is no wider than the page
func TestButtonCodeRowWidth(t *testing.T) {
	long := strings.Repeat("Up, Down, Left, Right, ", 12) + "Start"
	text := content.EntryText{Name: long, Where: long, Effect: long, Note: long, Warning: long}
	row := buildCodeRow(content.ButtonCode{EntryText: text, Input: long}, 500)
	if got, _ := row.PreferredSize(); got > 500 {
		t.Errorf("row is %d wide, want at most 500", got)
	}
}
