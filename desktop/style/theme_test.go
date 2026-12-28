package style

import (
	"image/color"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func TestFontSourcesLoad(t *testing.T) {
	if got := len(loadFontSources()); got != 2 {
		t.Fatalf("loaded %d font sources, want Go Regular and M+ 1p", got)
	}
	if _, ok := (*FontFace()).(*text.MultiFace); !ok {
		t.Errorf("FontFace is %T, want *text.MultiFace", *FontFace())
	}
}

func TestFontMetricsMatchGoRegular(t *testing.T) {
	sources := loadFontSources()
	if len(sources) != 2 {
		t.Fatalf("loaded %d font sources, want 2", len(sources))
	}
	want := (&text.GoTextFace{Source: sources[0], Size: 28}).Metrics()
	got := newFace(28).Metrics()
	if got.HAscent != want.HAscent || got.HDescent != want.HDescent || got.HLineGap != want.HLineGap {
		t.Errorf("combined metrics ascent %v descent %v gap %v, want Go Regular's %v %v %v",
			got.HAscent, got.HDescent, got.HLineGap, want.HAscent, want.HDescent, want.HLineGap)
	}
}

func TestGetThemeByName(t *testing.T) {
	tests := []struct {
		name         string
		expectedName string
	}{
		{"Default", "Default"},
		{"Dark", "Dark"},
		{"Light", "Light"},
		{"Retro", "Retro"},
		{"Pink", "Pink"},
		{"Hot Pink", "Hot Pink"},
		{"Green LCD", "Green LCD"},
		{"High Contrast", "High Contrast"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			theme := GetThemeByName(tc.name)
			if theme.Name != tc.expectedName {
				t.Errorf("GetThemeByName(%q).Name = %q, want %q", tc.name, theme.Name, tc.expectedName)
			}
		})
	}

	t.Run("unknown returns Default", func(t *testing.T) {
		theme := GetThemeByName("Nonexistent")
		if theme.Name != "Default" {
			t.Errorf("GetThemeByName(\"Nonexistent\").Name = %q, want \"Default\"", theme.Name)
		}
	})

	t.Run("empty returns Default", func(t *testing.T) {
		theme := GetThemeByName("")
		if theme.Name != "Default" {
			t.Errorf("GetThemeByName(\"\").Name = %q, want \"Default\"", theme.Name)
		}
	})
}

func TestIsValidThemeName(t *testing.T) {
	validNames := []string{"Default", "Dark", "Light", "Retro", "Pink", "Hot Pink", "Green LCD", "High Contrast"}
	for _, name := range validNames {
		t.Run("valid_"+name, func(t *testing.T) {
			if !IsValidThemeName(name) {
				t.Errorf("IsValidThemeName(%q) = false, want true", name)
			}
		})
	}

	invalidNames := []string{"", "Nonexistent", "default", "DARK", "light"}
	for _, name := range invalidNames {
		t.Run("invalid_"+name, func(t *testing.T) {
			if IsValidThemeName(name) {
				t.Errorf("IsValidThemeName(%q) = true, want false", name)
			}
		})
	}
}

func TestApplyTheme(t *testing.T) {
	// Save original state to restore after test
	origBg := Background
	origName := CurrentThemeName
	defer func() {
		Background = origBg
		CurrentThemeName = origName
	}()

	ApplyTheme(ThemeDark)

	if Background != ThemeDark.Background {
		t.Errorf("Background not updated after ApplyTheme")
	}
	if Surface != ThemeDark.Surface {
		t.Errorf("Surface not updated after ApplyTheme")
	}
	if Primary != ThemeDark.Primary {
		t.Errorf("Primary not updated after ApplyTheme")
	}
	if PrimaryHover != ThemeDark.PrimaryHover {
		t.Errorf("PrimaryHover not updated after ApplyTheme")
	}
	if Text != ThemeDark.Text {
		t.Errorf("Text not updated after ApplyTheme")
	}
	if TextSecondary != ThemeDark.TextSecondary {
		t.Errorf("TextSecondary not updated after ApplyTheme")
	}
	if Accent != ThemeDark.Accent {
		t.Errorf("Accent not updated after ApplyTheme")
	}
	if Warning != ThemeDark.Warning {
		t.Errorf("Warning not updated after ApplyTheme")
	}
	if Error != ThemeDark.Error {
		t.Errorf("Error not updated after ApplyTheme")
	}
	if Border != ThemeDark.Border {
		t.Errorf("Border not updated after ApplyTheme")
	}
	if Black != ThemeDark.Black {
		t.Errorf("Black not updated after ApplyTheme")
	}
	if DimOverlay != ThemeDark.DimOverlay {
		t.Errorf("DimOverlay not updated after ApplyTheme")
	}
	if OverlayBackground != ThemeDark.OverlayBackground {
		t.Errorf("OverlayBackground not updated after ApplyTheme")
	}
	if CurrentThemeName != "Dark" {
		t.Errorf("CurrentThemeName = %q, want \"Dark\"", CurrentThemeName)
	}
}

