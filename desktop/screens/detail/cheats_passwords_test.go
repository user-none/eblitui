// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"fmt"
	goimage "image"
	"slices"
	"strings"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/content"
)

func TestPasswordTexts(t *testing.T) {
	c, focus := newTabbedSection(twoCarts("game"))
	c.set.Passwords[0].Warning = "Erases saved games"
	page := widget.NewContainer()
	c.buildPasswords(focus, page)
	want := []string{"Levels", "Password screen", "Warning: Erases saved games", "Level 1", "ABCD", "Level 2", "EFGH"}
	got := texts(page)
	// The file label is the cartridge's own name
	if len(got) == 0 || !strings.HasPrefix(got[0], "For ") {
		t.Fatalf("texts = %q, want a file label first", got)
	}
	if !slices.Equal(got[1:], want) {
		t.Errorf("texts = %q, want %q", got[1:], want)
	}
}

// TestPasswordRowWidth checks that a row with texts too wide for one line
// is no wider than the page
func TestPasswordRowWidth(t *testing.T) {
	long := strings.Repeat("Up, Down, Left, Right, ", 12) + "Start"
	r := content.PasswordRow{Password: long, Effect: long}
	effect, password := passwordWidths([]content.PasswordList{{Rows: []content.PasswordRow{r}}}, 500)
	if got, _ := buildPasswordRow(r, effect, password).PreferredSize(); got > 500 {
		t.Errorf("row is %d wide, want at most 500", got)
	}
}

// TestLongPasswordShownWhole checks that a password with no spaces is on
// one line beside a long effect on the narrowest page, and that one too
// long for its row is wrapped with every character shown
func TestLongPasswordShownWhole(t *testing.T) {
	const width = 600
	for _, tt := range []struct {
		password string
		oneLine  bool
	}{
		{"7R2KVL6RSZXSK6NHGSDCB720663R12H0785P", true},
		{strings.Repeat("WMQ", 40), false},
	} {
		r := content.PasswordRow{Password: tt.password, Effect: "Start at the tavern with a sword and many more items"}
		effect, password := passwordWidths([]content.PasswordList{{Rows: []content.PasswordRow{r}}}, width)
		got := texts(buildPasswordRow(r, effect, password))[1]
		if strings.ReplaceAll(got, "\n", "") != tt.password {
			t.Errorf("password shown as %q, want all of %q", got, tt.password)
		}
		if oneLine := !strings.Contains(got, "\n"); oneLine != tt.oneLine {
			t.Errorf("%q on one line: %v, want %v", tt.password, oneLine, tt.oneLine)
		}
	}
}

// TestPasswordsLineUp checks that the passwords of every list on a page
// start at the same place, each in its own row
func TestPasswordsLineUp(t *testing.T) {
	c, focus := newTabbedSection(twoCarts("game"))
	c.set.Passwords = []content.PasswordList{
		{EntryText: content.EntryText{Name: "Short"}, Rows: []content.PasswordRow{{Password: "ABCD", Effect: "Level 1"}}},
		{EntryText: content.EntryText{Name: "Long"}, Rows: []content.PasswordRow{
			{Password: "ABCDEFGHIJ", Effect: "Level 2 with every item"}, {Password: "AB", Effect: "Level 3"}}},
	}
	page := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
	)))
	c.buildPasswords(focus, page)
	page.SetLocation(goimage.Rect(0, 0, 800, 600))
	// Containers place their children when they are drawn
	page.Render(ebiten.NewImage(800, 600))

	at := map[string]goimage.Point{}
	var find func(*widget.Container)
	find = func(parent *widget.Container) {
		for _, w := range parent.Children() {
			switch w := w.(type) {
			case *widget.Text:
				at[w.Label] = w.GetWidget().Rect.Min
			case *widget.Container:
				find(w)
			}
		}
	}
	find(page)
	first, second, third := at["ABCD"], at["ABCDEFGHIJ"], at["AB"]
	if first.X == 0 || first.X != second.X || second.X != third.X {
		t.Errorf("passwords start at %d, %d and %d, want one place", first.X, second.X, third.X)
	}
	if first.Y >= second.Y || second.Y >= third.Y {
		t.Errorf("passwords are at heights %d, %d and %d, want a row each", first.Y, second.Y, third.Y)
	}
}

func TestShareWidth(t *testing.T) {
	tests := []struct {
		name                     string
		effect, password         int
		wantEffect, wantPassword int
	}{
		{"both fit", 100, 300, 100, 300},
		{"wide effect wraps", 900, 100, 300, 100},
		{"password keeps its width", 900, 290, 110, 290},
		{"wide password wraps", 60, 900, 60, 340},
		{"both wrap", 900, 900, 100, 300},
	}
	for _, tt := range tests {
		if e, p := shareWidth(tt.effect, tt.password, 400); e != tt.wantEffect || p != tt.wantPassword {
			t.Errorf("%s: %d and %d, want %d and %d", tt.name, e, p, tt.wantEffect, tt.wantPassword)
		}
	}
}

// BenchmarkBuildPasswords builds and measures a page with a list as long
// as the longest one in use
func BenchmarkBuildPasswords(b *testing.B) {
	rows := make([]content.PasswordRow, 360)
	for i := range rows {
		rows[i] = content.PasswordRow{Password: fmt.Sprintf("PW%03d", i), Effect: fmt.Sprintf("Taxing %d", i)}
	}
	c, focus := newTabbedSection(twoCarts("game"))
	c.set.Passwords = []content.PasswordList{{Rows: rows}}
	for b.Loop() {
		page := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		)))
		c.buildPasswords(focus, page)
		page.PreferredSize()
	}
}
