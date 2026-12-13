package style

import (
	goimage "image"
	"image/color"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func TestScaleToRGBAPadded(t *testing.T) {
	src := goimage.NewRGBA(goimage.Rect(0, 0, 200, 400))
	for i := range src.Pix {
		src.Pix[i] = 0xff
	}

	got := ScaleToRGBAPadded(src, 100, 100, 1)

	// 200x400 fits 100x100 as 50x100, plus the 1 pixel border
	if size := got.Bounds().Size(); size != goimage.Pt(52, 102) {
		t.Fatalf("size = %v, want 52x102", size)
	}
	if c := got.RGBAAt(0, 0); c != (color.RGBA{}) {
		t.Errorf("border pixel = %v, want transparent", c)
	}
	if c := got.RGBAAt(51, 101); c != (color.RGBA{}) {
		t.Errorf("border pixel = %v, want transparent", c)
	}
	if c := got.RGBAAt(1, 1); c.A != 0xff {
		t.Errorf("picture pixel = %v, want opaque", c)
	}

	if size := scaleToRGBA(src, 100, 100).Bounds().Size(); size != goimage.Pt(50, 100) {
		t.Errorf("unpadded size = %v, want 50x100", size)
	}
}

func TestTruncateStart(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		maxLen      int
		expected    string
		shouldTrunc bool
	}{
		{"shorter than max", "hello", 10, "hello", false},
		{"exact length", "hello", 5, "hello", false},
		{"truncated with ellipsis", "/Users/john/very/long/path/to/file.sms", 20, ".../path/to/file.sms", true},
		{"maxLen 3", "abcdef", 3, "def", true},
		{"maxLen 2", "abcdef", 2, "ef", true},
		{"maxLen 1", "abcdef", 1, "f", true},
		{"empty string", "", 5, "", false},
		{"single char no trunc", "a", 5, "a", false},
		{"truncate to 4", "abcdef", 4, "...f", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, truncated := TruncateStart(tc.input, tc.maxLen)
			if got != tc.expected {
				t.Errorf("TruncateStart(%q, %d) = %q, want %q", tc.input, tc.maxLen, got, tc.expected)
			}
			if truncated != tc.shouldTrunc {
				t.Errorf("TruncateStart(%q, %d) truncated = %v, want %v", tc.input, tc.maxLen, truncated, tc.shouldTrunc)
			}
		})
	}
}

func TestTruncateEnd(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		maxLen      int
		expected    string
		shouldTrunc bool
	}{
		{"shorter than max", "hello", 10, "hello", false},
		{"exact length", "hello", 5, "hello", false},
		{"truncated with ellipsis", "Sonic the Hedgehog in Very Long Title", 20, "Sonic the Hedgeho...", true},
		{"maxLen 3", "abcdef", 3, "abc", true},
		{"maxLen 2", "abcdef", 2, "ab", true},
		{"maxLen 1", "abcdef", 1, "a", true},
		{"empty string", "", 5, "", false},
		{"single char no trunc", "a", 5, "a", false},
		{"truncate to 4", "abcdef", 4, "a...", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, truncated := TruncateEnd(tc.input, tc.maxLen)
			if got != tc.expected {
				t.Errorf("TruncateEnd(%q, %d) = %q, want %q", tc.input, tc.maxLen, got, tc.expected)
			}
			if truncated != tc.shouldTrunc {
				t.Errorf("TruncateEnd(%q, %d) truncated = %v, want %v", tc.input, tc.maxLen, truncated, tc.shouldTrunc)
			}
		})
	}
}

