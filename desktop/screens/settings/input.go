// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package settings

import (
	"fmt"
	"slices"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/user-none/eblitui/coreif"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// keyToNameFunc and related are injected from the standalone package to
// avoid import cycles. They must be set before InputSection is used.
var (
	KeyToNameFunc  func(ebiten.Key) (string, bool)
	PadToNameFunc  func(ebiten.StandardGamepadButton) (string, bool)
	IsReservedFunc func(ebiten.Key) bool
	ResolveKeyFunc func(string, string, map[string]string) string
	ResolvePadFunc func(string, string, map[string]string) string
)

// maxProfileNameLen bounds user-entered profile names.
const maxProfileNameLen = 32

// dpadEntry describes a d-pad button for the input settings UI.
type dpadEntry struct {
	Name       string
	DefaultKey string
	DefaultPad string
}

var dpadEntries = []dpadEntry{
	{"Up", "W", "DpadUp"},
	{"Down", "S", "DpadDown"},
	{"Left", "A", "DpadLeft"},
	{"Right", "D", "DpadRight"},
}

// inputView identifies which view the input section is showing.
type inputView int

const (
	inputViewMain inputView = iota
	inputViewKeyboard
	inputViewProfile
	inputViewNewProfile
)

// padModel is a connected controller model (deduped by identity key).
type padModel struct {
	sdlID string
	name  string
	count int
}

// InputSection manages input binding settings
type InputSection struct {
	callback   types.ScreenCallback
	config     *storage.Config
	systemInfo coreif.SystemInfo
	focus      types.FocusManager

	view          inputView
	profileID     string                // profile being edited in inputViewProfile
	confirmDelete widgets.ConfirmDelete // the two-press Delete of the profiles

	rumbleValueText *widget.Text

	// Capture state
	capturing  bool
	captureBtn string // button name being captured (e.g. "Up", "A")

	// Name entry state (profile edit and new profile views)
	textInputs *widgets.TextInputGroup
	nameInput  *widget.TextInput
	nameError  string

	// Connected controller models, as of the last build or change seen
	models     []padModel
	listModels func() []padModel // returns the models connected now

	// New-profile controller selection
	newSDLID      string
	newController string
	suggestedName string // name suggested for the selected controller
}

// NewInputSection creates a new input section
func NewInputSection(callback types.ScreenCallback, config *storage.Config, systemInfo coreif.SystemInfo) *InputSection {
	return &InputSection{
		callback:   callback,
		config:     config,
		systemInfo: systemInfo,
		listModels: connectedModels,
	}
}

// SetConfig updates the config reference
func (s *InputSection) SetConfig(config *storage.Config) {
	s.config = config
}

// SystemInfo returns the system info for navigation setup
func (s *InputSection) SystemInfo() coreif.SystemInfo {
	return s.systemInfo
}

// IsCapturing returns true when the section is waiting for a key/button press
func (s *InputSection) IsCapturing() bool {
	return s.capturing
}

// playerCount returns the number of player slots to show, bounded by the
// core's player support and the app's player limit.
func (s *InputSection) playerCount() int {
	n := s.systemInfo.Players
	if n < 1 {
		n = 1
	}
	if n > storage.MaxInputPlayers {
		n = storage.MaxInputPlayers
	}
	return n
}

// connectedModels returns the connected controller models, deduped by
// identity key, in gamepad ID order.
func connectedModels() []padModel {
	var models []padModel
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		sdlID := ebiten.GamepadSDLID(id)
		name := ebiten.GamepadName(id)
		found := false
		for i := range models {
			if models[i].sdlID == sdlID && models[i].name == name {
				models[i].count++
				found = true
				break
			}
		}
		if !found {
			models = append(models, padModel{sdlID: sdlID, name: name, count: 1})
		}
	}
	return models
}

