// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/metadata"
	"github.com/user-none/eblitui/desktop/region"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
)

// Rows of icon view art loaded past the visible rows on each side, and
// rows past them whose art is kept before it is released
const (
	artLoadMarginRows = 2
	artKeepMarginRows = 4
)

// LibraryScreen displays the game library
type LibraryScreen struct {
	BaseScreen // Embedded for focus restoration

	callback ScreenCallback
	library  *storage.Library
	config   *storage.Config
	updates  types.Updates // nil when the update system is off

	// UI state
	selectedIndex int
	games         []storage.GameEntry // copies, rebuilt from the library on each build

	// Selection and scroll preservation (independent for each view)
	iconSelectedID string  // Game ID of selected game in icon view
	listSelectedID string  // Game ID of selected game in list view
	iconScrollTop  float64 // Scroll position for icon view
	listScrollTop  float64 // Scroll position for list view

	// Scroll containers for scroll preservation (dual view mode)
	iconScrollContainer *widgets.ScrollView
	listScrollContainer *widgets.ScrollView

	// Set when the selected game still needs to be scrolled into place once
	// real layout rects are known (one frame after a rebuild): top-aligned in
	// the icon view (identified by iconSelectedID) or centered in the list
	// view (identified by listSelectedID).
	pendingScroll bool

	// Async artwork loader, and the icon view cards' art graphics by game
	// ID. The zoom and dim effect is applied at draw time by IconGraphic, so
	// one image serves both the focused and unfocused states.
	artLoader   *artworkLoader
	artGraphics map[string]*widgets.IconGraphic

	// Icon view layout for choosing the rows to load art for: set while the
	// icon view is built, its columns and row pitch, and the visible rows
	// art was last requested for
	iconActive  bool
	iconColumns int
	iconPitch   int
	artFirstRow int
	artLastRow  int

	// Search filter, shown in a floating bar while searchOpen
	searchText        string
	searchOpen        bool
	search            *searchBar // the bar's widgets; nil while closed
	searchRequests    SearchRequests
	searchFocusReturn bool // the next build focuses the game to return to

	// The game focused last, for moving back to from the search bar, and
	// the widget focused last, so NoteFocus looks up only a new one
	lastGameKey string
	lastFocused widget.Focuser
}

// NewLibraryScreen creates a new library screen. updates is nil when the
// update system is off.
func NewLibraryScreen(callback ScreenCallback, library *storage.Library, config *storage.Config, updates types.Updates) *LibraryScreen {
	s := &LibraryScreen{
		callback:      callback,
		library:       library,
		config:        config,
		updates:       updates,
		selectedIndex: 0,
	}
	s.artLoader = newArtworkLoader(callback.GetPlaceholderImageData(), callback.GetMissingArtImageData())
	s.InitBase()
	return s
}

// SetLibrary updates the library reference
func (s *LibraryScreen) SetLibrary(library *storage.Library) {
	s.library = library
}

// SetConfig updates the config reference
func (s *LibraryScreen) SetConfig(config *storage.Config) {
	s.config = config
}

// UpdateArtwork keeps the icon view's art loaded for the rows near the
// visible ones, releasing the rest, and swaps finished art into the cards
// in place without rebuilding the screen. Call it each frame.
func (s *LibraryScreen) UpdateArtwork() {
	if !s.iconActive || s.iconScrollContainer == nil {
		return
	}
	totalRows := (len(s.games) + s.iconColumns - 1) / s.iconColumns
	first, last := s.visibleIconRows(totalRows)
	if first != s.artFirstRow || last != s.artLastRow {
		s.artFirstRow, s.artLastRow = first, last
		load, keep := iconArtWanted(s.games, s.iconColumns, first, last)
		for _, id := range s.artLoader.Want(load, keep) {
			s.setCardArt(id)
		}
	}
	for _, id := range s.artLoader.Poll(maxArtUploadsPerFrame) {
		s.setCardArt(id)
	}
}

// setCardArt points a game's card at the loader's current art for it
func (s *LibraryScreen) setCardArt(gameID string) {
	if g := s.artGraphics[gameID]; g != nil {
		g.Image, _ = s.artLoader.Image(gameID)
	}
}

// visibleIconRows returns the first and last icon view rows in view. Before
// the first layout after a build it estimates them from the selected game
// or the restored scroll position.
func (s *LibraryScreen) visibleIconRows(totalRows int) (int, int) {
	view := s.iconScrollContainer.ViewRect()
	content := s.iconScrollContainer.ContentRect()
	if view.Dy() <= 0 || content.Dy() <= 0 {
		anchor := s.visibleAnchorIndex() / s.iconColumns
		return iconVisibleRows(anchor*s.iconPitch, style.EstimatedViewportHeight, s.iconPitch, totalRows)
	}
	return iconVisibleRows(view.Min.Y-content.Min.Y, view.Dy(), s.iconPitch, totalRows)
}

// iconVisibleRows returns the first and last rows of pitch height that a
// view of viewHeight scrolled offset pixels into the rows shows, clamped to
// the totalRows rows. With no rows, last is before first.
func iconVisibleRows(offset, viewHeight, pitch, totalRows int) (int, int) {
	if pitch <= 0 || totalRows <= 0 {
		return 0, -1
	}
	first := max(0, offset/pitch)
	last := (offset + max(viewHeight, 1) - 1) / pitch
	last = min(last, totalRows-1)
	first = min(first, last)
	return first, last
}

