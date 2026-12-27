// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package settings

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// buildProfileView creates the profile editor view: name entry plus the
// controller binding table for one profile.
func (s *InputSection) buildProfileView(focus types.FocusManager, section *widget.Container) {
	input := s.config.Values().Input
	prof := input.ProfileByID(s.profileID)
	if prof == nil {
		// Profile disappeared; fall back to the main view content.
		s.view = inputViewMain
		s.buildMainView(focus, section)
		return
	}

	section.AddChild(widgets.SectionHeader("Edit Profile: " + profileDisplay(prof)))
	section.AddChild(s.buildNameRow(focus, prof.Name))
	if s.nameError != "" {
		section.AddChild(widget.NewText(
			widget.TextOpts.Text(s.nameError, style.FontFace(), style.Accent),
		))
	}
	section.AddChild(s.buildProfileRumbleRow(focus, prof))
	if s.systemInfo.Analog.Sticks > 0 {
		section.AddChild(s.buildProfileSticksRow(focus, prof))
	}

	matching := len(matchingPadIDs(prof))
	hasPad := matching > 0
	if hasPad {
		section.AddChild(widgets.NoticeText(fmt.Sprintf("Capturing from: %s (%d connected)", prof.Controller, matching)))
	} else {
		section.AddChild(widgets.NoticeText(fmt.Sprintf("No %s controller connected. Connect one to change bindings.", prof.Controller)))
	}

	section.AddChild(s.buildHeaderRow("Controller"))
	for _, dp := range dpadEntries {
		section.AddChild(s.buildPadBindingRow(focus, prof, dp.Name, dp.DefaultPad, hasPad))
	}
	for _, btn := range s.systemInfo.Buttons {
		section.AddChild(s.buildPadBindingRow(focus, prof, btn.Name, btn.DefaultPad, hasPad))
	}

	section.AddChild(s.buildActionRow(focus,
		actionButton{label: "Reset to Defaults", focusKey: "input-reset-pad", handler: func() {
			cur := s.config.Values().Input
			if cur.ProfileByID(s.profileID) == nil {
				return
			}
			s.config.ResetProfileBindings(s.profileID)
			s.focus.SetPendingFocus("input-reset-pad")
			s.callback.RequestRebuild()
		}},
		actionButton{label: "Done", focusKey: "input-profile-done", handler: func() {
			s.commitProfileName()
		}},
	))

	bindingKeys := s.bindingFocusKeys("input-pad-")
	focus.RegisterNavZone("input-profile-rumble", types.NavZoneGrid, []string{"input-profile-rumble-dec", "input-profile-rumble-inc"}, 2)
	if s.systemInfo.Analog.Sticks > 0 {
		focus.RegisterNavZone("input-profile-sticks", types.NavZoneVertical, []string{"input-profile-sticks"}, 0)
	}
	focus.RegisterNavZone("input-pad-bindings", types.NavZoneVertical, bindingKeys, 0)
	focus.RegisterNavZone("input-profile-actions", types.NavZoneHorizontal, []string{"input-reset-pad", "input-profile-done"}, 0)
	types.ChainZones(focus, append([]string{nameFieldKey}, s.profileNavZones()...))
}

// profileNavZones returns the profile editor's content zones below the name
// field, in screen order. The field is not one of them because it uses Left
// itself. The Sticks row is shown only for a core with analog sticks.
func (s *InputSection) profileNavZones() []string {
	zones := []string{"input-profile-rumble"}
	if s.systemInfo.Analog.Sticks > 0 {
		zones = append(zones, "input-profile-sticks")
	}
	return append(zones, "input-pad-bindings", "input-profile-actions")
}

// profileSticksOptions returns the Sticks values offered for a core that
// declares the given number of analog sticks. Left + Right analog is
// offered only for a core with 2 sticks.
func profileSticksOptions(sticks int) []string {
	if sticks >= 2 {
		return []string{storage.SticksDpad, storage.SticksLeft, storage.SticksLeftRight}
	}
	return []string{storage.SticksDpad, storage.SticksLeft}
}

// profileSticksShown returns the Sticks value the row shows for a stored
// value, read the same way input routing reads it: an empty or unknown
// value is Left stick as D-pad, and Left + Right analog with a core of
// fewer than 2 sticks is Left analog.
func profileSticksShown(stored string, sticks int) string {
	switch stored {
	case storage.SticksLeftRight:
		if sticks >= 2 {
			return storage.SticksLeftRight
		}
		return storage.SticksLeft
	case storage.SticksLeft:
		return storage.SticksLeft
	}
	return storage.SticksDpad
}