// matchingPadIDs returns the connected gamepads matching the profile's model.
func matchingPadIDs(p *storage.ControllerProfile) []ebiten.GamepadID {
	var out []ebiten.GamepadID
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if p.MatchesPad(ebiten.GamepadSDLID(id), ebiten.GamepadName(id)) {
			out = append(out, id)
		}
	}
	return out
}

// profileDisplay returns the display label for a profile.
func profileDisplay(p *storage.ControllerProfile) string {
	return p.Controller + " - " + p.Name
}

// Update handles per-frame input capture, text input shortcuts and
// controllers being connected or disconnected
func (s *InputSection) Update() {
	if s.textInputs != nil {
		s.textInputs.Update()
	}
	s.updateModels()

	if !s.capturing {
		return
	}

	// ESC cancels
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		s.cancelCapture()
		return
	}

	switch s.view {
	case inputViewKeyboard:
		s.updateKeyboardCapture()
	case inputViewProfile:
		s.updateProfileCapture()
	}
}

// updateModels rebuilds a view that shows the connected controllers when
// they have changed since it was built.
func (s *InputSection) updateModels() {
	if s.view != inputViewProfile && s.view != inputViewNewProfile {
		return
	}
	models := s.listModels()
	if slices.Equal(models, s.models) {
		return
	}
	// The name field and Create come and go with the first controller, and
	// a controller row that goes away can hold the focus
	if s.view == inputViewNewProfile {
		shown := len(s.models) > 0 && len(models) > 0
		typing := s.nameInput != nil && s.nameInput.IsFocused()
		if !shown || len(models) < len(s.models) && !typing {
			s.focus.SetPendingFocus(newProfileFocusKey(models))
		}
	}
	// Recorded here so the change requests one rebuild even while another
	// settings section is shown and this one is not built
	s.models = models
	s.callback.RequestRebuild()
}

// cancelCapture exits capture mode without changing bindings
func (s *InputSection) cancelCapture() {
	s.capturing = false
	switch s.view {
	case inputViewKeyboard:
		s.focus.SetPendingFocus("input-kb-" + s.captureBtn)
	case inputViewProfile:
		s.focus.SetPendingFocus("input-pad-" + s.captureBtn)
	}
	s.callback.RequestRebuild()
}

// HandleBack handles back navigation within the section. Returns true when
// the back action was consumed (capture cancelled, delete confirmation
// cancelled, or sub-view exited).
func (s *InputSection) HandleBack() bool {
	if s.capturing {
		s.cancelCapture()
		return true
	}
	if s.confirmDelete.Disarm() {
		s.callback.RequestRebuild()
		return true
	}
	if s.view == inputViewMain {
		return false
	}

	var focusKey string
	switch s.view {
	case inputViewKeyboard:
		focusKey = "input-kb-edit"
	case inputViewProfile:
		focusKey = "input-profile-" + s.profileID + "-edit"
	case inputViewNewProfile:
		focusKey = "input-new-profile"
	}
	s.switchView(inputViewMain, focusKey)
	return true
}

// switchView changes the visible view and resets transient view state.
func (s *InputSection) switchView(view inputView, focusKey string) {
	s.view = view
	s.capturing = false
	s.nameError = ""
	s.textInputs = nil
	s.nameInput = nil
	if view != inputViewProfile {
		s.profileID = ""
	}
	if view != inputViewNewProfile {
		s.newSDLID = ""
		s.newController = ""
		s.suggestedName = ""
	}
	if focusKey != "" {
		s.focus.SetPendingFocus(focusKey)
	}
	s.callback.RequestRebuild()
}

// defaultKeyForButton returns the default keyboard key name for a button
func (s *InputSection) defaultKeyForButton(buttonName string) string {
	for _, dp := range dpadEntries {
		if dp.Name == buttonName {
			return dp.DefaultKey
		}
	}
	for _, btn := range s.systemInfo.Buttons {
		if btn.Name == buttonName {
			return btn.DefaultKey
		}
	}
	return ""
}

