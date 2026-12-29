// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"image/color"
	"math"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// buildButtons adds the button codes to page, a row for each
func (c *CheatsSection) buildButtons(focus types.FocusManager, page *widget.Container) {
	width := widgets.PageRowWidth(c.contentWidth())
	if label := c.fileLabel(); label != "" {
		page.AddChild(widgets.NoticeText("For " + label))
	}
	AddButtonCodes(page, c.set.Buttons, width)
	c.linkScrollBar(focus)
}

// AddButtonCodes adds a row for each of codes to page, width pixels wide
func AddButtonCodes(page *widget.Container, codes []content.ButtonCode, width int) {
	for _, code := range codes {
		page.AddChild(buildCodeRow(code, width))
	}
}

// buildCodeRow creates the row of a button code, width pixels wide: its
// name, then what to press and its description as labeled lines. Empty
// texts are left out.
func buildCodeRow(code content.ButtonCode, width int) *widget.Container {
	lines := []struct {
		label, text string
		clr         color.Color
	}{
		{"Buttons", code.Input, style.Text},
		{"Where", code.Where, style.TextSecondary},
		{"Effect", code.Effect, style.TextSecondary},
		{"Note", code.Note, style.TextSecondary},
		{"Warning", code.Warning, style.Warning},
	}
	// Every row has the same label width, so the texts line up down the page
	var labelWidth int
	for _, l := range lines {
		labelWidth = max(labelWidth, int(math.Ceil(style.MeasureWidth(l.label))))
	}
	textWidth := widgets.SettingsRowLabelWidth(width, labelWidth)

	details := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Spacing(style.DefaultSpacing, style.TinySpacing),
		)),
	)
	for _, l := range lines {
		if l.text != "" {
			details.AddChild(widgets.WrappedText(l.label, style.TextSecondary, labelWidth, labelWidth))
			details.AddChild(widgets.WrappedText(l.text, l.clr, textWidth, 0))
		}
	}

	body := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.TinySpacing),
		)),
	)
	body.AddChild(widgets.WrappedText(code.Name, style.Text, widgets.SettingsRowLabelWidth(width), 0))
	body.AddChild(details)
	row := widgets.SettingsRow(1)
	row.AddChild(body)
	return row
}
