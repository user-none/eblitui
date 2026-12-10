// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"sync"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/user-none/eblitui/desktop/achievements"
	"github.com/user-none/eblitui/desktop/content"
	"github.com/user-none/eblitui/desktop/metadata"
	"github.com/user-none/eblitui/desktop/rating"
	"github.com/user-none/eblitui/desktop/region"
	"github.com/user-none/eblitui/desktop/storage"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/types"
	"github.com/user-none/eblitui/desktop/widgets"
	"github.com/user-none/eblitui/romloader"
	"github.com/user-none/go-rcheevos"
)

// Navigation zones of the Overview disc and cartridge buttons
const (
	discsZone = "discs"
	cartsZone = "carts"
)

// OverviewSection is the detail Overview page: the game metadata, the
// disc and cartridge file selection for games with more than one, and
// achievement progress
type OverviewSection struct {
	callback           types.ScreenCallback
	library            *storage.Library
	achievementManager *achievements.Manager
	defaultConsoleID   int
	productKeys        bool // Game keys are product numbers, not CRC32s
	contentWidth       func() int
	game               *storage.GameEntry
	files              storage.FileStatus // Which of the game's files are missing

	// Achievement loading state. loadGen counts SetGame calls; a lookup
	// started for an earlier game carries an older generation and its
	// result is dropped.
	achMu       sync.Mutex
	loadGen     int
	achLoading  bool
	achLoadErr  error
	achFound    bool
	achProgress *rcheevos.UserProgressEntry

	discKeys []string // Focus keys of the disc buttons
	cartKeys []string // Focus keys of the cartridge buttons
}

// progressRequest is what one achievement progress lookup needs, copied
// from the game when it starts so the lookup never reads the game while
// the UI thread may change it.
type progressRequest struct {
	gen       int    // loadGen when the lookup started
	consoleID uint32 // console used to hash the game
	discFile  string // selected disc to hash, for disc games; empty when missing
	romFile   string // ROM to hash, for cartridge games; empty when missing
}

// NewOverviewSection creates the Overview page. productKeys reports
// whether game keys are product numbers, as for disc games and for
// cartridges the core identifies, rather than CRC32s. contentWidth returns
// the width of the page content area.
func NewOverviewSection(callback types.ScreenCallback, library *storage.Library, achievementManager *achievements.Manager, defaultConsoleID int, productKeys bool, contentWidth func() int) *OverviewSection {
	return &OverviewSection{
		callback:           callback,
		library:            library,
		achievementManager: achievementManager,
		defaultConsoleID:   defaultConsoleID,
		productKeys:        productKeys,
		contentWidth:       contentWidth,
	}
}

// SetGame sets the game to show, with which of its files are missing, and
// starts loading its achievement progress when logged in
func (o *OverviewSection) SetGame(game *storage.GameEntry, files storage.FileStatus) {
	o.game = game
	o.files = files

	// Reset achievement state and retire any lookup still running
	o.achMu.Lock()
	o.loadGen++
	req := progressRequest{gen: o.loadGen}
	o.achLoading = false
	o.achLoadErr = nil
	o.achFound = false
	o.achProgress = nil
	o.achMu.Unlock()

	if game == nil || o.achievementManager == nil || !o.achievementManager.IsLoggedIn() {
		return
	}

	// Copy what the lookup needs before handing it to the goroutine
	req.consoleID = uint32(o.defaultConsoleID)
	if game.ConsoleID != 0 {
		req.consoleID = uint32(game.ConsoleID)
	}
	// A missing file is left empty so the lookup does not try to hash it
	if !files.SelectedMissing(game) {
		if len(game.Discs) > 0 {
			req.discFile = game.SelectedFile()
		} else {
			req.romFile = game.SelectedFile()
		}
	}

	o.achMu.Lock()
	o.achLoading = true
	o.achMu.Unlock()
	go o.loadAchievementProgress(req)
}

