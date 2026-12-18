// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"fmt"
	"image/color"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/widgets"
)

// upgradeMode is what the upgrade screen shows
type upgradeMode int

const (
	upgradeProgress upgradeMode = iota // the running upgrade
	upgradeQuestion                    // a question from the upgrade
	upgradeFailed                      // the upgrade stopped with an error
)

// UpgradeScreen shows the library upgrade: its progress with a Cancel
// button, a question with its choices, or the error screen with Try again
// and Cancel. Progress updates change the built widgets in place, as on
// ScanProgressScreen, so a press on Cancel is never lost to a rebuild.
type UpgradeScreen struct {
	onCancel   func()    // stop the upgrade (Cancel while it runs)
	onAnswer   func(int) // answer the question with a choice's index
	onTryAgain func()    // run the upgrade again after an error
	onQuit     func()    // Cancel on the error screen

	mode          upgradeMode
	status        string
	progress      float64
	question      string
	choices       []string
	cancelPending bool

	// Widgets of the last Build in progress mode, updated by refresh
	root          *widget.Container
	statusLabel   *widget.Text
	progressFill  *widget.Container
	percentLabel  *widget.Text
	cancelButton  *widget.Button
	cancelingText *widget.Text
}

// NewUpgradeScreen creates the upgrade screen with its actions
func NewUpgradeScreen(onCancel func(), onAnswer func(int), onTryAgain, onQuit func()) *UpgradeScreen {
	s := &UpgradeScreen{onCancel: onCancel, onAnswer: onAnswer, onTryAgain: onTryAgain, onQuit: onQuit}
	s.Reset()
	return s
}

// Reset shows the progress of a newly started upgrade
func (s *UpgradeScreen) Reset() {
	s.mode = upgradeProgress
	s.status = "Upgrading library..."
	s.progress = 0
	s.question = ""
	s.choices = nil
	s.cancelPending = false
	s.root = nil
}

// UpdateProgress shows a progress update, in place when the progress is
// built
func (s *UpgradeScreen) UpdateProgress(status string, fraction float64) {
	if status != "" {
		s.status = status
	}
	s.progress = max(0, min(1, fraction))
	s.refresh()
}

// SetQuestion shows a question with its choices. The screen needs a
// rebuild.
func (s *UpgradeScreen) SetQuestion(text string, choices []string) {
	s.mode = upgradeQuestion
	s.question = text
	s.choices = append([]string(nil), choices...)
	s.root = nil
}

// SetFailed shows the upgrade error screen. The screen needs a rebuild.
func (s *UpgradeScreen) SetFailed() {
	s.mode = upgradeFailed
	s.root = nil
}

// Cancel stops the running upgrade once: the Cancel button is replaced by
// "Canceling..." until the upgrade has stopped.
func (s *UpgradeScreen) Cancel() {
	if s.mode != upgradeProgress || s.cancelPending {
		return
	}
	s.cancelPending = true
	if s.onCancel != nil {
		s.onCancel()
	}
	s.refresh()
}

// Build creates the upgrade screen UI
func (s *UpgradeScreen) Build() *widget.Container {
	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Background)),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	center := widgets.CenteredContainer(style.DefaultSpacing)
	center.AddChild(centeredText("Upgrading library", style.Text))

	switch s.mode {
	case upgradeQuestion:
		center.AddChild(centeredText(s.question, style.Text))
		buttons := buttonRow()
		for i, choice := range s.choices {
			buttons.AddChild(widgets.TextButton(choice, style.ButtonPaddingMedium, func(args *widget.ButtonClickedEventArgs) {
				if s.onAnswer == nil || s.mode != upgradeQuestion {
					return
				}
				s.mode = upgradeProgress
				s.onAnswer(i)
			}))
		}
		center.AddChild(buttons)
	case upgradeFailed:
		center.AddChild(centeredText("The library could not be upgraded.", style.Text))
		buttons := buttonRow()
		buttons.AddChild(widgets.TextButton("Try again", style.ButtonPaddingMedium, func(args *widget.ButtonClickedEventArgs) {
			if s.onTryAgain != nil {
				s.onTryAgain()
			}
		}))
		buttons.AddChild(widgets.TextButton("Cancel", style.ButtonPaddingMedium, func(args *widget.ButtonClickedEventArgs) {
			if s.onQuit != nil {
				s.onQuit()
			}
		}))
		center.AddChild(buttons)
	default:
		s.buildProgress(center)
	}

	root.AddChild(center)
	if s.mode == upgradeProgress {
		s.root = root
		s.refresh()
	}
	return root
}

// buildProgress adds the status, progress bar and Cancel button
func (s *UpgradeScreen) buildProgress(center *widget.Container) {
	s.statusLabel = centeredText("", style.Text)
	center.AddChild(s.statusLabel)

	progressBg := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Border)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(style.ProgressBarWidth, style.ProgressBarHeight),
		),
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
		)),
	)
	s.progressFill = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Primary)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(1, style.ProgressBarHeight),
		),
	)
	progressBg.AddChild(s.progressFill)
	center.AddChild(progressBg)

	s.percentLabel = centeredText("", style.TextSecondary)
	center.AddChild(s.percentLabel)

	s.cancelButton = widgets.TextButton("Cancel", style.ButtonPaddingMedium, func(args *widget.ButtonClickedEventArgs) {
		s.Cancel()
	})
	center.AddChild(s.cancelButton)
	s.cancelingText = centeredText("Canceling...", style.TextSecondary)
	center.AddChild(s.cancelingText)
}

// refresh shows the current progress in the widgets of the last progress
// Build. It does nothing when the progress is not built.
func (s *UpgradeScreen) refresh() {
	if s.root == nil {
		return
	}
	s.statusLabel.Label = s.status
	s.progressFill.GetWidget().MinWidth = max(1, int(float64(style.ProgressBarWidth)*s.progress))
	s.percentLabel.Label = fmt.Sprintf("%.0f%%", s.progress*100)
	if s.cancelPending {
		s.cancelButton.GetWidget().SetVisibility(widget.Visibility_Hide)
		s.cancelingText.GetWidget().SetVisibility(widget.Visibility_Show)
	} else {
		s.cancelButton.GetWidget().SetVisibility(widget.Visibility_Show)
		s.cancelingText.GetWidget().SetVisibility(widget.Visibility_Hide)
	}
	s.root.RequestRelayout()
}

// centeredText returns a centered text widget
func centeredText(text string, c color.Color) *widget.Text {
	return widget.NewText(
		widget.TextOpts.Text(text, style.FontFace(), c),
		widget.TextOpts.Position(widget.TextPositionCenter, widget.TextPositionCenter),
	)
}

// buttonRow returns a horizontal row for buttons
func buttonRow() *widget.Container {
	return widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(style.DefaultSpacing),
		)),
	)
}

// OnEnter is called when entering the upgrade screen
func (s *UpgradeScreen) OnEnter() {}