func TestFormatPlayTime(t *testing.T) {
	tests := []struct {
		name     string
		seconds  int64
		expected string
	}{
		{"zero", 0, "-"},
		{"1 second", 1, "< 1m"},
		{"30 seconds", 30, "< 1m"},
		{"59 seconds", 59, "< 1m"},
		{"exactly 1 minute", 60, "1m"},
		{"5 minutes", 300, "5m"},
		{"59 minutes", 3540, "59m"},
		{"exactly 1 hour", 3600, "1h 0m"},
		{"1 hour 30 minutes", 5400, "1h 30m"},
		{"2 hours 15 minutes", 8100, "2h 15m"},
		{"24 hours", 86400, "24h 0m"},
		{"100 hours 59 minutes", 363540, "100h 59m"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatPlayTime(tc.seconds)
			if got != tc.expected {
				t.Errorf("FormatPlayTime(%d) = %q, want %q", tc.seconds, got, tc.expected)
			}
		})
	}
}

func TestFormatDate(t *testing.T) {
	t.Run("zero timestamp", func(t *testing.T) {
		got := FormatDate(0)
		if got != "Unknown" {
			t.Errorf("FormatDate(0) = %q, want \"Unknown\"", got)
		}
	})

	t.Run("valid timestamp returns date", func(t *testing.T) {
		// Use a mid-day timestamp to avoid timezone boundary issues
		// 1609509600 = 2021-01-01 14:00:00 UTC
		got := FormatDate(1609509600)
		if got == "Unknown" {
			t.Error("FormatDate should not return \"Unknown\" for non-zero timestamp")
		}
		// Should contain year 2021 (or Dec 2020 depending on timezone, but not "Unknown")
		if len(got) < 5 {
			t.Errorf("FormatDate returned unexpectedly short result: %q", got)
		}
	})
}

func TestFormatLastPlayed(t *testing.T) {
	t.Run("zero timestamp", func(t *testing.T) {
		got := FormatLastPlayed(0)
		if got != "Never" {
			t.Errorf("FormatLastPlayed(0) = %q, want %q", got, "Never")
		}
	})

	t.Run("very old timestamp", func(t *testing.T) {
		// 1609459200 = Jan 1, 2021 - should show full date with year
		got := FormatLastPlayed(1609459200)
		if got == "Never" || got == "Today" || got == "Yesterday" {
			t.Errorf("FormatLastPlayed(1609459200) = %q, expected a date with year", got)
		}
	})
}