// iconArtWanted returns the games to load art for, in priority order, and
// the games whose art is kept, for the visible rows first to last of games
// laid out in columns
func iconArtWanted(games []storage.GameEntry, columns, first, last int) ([]string, map[string]bool) {
	if columns < 1 {
		columns = 1
	}
	totalRows := (len(games) + columns - 1) / columns
	row := func(r int) []storage.GameEntry {
		return games[r*columns : min((r+1)*columns, len(games))]
	}

	var load []string
	for _, r := range artworkRows(first, last, artLoadMarginRows, totalRows) {
		for _, g := range row(r) {
			load = append(load, g.GameID)
		}
	}
	keep := make(map[string]bool)
	for r := max(0, first-artKeepMarginRows); r <= min(totalRows-1, last+artKeepMarginRows); r++ {
		for _, g := range row(r) {
			keep[g.GameID] = true
		}
	}
	return load, keep
}

// HaltArtworkLoader permanently stops the background artwork loading.
func (s *LibraryScreen) HaltArtworkLoader() {
	s.artLoader.Halt()
}

// ClearArtworkCache releases the icon view's artwork. The next icon view
// build loads it again. Call it after a library scan, or to free the
// artwork while a game plays.
func (s *LibraryScreen) ClearArtworkCache() {
	s.artLoader.Clear()
	s.artFirstRow, s.artLastRow = -1, -2
}

// Build creates the library screen UI
func (s *LibraryScreen) Build() *widget.Container {
	// Clear button references for fresh build
	s.ClearFocusButtons()
	// Runs once the build has registered the games
	defer s.resolveSearchFocus()
	// Set again when the icon view is built
	s.iconActive = false

	view := s.config.Values().Library

	// Get sorted and filtered games
	s.games = s.library.GamesSortedFiltered(view.SortBy, view.FavoritesFilter, s.searchText, s.callback.GameInfo)

	// Check if library is truly empty vs filtered empty
	totalGames := s.library.GameCount()

	// Use standard screen container pattern
	rootContainer := widgets.ScreenContainer()

	// Track grid columns for navigation
	gridColumns := 1

	if totalGames == 0 {
		// Library is truly empty - single row that stretches to fill
		innerContainer := widgets.ScreenContentContainer([]bool{true})
		innerContainer.AddChild(s.buildEmptyState())
		rootContainer.AddChild(innerContainer)
		return rootContainer
	}

	// The update bar sits between the toolbar and the games
	barVersion := ""
	if s.updates != nil {
		barVersion = s.updates.BarVersion()
	}
	rowStretch := []bool{false, true} // toolbar=fixed, content=stretch
	if barVersion != "" {
		rowStretch = []bool{false, false, true}
	}
	innerContainer := widgets.ScreenContentContainer(rowStretch)

	innerContainer.AddChild(s.buildToolbar())
	if barVersion != "" {
		innerContainer.AddChild(s.buildUpdateBar(barVersion))
	}

	if len(s.games) == 0 {
		// Library has games but filter/search shows none
		if s.searchText != "" {
			innerContainer.AddChild(s.buildSearchEmptyState())
		} else {
			innerContainer.AddChild(s.buildFilteredEmptyState())
		}
		s.setupNavigation(1, barVersion != "") // Toolbar and update bar only
	} else {
		// Game list or grid (last row - stretches to fill)
		if view.ViewMode == "list" {
			innerContainer.AddChild(s.buildListView())
			gridColumns = 1
		} else {
			gridColumns = s.buildIconView(innerContainer)
		}
		s.setupNavigation(gridColumns, barVersion != "")
	}

	rootContainer.AddChild(innerContainer)
	return rootContainer
}

// buildEmptyState creates the empty library display
func (s *LibraryScreen) buildEmptyState() *widget.Container {
	button := widgets.TextButton("Open Settings", style.ButtonPaddingMedium, func(args *widget.ButtonClickedEventArgs) {
		s.callback.SwitchToSettingsSection(SettingsSectionLibrary)
	})
	return widgets.EmptyState("No games in library", "Add a ROM folder in Settings", button)
}

// buildFilteredEmptyState creates the display when filters hide all games
func (s *LibraryScreen) buildFilteredEmptyState() *widget.Container {
	return widgets.EmptyState("No favorites yet", "Turn off the favorites filter to see all games", nil)
}

// buildSearchEmptyState creates the display when search returns no results
func (s *LibraryScreen) buildSearchEmptyState() *widget.Container {
	return widgets.EmptyState("No matches found", "Try a different search term or close the filter", nil)
}