// finishLoad stores a lookup's outcome and requests a rebuild, unless a
// later SetGame has retired the lookup's generation.
func (o *OverviewSection) finishLoad(gen int, found bool, progress *rcheevos.UserProgressEntry, err error) {
	o.achMu.Lock()
	if gen != o.loadGen {
		o.achMu.Unlock()
		return
	}
	o.achLoading = false
	o.achLoadErr = err
	o.achFound = found
	o.achProgress = progress
	o.achMu.Unlock()
	o.callback.RequestRebuild()
}

// NavZones returns the page's navigation zones from the last Build
func (o *OverviewSection) NavZones() []string {
	var zones []string
	if len(o.discKeys) > 0 {
		zones = append(zones, discsZone)
	}
	if len(o.cartKeys) > 0 {
		zones = append(zones, cartsZone)
	}
	return zones
}

// loadAchievementProgress loads the achievement progress described by
// req on a background goroutine and stores it through finishLoad
func (o *OverviewSection) loadAchievementProgress(req progressRequest) {
	// Ensure libraries are loaded first
	done := make(chan bool, 1)
	o.achievementManager.EnsureLibrariesLoaded(func(success bool) {
		done <- success
	})
	if !<-done {
		o.finishLoad(req.gen, false, nil, fmt.Errorf("failed to load achievement data"))
		return
	}

	// If achievements were unlocked during gameplay, refresh the cached progress
	if o.achievementManager.IsProgressDirty() {
		refreshDone := make(chan bool, 1)
		o.achievementManager.RefreshUserProgress(func(success bool) {
			refreshDone <- success
		})
		<-refreshDone
		o.achievementManager.ClearProgressDirty()
	}

	// Compute the game's hash. Disc games hash the selected disc (rcheevos
	// reads sectors through it); cartridge games hash the ROM file. A game
	// whose file is missing cannot be hashed.
	var md5Hash string
	switch {
	case req.discFile != "":
		// Hashing reads part of the disc, so it is opened without
		// preparing the whole image.
		disc, err := romloader.OpenDiscLazy(req.discFile)
		if err != nil {
			o.finishLoad(req.gen, false, nil, err)
			return
		}
		md5Hash = o.achievementManager.ComputeGameHashFromDisc(disc, req.consoleID)
		disc.Close()
	case req.romFile != "":
		romData, _, err := romloader.Load(req.romFile, o.callback.GetExtensions())
		if err != nil {
			o.finishLoad(req.gen, false, nil, err)
			return
		}
		md5Hash = o.achievementManager.ComputeGameHash(romData, req.consoleID)
	default:
		o.finishLoad(req.gen, false, nil, nil)
		return
	}

	// Look up progress using MD5
	found, progress := o.achievementManager.LookupGameProgress(md5Hash)
	o.finishLoad(req.gen, found, progress, nil)
}