func TestSetWindowScale(t *testing.T) {
	// Ensure dpiScale is 1.0 for this test
	origDPI := dpiScale
	dpiScale = 1.0
	defer func() {
		dpiScale = origDPI
		SetWindowScale(1.0)
	}()

	// Save original values
	origListRowHeight := ListRowHeight
	origAchievementRowHeight := AchievementRowHeight
	origAchievementBadgeSize := AchievementBadgeSize
	origAchievementOverlayWidth := AchievementOverlayWidth
	origAchievementOverlayPadding := AchievementOverlayPadding

	// At scale 1.0 values match the base constants
	SetWindowScale(1.0)
	if ListRowHeight != 40 {
		t.Errorf("at 1x, ListRowHeight = %d, want 40", ListRowHeight)
	}
	if AchievementRowHeight != 92 {
		t.Errorf("at 1x, AchievementRowHeight = %d, want 92", AchievementRowHeight)
	}
	if DefaultPadding != 16 {
		t.Errorf("at 1x, DefaultPadding = %d, want 16", DefaultPadding)
	}

	// At 2x: spacing and text-coupled values double, badge values dampen
	SetWindowScale(2.0)
	if ListRowHeight != 80 {
		t.Errorf("at 2x, ListRowHeight = %d, want 80", ListRowHeight)
	}
	if ListHeaderHeight != 76 {
		t.Errorf("at 2x, ListHeaderHeight = %d, want 76", ListHeaderHeight)
	}
	if DefaultPadding != 32 {
		t.Errorf("at 2x, DefaultPadding = %d, want 32", DefaultPadding)
	}
	if AchievementRowHeight != 138 {
		t.Errorf("at 2x, AchievementRowHeight = %d, want 138", AchievementRowHeight)
	}
	if AchievementBadgeSize != 84 {
		t.Errorf("at 2x, AchievementBadgeSize = %d, want 84", AchievementBadgeSize)
	}
	if AchievementOverlayWidth != 1000 {
		t.Errorf("at 2x, AchievementOverlayWidth = %d, want 1000", AchievementOverlayWidth)
	}
	if AchievementOverlayPadding != 32 {
		t.Errorf("at 2x, AchievementOverlayPadding = %d, want 32", AchievementOverlayPadding)
	}
	if fontSize() != 28.0 {
		t.Errorf("font size at 2x = %f, want 28.0", fontSize())
	}
	if fontSize()*largeFontFactor != 56.0 {
		t.Errorf("large font size at 2x = %f, want 56.0", fontSize()*largeFontFactor)
	}
	if *FontFace() == nil || LargeFontFace() == nil {
		t.Error("font faces not created at 2x")
	}

	// Fractional scale flows through
	SetWindowScale(1.5)
	if ListRowHeight != 60 {
		t.Errorf("at 1.5x, ListRowHeight = %d, want 60", ListRowHeight)
	}

	// Clamped to the valid range
	SetWindowScale(0.5)
	if FontScale() != 1.0 {
		t.Errorf("FontScale() after setting 0.5 = %f, want 1.0", FontScale())
	}
	SetWindowScale(10.0)
	if FontScale() != maxWindowScale {
		t.Errorf("FontScale() after setting 10 = %f, want %f", FontScale(), maxWindowScale)
	}

	// Restore to 1.0
	SetWindowScale(1.0)
	if ListRowHeight != origListRowHeight {
		t.Errorf("after restore, ListRowHeight = %d, want %d", ListRowHeight, origListRowHeight)
	}
	if AchievementRowHeight != origAchievementRowHeight {
		t.Errorf("after restore, AchievementRowHeight = %d, want %d", AchievementRowHeight, origAchievementRowHeight)
	}
	if AchievementBadgeSize != origAchievementBadgeSize {
		t.Errorf("after restore, AchievementBadgeSize = %d, want %d", AchievementBadgeSize, origAchievementBadgeSize)
	}
	if AchievementOverlayWidth != origAchievementOverlayWidth {
		t.Errorf("after restore, AchievementOverlayWidth = %d, want %d", AchievementOverlayWidth, origAchievementOverlayWidth)
	}
	if AchievementOverlayPadding != origAchievementOverlayPadding {
		t.Errorf("after restore, AchievementOverlayPadding = %d, want %d", AchievementOverlayPadding, origAchievementOverlayPadding)
	}
}

func TestWindowScaleFor(t *testing.T) {
	tests := []struct {
		name string
		w, h int
		want float64
	}{
		{"minimum window", MinWindowWidth, MinWindowHeight, 1.0},
		{"below minimum clamps to 1", 800, 600, 1.0},
		{"1080p is height limited", 1920, 1080, 1.66},
		{"1440p", 2560, 1440, 2.22},
		{"4K", 3840, 2160, 3.32},
		{"tall window stays at width ratio", 900, 3000, 1.0},
		{"wide window stays at height ratio", 3000, 650, 1.0},
		{"huge window caps", 10000, 10000, maxWindowScale},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := WindowScaleFor(tc.w, tc.h); got != tc.want {
				t.Errorf("WindowScaleFor(%d, %d) = %f, want %f", tc.w, tc.h, got, tc.want)
			}
		})
	}
}