// buildToolbar creates the library toolbar
func (s *LibraryScreen) buildToolbar() *widget.Container {
	view := s.config.Values().Library

	// Use GridLayout with 3 columns: left (view toggles), center (sort/favorites), right (settings)
	toolbar := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(3),
			widget.GridLayoutOpts.Stretch([]bool{false, true, false}, nil),
			widget.GridLayoutOpts.Spacing(style.SmallSpacing, 0),
		)),
	)

	// LEFT SECTION: View mode toggles
	leftSection := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
		)),
	)

	iconViewBtn := widgets.ToggleButton("Icon", view.ViewMode == "icon", func(args *widget.ButtonClickedEventArgs) {
		s.config.SetViewMode("icon")
		s.SetPendingFocus("toolbar-icon")
		s.callback.RequestRebuild()
	})
	s.RegisterFocusButton("toolbar-icon", iconViewBtn)
	leftSection.AddChild(iconViewBtn)

	listViewBtn := widgets.ToggleButton("List", view.ViewMode == "list", func(args *widget.ButtonClickedEventArgs) {
		s.config.SetViewMode("list")
		s.SetPendingFocus("toolbar-list")
		s.callback.RequestRebuild()
	})
	s.RegisterFocusButton("toolbar-list", listViewBtn)
	leftSection.AddChild(listViewBtn)

	toolbar.AddChild(leftSection)

	// CENTER SECTION: Sort and Favorites
	centerSection := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)

	centerContent := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionCenter,
				VerticalPosition:   widget.AnchorLayoutPositionCenter,
			}),
		),
	)

	// Sort label (vertically centered via RowLayout position)
	sortLabel := widget.NewText(
		widget.TextOpts.Text("Sort:", style.FontFace(), style.Text),
		widget.TextOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Position: widget.RowLayoutPositionCenter,
			}),
		),
	)
	centerContent.AddChild(sortLabel)

	// Sort button
	sortOptions := []string{"Title", "Last Played", "Play Time"}
	sortValues := []string{"title", "lastPlayed", "playTime"}

	currentSortIdx := 0
	for i, v := range sortValues {
		if v == view.SortBy {
			currentSortIdx = i
			break
		}
	}

	sortButton := widget.NewButton(
		widget.ButtonOpts.Image(style.ButtonImage()),
		widget.ButtonOpts.Text(sortOptions[currentSortIdx], style.FontFace(), style.ButtonTextColor()),
		widget.ButtonOpts.TextPadding(widget.NewInsetsSimple(style.ButtonPaddingSmall)),
		widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
			currentSortIdx = (currentSortIdx + 1) % len(sortOptions)
			s.config.SetSortBy(sortValues[currentSortIdx])
			s.SetPendingFocus("toolbar-sort")
			s.callback.RequestRebuild()
		}),
	)
	s.RegisterFocusButton("toolbar-sort", sortButton)
	centerContent.AddChild(sortButton)

	// Favorites button
	favText := "Favorites"
	if view.FavoritesFilter {
		favText = "[*] Favorites"
	}
	favButton := widgets.ToggleButton(favText, view.FavoritesFilter, func(args *widget.ButtonClickedEventArgs) {
		s.config.ToggleFavoritesFilter()
		s.SetPendingFocus("toolbar-favorites")
		s.callback.RequestRebuild()
	})
	s.RegisterFocusButton("toolbar-favorites", favButton)
	centerContent.AddChild(favButton)

	centerSection.AddChild(centerContent)
	toolbar.AddChild(centerSection)

	// RIGHT SECTION: Settings button
	rightSection := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)

	settingsButton := widget.NewButton(
		widget.ButtonOpts.Image(style.ButtonImage()),
		widget.ButtonOpts.Text("Settings", style.FontFace(), style.ButtonTextColor()),
		widget.ButtonOpts.TextPadding(widget.NewInsetsSimple(style.ButtonPaddingSmall)),
		widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
			s.SetPendingFocus("toolbar-settings")
			s.callback.SwitchToSettings()
		}),
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionEnd,
			}),
		),
	)
	s.RegisterFocusButton("toolbar-settings", settingsButton)
	rightSection.AddChild(settingsButton)

	toolbar.AddChild(rightSection)

	return toolbar
}

// buildUpdateBar creates the row offering a new release of the application.
// Pressing any of its buttons closes it.
func (s *LibraryScreen) buildUpdateBar(version string) *widget.Container {
	bar := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Surface)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(4),
			widget.GridLayoutOpts.Stretch([]bool{true, false, false, false}, []bool{true}),
			widget.GridLayoutOpts.Spacing(style.SmallSpacing, 0),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(style.SmallSpacing)),
		)),
	)

	bar.AddChild(widget.NewText(
		widget.TextOpts.Text(s.updates.AppName()+" "+version+" is available", style.FontFace(), style.Text),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	))

	addButton := func(key, label string, action func()) {
		btn := widgets.TextButton(label, style.ButtonPaddingSmall, func(args *widget.ButtonClickedEventArgs) {
			action()
			// The bar is gone after the rebuild. Keyboard and gamepad
			// focus moves to the toolbar; a mouse click moves no focus.
			if args.Button.IsFocused() {
				s.SetPendingFocus("toolbar-icon")
			}
			s.callback.RequestRebuild()
		})
		s.RegisterFocusButton(key, btn)
		bar.AddChild(btn)
	}
	addButton("update-ignore", "Ignore This Version", s.updates.IgnoreVersion)
	addButton("update-dismiss", "Dismiss", s.updates.Dismiss)
	addButton("update-download", "Download", s.updates.Download)

	return bar
}