// Build creates the Overview page: the game metadata and, for games with
// more than one disc or cartridge file, their selection
func (o *OverviewSection) Build(focus types.FocusManager) *widget.Container {
	o.discKeys = nil
	o.cartKeys = nil

	// Outer metadata container that anchors content to top-left
	metadataOuter := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{
				Stretch: true,
			}),
		),
	)

	// Metadata uses the content area less the scrollbar
	metadataWidth := widgets.PageRowWidth(o.contentWidth())
	minMetadata := style.Px(200)
	if metadataWidth < minMetadata {
		metadataWidth = minMetadata
	}

	// Calculate pixel width for value text column
	// value column = metadataWidth - label - grid spacing - grid padding
	valueWidth := metadataWidth - metadataLabelWidth() - style.DefaultSpacing - style.SmallSpacing*2

	// Inner metadata container with fixed width
	metadataContainer := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
				HorizontalPosition: widget.AnchorLayoutPositionStart,
				VerticalPosition:   widget.AnchorLayoutPositionStart,
				StretchHorizontal:  true,
			}),
			widget.WidgetOpts.MinSize(metadataWidth, 0),
		),
	)

	// Game Info section
	metadataContainer.AddChild(widgets.SectionHeader("Game Info"))

	md, hasMetadata := o.callback.GameMetadata(o.game.GameID)

	// Title (with warning icon if missing)
	titleText := o.callback.GameTitle(o.game)
	if o.files.Missing {
		titleText = "[!] " + titleText
	}
	metadataContainer.AddChild(buildMetadataRow("Title", titleText, valueWidth))
	if md.NativeTitle != "" {
		metadataContainer.AddChild(buildMetadataRow("Native Title", md.NativeTitle, valueWidth))
	}

	if id := o.gameID(md, hasMetadata); id != "" {
		metadataContainer.AddChild(buildMetadataRow("Game ID", id, valueWidth))
	}
	metadataContainer.AddChild(buildMetadataRow("Region", regionText(md.Regions), valueWidth))

	// Discs and Cartridges sections, shown when the game has more than one
	// row. Each row is a focusable selection button; activating it only
	// marks that row as the selected one (persisted) - it does not launch.
	// The toolbar Play button launches the selected row, or removes it
	// when its file is missing. With no prior selection the first row is
	// selected by default.
	if len(o.game.Discs) > 1 && !o.files.Missing {
		labels := make([]string, len(o.game.Discs))
		for i, d := range o.game.Discs {
			labels[i] = d.Name
			if labels[i] == "" {
				labels[i] = fmt.Sprintf("Disc %d", d.Index+1)
			}
		}
		o.discKeys = o.addSelectionList(metadataContainer, focus, selectionList{
			header:   "Discs",
			keyBase:  "disc",
			labels:   labels,
			selected: o.game.SelectedDiscIndex(),
			missing:  o.files.DiscMissingAt,
			width:    metadataWidth,
			choose: func(i int) {
				// o.game is the detail screen's own copy; keep it in step
				// with the library
				o.library.SetSelectedDisc(o.game.GameID, i)
				o.game.SelectedDisc = i
			},
		})
	}
	if len(o.game.Carts) > 1 && !o.files.Missing {
		labels := make([]string, len(o.game.Carts))
		for i, c := range o.game.Carts {
			labels[i] = c.Name()
		}
		o.cartKeys = o.addSelectionList(metadataContainer, focus, selectionList{
			header:   "Cartridges",
			keyBase:  "cart",
			labels:   labels,
			selected: o.game.SelectedCartIndex(),
			missing:  o.files.CartMissingAt,
			width:    metadataWidth,
			choose: func(i int) {
				o.library.SetSelectedCart(o.game.GameID, i)
				o.game.SelectedCart = i
			},
		})
	}

	// Production section
	genre := strings.Join(md.Genres, ", ")
	players := playersText(md.MaxPlayers, md.Cooperative)
	released := metadata.FormatReleaseDate(md.ReleaseDate)
	publisher := publisherText(md.Publisher, md.Regions)
	ageRating := rating.Age(md.AgeRatings, md.Regions)
	hasProduction := md.Developer != "" || publisher != "" ||
		genre != "" || players != "" || released != "" || ageRating != ""
	if hasProduction {
		metadataContainer.AddChild(widgets.SectionHeader("Production"))
		if md.Developer != "" {
			metadataContainer.AddChild(buildMetadataRow("Developer", md.Developer, valueWidth))
		}
		if publisher != "" {
			metadataContainer.AddChild(buildMetadataRow("Publisher", publisher, valueWidth))
		}
		if genre != "" {
			metadataContainer.AddChild(buildMetadataRow("Genre", genre, valueWidth))
		}
		if players != "" {
			metadataContainer.AddChild(buildMetadataRow("Players", players, valueWidth))
		}
		if released != "" {
			metadataContainer.AddChild(buildMetadataRow("Released", released, valueWidth))
		}
		if ageRating != "" {
			metadataContainer.AddChild(buildMetadataRow("Age Rating", ageRating, valueWidth))
		}
	}

	// Critic Ratings section: one row per source
	if critics := rating.Critic(md.CriticRatings, md.Regions); len(critics) > 0 {
		metadataContainer.AddChild(widgets.SectionHeader("Critic Ratings"))
		for _, r := range critics {
			metadataContainer.AddChild(buildMetadataRow(r.Source, r.Score, valueWidth))
		}
	}

	// Activity section
	metadataContainer.AddChild(widgets.SectionHeader("Activity"))
	metadataContainer.AddChild(buildMetadataRow("Play Time", style.FormatPlayTime(o.game.PlayTimeSeconds), valueWidth))
	metadataContainer.AddChild(buildMetadataRow("Last Played", style.FormatLastPlayed(o.game.LastPlayed), valueWidth))
	metadataContainer.AddChild(buildMetadataRow("Added", style.FormatDate(o.game.Added), valueWidth))

	// Achievements section (only if logged in)
	if o.achievementManager != nil && o.achievementManager.IsLoggedIn() {
		metadataContainer.AddChild(widgets.SectionHeader("Achievements"))
		metadataContainer.AddChild(o.buildAchievementSection(valueWidth))
	}

	// Missing file warning: the whole game, or the selected disc or
	// cartridge file
	warning := ""
	switch {
	case o.files.Missing:
		warning = "ROM file not found"
	case !o.files.SelectedMissing(o.game):
		// The selected file is present: no warning
	case len(o.game.Discs) > 0:
		warning = "Disc file not found"
	default:
		warning = "Cartridge file not found"
	}
	if warning != "" {
		metadataContainer.AddChild(widgets.SectionHeader("Warning"))
		warningRow := widget.NewContainer(
			widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Surface)),
			widget.ContainerOpts.Layout(widget.NewRowLayout(
				widget.RowLayoutOpts.Padding(widget.NewInsetsSimple(style.SmallSpacing)),
			)),
			widget.ContainerOpts.WidgetOpts(
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
			),
		)
		warningLabel := widget.NewText(
			widget.TextOpts.Text(warning, style.FontFace(), style.Accent),
		)
		warningRow.AddChild(warningLabel)
		metadataContainer.AddChild(warningRow)
	}

	// Description: the game's description, wrapped, last on the page. Each
	// line is its own text so the lines can be spaced apart; an empty line
	// holds a space to keep its height.
	if md.Overview != "" {
		metadataContainer.AddChild(widgets.SectionHeader("Description"))
		overviewRow := widget.NewContainer(
			widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Surface)),
			widget.ContainerOpts.Layout(widget.NewRowLayout(
				widget.RowLayoutOpts.Direction(widget.DirectionVertical),
				widget.RowLayoutOpts.Padding(widget.NewInsetsSimple(style.SmallSpacing)),
				widget.RowLayoutOpts.Spacing(style.Px(2)),
			)),
			widget.ContainerOpts.WidgetOpts(
				widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
			),
		)
		for _, line := range style.WrapLines(md.Overview, *style.FontFace(), float64(metadataWidth-style.SmallSpacing*2)) {
			if line == "" {
				line = " "
			}
			overviewRow.AddChild(widget.NewText(
				widget.TextOpts.Text(line, style.FontFace(), style.Text),
			))
		}
		metadataContainer.AddChild(overviewRow)
	}

	metadataOuter.AddChild(metadataContainer)

	// Wrap content in a scrollable container so metadata scrolls when window is small
	scrollContent := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.DefaultSpacing),
		)),
	)
	scrollContent.AddChild(metadataOuter)

	scrollContainer, bar, scrollWrapper := widgets.ScrollableContainer(widgets.PageScrollOpts(scrollContent))
	focus.SetScrollContainer(scrollContainer)
	focus.RegisterScrollBar("scrollbar", scrollContainer, bar)
	focus.RestoreScrollPosition()

	page := widgets.FillContainer()
	page.AddChild(scrollWrapper)

	o.setupNavigation(focus)
	return page
}

