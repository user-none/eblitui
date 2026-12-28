// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package widgets

import (
	goimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/style"
)

// TestTabBarLayout checks that the line fills the bar and that the tabs
// stand side by side on it, each underline as wide as its tab
func TestTabBarLayout(t *testing.T) {
	bar := NewTabBar()
	clicked := false
	first := bar.AddTab("One", true, func(*widget.ButtonClickedEventArgs) { clicked = true })
	second := bar.AddTab("A longer tab", false, func(*widget.ButtonClickedEventArgs) {})

	_, h := bar.Container.PreferredSize()
	area := goimage.Rect(10, 20, 610, 20+h)
	bar.Container.SetLocation(area)
	// Containers place their children when they are drawn
	bar.Container.Render(ebiten.NewImage(640, 200))

	line := bar.Container.Children()[0].(*widget.Container).Children()[0].GetWidget().Rect
	if want := goimage.Rect(area.Min.X, area.Max.Y-style.Px(tabBaseLine), area.Max.X, area.Max.Y); line != want {
		t.Errorf("line at %v, want %v", line, want)
	}
	for i, btn := range []*widget.Button{first, second} {
		tab := bar.tabs.Children()[i*2].(*widget.Container)
		underline := tab.Children()[1].GetWidget().Rect
		r := btn.GetWidget().Rect
		if want := goimage.Rect(r.Min.X, r.Max.Y, r.Max.X, area.Max.Y); underline != want {
			t.Errorf("tab %d: underline at %v, want %v", i, underline, want)
		}
		if underline.Dy() != style.Px(tabUnderline) {
			t.Errorf("tab %d: underline is %d high, want %d", i, underline.Dy(), style.Px(tabUnderline))
		}
	}
	a, b := first.GetWidget().Rect, second.GetWidget().Rect
	if a.Min.X != area.Min.X || b.Min.X <= a.Max.X {
		t.Errorf("tabs at %v and %v, want them side by side from the left edge", a, b)
	}
	if got := len(bar.tabs.Children()); got != 3 {
		t.Fatalf("bar has %d parts, want two tabs and a divider", got)
	}
	divider := bar.tabs.Children()[1].(*widget.Container).Children()[0].GetWidget().Rect
	if divider.Min.X-a.Max.X != b.Min.X-divider.Max.X || divider.Dx() != style.Px(tabBaseLine) {
		t.Errorf("divider at %v, want it midway between %v and %v", divider, a, b)
	}
	if divider.Min.Y-a.Min.Y != a.Max.Y-divider.Max.Y {
		t.Errorf("divider at %v, want it centered on the height of %v", divider, a)
	}

	first.Click()
	event.ExecuteDeferred()
	if !clicked {
		t.Error("tab handler not called on click")
	}
}
