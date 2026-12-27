// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package settings

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// newProfileFocusKey returns the button the new-profile view starts on:
// Create, which it has when a controller is connected, otherwise Cancel.
func newProfileFocusKey(models []padModel) string {
	if len(models) > 0 {
		return "input-newp-create"
	}
	return "input-newp-cancel"
}

// defaultModel returns the controller to select for a new profile: the
// first without a profile, or the first when all have one. models is not
// empty.
func (s *InputSection) defaultModel(models []padModel) padModel {
	profs := s.config.Values().Input.Profiles
	for _, m := range models {
		if !slices.ContainsFunc(profs, func(p storage.ControllerProfile) bool { return p.MatchesPad(m.sdlID, m.name) }) {
			return m
		}
	}
	return models[0]
}

// freeProfileName returns the first "Profile N" that no profile of the
// controller model has.
func (s *InputSection) freeProfileName(m padModel) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("Profile %d", n)
		if s.validateProfileName(name, m.sdlID, m.name, "") == "" {
			return name
		}
	}
}

// modelSelected reports whether m is the selected controller model.
func (s *InputSection) modelSelected(m padModel) bool {
	return s.newSDLID == m.sdlID && s.newController == m.name
}

// selectModel selects the controller of the new profile and suggests a name
// for it. A name the user typed is left alone.
func (s *InputSection) selectModel(m padModel) {
	previous := s.suggestedName
	s.newSDLID = m.sdlID
	s.newController = m.name
	s.suggestedName = s.freeProfileName(m)
	s.nameError = ""
	if s.nameInput == nil {
		return
	}
	if text := strings.TrimSpace(s.nameInput.GetText()); text == "" || text == previous {
		s.nameInput.SetText(s.suggestedName)
	}
}

// buildNewProfileView creates the new-profile view: connected controller
// selection plus name entry.
func (s *InputSection) buildNewProfileView(focus types.FocusManager, section *widget.Container) {
	section.AddChild(widgets.SectionHeader("New Profile"))

	models := s.models
	if len(models) == 0 {
		// The name field is not shown, but keeps its text for when a
		// controller is connected
		s.textInputs = nil
		section.AddChild(widgets.NoticeText("No controllers connected. Connect one to create a profile."))
	} else {
		if s.suggestedName == "" || !slices.ContainsFunc(models, s.modelSelected) {
			s.selectModel(s.defaultModel(models))
		}

		section.AddChild(widgets.NoticeText("Controller (connected):"))
		modelKeys := make([]string, 0, len(models))
		for i, m := range models {
			section.AddChild(s.buildModelRow(focus, i, m))
			modelKeys = append(modelKeys, fmt.Sprintf("input-model-%d", i))
		}
		focus.RegisterNavZone("input-models", types.NavZoneVertical, modelKeys, 0)

		section.AddChild(s.buildNameRow(focus, s.suggestedName))
	}

	if s.nameError != "" {
		section.AddChild(widget.NewText(
			widget.TextOpts.Text(s.nameError, style.FontFace(), style.Accent),
		))
	}

	var actions []actionButton
	if len(models) > 0 {
		actions = append(actions, actionButton{label: "Create", focusKey: "input-newp-create", primary: true, handler: func() {
			s.createProfile()
		}})
	}
	actions = append(actions, actionButton{label: "Cancel", focusKey: "input-newp-cancel", handler: func() {
		s.switchView(inputViewMain, "input-new-profile")
	}})
	section.AddChild(s.buildActionRow(focus, actions...))

	actionKeys := make([]string, 0, len(actions))
	for _, a := range actions {
		actionKeys = append(actionKeys, a.focusKey)
	}
	focus.RegisterNavZone("input-newp-actions", types.NavZoneHorizontal, actionKeys, 0)
	if len(models) > 0 {
		types.ChainZones(focus, []string{"input-models", nameFieldKey, "input-newp-actions"})
	}
}

// buildModelRow creates a selectable connected-controller row.
func (s *InputSection) buildModelRow(focus types.FocusManager, index int, m padModel) *widget.Container {
	row := widgets.SettingsRow(2)

	focusKey := fmt.Sprintf("input-model-%d", index)

	btn := widget.NewButton(
		widget.ButtonOpts.Image(style.ActiveButtonImage(s.modelSelected(m))),
		widget.ButtonOpts.Text(m.name, style.FontFace(), style.ButtonTextColor()),
		widget.ButtonOpts.TextPadding(widget.NewInsetsSimple(style.ButtonPaddingSmall)),
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.GridLayoutData{
				VerticalPosition: widget.GridLayoutPositionCenter,
			}),
		),
		widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
			s.selectModel(m)
			s.focus.SetPendingFocus(focusKey)
			s.callback.RequestRebuild()
		}),
	)
	focus.RegisterFocusButton(focusKey, btn)
	row.AddChild(btn)

	row.AddChild(widget.NewText(
		widget.TextOpts.Text(fmt.Sprintf("(%d connected)", m.count), style.FontFace(), style.TextSecondary),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	))

	return row
}

// createProfile validates the new-profile form and appends the profile.
func (s *InputSection) createProfile() {
	if s.newSDLID == "" && s.newController == "" {
		s.nameError = "Select a controller"
		s.callback.RequestRebuild()
		return
	}

	name := strings.TrimSpace(s.nameInput.GetText())
	if msg := s.validateProfileName(name, s.newSDLID, s.newController, ""); msg != "" {
		s.nameError = msg
		s.callback.RequestRebuild()
		return
	}

	id := s.config.AddProfile(storage.ControllerProfile{
		SDLID:       s.newSDLID,
		Controller:  s.newController,
		Name:        name,
		RumbleScale: storage.DefaultRumbleScale,
		Sticks:      storage.SticksDpad,
	})
	s.switchView(inputViewMain, "input-profile-"+id+"-edit")
}
