// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package widgets

import (
	"image/color"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/style"
)

// breakWords splits the words of s that are wider than maxWidth pixels into
// pieces that fit, so that wrapping s does not cut them off
func breakWords(s string, maxWidth float64) string {
	var out []string
	for _, word := range strings.Fields(s) {
		runes := []rune(word)
		for len(runes) > 1 && style.MeasureWidth(string(runes)) > maxWidth {
			n := 1
			for style.MeasureWidth(string(runes[:n+1])) <= maxWidth {
				n++
			}
			out = append(out, string(runes[:n]))
			runes = runes[n:]
		}
		out = append(out, string(runes))
	}
	return strings.Join(out, " ")
}

// WrappedText creates a text wrapped to maxWidth pixels and at least
// minWidth wide, with all of s shown. Text that fits is shown as it is,
// keeping its spaces.
func WrappedText(s string, clr color.Color, maxWidth, minWidth int) *widget.Text {
	if w := float64(maxWidth); style.MeasureWidth(s) > w {
		s = strings.Join(style.WrapLines(breakWords(s, w), *style.FontFace(), w), "\n")
	}
	return widget.NewText(
		widget.TextOpts.Text(s, style.FontFace(), clr),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.MinSize(minWidth, 0)),
	)
}