// defaultPadForButton returns the default controller button name for a button
func (s *InputSection) defaultPadForButton(buttonName string) string {
	for _, dp := range dpadEntries {
		if dp.Name == buttonName {
			return dp.DefaultPad
		}
	}
	for _, btn := range s.systemInfo.Buttons {
		if btn.Name == buttonName {
			return btn.DefaultPad
		}
	}
	return ""
}

// validateProfileName checks a profile name for the given controller model.
// excludeID skips a profile (for rename). Returns an error message or "".
func (s *InputSection) validateProfileName(name, sdlID, controller, excludeID string) string {
	if name == "" {
		return "Name required"
	}
	if len(name) > maxProfileNameLen {
		return fmt.Sprintf("Name too long (max %d)", maxProfileNameLen)
	}
	profs := s.config.Values().Input.Profiles
	for i := range profs {
		p := &profs[i]
		if p.ID == excludeID {
			continue
		}
		if p.SDLID == sdlID && p.Controller == controller && p.Name == name {
			return fmt.Sprintf("A %s profile named %q already exists", controller, name)
		}
	}
	return ""
}

// Build creates the input section UI for the current view
func (s *InputSection) Build(focus types.FocusManager) *widget.Container {
	s.focus = focus
	s.models = s.listModels()

	outer := widgets.FillContainer()

	section := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
		)),
	)

	switch s.view {
	case inputViewKeyboard:
		s.buildKeyboardView(focus, section)
	case inputViewProfile:
		s.buildProfileView(focus, section)
	case inputViewNewProfile:
		s.buildNewProfileView(focus, section)
	default:
		s.buildMainView(focus, section)
	}

	// Wrap in scrollable container
	scrollContainer, bar, scrollWrapper := widgets.ScrollableContainer(widgets.PageScrollOpts(section))
	focus.SetScrollContainer(scrollContainer)
	focus.RegisterScrollBar("scrollbar", scrollContainer, bar)
	focus.RestoreScrollPosition()
	outer.AddChild(scrollWrapper)
	return outer
}

// buildHeaderRow creates the column headers for a binding table
func (s *InputSection) buildHeaderRow(bindingColumn string) *widget.Container {
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{true, false}, []bool{true}),
			widget.GridLayoutOpts.Spacing(style.DefaultSpacing, 0),
			widget.GridLayoutOpts.Padding(&widget.Insets{
				Left:  style.SmallSpacing,
				Right: style.SmallSpacing,
			}),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
		),
	)

	row.AddChild(widget.NewText(
		widget.TextOpts.Text("Button", style.FontFace(), style.TextSecondary),
	))
	row.AddChild(widget.NewText(
		widget.TextOpts.Text(bindingColumn, style.FontFace(), style.TextSecondary),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.MinSize(style.Px(90), 0)),
	))

	return row
}

// bindingFocusKeys returns the focus keys for all binding rows with the
// given prefix, in display order.
func (s *InputSection) bindingFocusKeys(prefix string) []string {
	keys := make([]string, 0, len(dpadEntries)+len(s.systemInfo.Buttons))
	for _, dp := range dpadEntries {
		keys = append(keys, prefix+dp.Name)
	}
	for _, btn := range s.systemInfo.Buttons {
		keys = append(keys, prefix+btn.Name)
	}
	return keys
}

// actionButton describes an action row button. primary marks the
// confirming action.
type actionButton struct {
	label    string
	focusKey string
	handler  func()
	primary  bool
}

// buildActionRow creates the view's action row with widgets.ActionRow
func (s *InputSection) buildActionRow(focus types.FocusManager, actions ...actionButton) *widget.Container {
	buttons := make([]*widget.Button, 0, len(actions))
	for _, a := range actions {
		handler := a.handler
		onClick := func(args *widget.ButtonClickedEventArgs) {
			handler()
		}
		btn := widgets.TextButton(a.label, style.ButtonPaddingSmall, onClick)
		if a.primary {
			btn = widgets.PrimaryTextButton(a.label, style.ButtonPaddingSmall, onClick)
		}
		focus.RegisterFocusButton(a.focusKey, btn)
		buttons = append(buttons, btn)
	}
	return widgets.ActionRow(buttons...)
}