func TestTruncateToWidth(t *testing.T) {
	// Initialize font face for testing
	face := FontFace()
	if face == nil || *face == nil {
		t.Fatal("FontFace() returned nil")
	}

	t.Run("string that fits returns unchanged", func(t *testing.T) {
		got, truncated := TruncateToWidth("Hi", *face, 500)
		if truncated {
			t.Errorf("expected no truncation for short string, got truncated=%v result=%q", truncated, got)
		}
		if got != "Hi" {
			t.Errorf("expected %q, got %q", "Hi", got)
		}
	})

	t.Run("long string is truncated with ellipsis", func(t *testing.T) {
		long := "Sonic The Hedgehog (USA, Europe, Brazil) (En,Fr,De,Es,It,Pt)"
		got, truncated := TruncateToWidth(long, *face, 200)
		if !truncated {
			t.Error("expected truncation for long string")
		}
		if len(got) < 4 {
			t.Errorf("truncated result too short: %q", got)
		}
		// Must end with ellipsis
		if got[len(got)-3:] != "..." {
			t.Errorf("expected ellipsis suffix, got %q", got)
		}
		// Must be shorter than original
		if len(got) >= len(long) {
			t.Errorf("truncated result should be shorter than original: %q vs %q", got, long)
		}
		// Verify it actually fits
		w, _ := text.Measure(got, *face, 0)
		if w > 200 {
			t.Errorf("truncated string width %.1f exceeds max 200", w)
		}
	})

	t.Run("empty string returns empty", func(t *testing.T) {
		got, truncated := TruncateToWidth("", *face, 100)
		if truncated {
			t.Error("expected no truncation for empty string")
		}
		if got != "" {
			t.Errorf("expected empty string, got %q", got)
		}
	})

	t.Run("very narrow width returns ellipsis", func(t *testing.T) {
		got, truncated := TruncateToWidth("Hello World", *face, 5)
		if !truncated {
			t.Error("expected truncation for very narrow width")
		}
		if got != "..." {
			t.Errorf("expected %q for very narrow width, got %q", "...", got)
		}
	})
}

func TestPx(t *testing.T) {
	origDPI := dpiScale
	defer func() { dpiScale = origDPI }()

	dpiScale = 1.0
	if got := Px(10); got != 10 {
		t.Errorf("Px(10) at scale 1.0 = %d, want 10", got)
	}

	dpiScale = 2.0
	if got := Px(10); got != 20 {
		t.Errorf("Px(10) at scale 2.0 = %d, want 20", got)
	}

	dpiScale = 1.5
	if got := Px(10); got != 15 {
		t.Errorf("Px(10) at scale 1.5 = %d, want 15", got)
	}
}

func TestSetDPIScale(t *testing.T) {
	origDPI := dpiScale
	defer func() {
		dpiScale = origDPI
		SetWindowScale(1.0)
	}()

	// Set to 2.0x and verify spatial vars double
	SetDPIScale(2.0)

	if DPIScale() != 2.0 {
		t.Errorf("DPIScale() = %f, want 2.0", DPIScale())
	}

	// Non-font-dependent vars should be exactly 2x base
	if DefaultPadding != 32 {
		t.Errorf("DefaultPadding at 2x = %d, want 32", DefaultPadding)
	}
	if SmallSpacing != 16 {
		t.Errorf("SmallSpacing at 2x = %d, want 16", SmallSpacing)
	}
	if ScrollbarWidth != 40 {
		t.Errorf("ScrollbarWidth at 2x = %d, want 40", ScrollbarWidth)
	}
	if IconMinCardWidth != 400 {
		t.Errorf("IconMinCardWidth at 2x = %d, want 400", IconMinCardWidth)
	}
	if AchievementRowSpacing != 8 {
		t.Errorf("AchievementRowSpacing at 2x = %d, want 8", AchievementRowSpacing)
	}

	// ListRowHeight = int(40 * 1.0 * 2.0) = 80
	if ListRowHeight != 80 {
		t.Errorf("ListRowHeight at 1x/2x DPI = %d, want 80", ListRowHeight)
	}

	// Font size should incorporate DPI scale
	if fontSize() != 28.0 {
		t.Errorf("font size at 1x/2x DPI = %f, want 28.0", fontSize())
	}

	// Restore to 1.0
	SetDPIScale(1.0)
	if DefaultPadding != 16 {
		t.Errorf("DefaultPadding after restore = %d, want 16", DefaultPadding)
	}
	if ListRowHeight != 40 {
		t.Errorf("ListRowHeight after restore = %d, want 40", ListRowHeight)
	}
}

