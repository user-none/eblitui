// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"math"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// buildPasswords adds the password lists to page, each a heading with its
// description and a row for each password
func (c *CheatsSection) buildPasswords(focus types.FocusManager, page *widget.Container) {
	width := widgets.PageRowWidth(c.contentWidth())
	if label := c.fileLabel(); label != "" {
		page.AddChild(widgets.NoticeText("For " + label))
	}
	effect, password := passwordWidths(c.set.Passwords, width)
	for _, list := range c.set.Passwords {
		addPasswordHeader(page, list.EntryText, width)
		for _, r := range list.Rows {
			page.AddChild(buildPasswordRow(r, effect, password))
		}
	}
	c.linkScrollBar(focus)
}

// addPasswordHeader adds the top of a password list to page: its name as a
// heading, then its description wrapped to width
func addPasswordHeader(page *widget.Container, t content.EntryText, width int) {
	page.AddChild(widgets.SectionHeader(t.Name))
	for _, text := range []string{t.Where, t.Effect, t.Note} {
		if text != "" {
			page.AddChild(wrappedText(text, style.TextSecondary, width, 0))
		}
	}
	if t.Warning != "" {
		page.AddChild(wrappedText("Warning: "+t.Warning, style.Warning, width, 0))
	}
}

// shareWidth narrows the widths of an effect and a password that together
// are wider than room. The password keeps its width as long as the effect
// has a quarter of room, or all it needs when that is less.
func shareWidth(effect, password, room int) (int, int) {
	if effect+password <= room {
		return effect, password
	}
	password = min(password, room-min(effect, room/4))
	return room - password, password
}

// passwordWidths returns the pixel widths of the effect and password texts
// in rows width pixels wide. They are the same for every list, so the
// passwords line up down the page.
func passwordWidths(lists []content.PasswordList, width int) (effect, password int) {
	var e, p float64
	for _, list := range lists {
		for _, r := range list.Rows {
			e = max(e, style.MeasureWidth(r.Effect))
			p = max(p, style.MeasureWidth(r.Password))
		}
	}
	return shareWidth(int(math.Ceil(e)), int(math.Ceil(p)), widgets.SettingsRowLabelWidth(width, 0))
}

// buildPasswordRow creates the row of a password: its effect, effect
// pixels wide, then the password, wrapped to password pixels
func buildPasswordRow(r content.PasswordRow, effect, password int) *widget.Container {
	texts := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Spacing(style.DefaultSpacing),
		)),
	)
	texts.AddChild(wrappedText(r.Effect, style.TextSecondary, effect, effect))
	texts.AddChild(wrappedText(r.Password, style.Text, password, 0))
	row := widgets.SettingsRow(1)
	row.AddChild(texts)
	return row
}
