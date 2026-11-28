// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/widgets"
)

const (
	// loadingText is the stage line before the launch reports a stage.
	loadingText = "Loading"
	// loadingDots is the most dots that follow the stage line.
	loadingDots = 3
	// loadingDotInterval is how long each count of dots shows.
	loadingDotInterval = 400 * time.Millisecond
	// loadingDetailLines is the most detail lines shown.
	loadingDetailLines = 8
)

// LoadingScreen shows the title of a game being started over a stage line
// whose dots cycle, so the screen is seen to be alive while the launch
// runs. The stage line shows the launch's current stage, followed by its
// count when the stage is counted. A counted stage also shows a progress
// bar, and the stage's items in progress show one per line below it. The
// title and stage line never move: the bar and lines appear in an area of
// fixed height below them, with a spacer of half that height above.
// It takes no input.
type LoadingScreen struct {
	title   string
	entered time.Time
	status  coreif.Progress

	// Widgets of the last Build, updated in place by refresh
	root         *widget.Container
	stageLabel   *widget.Text
	progressBar  *widget.Container
	progressFill *widget.Container
	detailLabels []*widget.Text

	// The stage text and total the stage line's minimum width was
	// measured for; measured is clear until the first measure after a
	// Build.
	measured      bool
	measuredStage string
	measuredTotal int
}

// NewLoadingScreen creates a new loading screen
func NewLoadingScreen() *LoadingScreen {
	return &LoadingScreen{}
}

// OnEnter is called when entering the loading screen for the game with the
// given title. The status of a previous launch is cleared.
func (s *LoadingScreen) OnEnter(title string) {
	s.title = title
	s.entered = time.Now()
	s.status = coreif.Progress{}
}

// SetStatus sets what the launch is doing. The next Update shows it.
func (s *LoadingScreen) SetStatus(p coreif.Progress) {
	s.status = p
}

// lineHeight is the height of one line of text in face, as widget.Text
// sizes it.
func lineHeight(face text.Face) int {
	_, h := text.Measure(" ", face, 0)
	return int(math.Ceil(h))
}

// loadingBottomHeight is the height of the area below the stage line: the
// progress bar, the spacing below it, and every detail line with the
// spacing between them.
func loadingBottomHeight(face text.Face) int {
	return style.ProgressBarHeight + style.DefaultSpacing +
		loadingDetailLines*lineHeight(face) + (loadingDetailLines-1)*style.TinySpacing
}

// Build creates the loading screen UI
func (s *LoadingScreen) Build() *widget.Container {
	rootContainer := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Background)),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)

	centerContent := widgets.CenteredContainer(style.DefaultSpacing)
	bottomHeight := loadingBottomHeight(*style.FontFace())

	// Spacer half the bottom area's height, so the title and stage line
	// sit above the window's center by a quarter of the bottom area and
	// the stage, bar and first detail line read as one block near the
	// center. It needs a width: the row layout's preferred size is the
	// union of its children's rectangles, and a zero-width rectangle is
	// empty and left out of the union.
	centerContent.AddChild(widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(style.ProgressBarWidth, bottomHeight/2),
		),
	))

	// Game title, in the large face when there is one
	titleFace := style.FontFace()
	if large := style.LargeFontFace(); large != nil {
		titleFace = &large
	}
	centerContent.AddChild(widget.NewText(
		widget.TextOpts.Text(s.title, titleFace, style.Text),
		widget.TextOpts.Position(widget.TextPositionCenter, widget.TextPositionCenter),
		widget.TextOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
			}),
		),
	))

	// Stage line. Its minimum width is set by refresh to its widest text,
	// and the text starts at its left edge, so neither the count's digits
	// nor the dots move the text.
	stageLabel := widget.NewText(
		widget.TextOpts.Text("", style.FontFace(), style.TextSecondary),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
		widget.TextOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
			}),
		),
	)
	centerContent.AddChild(stageLabel)

	// Bottom area of fixed size: the progress bar and the detail lines
	bottom := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.DefaultSpacing),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(style.ProgressBarWidth, bottomHeight),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
			}),
		),
	)

	progressBar := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Border)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(style.ProgressBarWidth, style.ProgressBarHeight),
		),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
		)),
	)
	progressFill := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Primary)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(1, style.ProgressBarHeight),
		),
	)
	progressBar.AddChild(progressFill)
	bottom.AddChild(progressBar)

	details := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.TinySpacing),
		)),
	)
	detailLabels := make([]*widget.Text, loadingDetailLines)
	for i := range detailLabels {
		detailLabels[i] = widget.NewText(
			widget.TextOpts.Text("", style.FontFace(), style.TextSecondary),
			widget.TextOpts.Position(widget.TextPositionCenter, widget.TextPositionCenter),
			widget.TextOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(style.ProgressBarWidth, 0),
			),
		)
		details.AddChild(detailLabels[i])
	}
	bottom.AddChild(details)
	centerContent.AddChild(bottom)

	rootContainer.AddChild(centerContent)

	s.root = rootContainer
	s.stageLabel = stageLabel
	s.progressBar = progressBar
	s.progressFill = progressFill
	s.detailLabels = detailLabels
	s.measured = false
	s.refresh()

	return rootContainer
}