func TestPxScales(t *testing.T) {
	origDPI := dpiScale
	defer func() {
		dpiScale = origDPI
		SetWindowScale(1.0)
	}()

	// Px applies both scales
	dpiScale = 1.0
	SetWindowScale(1.0)
	if got := Px(80); got != 80 {
		t.Errorf("Px(80) at 1x/1x = %d, want 80", got)
	}

	SetWindowScale(2.0)
	if got := Px(80); got != 160 {
		t.Errorf("Px(80) at 2x window/1x DPI = %d, want 160", got)
	}

	dpiScale = 2.0
	SetWindowScale(1.0)
	if got := Px(80); got != 160 {
		t.Errorf("Px(80) at 1x window/2x DPI = %d, want 160", got)
	}

	SetWindowScale(2.0)
	if got := Px(80); got != 320 {
		t.Errorf("Px(80) at 2x/2x = %d, want 320", got)
	}
}

func TestSetDPIScaleNewVars(t *testing.T) {
	origDPI := dpiScale
	defer func() {
		dpiScale = origDPI
		SetWindowScale(1.0)
	}()

	SetDPIScale(2.0)

	if OverlayPadding != 24 {
		t.Errorf("OverlayPadding at 2x = %d, want 24", OverlayPadding)
	}
	if OverlayMargin != 16 {
		t.Errorf("OverlayMargin at 2x = %d, want 16", OverlayMargin)
	}
	if PauseMenuMinWidth != 300 {
		t.Errorf("PauseMenuMinWidth at 2x = %d, want 300", PauseMenuMinWidth)
	}
	if PauseMenuMaxWidth != 700 {
		t.Errorf("PauseMenuMaxWidth at 2x = %d, want 700", PauseMenuMaxWidth)
	}
	if PauseMenuMinBtnHeight != 80 {
		t.Errorf("PauseMenuMinBtnHeight at 2x = %d, want 80", PauseMenuMinBtnHeight)
	}
	if PauseMenuMaxBtnHeight != 120 {
		t.Errorf("PauseMenuMaxBtnHeight at 2x = %d, want 120", PauseMenuMaxBtnHeight)
	}
	if AchievementPanelMargin != 80 {
		t.Errorf("AchievementPanelMargin at 2x = %d, want 80", AchievementPanelMargin)
	}
	if AchievementMinPanelHeight != 400 {
		t.Errorf("AchievementMinPanelHeight at 2x = %d, want 400", AchievementMinPanelHeight)
	}
	if AchievementNotifyMargin != 40 {
		t.Errorf("AchievementNotifyMargin at 2x = %d, want 40", AchievementNotifyMargin)
	}
	if AchievementNotifyBadgeSize != 128 {
		t.Errorf("AchievementNotifyBadgeSize at 2x = %d, want 128", AchievementNotifyBadgeSize)
	}
	if ListMinTitleWidth != 300 {
		t.Errorf("ListMinTitleWidth at 2x = %d, want 300", ListMinTitleWidth)
	}

	// Restore and verify
	SetDPIScale(1.0)
	if OverlayPadding != 12 {
		t.Errorf("OverlayPadding after restore = %d, want 12", OverlayPadding)
	}
	if PauseMenuMinWidth != 150 {
		t.Errorf("PauseMenuMinWidth after restore = %d, want 150", PauseMenuMinWidth)
	}
}

func TestSetDPIScaleClampsBelowOne(t *testing.T) {
	origDPI := dpiScale
	defer func() {
		dpiScale = origDPI
		SetWindowScale(1.0)
	}()

	SetDPIScale(0.5) // Should be clamped to 1.0
	if DPIScale() != 1.0 {
		t.Errorf("DPIScale() after setting 0.5 = %f, want 1.0", DPIScale())
	}
}