// setupNavigation registers the disc and cartridge list zones that are
// shown, linked top to bottom when both are
func (o *OverviewSection) setupNavigation(focus types.FocusManager) {
	if len(o.discKeys) > 0 {
		focus.RegisterNavZone(discsZone, types.NavZoneVertical, o.discKeys, 0)
	}
	if len(o.cartKeys) > 0 {
		focus.RegisterNavZone(cartsZone, types.NavZoneVertical, o.cartKeys, 0)
	}
	types.ChainZones(focus, o.NavZones())
}

// selectionList describes a Discs or Cartridges list of the Overview page
type selectionList struct {
	header   string             // Section header
	keyBase  string             // Focus key prefix; row i is keyBase-i
	labels   []string           // Row labels
	selected int                // Index of the selected row
	missing  func(idx int) bool // Reports whether row idx's file is missing
	width    int                // Width the row buttons fit in
	choose   func(idx int)      // Selects row idx
}

// addSelectionList adds the list's header and one selection button per row
// to c, and returns the buttons' focus keys. A row is marked "> " when
// selected and "[!] " when its file is missing; a label wider than the
// list is truncated, with the full label in a tooltip. Activating a row
// selects it and rebuilds the page.
func (o *OverviewSection) addSelectionList(c *widget.Container, focus types.FocusManager, l selectionList) []string {
	c.AddChild(widgets.SectionHeader(l.header))
	keys := make([]string, 0, len(l.labels))
	textWidth := float64(l.width - style.ButtonPaddingMedium*2)
	for i, label := range l.labels {
		if l.missing(i) {
			label = "[!] " + label
		}
		if i == l.selected {
			label = "> " + label
		}
		display, truncated := style.TruncateToWidth(label, *style.FontFace(), textWidth)
		handler := func(args *widget.ButtonClickedEventArgs) {
			l.choose(i)
			o.callback.RequestRebuild()
		}
		var btn *widget.Button
		if i == l.selected {
			btn = widgets.PrimaryTextButton(display, style.ButtonPaddingMedium, handler)
		} else {
			btn = widgets.TextButton(display, style.ButtonPaddingMedium, handler)
		}
		if truncated {
			widget.WidgetOpts.ToolTip(widget.NewToolTip(
				widget.ToolTipOpts.Content(widgets.TooltipContent(label)),
			))(btn.GetWidget())
		}
		key := fmt.Sprintf("%s-%d", l.keyBase, i)
		focus.RegisterFocusButton(key, btn)
		keys = append(keys, key)
		c.AddChild(btn)
	}
	return keys
}

