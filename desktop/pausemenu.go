// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package desktop

import (
	"github.com/ebitenui/ebitenui"
	ebitenuiInput "github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/user-none/eblitui/desktop/screens"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
)

// PauseMenu shows the pause screen over the game and handles its input. It
// has a UI of its own, since the game is drawn without one.
type PauseMenu struct {
	screen   *screens.PauseScreen
	onResume func()
	visible  bool

	// ui is made by Draw, which knows the screen size: when the menu opens,
	// when stale is set, and when the size or scale it was made for changes.
	// It is nil while the menu is closed.
	ui            *ebitenui.UI
	stale         bool
	width, height int
	scale         float64

	// inputGuard is set when the menu opens. It keeps the UI from taking an
	// Enter, Space or mouse press held from playing as a press of a button.
	inputGuard bool
}

// NewPauseMenu creates the pause menu. achievements is nil when the
// application has none.
func NewPauseMenu(actions screens.PauseActions, achievements screens.PauseAchievements) *PauseMenu {
	m := &PauseMenu{onResume: actions.Resume}
	m.screen = screens.NewPauseScreen(actions, achievements, func() { m.stale = true })
	return m
}

// SetGame sets what the menu shows for the game that is now running
func (m *PauseMenu) SetGame(game screens.PauseGame) {
	m.screen.SetGame(game)
}

// Show opens the menu on tab, or changes to it when the menu is open
func (m *PauseMenu) Show(tab screens.PauseTab) {
	if !m.visible {
		m.visible = true
		m.inputGuard = true
	}
	m.stale = true
	m.screen.OnEnter(tab)
}

// Hide closes the menu
func (m *PauseMenu) Hide() {
	m.visible = false
	m.ui = nil
	m.screen.OnExit()
}

// IsVisible returns whether the menu is open
func (m *PauseMenu) IsVisible() bool {
	return m.visible
}

// Tab returns the open tab
func (m *PauseMenu) Tab() screens.PauseTab {
	return m.screen.Tab()
}

// HasTab reports whether the running game has something for tab
func (m *PauseMenu) HasTab(tab screens.PauseTab) bool {
	return m.screen.HasTab(tab)
}

// Update handles input for the menu. Directions and the gamepad buttons
// come from the shared InputManager in nav. Enter, Space and the mouse are
// handled by the UI.
func (m *PauseMenu) Update(nav UINavigation) {
	if !m.visible {
		return
	}
	// Back (ESC / B) and Start resume from any tab
	if nav.Back || nav.OpenSettings {
		m.onResume()
		return
	}
	if m.ui != nil {
		m.navigate(nav)
	}
	if m.inputGuard || m.ui == nil {
		// ui.Update does this otherwise. Without it a mouse press made now
		// would look new to the UI later.
		ebitenuiInput.Update()
		ebitenuiInput.AfterUpdate()
		m.inputGuard = m.inputGuard && activationHeld()
		return
	}
	m.scrollKeys()
	m.ui.Update()
}

// navigate applies a direction and the gamepad's activate button to the
// focused widget. A direction with nowhere to go leaves the focus as it is.
func (m *PauseMenu) navigate(nav UINavigation) {
	focused := m.ui.GetFocusedWidget()
	if nav.Direction != types.DirNone {
		switch {
		case focused == nil:
			// A click beside the buttons takes the focus away
			m.ui.SetFocusedWidget(m.screen.FirstFocus())
		case m.screen.ScrollBy(focused, nav.Direction):
		default:
			if next := m.screen.FindFocusInDirection(focused, nav.Direction); next != nil {
				m.ui.SetFocusedWidget(next)
				m.screen.EnsureFocusedVisible(next)
			}
		}
	}
	if nav.Activate {
		if btn, ok := m.ui.GetFocusedWidget().(*widget.Button); ok {
			btn.Click()
		}
	}
}

// scrollKeys scrolls the open tab's list for the keys that are not part of
// UINavigation
func (m *PauseMenu) scrollKeys() {
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyPageUp):
		m.screen.ScrollPage(-1)
	case inpututil.IsKeyJustPressed(ebiten.KeyPageDown):
		m.screen.ScrollPage(1)
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		m.screen.ScrollToEnd(-1)
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		m.screen.ScrollToEnd(1)
	}
}

// build makes the UI for a screen width by height pixels, keeping the
// scroll position and focus of the one it replaces
func (m *PauseMenu) build(width, height int) {
	m.screen.SaveScrollPosition()
	if m.ui != nil {
		m.screen.SaveFocusState(m.ui.GetFocusedWidget())
	}
	// Tab opens and closes the achievements, so it does not move the focus
	m.ui = &ebitenui.UI{Container: m.screen.Build(width, height), DisableDefaultFocus: true}
	if target := m.screen.GetPendingFocus(); target != nil {
		m.ui.SetFocusedWidget(target)
	}
	m.screen.ClearPendingFocus()
	m.width, m.height, m.scale = width, height, style.FontScale()
	m.stale = false
}

// Draw renders the menu. A change waits for a held mouse button: a button
// is clicked on release, and one made during the press would miss it.
func (m *PauseMenu) Draw(screen *ebiten.Image) {
	if !m.visible {
		return
	}
	width, height := screen.Bounds().Dx(), screen.Bounds().Dy()
	stale := m.stale && !ebitenuiInput.MouseButtonPressed(ebiten.MouseButtonLeft)
	if m.ui == nil || stale || width != m.width || height != m.height || m.scale != style.FontScale() {
		m.build(width, height)
	}
	m.ui.Draw(screen)
}

// activationHeld reports whether an input that presses a focused or hovered
// button is held
func activationHeld() bool {
	return ebiten.IsKeyPressed(ebiten.KeyEnter) ||
		ebiten.IsKeyPressed(ebiten.KeySpace) ||
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
}
