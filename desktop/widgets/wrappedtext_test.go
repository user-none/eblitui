// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package widgets

import (
	"strings"
	"testing"

	"github.com/user-none/eblitui/desktop/style"
)

func TestWrappedText(t *testing.T) {
	input := strings.Repeat("Up, Down, Left, Right, ", 12) + "Start"
	txt := WrappedText(input, style.Text, 300, 0)
	lines := strings.Split(txt.Label, "\n")
	if len(lines) < 2 {
		t.Fatalf("a long input is on %d line", len(lines))
	}
	for _, l := range lines {
		if w := style.MeasureWidth(l); w > 300 {
			t.Errorf("line %q is %v wide, want at most 300", l, w)
		}
	}
	if got := strings.Join(lines, " "); got != input {
		t.Errorf("wrapped text = %q, want all of %q", got, input)
	}
	// A password that fits keeps its spaces
	if got := WrappedText("  AB  C", style.Text, 300, 0).Label; got != "  AB  C" {
		t.Errorf("short text = %q, want it unchanged", got)
	}
}
