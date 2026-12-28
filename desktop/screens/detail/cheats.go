// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"image/color"
	"io/fs"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/cheats"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/gamecheats"
	"github.com/user-none/eblitui/desktop/metadata"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// Focus keys and navigation zones of the Cheats page tabs and scroll bar
const (
	tabsZone        = "cheats-tabs"          // the tabs
	barZone         = "cheats-scrollbar"     // the page's scroll bar
	deviceTabKey    = "cheats-tab-device"    // focus key of the Cheat Codes tab
	buttonsTabKey   = "cheats-tab-buttons"   // focus key of the Button Codes tab
	passwordsTabKey = "cheats-tab-passwords" // focus key of the Passwords tab
	scrollBarKey    = "scrollbar"            // focus key of the page's scroll bar
)

// cheatsTab is a tab of the Cheats page
type cheatsTab int

const (
	deviceTab    cheatsTab = iota // the custom and database cheats
	buttonsTab                    // the game's own button codes
	passwordsTab                  // the game's own passwords
)

// tabItem is a tab shown on the page: its focus key and its label
type tabItem struct {
	tab        cheatsTab
	key, label string
}

// CheatsSection is the detail Cheats page: the custom cheats with Edit,
// Delete, and an On/Off toggle each, an Add Cheat button, and the
// database cheats with an On/Off toggle each. Add and Edit replace the
// page with a form. When the game has button codes or passwords of its
// own, tabs above the page switch between the cheats and each of those.
// The game's cheats and settings are read by SetGame and kept until the
// next SetGame.
type CheatsSection struct {
	callback     types.ScreenCallback
	cheatFiles   fs.FS // the emulator's database cheat files, nil when it has none
	system       cheats.System
	bigEndian    bool          // byte order of the core's memory
	spaces       cheats.Spaces // address spaces the core's cheats can use
	contentWidth func() int
	game         *storage.GameEntry
	target       gamecheats.Target // the file the set was chosen for

	set           gamecheats.Set
	tab           cheatsTab                 // the open tab
	gameSettings  *storage.GameSettingsFile // which cheats are on, and the custom cheats; shared with the Settings page
	form          *cheatForm
	confirmDelete widgets.ConfirmDelete // the two-press Delete of the custom cheats
	textInputs    *widgets.TextInputGroup
	zones         []string           // navigation zones from the last Build, in order
	focus         types.FocusManager // from the last Build; set before any row or form handler can run

	// save writes a game's settings file: storage.SaveGameSettings
	save func(gameID string, settings *storage.GameSettingsFile) error
}

// NewCheatsSection creates the Cheats page. cheatFiles holds the
// database cheat files, nil when the core has none. system is the core's cheat
// system and bigEndian the byte order of the core's memory, which cheats
// are converted to. spaces are the address spaces the core's cheats can
// use. contentWidth returns the width of the page content area.
func NewCheatsSection(callback types.ScreenCallback, cheatFiles fs.FS, system cheats.System, bigEndian bool, spaces cheats.Spaces, contentWidth func() int) *CheatsSection {
	return &CheatsSection{
		callback:     callback,
		cheatFiles:   cheatFiles,
		system:       system,
		bigEndian:    bigEndian,
		spaces:       spaces,
		contentWidth: contentWidth,
		textInputs:   widgets.NewTextInputGroup(),
		save:         storage.SaveGameSettings,
	}
}

// SetGame sets the game and its settings file, reads the game's cheats,
// closes any open form, and selects the Cheat Codes tab. A nil game
// clears the page.
func (c *CheatsSection) SetGame(game *storage.GameEntry, gameSettings *storage.GameSettingsFile) {
	c.game = game
	c.set = gamecheats.Set{}
	c.tab = deviceTab
	c.gameSettings = nil
	c.form = nil
	c.confirmDelete.Disarm()
	if game == nil {
		return
	}

	c.gameSettings = gameSettings
	c.load()
}

// load reads the cheats, button codes and passwords for the game's
// selected cartridge or disc. The Cheat Codes tab is selected when the
// open tab has nothing for it.
func (c *CheatsSection) load() {
	c.target = gamecheats.SelectedTarget(c.game)
	var md content.GameMetadata
	if c.cheatFiles != nil {
		md, _ = c.callback.GameMetadata(c.game.GameID)
	}
	c.set = gamecheats.Load(c.target, md, c.cheatFiles, c.gameSettings, c.system, c.bigEndian, c.spaces)
	if c.openTab(c.tabs()) < 0 {
		c.tab = deviceTab
	}
}

// tabs returns the tabs to show, in order: Cheat Codes, and each of Button
// Codes and Passwords that has entries. There are none when neither has.
func (c *CheatsSection) tabs() []tabItem {
	if len(c.set.Buttons) == 0 && len(c.set.Passwords) == 0 {
		return nil
	}
	tabs := []tabItem{{deviceTab, deviceTabKey, "Cheat Codes"}}
	if len(c.set.Buttons) > 0 {
		tabs = append(tabs, tabItem{buttonsTab, buttonsTabKey, "Button Codes"})
	}
	if len(c.set.Passwords) > 0 {
		tabs = append(tabs, tabItem{passwordsTab, passwordsTabKey, "Passwords"})
	}
	return tabs
}

// openTab returns the index of the open tab in tabs, -1 when it is not
// there
func (c *CheatsSection) openTab(tabs []tabItem) int {
	return slices.IndexFunc(tabs, func(t tabItem) bool { return t.tab == c.tab })
}

