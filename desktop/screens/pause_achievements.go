// Copyright 2026 The eblitui Authors
// SPDX-License-Identifier: GPL-3.0-or-later

package screens

import (
	"fmt"
	"math"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/user-none/eblitui/desktop/style"
	"github.com/user-none/eblitui/desktop/widgets"
	"github.com/user-none/go-rcheevos"
)

// PauseAchievements is where the pause menu gets the running game's
// achievements: the achievements manager
type PauseAchievements interface {
	GetCachedAchievements() []*rcheevos.Achievement
	GetCachedGameTitle() string
	IsSpectatorMode() bool
	// GetBadgeImage returns an achievement's badge, nil until it is loaded
	GetBadgeImage(achievementID uint32) *ebiten.Image
	// GetBadgeImageAsync loads a badge in the background
	GetBadgeImageAsync(achievementID uint32, callback func(*ebiten.Image))
}

// buildAchievements creates the Achievements tab: the game's title and
// progress, over a row for each achievement
func (s *PauseScreen) buildAchievements(open, width int) widget.PreferredSizeLocateableWidget {
	list := s.achievements.GetCachedAchievements()

	header := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		widget.RowLayoutOpts.Spacing(style.TinySpacing),
	)))
	if title := s.achievements.GetCachedGameTitle(); title != "" {
		header.AddChild(widgets.WrappedText(title, style.Accent, width, 0))
	}
	header.AddChild(widgets.WrappedText(achievementSummary(list), style.TextSecondary, width, 0))
	if s.achievements.IsSpectatorMode() {
		header.AddChild(widgets.WrappedText("Spectator mode", style.TextSecondary, width, 0))
	}

	rows := listRows()
	for _, ach := range list {
		rows.AddChild(s.buildAchievementRow(ach, widgets.PageRowWidth(width)))
	}

	page := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Spacing(0, style.DefaultSpacing),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
	)))
	page.AddChild(header)
	page.AddChild(s.list(open, rows))
	return page
}

// achievementSummary returns the line counting the achievements of list
// that are unlocked, and their points
func achievementSummary(list []*rcheevos.Achievement) string {
	var unlocked int
	var points, pointsTotal uint32
	for _, ach := range list {
		pointsTotal += ach.Points
		if isUnlocked(ach) {
			unlocked++
			points += ach.Points
		}
	}
	percent := 0
	if len(list) > 0 {
		percent = unlocked * 100 / len(list)
	}
	return fmt.Sprintf("Progress: %d/%d (%d%%)    Points: %d/%d", unlocked, len(list), percent, points, pointsTotal)
}

// isUnlocked reports whether the player has ach
func isUnlocked(ach *rcheevos.Achievement) bool {
	return ach.Unlocked != rcheevos.AchievementUnlockedNone
}

// buildAchievementRow creates the row of an achievement, width pixels
// wide: its badge, its title over its description, and its points
func (s *PauseScreen) buildAchievementRow(ach *rcheevos.Achievement, width int) *widget.Container {
	titleColor, pointsColor := style.TextSecondary, style.TextSecondary
	if isUnlocked(ach) {
		titleColor, pointsColor = style.Text, style.Primary
	}
	points := fmt.Sprintf("%d pts", ach.Points)
	pointsWidth := int(math.Ceil(style.MeasureWidth(points)))
	textWidth := widgets.SettingsRowLabelWidth(width, pointsWidth, style.AchievementBadgeSize)

	texts := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(style.TinySpacing),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{
			Position: widget.RowLayoutPositionCenter,
		})),
	)
	texts.AddChild(widgets.WrappedText(ach.Title, titleColor, textWidth, 0))
	texts.AddChild(widgets.WrappedText(ach.Description, style.TextSecondary, textWidth, 0))

	body := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Spacing(style.DefaultSpacing),
	)))
	body.AddChild(newBadge(func() *ebiten.Image { return s.badgeImage(ach) }))
	body.AddChild(texts)

	row := widgets.SettingsRow(2)
	row.AddChild(body)
	row.AddChild(widgets.WrappedText(points, pointsColor, pointsWidth, 0))
	return row
}

// badgeImages are the achievement badges the menu has shown since it was
// opened, and which ones it has asked for
type badgeImages struct {
	shown map[uint32]*ebiten.Image
	asked map[uint32]bool
}

// badgeImage returns the badge to show for ach, gray while it is locked.
// It returns nil until the badge is loaded, asking for it the first time.
func (s *PauseScreen) badgeImage(ach *rcheevos.Achievement) *ebiten.Image {
	if img := s.badges.shown[ach.ID]; img != nil {
		return img
	}
	if s.badges.shown == nil {
		s.badges = badgeImages{shown: make(map[uint32]*ebiten.Image), asked: make(map[uint32]bool)}
	}
	img := s.achievements.GetBadgeImage(ach.ID)
	if img == nil {
		if !s.badges.asked[ach.ID] {
			s.badges.asked[ach.ID] = true
			s.achievements.GetBadgeImageAsync(ach.ID, nil)
		}
		return nil
	}
	if !isUnlocked(ach) {
		img = style.ApplyGrayscale(img)
	}
	s.badges.shown[ach.ID] = img
	return img
}

// badge draws an achievement badge, or a plain square until its image is
// loaded. The image is asked for only once the badge is in view, so opening
// a long list does not load all of them.
type badge struct {
	*widgets.FitGraphic
	load        func() *ebiten.Image // the badge's image, nil until it is loaded
	placeholder *image.NineSlice
}

// newBadge creates a badge showing the image load returns
func newBadge(load func() *ebiten.Image) *badge {
	return &badge{
		FitGraphic: widgets.NewFitGraphic(nil, widget.WidgetOpts.LayoutData(widget.RowLayoutData{
			Position: widget.RowLayoutPositionCenter,
		})),
		load:        load,
		placeholder: image.NewNineSliceColor(style.Border),
	}
}

// PreferredSize returns the size badges are shown at
func (b *badge) PreferredSize() (int, int) {
	return style.AchievementBadgeSize, style.AchievementBadgeSize
}

// Render draws the badge
func (b *badge) Render(screen *ebiten.Image) {
	rect := b.GetWidget().Rect
	if !rect.Overlaps(screen.Bounds()) {
		return
	}
	if b.Image == nil {
		b.Image = b.load()
	}
	if b.Image == nil {
		b.placeholder.Draw(screen, rect.Dx(), rect.Dy(), func(opts *ebiten.DrawImageOptions) {
			opts.GeoM.Translate(float64(rect.Min.X), float64(rect.Min.Y))
		})
	}
	b.FitGraphic.Render(screen)
}