// sticksLabel returns the display name of a Sticks value.
func sticksLabel(v string) string {
	switch v {
	case storage.SticksLeft:
		return "Left analog"
	case storage.SticksLeftRight:
		return "Left + Right analog"
	}
	return "Left stick as D-pad"
}

// buildProfileSticksRow creates the profile Sticks row: what the
// controller's sticks are used for, cycling through the values the core
// supports and saved on each press.
func (s *InputSection) buildProfileSticksRow(focus types.FocusManager, prof *storage.ControllerProfile) *widget.Container {
	row := widgets.SettingsRow(2)

	row.AddChild(widget.NewText(
		widget.TextOpts.Text("Sticks", style.FontFace(), style.Text),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	))

	sticks := s.systemInfo.Analog.Sticks
	options := profileSticksOptions(sticks)
	current := profileSticksShown(prof.Sticks, sticks)
	minWidth := 0
	for _, o := range options {
		minWidth = max(minWidth, widgets.ButtonWidth(sticksLabel(o)))
	}
	cycleBtn := widgets.CycleButton(sticksLabel(current), slices.Index(options, current), len(options), minWidth, func(next int) {
		s.config.SetProfileSticks(s.profileID, options[next])
		focus.SetPendingFocus("input-profile-sticks")
		s.callback.RequestRebuild()
	})
	focus.RegisterFocusButton("input-profile-sticks", cycleBtn)
	row.AddChild(cycleBtn)

	return row
}

const (
	rumbleScaleMin  = 0.0
	rumbleScaleMax  = 3.0
	rumbleScaleStep = 0.05
)

// rumbleLabel returns a rumble scale as a percentage string, or "Off"
// when the scale is 0.
func rumbleLabel(scale float64) string {
	if scale <= 0 {
		return "Off"
	}
	return fmt.Sprintf("%d%%", int(math.Round(scale*100)))
}

// updateRumbleLabel updates the rumble text label in-place without
// triggering a full UI rebuild, preserving keyboard/gamepad focus.
func (s *InputSection) updateRumbleLabel(scale float64) {
	if s.rumbleValueText != nil {
		s.rumbleValueText.Label = rumbleLabel(scale)
	}
}

// adjustProfileRumble steps the edited profile's rumble scale by delta,
// snapped to the step grid and clamped to the valid range, then saves.
func (s *InputSection) adjustProfileRumble(delta float64) {
	input := s.config.Values().Input
	prof := input.ProfileByID(s.profileID)
	if prof == nil {
		return
	}
	scale := math.Round((prof.RumbleScale+delta)*20) / 20
	if scale < rumbleScaleMin {
		scale = rumbleScaleMin
	}
	if scale > rumbleScaleMax {
		scale = rumbleScaleMax
	}
	s.config.SetProfileRumbleScale(s.profileID, scale)
	s.updateRumbleLabel(scale)
}

// buildProfileRumbleRow creates the profile rumble intensity row with
// [-] value [+] buttons.
func (s *InputSection) buildProfileRumbleRow(focus types.FocusManager, prof *storage.ControllerProfile) *widget.Container {
	row := widgets.SettingsRow(2)

	row.AddChild(widget.NewText(
		widget.TextOpts.Text("Rumble", style.FontFace(), style.Text),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	))

	// Controls group: [-] value [+]
	controls := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
		)),
	)

	// Value display (created first so click handlers can reference it)
	s.rumbleValueText = widget.NewText(
		widget.TextOpts.Text(rumbleLabel(prof.RumbleScale), style.FontFace(), style.Text),
		widget.TextOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
			}),
			widget.WidgetOpts.MinSize(style.Px(50), 0),
		),
	)

	decBtn := widget.NewButton(
		widget.ButtonOpts.Image(style.ButtonImage()),
		widget.ButtonOpts.Text("-", style.FontFace(), style.ButtonTextColor()),
		widget.ButtonOpts.TextPadding(widget.NewInsetsSimple(style.ButtonPaddingSmall)),
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
			}),
		),
		widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
			s.adjustProfileRumble(-rumbleScaleStep)
		}),
	)
	focus.RegisterFocusButton("input-profile-rumble-dec", decBtn)
	controls.AddChild(decBtn)

	controls.AddChild(s.rumbleValueText)

	incBtn := widget.NewButton(
		widget.ButtonOpts.Image(style.ButtonImage()),
		widget.ButtonOpts.Text("+", style.FontFace(), style.ButtonTextColor()),
		widget.ButtonOpts.TextPadding(widget.NewInsetsSimple(style.ButtonPaddingSmall)),
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
			}),
		),
		widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
			s.adjustProfileRumble(rumbleScaleStep)
		}),
	)
	focus.RegisterFocusButton("input-profile-rumble-inc", incBtn)
	controls.AddChild(incBtn)

	row.AddChild(controls)

	return row
}