// followSelection reloads the cheats when the game's selected cartridge
// or disc has changed since they were read, so the page shows those of the
// file that would be launched.
func (c *CheatsSection) followSelection() {
	if c.game == nil || c.gameSettings == nil {
		return
	}
	if gamecheats.SelectedTarget(c.game) != c.target {
		c.load()
	}
}

// fileLabel returns the label of the file the database cheats, button codes
// and passwords are for, or "" when the game has only one file. A file the metadata lists by
// CRC-32 shows its release; any other shows its file name.
func (c *CheatsSection) fileLabel() string {
	if len(c.game.Discs) <= 1 && len(c.game.Carts) <= 1 {
		return ""
	}
	md, _ := c.callback.GameMetadata(c.game.GameID)
	if len(c.game.Discs) > 1 {
		i := c.game.SelectedDiscIndex()
		d := c.game.Discs[i]
		if label, ok := metadata.DiscLabel(md, d.CRC32, d.Index+1); ok {
			return label
		}
		return d.Name
	}
	if len(c.game.Discs) == 0 && len(c.game.Carts) > 1 {
		cart := c.game.Carts[c.game.SelectedCartIndex()]
		if label, ok := metadata.CartLabel(md, cart.CRC32); ok {
			return label
		}
		return cart.Name()
	}
	return ""
}

// NavZones returns the page's navigation zones from the last Build, in
// order from the top
func (c *CheatsSection) NavZones() []string {
	return c.zones
}

// Update handles the form's clipboard shortcuts
func (c *CheatsSection) Update() {
	if c.form != nil {
		c.textInputs.Update()
	}
}

// HandleBack closes an open form or cancels a pending delete
// confirmation, reporting whether there was either
func (c *CheatsSection) HandleBack() bool {
	if c.form != nil {
		c.closeForm()
		c.callback.RequestRebuild()
		return true
	}
	if !c.confirmDelete.Disarm() {
		return false
	}
	c.callback.RequestRebuild()
	return true
}

// Build creates the page: the form when one is open, otherwise the
// selected tab, with the tabs above it when the game has button codes or
// passwords
func (c *CheatsSection) Build(focus types.FocusManager) *widget.Container {
	c.followSelection()
	c.focus = focus
	c.zones = c.zones[:0]
	page := widgets.FillContainer()
	var tabs []tabItem
	if c.form == nil {
		tabs = c.tabs()
	}
	if len(tabs) > 0 {
		page = widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewGridLayout(
				widget.GridLayoutOpts.Columns(1),
				widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
				widget.GridLayoutOpts.Spacing(0, style.DefaultSpacing),
			)),
		)
		page.AddChild(c.buildTabs(focus, tabs))
	}

	content := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
		)),
	)
	switch {
	case c.form != nil:
		c.buildForm(focus, content)
	case c.tab == buttonsTab:
		c.buildButtons(focus, content)
	case c.tab == passwordsTab:
		c.buildPasswords(focus, content)
	default:
		c.buildLists(focus, content)
	}
	if len(tabs) > 0 {
		// Up from the page, or from its scroll bar, goes to the open tab
		focus.RegisterNavZone(barZone, types.NavZoneVertical, []string{scrollBarKey}, 0)
		for _, zone := range []string{c.zones[1], barZone} {
			focus.SetNavTransition(zone, types.DirUp, tabsZone, c.openTab(tabs))
		}
	}

	scrollContainer, bar, scrollWrapper := widgets.ScrollableContainer(widgets.PageScrollOpts(content))
	focus.SetScrollContainer(scrollContainer)
	focus.RegisterScrollBar(scrollBarKey, scrollContainer, bar)
	focus.RestoreScrollPosition()
	page.AddChild(scrollWrapper)
	return page
}

// buildTabs creates the tab bar and registers its zone
func (c *CheatsSection) buildTabs(focus types.FocusManager, tabs []tabItem) *widget.Container {
	bar := widgets.NewTabBar()
	var keys []string
	for _, t := range tabs {
		btn := bar.AddTab(t.label, c.tab == t.tab, func(*widget.ButtonClickedEventArgs) {
			if c.tab != t.tab {
				c.tab = t.tab
				c.confirmDelete.Disarm()
				focus.ResetScrollPosition()
			}
			focus.SetPendingFocus(t.key)
			c.callback.RequestRebuild()
		})
		focus.RegisterFocusButton(t.key, btn)
		keys = append(keys, t.key)
	}
	focus.RegisterNavZone(tabsZone, types.NavZoneHorizontal, keys, 0)
	c.zones = append(c.zones, tabsZone)
	return bar.Container
}

// linkScrollBar makes the scroll bar the page's zone, for a tab that holds
// nothing to select
func (c *CheatsSection) linkScrollBar(focus types.FocusManager) {
	c.zones = append(c.zones, barZone)
	types.ChainZones(focus, c.zones)
}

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

// wrappedText creates a text wrapped to maxWidth pixels and at least
// minWidth wide, with all of s shown. Text that fits is shown as it is,
// keeping its spaces.
func wrappedText(s string, clr color.Color, maxWidth, minWidth int) *widget.Text {
	if w := float64(maxWidth); style.MeasureWidth(s) > w {
		s = strings.Join(style.WrapLines(breakWords(s, w), *style.FontFace(), w), "\n")
	}
	return widget.NewText(
		widget.TextOpts.Text(s, style.FontFace(), clr),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.MinSize(minWidth, 0)),
	)
}