// buildListView creates the list view of games using custom ScrollContainer for scroll control
func (s *LibraryScreen) buildListView() widget.PreferredSizeLocateableWidget {
	selectedIndex := -1

	// Compute responsive column widths based on available window width
	windowWidth := s.callback.GetWindowWidth()
	if windowWidth < 400 {
		windowWidth = style.IconDefaultWindowWidth
	}

	// Available width for the list content (subtract screen padding, scrollbar, and spacing)
	availableWidth := windowWidth - style.DefaultPadding*2 - style.ScrollbarWidth - style.TinySpacing

	// Grid overhead: 5 column gaps + left/right padding inside the grid
	gridOverhead := 5*style.SmallSpacing + 2*style.SmallSpacing

	// Preferred fixed column widths (from scaled constants)
	prefFav := style.ListColFavorite
	prefGenre := style.ListColGenre
	prefRegion := style.ListColRegion
	prefPlayTime := style.ListColPlayTime
	prefLastPlayed := style.ListColLastPlayed
	totalFixed := prefFav + prefGenre + prefRegion + prefPlayTime + prefLastPlayed

	// Minimum title width to keep usable
	minTitleWidth := style.ListMinTitleWidth

	// Compute minimum widths from header text measurement + padding
	minGenre := int(style.MeasureWidth("Genre")) + style.SmallSpacing
	minRegion := int(style.MeasureWidth("Region")) + style.SmallSpacing
	minPlayTime := int(style.MeasureWidth("Play Time")) + style.SmallSpacing
	minLastPlayed := int(style.MeasureWidth("Last Played")) + style.SmallSpacing
	minFav := prefFav // Favorite column has no text header, keep as-is

	// Compute actual column widths, shrinking if needed
	favW := prefFav
	genreW := prefGenre
	regionW := prefRegion
	playTimeW := prefPlayTime
	lastPlayedW := prefLastPlayed

	maxFixed := availableWidth - gridOverhead - minTitleWidth
	if totalFixed > maxFixed && maxFixed > 0 {
		// First try: use text-measured minimums directly
		totalMin := minFav + minGenre + minRegion + minPlayTime + minLastPlayed
		if totalMin <= maxFixed {
			// Distribute remaining space proportionally above minimums
			extra := maxFixed - totalMin
			prefExtra := totalFixed - totalMin
			if prefExtra > 0 {
				genreW = minGenre + (prefGenre-minGenre)*extra/prefExtra
				regionW = minRegion + (prefRegion-minRegion)*extra/prefExtra
				playTimeW = minPlayTime + (prefPlayTime-minPlayTime)*extra/prefExtra
				lastPlayedW = minLastPlayed + (prefLastPlayed-minLastPlayed)*extra/prefExtra
				favW = minFav
			} else {
				genreW = minGenre
				regionW = minRegion
				playTimeW = minPlayTime
				lastPlayedW = minLastPlayed
				favW = minFav
			}
		} else {
			// Extremely tight: use minimums (title gets minTitleWidth)
			favW = minFav
			genreW = minGenre
			regionW = minRegion
			playTimeW = minPlayTime
			lastPlayedW = minLastPlayed
		}
	}

	// Compute actual title width for truncation
	actualFixed := favW + genreW + regionW + playTimeW + lastPlayedW
	titleWidth := availableWidth - gridOverhead - actualFixed
	if titleWidth < minTitleWidth {
		titleWidth = minTitleWidth
	}

	fontFace := *style.FontFace()

	// Build header row
	header := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(6),
			widget.GridLayoutOpts.Stretch([]bool{false, true, false, false, false, false}, nil),
			widget.GridLayoutOpts.Spacing(style.SmallSpacing, 0),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: style.SmallSpacing, Right: style.SmallSpacing}),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(0, style.ListHeaderHeight),
		),
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Surface)),
	)
	header.AddChild(widgets.TableHeaderCell("", favW, style.ListHeaderHeight))
	header.AddChild(widgets.TableHeaderCell("Title", 0, style.ListHeaderHeight))
	header.AddChild(widgets.TableHeaderCell("Genre", genreW, style.ListHeaderHeight))
	header.AddChild(widgets.TableHeaderCell("Region", regionW, style.ListHeaderHeight))
	header.AddChild(widgets.TableHeaderCell("Play Time", playTimeW, style.ListHeaderHeight))
	header.AddChild(widgets.TableHeaderCell("Last Played", lastPlayedW, style.ListHeaderHeight))

	// Create vertical container for all game rows
	listContent := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(0),
		)),
	)

	// Add a row for each game
	for i := range s.games {
		idx := i
		g := &s.games[i]

		// Track selected index for scroll centering
		if g.GameID == s.listSelectedID {
			selectedIndex = idx
		}

		// Format cell values
		fav := ""
		if g.Favorite {
			fav = "*"
		}
		title := s.callback.GameTitle(g)
		md, _ := s.callback.GameMetadata(g.GameID)
		regions := region.Abbreviations(region.Codes(metadata.Regions(md)))
		if regions == "" {
			regions = "-"
		}
		genre := "-"
		if len(md.Genres) > 0 {
			genre = strings.Join(md.Genres, ", ")
		}
		playTime := style.FormatPlayTime(g.PlayTimeSeconds)
		lastPlayed := style.FormatLastPlayed(g.LastPlayed)

		// Determine row background color for alternating rows
		rowIdleBg := widgets.AlternatingRowColor(idx)

		// Create row container with grid layout (transparent background - button handles colors)
		row := widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewGridLayout(
				widget.GridLayoutOpts.Columns(6),
				widget.GridLayoutOpts.Stretch([]bool{false, true, false, false, false, false}, nil),
				widget.GridLayoutOpts.Spacing(style.SmallSpacing, 0),
				widget.GridLayoutOpts.Padding(&widget.Insets{Left: style.SmallSpacing, Right: style.SmallSpacing}),
			)),
			widget.ContainerOpts.WidgetOpts(
				widget.WidgetOpts.MinSize(0, style.ListRowHeight),
			),
		)

		// Truncate cell content to fit computed column widths
		displayName, _ := style.TruncateToWidth(title, fontFace, float64(titleWidth))
		truncGenre, _ := style.TruncateToWidth(genre, fontFace, float64(genreW))
		truncRegion, _ := style.TruncateToWidth(regions, fontFace, float64(regionW))
		truncPlayTime, _ := style.TruncateToWidth(playTime, fontFace, float64(playTimeW))
		truncLastPlayed, _ := style.TruncateToWidth(lastPlayed, fontFace, float64(lastPlayedW))

		// Add cells
		row.AddChild(widgets.TableCell(fav, favW, style.ListRowHeight, style.Accent))
		row.AddChild(widgets.TableCell(displayName, 0, style.ListRowHeight, style.Text))
		row.AddChild(widgets.TableCell(truncGenre, genreW, style.ListRowHeight, style.TextSecondary))
		row.AddChild(widgets.TableCell(truncRegion, regionW, style.ListRowHeight, style.TextSecondary))
		row.AddChild(widgets.TableCell(truncPlayTime, playTimeW, style.ListRowHeight, style.TextSecondary))
		row.AddChild(widgets.TableCell(truncLastPlayed, lastPlayedW, style.ListRowHeight, style.TextSecondary))

		// Create button with alternating row color as idle, focus/hover colors for interaction
		gameID := g.GameID // Capture for closure
		rowButton := widget.NewButton(
			widget.ButtonOpts.Image(&widget.ButtonImage{
				Idle:    image.NewNineSliceColor(rowIdleBg),
				Hover:   image.NewNineSliceColor(style.PrimaryHover),
				Pressed: image.NewNineSliceColor(style.Primary),
			}),
			widget.ButtonOpts.WidgetOpts(
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{
					Stretch: true,
				}),
				widget.WidgetOpts.MinSize(0, style.ListRowHeight),
			),
			widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
				if s.listScrollContainer != nil {
					s.listScrollTop = s.listScrollContainer.ScrollTop
				}
				s.listSelectedID = gameID
				s.SetPendingFocus("game-" + gameID)
				s.callback.SwitchToDetail(gameID)
			}),
		)

		// Store button reference for focus restoration
		s.RegisterFocusButton("game-"+gameID, rowButton)

		// Stack: button at bottom (shows background), row content on top (transparent)
		rowWrapper := widget.NewContainer(
			widget.ContainerOpts.Layout(widget.NewStackedLayout()),
			widget.ContainerOpts.WidgetOpts(
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{
					Stretch: true,
				}),
				widget.WidgetOpts.MinSize(0, style.ListRowHeight),
			),
		)
		rowWrapper.AddChild(rowButton)
		rowWrapper.AddChild(row)

		listContent.AddChild(rowWrapper)
	}

	// Create scrollable container (we use custom layout for header alignment, so ignore wrapper)
	scrollContainer, bar, scrollRow := widgets.ScrollableContainer(widgets.ScrollableOpts{
		Content: listContent,
		BgColor: style.Background,
		Spacing: style.TinySpacing,
	})
	s.RegisterScrollBar("scrollbar", scrollContainer, bar)

	// Store reference for scroll preservation
	s.listScrollContainer = scrollContainer

	// Scroll so the selected row is visible (centered); otherwise restore the
	// preserved scroll position. Keeping the selection visible matters when a
	// sort change (e.g. Last Played) moves the selected game. The exact
	// centering needs the real layout rects, which are not known until after
	// the first render, so set an estimate now and refine it next frame in
	// ApplyPendingScroll.
	s.pendingScroll = false
	if selectedIndex >= 0 {
		scrollContainer.SetScrollTop(centerScrollFraction(selectedIndex*style.ListRowHeight, style.ListRowHeight,
			len(s.games)*style.ListRowHeight, style.EstimatedViewportHeight))
		s.pendingScroll = true
	} else if s.listScrollTop > 0 {
		scrollContainer.SetScrollTop(s.listScrollTop)
	}

	// Header row with spacer for slider alignment
	headerRow := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Spacing(style.TinySpacing, 0),
			widget.GridLayoutOpts.Stretch([]bool{true, false}, nil),
		)),
	)
	headerRow.AddChild(header)
	// Empty spacer matching slider width
	headerSpacer := widget.NewContainer(
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(style.ScrollbarWidth, 0),
		),
	)
	headerRow.AddChild(headerSpacer)

	// Main container: header row + scroll area
	mainContainer := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
			widget.GridLayoutOpts.Spacing(0, style.TinySpacing),
		)),
	)
	mainContainer.AddChild(headerRow)
	mainContainer.AddChild(scrollRow)

	return mainContainer
}