func TestApplyThemeByName(t *testing.T) {
	origName := CurrentThemeName
	defer func() {
		ApplyThemeByName(origName)
	}()

	ApplyThemeByName("Light")
	if CurrentThemeName != "Light" {
		t.Errorf("CurrentThemeName = %q, want \"Light\"", CurrentThemeName)
	}
	if Background != ThemeLight.Background {
		t.Errorf("Background not updated for Light theme")
	}

	// Unknown name falls back to Default
	ApplyThemeByName("DoesNotExist")
	if CurrentThemeName != "Default" {
		t.Errorf("CurrentThemeName = %q, want \"Default\" for unknown theme", CurrentThemeName)
	}
}

func TestAvailableThemesCompleteness(t *testing.T) {
	// All defined themes should be in AvailableThemes
	definedThemes := []Theme{ThemeDefault, ThemeDark, ThemeLight, ThemeRetro, ThemePink, ThemeHotPink, ThemeGreenLCD, ThemeHighContrast}

	if len(AvailableThemes) != len(definedThemes) {
		t.Errorf("AvailableThemes has %d themes, expected %d", len(AvailableThemes), len(definedThemes))
	}

	for _, dt := range definedThemes {
		found := false
		for _, at := range AvailableThemes {
			if at.Name == dt.Name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("theme %q not found in AvailableThemes", dt.Name)
		}
	}
}

func TestAvailableThemesNoDuplicates(t *testing.T) {
	seen := make(map[string]bool)
	for _, theme := range AvailableThemes {
		if seen[theme.Name] {
			t.Errorf("duplicate theme name in AvailableThemes: %q", theme.Name)
		}
		seen[theme.Name] = true
	}
}

// contrast returns the WCAG contrast ratio of two opaque colors
func contrast(a, b color.NRGBA) float64 {
	luminance := func(c color.NRGBA) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
	}
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// TestThemeWarningAndError checks that warnings and errors look different
// from headings, other text and each other, and are readable on rows and
// on the page
func TestThemeWarningAndError(t *testing.T) {
	for _, theme := range AvailableThemes {
		minimum := 4.5
		if theme.Name == ThemeHighContrast.Name {
			minimum = 7
		}
		if theme.Warning == theme.Error {
			t.Errorf("%s: Warning and Error are the same color", theme.Name)
		}
		for name, c := range map[string]color.NRGBA{"Warning": theme.Warning, "Error": theme.Error} {
			if c == theme.Accent || c == theme.Text || c == theme.TextSecondary {
				t.Errorf("%s: %s is the color of other text", theme.Name, name)
			}
			for ground, g := range map[string]color.NRGBA{"Surface": theme.Surface, "Background": theme.Background} {
				if got := contrast(c, g); got < minimum {
					t.Errorf("%s: %s on %s has contrast %.1f, want at least %.1f", theme.Name, name, ground, got, minimum)
				}
			}
		}
	}
}

func TestThemeColorsNonZeroAlpha(t *testing.T) {
	// All theme colors should have full alpha (0xff) to be visible
	for _, theme := range AvailableThemes {
		t.Run(theme.Name, func(t *testing.T) {
			colors := map[string]uint8{
				"Background":        theme.Background.A,
				"Surface":           theme.Surface.A,
				"Primary":           theme.Primary.A,
				"PrimaryHover":      theme.PrimaryHover.A,
				"Text":              theme.Text.A,
				"TextSecondary":     theme.TextSecondary.A,
				"Accent":            theme.Accent.A,
				"Warning":           theme.Warning.A,
				"Error":             theme.Error.A,
				"Border":            theme.Border.A,
				"Black":             theme.Black.A,
				"DimOverlay":        theme.DimOverlay.A,
				"OverlayBackground": theme.OverlayBackground.A,
			}
			for name, alpha := range colors {
				if alpha != 0xff {
					t.Errorf("%s.%s alpha = 0x%02x, want 0xff", theme.Name, name, alpha)
				}
			}
		})
	}
}