// gameID returns the Game ID to show: the metadata serial, else the game
// key when it is a product number. A CRC32 key is not shown, so the result
// is "" for a game keyed by CRC32 without a metadata serial.
func (o *OverviewSection) gameID(md content.GameMetadata, hasMetadata bool) string {
	switch {
	case hasMetadata && md.Serial != "":
		return md.Serial
	case o.productKeys:
		return o.game.GameID
	}
	return ""
}

// playersText returns the Players value: "1" or "1-n" for up to n players,
// with ", co-op" when the game is cooperative, or "" when neither is known
func playersText(maxPlayers int, coop bool) string {
	var s string
	switch {
	case maxPlayers == 1:
		s = "1"
	case maxPlayers > 1:
		s = fmt.Sprintf("1-%d", maxPlayers)
	}
	if coop {
		if s == "" {
			return "Co-op"
		}
		s += ", co-op"
	}
	return s
}

// regionText returns the Region row's value: the names of the supported
// regions a game's metadata regions belong to, each once, in the order of
// the metadata regions, such as "USA, Europe" for USA, Germany and France,
// or "Unknown" when it has none.
func regionText(regions []string) string {
	names := region.Names(region.Codes(regions))
	if names == "" {
		return "Unknown"
	}
	return names
}

// publisherText lists a game's publisher names, comma separated, in the
// order of the game's regions: each publisher is listed at the first of
// its regions, and once. Only supported regions count, so a publisher for
// any other region is left out.
func publisherText(publishers []content.Publisher, regions []string) string {
	var names []string
	listed := make(map[int]bool, len(publishers))
	for _, r := range regions {
		if region.Code(r) == "" {
			continue
		}
		for i, p := range publishers {
			if !listed[i] && slices.Contains(p.Regions, r) {
				listed[i] = true
				names = append(names, p.Name)
			}
		}
	}
	return strings.Join(names, ", ")
}