// buildIconView creates the icon/grid view of games with artwork
// Returns the number of columns for navigation setup
func (s *LibraryScreen) buildIconView(container *widget.Container) int {
	s.artGraphics = make(map[string]*widgets.IconGraphic)

	// Calculate responsive grid dimensions
	windowWidth := s.callback.GetWindowWidth()
	if windowWidth < 400 {
		windowWidth = style.IconDefaultWindowWidth
	}

	// Available width for cards (subtract padding and scrollbar)
	availableWidth := windowWidth - (style.DefaultPadding * 2) - style.ScrollbarWidth

	// Calculate number of columns that fit with minimum card width
	// Formula: columns = floor((availableWidth + spacing) / (minCardWidth + spacing))
	columns := (availableWidth + style.SmallSpacing) / (style.IconMinCardWidth + style.SmallSpacing)
	if columns < 2 {
		columns = 2
	}

	// Calculate exact card width to fill the available space
	// Formula: cardWidth = (availableWidth - (columns - 1) * spacing) / columns
	cardWidth := (availableWidth - (columns-1)*style.SmallSpacing) / columns

	// Card height maintains ~4:3 aspect ratio for artwork + text
	artHeight := cardWidth * 4 / 3
	cardHeight := artHeight + style.IconCardTextHeight

	// Art loads for the rows near the visible ones, chosen each frame by
	// UpdateArtwork, starting from the next frame
	s.artLoader.Configure(cardWidth, artHeight, s.config.Values().Library.BoxArtRegion)
	s.iconActive = true
	s.iconColumns = columns
	s.iconPitch = cardHeight + style.SmallSpacing
	s.artFirstRow, s.artLastRow = -1, -2

	// Create stretch array - all columns stretch equally to fill width
	columnStretches := make([]bool, columns)
	for i := range columnStretches {
		columnStretches[i] = true
	}

	// Grid container for the cards - columns stretch to fill available width
	gridContainer := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(columns),
			widget.GridLayoutOpts.Spacing(style.SmallSpacing, style.SmallSpacing),
			widget.GridLayoutOpts.Stretch(columnStretches, nil),
		)),
	)

	// Add game cards with calculated dimensions
	for i := range s.games {
		card := s.buildGameCardSized(&s.games[i], cardWidth, cardHeight, artHeight)
		gridContainer.AddChild(card)
	}

	// Create scrollable container
	scrollContainer, bar, wrapper := widgets.ScrollableContainer(widgets.ScrollableOpts{
		Content: gridContainer,
		BgColor: style.Background,
		Spacing: 4,
	})
	s.RegisterScrollBar("scrollbar", scrollContainer, bar)

	// Store reference for scroll preservation
	s.iconScrollContainer = scrollContainer

	// Scroll so the selected card's row is the top visible row; otherwise
	// restore the preserved scroll position. Keeping the selection visible
	// matters when a sort change (e.g. Last Played) moves the selected game.
	// The exact top-alignment needs the real layout rects, which are not known
	// until after the first render, so set an estimate now and refine it next
	// frame in ApplyPendingScroll.
	selectedIndex := -1
	if s.iconSelectedID != "" {
		for i, g := range s.games {
			if g.GameID == s.iconSelectedID {
				selectedIndex = i
				break
			}
		}
	}
	if selectedIndex >= 0 {
		rowPitch := cardHeight + style.SmallSpacing
		totalRows := (len(s.games) + columns - 1) / columns
		scrollContainer.SetScrollTop(topAlignScrollFraction((selectedIndex/columns)*rowPitch,
			totalRows*rowPitch, style.EstimatedViewportHeight))
		s.pendingScroll = true
	} else if s.iconScrollTop > 0 {
		scrollContainer.SetScrollTop(s.iconScrollTop)
		s.pendingScroll = false
		s.iconSelectedID = ""
	} else {
		s.pendingScroll = false
		s.iconSelectedID = ""
	}

	container.AddChild(wrapper)
	return columns
}

