// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package detail

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"sync"
	"time"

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

	// Achievement loading state. loadGen counts loadAchievements calls; a
	// lookup started for an earlier game or selected file carries an older
	// generation and its result is dropped.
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
	o.loadAchievements()
}

// loadAchievements retires any lookup still running, resets the
// achievement state and, when logged in, starts loading the achievement
// progress of the game's selected file. A Japanese and an English release
// can have different achievement sets, so it runs again whenever the
// selected disc or cartridge changes.
func (o *OverviewSection) loadAchievements() {
	game, files := o.game, o.files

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

	// Title (with warning icon if missing). The build type has its own
	// row, so the title is shown without it.
	titleText := o.titleText(md, hasMetadata)
	if o.files.Missing {
		titleText = "[!] " + titleText
	}
	metadataContainer.AddChild(buildMetadataRow("Title", titleText, valueWidth))
	if jt := metadata.JapaneseTitle(md); jt != "" {
		metadataContainer.AddChild(buildMetadataRow("Japanese Title", jt, valueWidth))
	}
	if t := metadata.BuildType(md, o.game); t != "" {
		metadataContainer.AddChild(buildMetadataRow("Build Type", t, valueWidth))
	}

	if id := o.gameID(); id != "" {
		metadataContainer.AddChild(buildMetadataRow("Game ID", id, valueWidth))
	}
	regions := metadata.Regions(md)
	metadataContainer.AddChild(buildMetadataRow("Region", regionText(regions), valueWidth))

	// Discs and Cartridges sections, shown when the game has more than one
	// row. Each row is a focusable selection button; activating it only
	// marks that row as the selected one (persisted) - it does not launch.
	// The toolbar Play button launches the selected row, or removes it
	// when its file is missing. With no prior selection the first row is
	// selected by default.
	if len(o.game.Discs) > 1 && !o.files.Missing {
		// A row whose disc data the metadata lists by CRC-32 shows its
		// release; any other row (unknown dump, translation, not hashed)
		// shows its file name tags, as cartridges do
		labels := make([]string, len(o.game.Discs))
		for i, d := range o.game.Discs {
			if label, ok := metadata.DiscLabel(md, d.CRC32, d.Index+1); ok {
				labels[i] = label
				continue
			}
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
				o.loadAchievements()
			},
		})
	}
	if len(o.game.Carts) > 1 && !o.files.Missing {
		// A row the metadata lists by CRC-32 shows its release; any other
		// row (unknown dump, hack, no metadata) shows its file name
		labels := make([]string, len(o.game.Carts))
		for i, c := range o.game.Carts {
			label, ok := metadata.CartLabel(md, c.CRC32)
			if !ok {
				label = c.Name()
			}
			labels[i] = label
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
				o.loadAchievements()
			},
		})
	}

	// Production section
	genre := strings.Join(md.Genres, ", ")
	players := playersText(md.MaxPlayers, md.Cooperative)
	released := metadata.FormatReleaseDate(metadata.FirstReleaseDate(md))
	publisher := strings.Join(metadata.PublisherNames(md), ", ")
	ageRating := rating.Age(md.AgeRatings, regions)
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

	// Versions section: one row per revision and region set of the finished
	// game, with the products released as it
	if rows := versionRows(md.Releases); len(rows) > 0 {
		metadataContainer.AddChild(widgets.SectionHeader("Versions"))
		for _, r := range rows {
			metadataContainer.AddChild(buildMetadataRow(r[0], r[1], valueWidth))
		}
	}

	// Pre-production Builds section: one row per pre-production release,
	// its label and date, with a note for a build whose file is not in this
	// entry
	if builds := preproductionReleases(md.Releases); len(builds) > 0 {
		metadataContainer.AddChild(widgets.SectionHeader("Pre-production Builds"))
		for _, b := range builds {
			metadataContainer.AddChild(buildMetadataRow(b.Label, buildText(b, o.metadataTitle), valueWidth))
		}
	}

	// Critic Ratings section: one row per source
	if critics := rating.Critic(md.CriticRatings, regions); len(critics) > 0 {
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
			widget.TextOpts.Text(warning, style.FontFace(), style.Warning),
		)
		warningRow.AddChild(warningLabel)
		metadataContainer.AddChild(warningRow)
	}

	// Description: the game's description, else the English text on the
	// back of its box (metadata.OverviewText), wrapped, last on the page.
	// Each line is its own text so the lines can be spaced apart; an empty
	// line holds a space to keep its height.
	if overview := metadata.OverviewText(md); overview != "" {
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
		for _, line := range style.WrapLines(overview, *style.FontFace(), float64(metadataWidth-style.SmallSpacing*2)) {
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

// gameID returns the Game ID to show: the game ID of the entry's selected
// file when game IDs are product numbers, else "" (a CRC32 is not shown).
func (o *OverviewSection) gameID() string {
	if o.productKeys {
		return o.game.SelectedFileID()
	}
	return ""
}

// titleText returns the Title row's value: the metadata title, without the
// build type the library adds, or the library title when the metadata has
// no title
func (o *OverviewSection) titleText(md content.GameMetadata, hasMetadata bool) string {
	if hasMetadata && md.Title != "" {
		return md.Title
	}
	return o.callback.GameTitle(o.game)
}

// metadataTitle returns the metadata title of the game with ID id, or ""
// when it has none
func (o *OverviewSection) metadataTitle(id string) string {
	md, ok := o.callback.GameMetadata(id)
	if !ok {
		return ""
	}
	return md.Title
}

// buildText returns a Pre-production Builds row's value: the build date
// (buildDateText), followed by a note on the build's ID: "(ID of
// <title>)" for a build with another game's ID, title giving that game's
// title (the ID when it has none), "(shared ID)" or "(no ID)".
func buildText(r content.Release, title func(id string) string) string {
	date := buildDateText(r.BuildDate)
	switch r.IDUse {
	case content.IDUseReused:
		owner := title(r.ID)
		if owner == "" {
			owner = r.ID
		}
		return date + " (ID of " + owner + ")"
	case content.IDUsePlaceholder:
		return date + " (shared ID)"
	case content.IDUseNone:
		return date + " (no ID)"
	}
	return date
}

// preproductionReleases returns the releases that are not the finished
// game, in order
func preproductionReleases(rs []content.Release) []content.Release {
	var out []content.Release
	for _, r := range rs {
		if r.Content != content.ContentFinal {
			out = append(out, r)
		}
	}
	return out
}

// buildDateText returns a Builds row's value: the build date, such as
// "May 26, 1995" for YYYY-MM-DD or "May 1995" for YYYY-MM, "Unknown" when
// there is none, or the date as is otherwise (YYYY)
func buildDateText(date string) string {
	if date == "" {
		return "Unknown"
	}
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Format("Jan 2, 2006")
	}
	if t, err := time.Parse("2006-01", date); err == nil {
		return t.Format("Jan 2006")
	}
	return date
}

// versionRows returns the Versions rows, label and value: one row for each
// revision and set of regions of the finished game's releases, in order of
// first appearance. The label is the revision, such as "Rev A", and the
// value the labels of its releases followed by its regions, such as
// "Retail, Virtual Console (USA, Europe)". The revision and the labels are
// "Unknown" when the source does not record them.
func versionRows(rs []content.Release) [][2]string {
	type row struct {
		revision string
		regions  []string
		labels   []string
	}
	var rows []*row
	for _, r := range rs {
		if r.Content != content.ContentFinal {
			continue
		}
		i := slices.IndexFunc(rows, func(x *row) bool {
			return x.revision == r.Revision && slices.Equal(x.regions, r.Regions)
		})
		if i < 0 {
			rows = append(rows, &row{revision: r.Revision, regions: r.Regions})
			i = len(rows) - 1
		}
		if r.Label != "" && !slices.Contains(rows[i].labels, r.Label) {
			rows[i].labels = append(rows[i].labels, r.Label)
		}
	}
	out := make([][2]string, 0, len(rows))
	for _, x := range rows {
		label, value := x.revision, strings.Join(x.labels, ", ")
		if label == "" {
			label = "Unknown"
		}
		if value == "" {
			value = "Unknown"
		}
		if len(x.regions) > 0 {
			value += " (" + region.MetadataNames(x.regions) + ")"
		}
		out = append(out, [2]string{label, value})
	}
	return out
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