// buildMetadataRow creates a metadata row with background, label on left, value on right
// valuePixelWidth specifies the maximum pixel width for the value before truncation
func buildMetadataRow(label, value string, valuePixelWidth int) *widget.Container {
	row := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(style.Surface)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(style.DefaultSpacing, 0),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(style.SmallSpacing)),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
		),
	)

	// Label: fixed width for alignment, scales with font size
	labelWidth := metadataLabelWidth()
	row.AddChild(metadataText(label, style.TextSecondary, labelWidth, labelWidth))

	// Value
	row.AddChild(metadataText(value, style.Text, valuePixelWidth, 0))

	return row
}

// metadataLabelWidth is the width of the label column of metadata rows
func metadataLabelWidth() int {
	return style.Px(100)
}

// metadataText creates a metadata row text, vertically centered and
// truncated to maxWidth pixels, with a tooltip showing the full text when
// it was truncated. minWidth is the text's minimum width, 0 for none.
func metadataText(s string, clr color.Color, maxWidth, minWidth int) *widget.Text {
	display, truncated := style.TruncateToWidth(s, *style.FontFace(), float64(maxWidth))

	widgetOpts := []widget.WidgetOpt{
		widget.WidgetOpts.LayoutData(widget.GridLayoutData{
			VerticalPosition: widget.GridLayoutPositionCenter,
		}),
	}
	if minWidth > 0 {
		widgetOpts = append(widgetOpts, widget.WidgetOpts.MinSize(minWidth, 0))
	}
	if truncated {
		widgetOpts = append(widgetOpts, widget.WidgetOpts.ToolTip(
			widget.NewToolTip(
				widget.ToolTipOpts.Content(widgets.TooltipContent(s)),
			),
		))
	}

	return widget.NewText(
		widget.TextOpts.Text(display, style.FontFace(), clr),
		widget.TextOpts.WidgetOpts(widgetOpts...),
	)
}

// buildAchievementSection creates the achievements section content
func (o *OverviewSection) buildAchievementSection(valuePixelWidth int) *widget.Container {
	container := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.SmallSpacing),
		)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
		),
	)

	o.achMu.Lock()
	loading := o.achLoading
	loadErr := o.achLoadErr
	found := o.achFound
	progress := o.achProgress
	o.achMu.Unlock()

	if loading {
		container.AddChild(buildMetadataRow("Status", "Loading...", valuePixelWidth))
		return container
	}

	if loadErr != nil {
		container.AddChild(buildMetadataRow("Status", "Unable to load", valuePixelWidth))
		return container
	}

	if !found {
		container.AddChild(buildMetadataRow("Status", "Not found", valuePixelWidth))
		return container
	}

	if progress == nil || progress.NumAchievements == 0 {
		container.AddChild(buildMetadataRow("Status", "No achievements", valuePixelWidth))
		return container
	}

	// Has achievements - show progress
	pct := 0
	if progress.NumAchievements > 0 {
		pct = int(progress.NumUnlockedAchievements * 100 / progress.NumAchievements)
	}
	progressText := fmt.Sprintf("%d / %d (%d%%)",
		progress.NumUnlockedAchievements, progress.NumAchievements, pct)
	container.AddChild(buildMetadataRow("Progress", progressText, valuePixelWidth))

	return container
}