// Update shows the status SetStatus last set and the stage line's dots
// for the current time. Before the first Build it does nothing.
func (s *LoadingScreen) Update() {
	s.refresh()
}

// loadingDetail returns the detail lines to show for the items: every item
// when there are at most loadingDetailLines, otherwise the first
// loadingDetailLines-1 and a last line counting the rest.
func loadingDetail(items []string) []string {
	if len(items) <= loadingDetailLines {
		return items
	}
	lines := make([]string, loadingDetailLines)
	copy(lines, items[:loadingDetailLines-1])
	lines[loadingDetailLines-1] = fmt.Sprintf("+%d more", len(items)-(loadingDetailLines-1))
	return lines
}

// refresh shows the status and the dots for the current time in the
// widgets of the last Build, and lays the screen out again when anything
// shown changed. Before the first Build it does nothing.
func (s *LoadingScreen) refresh() {
	if s.root == nil {
		return
	}
	changed := false
	face := *style.FontFace()

	stage := s.status.Stage
	if stage == "" {
		stage = loadingText
	}
	total := max(s.status.Total, 0)
	done := min(max(s.status.Done, 0), total)
	count := ""
	if total > 0 {
		count = fmt.Sprintf(" %d / %d", done, total)
	}

	// The stage line is as wide as its stage text with the widest count
	// and every dot
	if !s.measured || stage != s.measuredStage || total != s.measuredTotal {
		widest := stage
		if total > 0 {
			widest += fmt.Sprintf(" %d / %d", total, total)
		}
		width, _ := text.Measure(widest+strings.Repeat(".", loadingDots), face, 0)
		s.stageLabel.GetWidget().MinWidth = int(math.Ceil(width))
		s.measured, s.measuredStage, s.measuredTotal = true, stage, total
		changed = true
	}

	dots := int(time.Since(s.entered)/loadingDotInterval) % (loadingDots + 1)
	if label := stage + count + strings.Repeat(".", dots); s.stageLabel.Label != label {
		s.stageLabel.Label = label
		changed = true
	}

	// Progress bar, shown for a counted stage
	if total > 0 {
		fill := max(1, style.ProgressBarWidth*done/total)
		if s.progressFill.GetWidget().MinWidth != fill {
			s.progressFill.GetWidget().MinWidth = fill
			changed = true
		}
		changed = setVisible(s.progressBar, true) || changed
	} else {
		changed = setVisible(s.progressBar, false) || changed
	}

	// Detail lines, each shortened to the bar's width
	lines := loadingDetail(s.status.Detail)
	for i, label := range s.detailLabels {
		if i >= len(lines) {
			changed = setVisible(label, false) || changed
			continue
		}
		line, _ := style.TruncateToWidth(lines[i], face, float64(style.ProgressBarWidth))
		if label.Label != line {
			label.Label = line
			changed = true
		}
		changed = setVisible(label, true) || changed
	}

	if changed {
		s.root.RequestRelayout()
	}
}

// setVisible shows or hides w, freeing its space when hidden, and reports
// whether its visibility changed.
func setVisible(w widget.HasWidget, show bool) bool {
	v := widget.Visibility_Hide
	if show {
		v = widget.Visibility_Show
	}
	if w.GetWidget().GetVisibility() == v {
		return false
	}
	w.GetWidget().SetVisibility(v)
	return true
}