// updateProfileCapture reads the next button press from a controller
// matching the edited profile and applies it to the captured button.
func (s *InputSection) updateProfileCapture() {
	input := s.config.Values().Input
	prof := input.ProfileByID(s.profileID)
	if prof == nil {
		s.capturing = false
		return
	}
	for _, id := range matchingPadIDs(prof) {
		for btn := ebiten.StandardGamepadButton(0); btn <= ebiten.StandardGamepadButtonMax; btn++ {
			if !inpututil.IsStandardGamepadButtonJustPressed(id, btn) {
				continue
			}
			if PadToNameFunc == nil {
				continue
			}
			name, ok := PadToNameFunc(btn)
			if !ok {
				continue
			}
			s.applyProfileBinding(s.captureBtn, name)
			return
		}
	}
}

// applyProfileBinding saves a controller binding on the edited profile and
// exits capture mode
func (s *InputSection) applyProfileBinding(buttonName, padName string) {
	input := s.config.Values().Input
	if input.ProfileByID(s.profileID) == nil {
		s.capturing = false
		return
	}

	// Check if this is the default - if so, remove the override
	defaultPad := s.defaultPadForButton(buttonName)
	if padName == defaultPad {
		s.config.SetProfileBinding(s.profileID, buttonName, "")
	} else {
		s.config.SetProfileBinding(s.profileID, buttonName, padName)
	}

	s.capturing = false
	s.focus.SetPendingFocus("input-pad-" + buttonName)
	s.callback.RequestRebuild()
}

// commitProfileName validates and saves the edited name, then returns to
// the main view. An invalid name blocks leaving the editor.
func (s *InputSection) commitProfileName() {
	input := s.config.Values().Input
	prof := input.ProfileByID(s.profileID)
	if prof == nil {
		s.switchView(inputViewMain, "input-new-profile")
		return
	}

	name := strings.TrimSpace(s.nameInput.GetText())
	if name != prof.Name {
		if msg := s.validateProfileName(name, prof.SDLID, prof.Controller, prof.ID); msg != "" {
			s.nameError = msg
			s.callback.RequestRebuild()
			return
		}
		s.config.SetProfileName(prof.ID, name)
	}
	s.switchView(inputViewMain, "input-profile-"+prof.ID+"-edit")
}

// buildPadBindingRow creates a row for a single controller binding.
// When no matching controller is connected the row is not activatable.
func (s *InputSection) buildPadBindingRow(focus types.FocusManager, prof *storage.ControllerProfile, buttonName, defaultPad string, hasPad bool) *widget.Container {
	row := widgets.SettingsRow(2)

	row.AddChild(widget.NewText(
		widget.TextOpts.Text(buttonName, style.FontFace(), style.Text),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	))

	display := resolvePadDisplay(buttonName, defaultPad, prof.Bindings)
	focusKey := "input-pad-" + buttonName

	if s.capturing && s.captureBtn == buttonName {
		display = "Press a button..."
	}

	btn := widget.NewButton(
		widget.ButtonOpts.Image(s.bindingButtonImage(buttonName, defaultPad, prof.Bindings)),
		widget.ButtonOpts.Text(display, style.FontFace(), style.ButtonTextColor()),
		widget.ButtonOpts.TextPadding(widget.NewInsetsSimple(style.ButtonPaddingSmall)),
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.GridLayoutData{
				VerticalPosition: widget.GridLayoutPositionCenter,
			}),
			widget.WidgetOpts.MinSize(style.Px(90), 0),
		),
		widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
			if !hasPad {
				return
			}
			s.capturing = true
			s.captureBtn = buttonName
			focus.SetPendingFocus(focusKey)
			s.callback.RequestRebuild()
		}),
	)
	focus.RegisterFocusButton(focusKey, btn)
	row.AddChild(btn)

	return row
}