// ApplyPendingScroll finishes scrolling the selected game into place using the
// real scroll-container rects: top-aligning the card in the icon view and
// centering the row in the list view. The build functions can only estimate
// the position because widget layout is unknown until the first render after a
// rebuild, so this runs each frame and applies the exact position once the
// rects are available, then clears the request.
func (s *LibraryScreen) ApplyPendingScroll() {
	if !s.pendingScroll {
		return
	}

	isList := s.config.Values().Library.ViewMode == "list"
	scrollContainer := s.iconScrollContainer
	selectedID := s.iconSelectedID
	if isList {
		scrollContainer = s.listScrollContainer
		selectedID = s.listSelectedID
	}

	var btn widget.Focuser
	if scrollContainer != nil && selectedID != "" {
		btn = s.target("game-" + selectedID)
	}
	if btn == nil {
		s.pendingScroll = false
		if !isList {
			s.iconSelectedID = ""
		}
		return
	}

	// Wait until the layout rects are known (the frame after a rebuild).
	if scrollContainer.ContentRect().Dy() <= 0 || scrollContainer.ViewRect().Dy() <= 0 {
		return
	}

	s.pendingScroll = false
	if isList {
		scrollContainer.ScrollRectToCenter(btn.GetWidget().Rect)
		return
	}
	s.iconSelectedID = ""
	scrollContainer.ScrollRectToTop(btn.GetWidget().Rect)
}