func TestWrapLines(t *testing.T) {
	face := *FontFace()
	if face == nil {
		t.Fatal("FontFace() returned nil")
	}
	w, _ := text.Measure("alpha beta", face, 0)

	got := WrapLines("alpha beta gamma\n\ndelta", face, w)
	want := []string{"alpha beta", "gamma", "", "delta"}
	if len(got) != len(want) {
		t.Fatalf("WrapLines = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}

	for _, ln := range WrapLines("averyveryverylongword short", face, w/2) {
		if lw, _ := text.Measure(ln, face, 0); lw > w/2 {
			t.Errorf("line %q is %v wide, over %v", ln, lw, w/2)
		}
	}

	if got := WrapLines("", face, w); len(got) != 0 {
		t.Errorf("empty text = %q, want no lines", got)
	}
}

func TestWrapToBox(t *testing.T) {
	face := FontFace()
	if face == nil || *face == nil {
		t.Fatal("FontFace() returned nil")
	}
	_, lineHeight := text.Measure(" ", *face, 0)
	if lineHeight <= 0 {
		t.Fatalf("unexpected line height %.2f", lineHeight)
	}

	const longTitle = "SHINING FORCE 3 SCENARIO 1 TRANSLATION VERSION 23 SF3TRANS.SHININGFORCECENTRAL.COM"

	maxLineWidth := func(s string) float64 {
		var max float64
		for _, ln := range strings.Split(s, "\n") {
			if w, _ := text.Measure(ln, *face, 0); w > max {
				max = w
			}
		}
		return max
	}

	// Widest single word, measured at the test font size, so widths are
	// derived rather than hard-coded and the tests stay font-agnostic.
	var widestWord float64
	for _, w := range strings.Fields(longTitle) {
		if ww, _ := text.Measure(w, *face, 0); ww > widestWord {
			widestWord = ww
		}
	}

	t.Run("empty string returns empty", func(t *testing.T) {
		if got := WrapToBox("", *face, 100, 100); got != "" {
			t.Errorf("expected empty, got %q", got)
		}
	})

	t.Run("short text in a large box is unchanged", func(t *testing.T) {
		got := WrapToBox("Sonic Jam", *face, 1000, 1000)
		if got != "Sonic Jam" {
			t.Errorf("expected unchanged, got %q", got)
		}
	})

	t.Run("long text wraps to multiple lines within width", func(t *testing.T) {
		// Wide enough for any single word, so nothing is truncated, but
		// far narrower than the full single-line title, forcing wrap.
		maxW := widestWord + 10
		got := WrapToBox(longTitle, *face, maxW, lineHeight*20)
		lines := strings.Split(got, "\n")
		if len(lines) < 2 {
			t.Fatalf("expected wrapping into multiple lines, got %q", got)
		}
		if w := maxLineWidth(got); w > maxW {
			t.Errorf("a wrapped line width %.1f exceeds maxWidth %.1f", w, maxW)
		}
		if strings.Contains(got, "...") {
			t.Errorf("nothing should be dropped when no word exceeds width and height is ample: %q", got)
		}
	})

	t.Run("over-tall text is truncated to fit height with ellipsis", func(t *testing.T) {
		maxW := widestWord + 10
		got := WrapToBox(longTitle, *face, maxW, lineHeight*1.5) // maxLines == 1
		if strings.Contains(got, "\n") {
			t.Fatalf("expected a single line, got %q", got)
		}
		if !strings.HasSuffix(got, "...") {
			t.Errorf("expected ellipsis suffix, got %q", got)
		}
		if w, _ := text.Measure(got, *face, 0); w > maxW {
			t.Errorf("truncated line width %.1f exceeds maxWidth %.1f", w, maxW)
		}
	})

	t.Run("single word wider than the box is truncated", func(t *testing.T) {
		// Half the widest word's width guarantees it cannot fit.
		maxW := widestWord / 2
		got := WrapToBox("SF3TRANS.SHININGFORCECENTRAL.COM", *face, maxW, lineHeight*20)
		if strings.Contains(got, " ") {
			t.Errorf("single word should stay one token, got %q", got)
		}
		if !strings.HasSuffix(got, "...") {
			t.Errorf("expected ellipsis suffix, got %q", got)
		}
		if w := maxLineWidth(got); w > maxW {
			t.Errorf("line width %.1f exceeds maxWidth %.1f", w, maxW)
		}
	})
}
