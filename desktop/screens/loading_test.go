// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/style"
)

// loadingColumn returns the loading screen's centered column
func loadingColumn(t *testing.T, s *LoadingScreen) *widget.Container {
	t.Helper()
	col, ok := s.root.Children()[0].(*widget.Container)
	if !ok {
		t.Fatal("root's first child is not the column container")
	}
	return col
}

// show sets the status and updates the screen, as App does every tick
func show(s *LoadingScreen, p coreif.Progress) {
	s.SetStatus(p)
	s.Update()
}

// stageText returns the stage line without its cycling dots
func stageText(s *LoadingScreen) string {
	return strings.TrimRight(s.stageLabel.Label, ".")
}

// shownDetail returns the labels of the shown detail lines
func shownDetail(s *LoadingScreen) []string {
	var out []string
	for _, l := range s.detailLabels {
		if visible(l) {
			out = append(out, l.Label)
		}
	}
	return out
}

func TestLoadingUncountedStage(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("Game")
	s.Build()
	show(s, coreif.Progress{Stage: "Opening disc"})
	if visible(s.progressBar) {
		t.Error("bar shown for a stage with no count")
	}
	if got := stageText(s); got != "Opening disc" {
		t.Errorf("stage line %q, want %q", got, "Opening disc")
	}
	if got := shownDetail(s); len(got) != 0 {
		t.Errorf("detail lines %v shown with no detail", got)
	}
}

func TestLoadingCountedStage(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("Game")
	s.Build()
	show(s, coreif.Progress{Stage: "Compiling shaders", Detail: []string{"A", "B"}, Done: 12, Total: 23})
	if !visible(s.progressBar) {
		t.Error("bar hidden for a counted stage")
	}
	if got, want := stageText(s), "Compiling shaders 12 / 23"; got != want {
		t.Errorf("stage line %q, want %q", got, want)
	}
	if got, want := shownDetail(s), []string{"A", "B"}; !reflect.DeepEqual(got, want) {
		t.Errorf("detail lines %v, want %v", got, want)
	}
}

func TestLoadingCountClamped(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("Game")
	s.Build()
	show(s, coreif.Progress{Stage: "Compiling shaders", Done: 24, Total: 23})
	if got, want := stageText(s), "Compiling shaders 23 / 23"; got != want {
		t.Errorf("done above total: stage line %q, want %q", got, want)
	}
	show(s, coreif.Progress{Stage: "Compiling shaders", Done: -1, Total: 23})
	if got, want := stageText(s), "Compiling shaders 0 / 23"; got != want {
		t.Errorf("negative done: stage line %q, want %q", got, want)
	}
}

func TestLoadingBeforeFirstStage(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("Game")
	s.Build()
	if got := stageText(s); got != loadingText {
		t.Errorf("stage line %q before any stage, want %q", got, loadingText)
	}
}

func TestLoadingOnEnterClearsStatus(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("First")
	s.Build()
	show(s, coreif.Progress{Stage: "Loading cheats"})
	s.OnEnter("Second")
	s.Build()
	if got := stageText(s); got != loadingText {
		t.Errorf("stage line %q after OnEnter, want %q", got, loadingText)
	}
}

func TestLoadingStageWidthMeasuredOnChange(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("Game")
	s.Build()
	show(s, coreif.Progress{Stage: "Compiling shaders", Done: 1, Total: 23})
	width := s.stageLabel.GetWidget().MinWidth
	show(s, coreif.Progress{Stage: "Compiling shaders", Done: 22, Total: 23})
	if got := s.stageLabel.GetWidget().MinWidth; got != width {
		t.Errorf("width changed from %d to %d with only the done count changing", width, got)
	}
	show(s, coreif.Progress{Stage: "Compiling shaders", Done: 22, Total: 230})
	if got := s.stageLabel.GetWidget().MinWidth; got <= width {
		t.Errorf("width %d for a wider total, want more than %d", got, width)
	}
}

func TestLoadingDetailLimit(t *testing.T) {
	items := make([]string, 0, 12)
	for i := range 12 {
		items = append(items, fmt.Sprintf("E%d", i))
	}
	tests := []struct {
		n    int
		want []string
	}{
		{0, nil},
		{3, items[:3]},
		{loadingDetailLines, items[:loadingDetailLines]},
		{loadingDetailLines + 1, append(append([]string(nil), items[:loadingDetailLines-1]...), "+2 more")},
		{12, append(append([]string(nil), items[:loadingDetailLines-1]...), "+5 more")},
	}
	for _, tt := range tests {
		s := NewLoadingScreen()
		s.OnEnter("Game")
		s.Build()
		show(s, coreif.Progress{Stage: "Compiling shaders", Detail: items[:tt.n], Total: 12})
		if got := shownDetail(s); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%d items: detail lines %v, want %v", tt.n, got, tt.want)
		}
	}
}

func TestLoadingRebuildShowsStatus(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("Game")
	s.Build()
	p := coreif.Progress{Stage: "Compiling shaders", Detail: []string{"A"}, Done: 2, Total: 5}
	show(s, p)
	s.Build()
	if !visible(s.progressBar) || stageText(s) != "Compiling shaders 2 / 5" {
		t.Errorf("after rebuild: bar shown %v, stage line %q", visible(s.progressBar), stageText(s))
	}
	if s.stageLabel.GetWidget().MinWidth == 0 {
		t.Error("after rebuild: stage line width not measured")
	}
	if got, want := shownDetail(s), []string{"A"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after rebuild: detail lines %v, want %v", got, want)
	}
}

func TestLoadingColumnHeightFixed(t *testing.T) {
	s := NewLoadingScreen()
	s.OnEnter("Game")
	s.Build()
	_, empty := loadingColumn(t, s).PreferredSize()

	items := make([]string, loadingDetailLines)
	for i := range items {
		items[i] = fmt.Sprintf("Entry%d", i)
	}
	show(s, coreif.Progress{Stage: "Compiling shaders", Detail: items, Done: 3, Total: 23})
	_, full := loadingColumn(t, s).PreferredSize()
	if empty != full {
		t.Errorf("column height %d with no bar or lines, %d with the bar and %d lines", empty, full, loadingDetailLines)
	}

	// Every row counts toward the column's height, the spacer included,
	// and the spacer is half the bottom area's height
	rows := loadingColumn(t, s).Children()
	sum := (len(rows) - 1) * style.DefaultSpacing
	for _, r := range rows {
		_, h := r.PreferredSize()
		sum += h
	}
	if full != sum {
		t.Errorf("column height %d, want the rows' heights and spacing %d", full, sum)
	}
	_, spacer := rows[0].PreferredSize()
	_, bottom := rows[len(rows)-1].PreferredSize()
	if spacer != bottom/2 {
		t.Errorf("spacer height %d, want half the bottom area's %d", spacer, bottom)
	}
}
