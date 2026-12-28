// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package widgets

import (
	"image/color"
	"math"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/style"
)

// Logical heights of the lines under a tab bar
const (
	tabBaseLine  = 2 // the line all tabs stand on, and the width of the dividers
	tabUnderline = 4 // the line under the selected tab
)

// TabBar is a row of tabs, with dividers between them, standing on a line
// as wide as the bar. The selected tab is filled and has a thick underline.
// Focus and hover show as the button highlight and leave the underline as
// it is, so the selected tab and the focused one can be told apart. Focus
// registration is left to the owning screen, which knows its keys.
type TabBar struct {
	Container *widget.Container
	tabs      *widget.Container
}

// NewTabBar creates an empty tab bar. The line fills the width the bar is
// given by its layout.
func NewTabBar() *TabBar {
	bar := &TabBar{
		Container: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewStackedLayout())),
		tabs: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Spacing(style.TinySpacing),
		))),
	}
	line := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewAnchorLayout()))
	line.AddChild(widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Border)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(0, style.Px(tabBaseLine)),
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				VerticalPosition:  widget.AnchorLayoutPositionEnd,
				StretchHorizontal: true,
			}),
		),
	))
	// The line is first, so the selected tab's underline covers it
	bar.Container.AddChild(line)
	bar.Container.AddChild(bar.tabs)
	return bar
}

// addDivider appends a line as tall as the text of the tabs beside it
func (b *TabBar) addDivider() {
	divider := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Padding(&widget.Insets{Top: style.ButtonPaddingSmall}),
	)))
	divider.AddChild(widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Border)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(style.Px(tabBaseLine), int(math.Ceil(lineHeight()))),
		),
	))
	b.tabs.AddChild(divider)
}

// AddTab appends a tab, with a divider before it when it is not the first.
// active marks the selected one.
func (b *TabBar) AddTab(label string, active bool, handler widget.ButtonClickedHandlerFunc) *widget.Button {
	if len(b.tabs.Children()) > 0 {
		b.addDivider()
	}
	var fill, underline, text color.Color = color.Transparent, color.Transparent, style.TextSecondary
	if active {
		fill, underline, text = style.Surface, style.Text, style.Text
	}
	img := style.ButtonImage()
	img.Idle = image.NewNineSliceColor(fill)
	btn := widget.NewButton(
		widget.ButtonOpts.Image(img),
		widget.ButtonOpts.Text(label, style.FontFace(), &widget.ButtonTextColor{
			Idle:    text,
			Hover:   style.Text,
			Pressed: style.Text,
		}),
		widget.ButtonOpts.TextPadding(widget.NewInsetsSimple(style.ButtonPaddingSmall)),
		widget.ButtonOpts.ClickedHandler(handler),
	)
	tab := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
	)))
	tab.AddChild(btn)
	tab.AddChild(widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(underline)),
		widget.ContainerOpts.WidgetOpts(
			// The row layout does not count the height of a zero width child
			widget.WidgetOpts.MinSize(1, style.Px(tabUnderline)),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
		),
	))
	b.tabs.AddChild(tab)
	return btn
}