// centerScrollFraction returns the scroll fraction (0..1) that centers an item
// of height itemHeight whose top edge is at itemY within content of height
// totalHeight, for the given viewport height. The scroll view offsets content
// by (totalHeight-viewportHeight)*fraction, so the divisor is the scroll range,
// not the full content height. Returns 0 when the content fits.
func centerScrollFraction(itemY, itemHeight, totalHeight, viewportHeight int) float64 {
	scrollRange := totalHeight - viewportHeight
	if scrollRange <= 0 {
		return 0
	}
	target := itemY - viewportHeight/2 + itemHeight/2
	f := float64(target) / float64(scrollRange)
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return f
}

// topAlignScrollFraction returns the scroll fraction (0..1) that places the top
// of an item at itemY at the top of the viewport, within content of height
// totalHeight. ebitenui offsets content by (totalHeight-viewportHeight)*fraction,
// so the divisor is the scroll range, not the full content height. Returns 0
// when the content fits.
func topAlignScrollFraction(itemY, totalHeight, viewportHeight int) float64 {
	scrollRange := totalHeight - viewportHeight
	if scrollRange <= 0 {
		return 0
	}
	f := float64(itemY) / float64(scrollRange)
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return f
}

// visibleAnchorIndex estimates the index in s.games of a game in view before
// the icon view's first layout. It prefers the selected game (the icon view
// scrolls to keep that card visible), falls back to the restored scroll
// position, and otherwise anchors at the top of the list.
func (s *LibraryScreen) visibleAnchorIndex() int {
	if s.iconSelectedID != "" {
		for i, g := range s.games {
			if g.GameID == s.iconSelectedID {
				return i
			}
		}
	}
	if s.iconScrollTop > 0 && len(s.games) > 0 {
		idx := int(s.iconScrollTop * float64(len(s.games)))
		if idx >= len(s.games) {
			idx = len(s.games) - 1
		}
		return idx
	}
	return 0
}

// buildGameCardSized creates a game card with specific dimensions
func (s *LibraryScreen) buildGameCardSized(game *storage.GameEntry, cardWidth, cardHeight, artHeight int) *widget.Container {
	// The card's art, or the loading image until UpdateArtwork swaps the
	// art in
	art, _ := s.artLoader.Image(game.GameID)

	// Inner card content
	cardContent := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.Px(2)),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionCenter,
			}),
			widget.WidgetOpts.MinSize(cardWidth, cardHeight),
		),
	)

	// Game title (truncated based on card pixel width)
	displayName, _ := style.TruncateToWidth(s.callback.GameTitle(game), *style.FontFace(), float64(cardWidth-4))
	titleLabel := widget.NewText(
		widget.TextOpts.Text(displayName, style.FontFace(), style.Text),
		widget.TextOpts.Position(widget.TextPositionCenter, widget.TextPositionStart),
		widget.TextOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Stretch: true,
			}),
		),
	)

	// Artwork graphic (renders on top of button, scaled/dimmed for zoom effect)
	artGraphic := widgets.NewIconGraphic(art, style.IconUnfocusedScale, float32(style.IconUnfocusedDim))

	// Artwork button (handles bg colors, click, focus - no graphic image)
	gameID := game.GameID // Capture for closure
	var artButton *widget.Button
	artButton = widget.NewButton(
		widget.ButtonOpts.Image(&widget.ButtonImage{
			Idle:    image.NewNineSliceColor(style.Surface),
			Hover:   image.NewNineSliceColor(style.PrimaryHover),
			Pressed: image.NewNineSliceColor(style.Primary),
		}),
		widget.ButtonOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(cardWidth, artHeight),
			widget.WidgetOpts.CursorEnterHandler(func(args *widget.WidgetCursorEnterEventArgs) {
				titleLabel.SetColor(style.Accent)
				artGraphic.Focused = true
			}),
			widget.WidgetOpts.CursorExitHandler(func(args *widget.WidgetCursorExitEventArgs) {
				if !artButton.IsFocused() {
					titleLabel.SetColor(style.Text)
					artGraphic.Focused = false
				}
			}),
		),
		widget.ButtonOpts.ClickedHandler(func(args *widget.ButtonClickedEventArgs) {
			// Save scroll position and selected game before navigating
			s.iconSelectedID = gameID
			s.SetPendingFocus("game-" + gameID)
			if s.iconScrollContainer != nil {
				s.iconScrollTop = s.iconScrollContainer.ScrollTop
			}
			s.callback.SwitchToDetail(gameID)
		}),
	)

	// Update title color and artwork on keyboard/gamepad focus changes
	artButton.GetWidget().FocusEvent.AddHandler(func(args interface{}) {
		if a, ok := args.(*widget.WidgetFocusEventArgs); ok {
			if a.Focused {
				titleLabel.SetColor(style.Accent)
				artGraphic.Focused = true
			} else {
				titleLabel.SetColor(style.Text)
				artGraphic.Focused = false
			}
		}
	})

	// Every card is tracked: UpdateArtwork swaps its art in when loaded and
	// back to the loading image when released
	s.artGraphics[gameID] = artGraphic

	// Store button reference for focus restoration
	s.RegisterFocusButton("game-"+gameID, artButton)

	// Stack: button at bottom (background), graphic on top (artwork)
	artStack := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewStackedLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Stretch: true,
			}),
			widget.WidgetOpts.MinSize(cardWidth, artHeight),
		),
	)
	artStack.AddChild(artButton)
	artStack.AddChild(artGraphic)

	cardContent.AddChild(artStack)
	cardContent.AddChild(titleLabel)

	// Wrapper with AnchorLayout to center the card content in the grid cell
	card := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	card.AddChild(cardContent)

	return card
}