// nameFieldKey is the focus key of the profile name field, and the name of
// the navigation zone that holds it.
const nameFieldKey = "input-name"

// buildNameRow creates the profile name entry row. The field starts with
// initial when the view opens and keeps its text and focus when the view is
// rebuilt. The view links the field's zone to its others, so navigation can
// leave the field.
func (s *InputSection) buildNameRow(focus types.FocusManager, initial string) *widget.Container {
	text := initial
	if s.nameInput != nil {
		text = s.nameInput.GetText()
	}

	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(style.DefaultSpacing, 0),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
		),
	)

	row.AddChild(widget.NewText(
		widget.TextOpts.Text("Name", style.FontFace(), style.Text),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
		widget.TextOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(style.Px(80), 0),
		),
	))

	s.textInputs = widgets.NewTextInputGroup()
	s.nameInput = widgets.StyledTextInput("Profile name", false, style.Px(200))
	s.textInputs.Add(s.nameInput)
	if text != "" {
		s.nameInput.SetText(text)
	}
	row.AddChild(s.nameInput)
	focus.RegisterFocusWidget(nameFieldKey, s.nameInput)
	focus.RegisterNavZone(nameFieldKey, types.NavZoneVertical, []string{nameFieldKey}, 0)

	return row
}

// resolvePadDisplay returns the display string for a controller binding
func resolvePadDisplay(buttonName, defaultPad string, overrides map[string]string) string {
	if ResolvePadFunc != nil {
		return ResolvePadFunc(buttonName, defaultPad, overrides)
	}
	if override, ok := overrides[buttonName]; ok {
		return override
	}
	return defaultPad
}

// resolveKeyDisplay returns the display string for a keyboard binding
func (s *InputSection) resolveKeyDisplay(buttonName, defaultKey string) string {
	overrides := s.config.Values().Input.P1Keyboard
	if ResolveKeyFunc != nil {
		return ResolveKeyFunc(buttonName, defaultKey, overrides)
	}
	if override, ok := overrides[buttonName]; ok {
		return override
	}
	return defaultKey
}

// bindingButtonImage returns the button image based on whether the binding is overridden
func (s *InputSection) bindingButtonImage(buttonName, defaultVal string, overrides map[string]string) *widget.ButtonImage {
	if override, ok := overrides[buttonName]; ok && override != defaultVal {
		return style.ActiveButtonImage(true)
	}
	return style.ButtonImage()
}

// FirstNavZone returns the first content zone for sidebar navigation in the
// current view.
func (s *InputSection) FirstNavZone() string {
	switch s.view {
	case inputViewKeyboard:
		return "input-kb-bindings"
	case inputViewProfile:
		return "input-profile-rumble"
	case inputViewNewProfile:
		if len(s.models) > 0 {
			return "input-models"
		}
		return "input-newp-actions"
	}
	for _, opt := range s.systemInfo.CoreOptions {
		if opt.Category == coreif.CoreOptionCategoryInput {
			return "input-core-opts"
		}
	}
	return "input-players"
}

// NavZones returns all content zones for the current view, for wiring
// left-exit transitions to the sidebar.
func (s *InputSection) NavZones() []string {
	switch s.view {
	case inputViewKeyboard:
		return []string{"input-kb-bindings", "input-kb-actions"}
	case inputViewProfile:
		return s.profileNavZones()
	case inputViewNewProfile:
		return []string{"input-models", "input-newp-actions"}
	}
	return []string{
		"input-core-opts", "input-players", "input-kb-edit", "input-profiles", "input-new-profile",
	}
}