// SaveScrollPosition saves the current scroll position before a rebuild
// This should be called before rebuildCurrentScreen
func (s *LibraryScreen) SaveScrollPosition() {
	if s.config.Values().Library.ViewMode == "icon" {
		if s.iconScrollContainer != nil {
			s.iconScrollTop = s.iconScrollContainer.ScrollTop
		}
	} else {
		if s.listScrollContainer != nil {
			s.listScrollTop = s.listScrollContainer.ScrollTop
		}
	}
}

// OnEnter is called when entering the library screen
func (s *LibraryScreen) OnEnter() {
	view := s.config.Values().Library
	s.games = s.library.GamesSortedFiltered(view.SortBy, view.FavoritesFilter, s.searchText, s.callback.GameInfo)
	s.SetDefaultFocus("toolbar-icon") // Only sets if no pending focus (preserves game selection when returning)
}

// isGameButton returns true if the button is a game button (not a toolbar button)
func (s *LibraryScreen) isGameButton(btn *widget.Button) bool {
	// Game buttons have keys starting with "game-"
	for key, b := range s.focusTargets {
		if b == widget.Focuser(btn) && len(key) > 5 && key[:5] == "game-" {
			return true
		}
	}
	return false
}

// setupNavigation registers navigation zones and transitions. showBar adds
// the update bar zone between the toolbar and the games.
func (s *LibraryScreen) setupNavigation(gridColumns int, showBar bool) {
	// Toolbar zone (horizontal)
	toolbarKeys := []string{
		"toolbar-icon",
		"toolbar-list",
		"toolbar-sort",
		"toolbar-favorites",
		"toolbar-settings",
	}
	s.RegisterNavZone("toolbar", types.NavZoneHorizontal, toolbarKeys, 0)

	// Update bar zone, between the toolbar and the games
	if showBar {
		s.RegisterNavZone("update", types.NavZoneHorizontal, []string{
			"update-ignore",
			"update-dismiss",
			"update-download",
		}, 0)
		s.SetNavTransition("toolbar", types.DirDown, "update", types.NavIndexFirst)
		s.SetNavTransition("update", types.DirUp, "toolbar", types.NavIndexFirst)
	}

	// Content zone (grid or list)
	if len(s.games) > 0 {
		gameKeys := make([]string, len(s.games))
		for i, game := range s.games {
			gameKeys[i] = gameKeyPrefix + game.GameID
		}

		zoneType := types.NavZoneGrid
		if s.config.Values().Library.ViewMode == "list" {
			zoneType = types.NavZoneVertical
			gridColumns = 1
		}

		s.RegisterNavZone("content", zoneType, gameKeys, gridColumns)

		// Set up transitions. Up from the toolbar wraps to the bottom of the
		// games; down enters them from the top.
		s.SetNavTransition("toolbar", types.DirUp, "content", types.NavIndexPreserve)
		if showBar {
			s.SetNavTransition("update", types.DirDown, "content", types.NavIndexPreserve)
			s.SetNavTransition("content", types.DirUp, "update", types.NavIndexPreserve)
		} else {
			s.SetNavTransition("toolbar", types.DirDown, "content", types.NavIndexPreserve)
			s.SetNavTransition("content", types.DirUp, "toolbar", types.NavIndexPreserve)
		}
	}

	// The search bar's zone, below the games
	above := "toolbar"
	if showBar {
		above = "update"
	}
	s.setupSearchNavigation(above)
}

// EnsureFocusedVisible scrolls the view to ensure the focused widget is visible
// This is called after gamepad navigation changes focus
func (s *LibraryScreen) EnsureFocusedVisible(focused widget.Focuser) {
	if focused == nil {
		return
	}

	// Check if this is a game button (not toolbar)
	// Only game buttons should trigger scrolling
	btn, ok := focused.(*widget.Button)
	if !ok || !s.isGameButton(btn) {
		return
	}

	// Get the appropriate scroll container based on view mode
	var scrollContainer *widgets.ScrollView
	if s.config.Values().Library.ViewMode == "icon" {
		scrollContainer = s.iconScrollContainer
	} else {
		scrollContainer = s.listScrollContainer
	}

	if scrollContainer == nil {
		return
	}

	focusWidget := focused.GetWidget()
	if focusWidget == nil {
		return
	}
	scrollContainer.ScrollRectIntoView(focusWidget.Rect)
}
