// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"math"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3/color"
)

func TestParseDitherAndGlyphModes(t *testing.T) {
	ditherCases := []struct {
		in     string
		want   DitherMode
		isAuto bool
	}{
		{"", DitherNone, true},
		{"auto", DitherNone, true},
		{"none", DitherNone, false},
		{"off", DitherNone, false},
		{"bayer", DitherBayer, false},
		{"ordered", DitherBayer, false},
	}
	for _, tc := range ditherCases {
		got, isAuto, err := ParseDitherMode(tc.in)
		if err != nil || got != tc.want || isAuto != tc.isAuto {
			t.Fatalf("ParseDitherMode(%q) = (%v, auto=%v, %v), want (%v, auto=%v, nil)", tc.in, got, isAuto, err, tc.want, tc.isAuto)
		}
	}
	for _, bad := range []string{"bogus", "mix", "shade", "quad", "quad-bayer", "fs", "atkinson"} {
		if _, _, err := ParseDitherMode(bad); err == nil {
			t.Fatalf("ParseDitherMode(%q) expected error", bad)
		}
	}

	glyphCases := []struct {
		in     string
		want   GlyphMode
		custom string
		isAuto bool
	}{
		{"", GlyphHalf, "", true},
		{"auto", GlyphHalf, "", true},
		{"half", GlyphHalf, "", false},
		{"half-block", GlyphHalf, "", false},
		{"quad", GlyphQuad, "", false},
		{"quadrant", GlyphQuad, "", false},
		{"quadrants", GlyphQuad, "", false},
		{"braille", GlyphBraille, "", false},
		{"dots", GlyphBraille, "", false},
		{"shade", GlyphShade, "", false},
		{"shades", GlyphShade, "", false},
		{"ascii", GlyphASCII, "", false},
		{"tty", GlyphASCII, "", false},
		{"ascii-fine", GlyphASCIIFine, "", false},
		{"fine", GlyphASCIIFine, "", false},
		{"ascii-hd", GlyphASCIIHD, "", false},
		{"hd", GlyphASCIIHD, "", false},
		{"ascii-fit", GlyphASCIIHD, "", false},
		{"fit", GlyphASCIIHD, "", false},
		{"art", GlyphASCIIHD, "", false},
		{"[ .:*]", GlyphCustom, " .:*", false},
		{`[.oO*\]0+]`, GlyphCustom, ".oO*]0+", false},
		{"[🌑🌒🌓🌔🌕]", GlyphCustom, "🌑🌒🌓🌔🌕", false},
		{"[ ❤️👨‍👩‍👧]", GlyphCustom, " ❤️👨‍👩‍👧", false},
		{"{ .=#}", GlyphCustomBag, " .=#", false},
		{`{ /\\\}#}`, GlyphCustomBag, ` /\}#`, false},
		{"{ ░▒▓}", GlyphCustomBag, " ░▒▓", false},
		{"{ ▁▂▃▄▅▆▇█}", GlyphCustomBag, " ▁▂▃▄▅▆▇█", false},
		{"{ ─│┌┐└┘┼╱╲}", GlyphCustomBag, " ─│┌┐└┘┼╱╲", false},
		{"{ ·•○●▲▼}", GlyphCustomBag, " ·•○●▲▼", false},
		{"{ αβγΩé}", GlyphCustomBag, " αβγΩé", false},
	}
	for _, tc := range glyphCases {
		got, custom, isAuto, err := ParseGlyphMode(tc.in)
		if err != nil || got != tc.want || strings.Join(custom, "") != tc.custom || isAuto != tc.isAuto {
			t.Fatalf("ParseGlyphMode(%q) = (%v, %q, auto=%v, %v), want (%v, %q, auto=%v, nil)", tc.in, got, strings.Join(custom, ""), isAuto, err, tc.want, tc.custom, tc.isAuto)
		}
	}
	// Multi-rune emoji (variation selector + ZWJ sequence) must stay intact as single ramp entries.
	_, emojiRamp, _, err := ParseGlyphMode("[ ❤️👨‍👩‍👧]")
	if err != nil || len(emojiRamp) != 3 || emojiRamp[1] != "❤️" || emojiRamp[2] != "👨‍👩‍👧" {
		t.Fatalf("ParseGlyphMode multi-rune emoji = (%q, %v), want 3 intact grapheme clusters", emojiRamp, err)
	}
	for _, bad := range []string{"bogus", "mix", "[]", "[a]", "[❤️]", `[abc\]`, "[ \n]", "[ \t]", "[ \x1b]", "{}", "{a}", "{aa}", "{🌑🌒}", `{abc\}`} {
		if _, _, _, err := ParseGlyphMode(bad); err == nil {
			t.Fatalf("ParseGlyphMode(%q) expected error", bad)
		}
	}

	if DefaultDitherForMode(ModeTrueColor) != DitherNone || DefaultDitherForMode(ModeMono) != DitherBayer || DefaultDitherForMode(Mode256) != DitherBayer || DefaultDitherForMode(Mode16) != DitherBayer {
		t.Fatalf("unexpected DefaultDitherForMode values")
	}
	if DefaultGlyphForMode(ModeTrueColor) != GlyphQuad || DefaultGlyphForMode(Mode256) != GlyphQuad || DefaultGlyphForMode(Mode16) != GlyphHalf || DefaultGlyphForMode(ModeMono) != GlyphASCII {
		t.Fatalf("unexpected DefaultGlyphForMode values")
	}
}

func TestRampGlyphAndInvert(t *testing.T) {
	ramp, w := SplitRamp(" .:*")
	if w != 1 {
		t.Fatalf("SplitRamp ASCII width = %d, want 1", w)
	}
	if _, ew := SplitRamp(" *🌑"); ew != 2 {
		t.Fatalf("SplitRamp mixed emoji width = %d, want 2", ew)
	}
	if got := GlyphWidth("✌🏼"); got != 2 {
		t.Fatalf("GlyphWidth(✌🏼) = %d, want 2", got)
	}
	// On dark terminals, in-set stays dark/empty by default and flips bright when inverted.
	if got := RampGlyphRange(-1, 500, 0, 0, ramp, false); got != " " {
		t.Fatalf("in-set RampGlyphRange = %q, want ' '", got)
	}
	if got := RampGlyphRange(-1, 500, 0, 0, ramp, true); got != "*" {
		t.Fatalf("inverted in-set RampGlyphRange = %q, want '*'", got)
	}
	// Exterior flips polarity when inverted so invert has a visible effect even
	// on zoomed views with no interior bulb.
	if got := RampGlyphRange(0, 500, 0, 0, ramp, false); got != " " {
		t.Fatalf("fast-escape RampGlyphRange = %q, want ' '", got)
	}
	if got := RampGlyphRange(0, 500, 0, 0, ramp, true); got != "*" {
		t.Fatalf("inverted fast-escape RampGlyphRange = %q, want '*'", got)
	}
	// Frame-range normalization spans the full ramp regardless of high maxIter.
	if got := RampGlyphRange(3, 10000, 1.0, 5.0, ramp, false); got != "." {
		t.Fatalf("RampGlyphRange low-mid = %q, want '.'", got)
	}
	if got := RampGlyphRange(31, 10000, 1.0, 5.0, ramp, false); got != "*" {
		t.Fatalf("RampGlyphRange top = %q, want '*'", got)
	}
}

func TestAttrModeAndRampCellRange(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want AttrMode
	}{{"", AttrAuto}, {"auto", AttrAuto}, {"on", AttrOn}, {"off", AttrOff}} {
		if got, err := ParseAttrMode(tc.in); err != nil || got != tc.want {
			t.Fatalf("ParseAttrMode(%q) = (%v, %v), want (%v, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseAttrMode("bogus"); err == nil {
		t.Fatal("ParseAttrMode(\"bogus\") expected error")
	}

	for _, tc := range []struct {
		in   string
		want GlowMode
	}{{"", GlowAuto}, {"auto", GlowAuto}, {"on", GlowOn}, {"off", GlowOff}} {
		if got, err := ParseGlowMode(tc.in); err != nil || got != tc.want {
			t.Fatalf("ParseGlowMode(%q) = (%v, %v), want (%v, nil)", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseGlowMode("bogus"); err == nil {
		t.Fatal("ParseGlowMode(\"bogus\") expected error")
	}

	// DimmedBGColor produces RGB in truecolor, non-RGB xterm-256 index in Mode256,
	// and Default in Mode16/ModeMono or when quantized bg matches fg.
	cyan256 := color.PaletteColor(45)
	if bg := DimmedBGColor(cyan256, RGB{}, 0.35, Mode256); bg == color.Default || bg == cyan256 || bg.IsRGB() {
		t.Fatalf("DimmedBGColor Mode256 = %v, want distinct indexed 256 color", bg)
	}
	if bg := DimmedBGColor(color.NewRGBColor(24, 118, 196), RGB{}, 0.20, ModeTrueColor); !bg.IsRGB() {
		t.Fatalf("DimmedBGColor ModeTrueColor = %v, want RGB color", bg)
	}
	if bg := DimmedBGColor(color.Aqua, RGB{}, 0.35, Mode16); bg != color.Default {
		t.Fatalf("DimmedBGColor Mode16 = %v, want Default", bg)
	}

	valForT := func(t float64) float32 { return float32(math.Exp2(t*10.0) - 1.0) }
	for _, tc := range []struct {
		val       float32
		trueColor bool
		want      CellAttr
	}{
		{-1, false, AttrNone},
		{valForT(0.12), false, AttrDim},
		{valForT(0.12), true, AttrNone}, // dim skipped in truecolor
		{valForT(0.50), false, AttrNone},
		{valForT(0.85), false, AttrBold},
		{valForT(1.0), true, AttrBold},
	} {
		if _, attr := RampCellRange(tc.val, 500, 0, 10, DefaultASCIIFineRamp, false, true, tc.trueColor); attr != tc.want {
			t.Fatalf("RampCellRange(v=%v, tc=%v) attr = %v, want %v", tc.val, tc.trueColor, attr, tc.want)
		}
	}

	if ch, useUpper := ShadeMixCell(0.0, 0.5, false); ch != " " || useUpper {
		t.Fatalf("ShadeMixCell(0.0) = (%q, %v), want (' ', false)", ch, useUpper)
	}
	if ch, useUpper := ShadeMixCell(0.30, 0.5, false); ch != "░" || useUpper {
		t.Fatalf("ShadeMixCell(0.30) = (%q, %v), want ('░', false)", ch, useUpper)
	}
	if ch, useUpper := ShadeMixCell(0.60, 0.5, false); ch != "▒" || useUpper {
		t.Fatalf("ShadeMixCell(0.60) = (%q, %v), want ('▒', false)", ch, useUpper)
	}
	if ch, useUpper := ShadeMixCell(0.80, 0.5, false); ch != "▓" || useUpper {
		t.Fatalf("ShadeMixCell(0.80) = (%q, %v), want ('▓', false)", ch, useUpper)
	}
	if ch, useUpper := ShadeMixCell(0.90, 0.4, true); ch != " " || !useUpper {
		t.Fatalf("ShadeMixCell(0.90, 0.4, dither=true) = (%q, %v), want (' ', true)", ch, useUpper)
	}
	if ch, useUpper := ASCIIFillCell(0.0, 0.5, false); ch != " " || useUpper {
		t.Fatalf("ASCIIFillCell(0.0) = (%q, %v), want (' ', false)", ch, useUpper)
	}
	if ch, useUpper := ASCIIFillCell(0.50, 0.5, false); ch != "a" || useUpper {
		t.Fatalf("ASCIIFillCell(0.50) = (%q, %v), want ('a', false)", ch, useUpper)
	}
	if ch, useUpper := ASCIIFillCell(0.95, 0.5, false); ch != "@" || useUpper {
		t.Fatalf("ASCIIFillCell(0.95) = (%q, %v), want ('@', false)", ch, useUpper)
	}
	if ch, useUpper := ASCIIFillCell(0.98, 0.4, true); ch != " " || !useUpper {
		t.Fatalf("ASCIIFillCell(0.98, 0.4, dither=true) = (%q, %v), want (' ', true)", ch, useUpper)
	}
	if len(DefaultASCIIFillRamp) < 16 {
		t.Fatalf("len(DefaultASCIIFillRamp) = %d, want >= 16", len(DefaultASCIIFillRamp))
	}
	for _, ch := range DefaultASCIIFillRamp {
		if len(ch) != 1 || ch[0] < 0x20 || ch[0] > 0x7e {
			t.Fatalf("non-printable-ASCII glyph %q in DefaultASCIIFillRamp", ch)
		}
	}
	for _, tc := range []struct {
		t    float64
		want CellAttr
	}{{0.10, AttrDim}, {0.50, AttrNone}, {0.90, AttrBold}} {
		if attr, _ := MonoCellTier(tc.t); attr != tc.want {
			t.Fatalf("MonoCellTier(%v) = %v, want %v", tc.t, attr, tc.want)
		}
	}
}

func TestRampGlyphTwoCharBinaryMask(t *testing.T) {
	ramp, _ := SplitRamp(" *")
	// 2-character ramps act as a binary mask: ramp[0] = exterior, ramp[1] = interior.
	for _, tc := range []struct {
		name   string
		smooth float32
		invert bool
		want   string
	}{
		{"in-set", -1, false, "*"},
		{"fast-escape", 0, false, " "},
		{"high-escape", 499, false, " "},
		{"in-set inverted", -1, true, " "},
		{"fast-escape inverted", 0, true, "*"},
		{"high-escape inverted", 499, true, "*"},
	} {
		if got := RampGlyphRange(tc.smooth, 500, 0, 0, ramp, tc.invert); got != tc.want {
			t.Fatalf("%s: RampGlyphRange(%v, 500, 0, 0, %q, %v) = %q, want %q", tc.name, tc.smooth, strings.Join(ramp, ""), tc.invert, got, tc.want)
		}
	}
}

func TestBayerDitherRangeAndStability(t *testing.T) {
	seen := make(map[float64]bool, 64)
	for y := range 8 {
		for x := range 8 {
			th := BayerThreshold(x, y)
			if th <= 0 || th >= 1 {
				t.Fatalf("BayerThreshold(%d,%d) = %v, want strictly in (0,1)", x, y, th)
			}
			seen[th] = true
		}
	}
	if len(seen) != 64 {
		t.Fatalf("expected 64 distinct 8x8 Bayer thresholds, got %d", len(seen))
	}
	// Negative coordinates wrap cleanly via &7.
	if BayerThreshold(-1, -1) != BayerThreshold(7, 7) {
		t.Fatalf("negative coordinate wrap mismatch")
	}
	pal := At(IndexByName("Ocean"))
	if got := pal.ColorForSmoothBayerScheme(-1, 1, 0, 0, Mode16, DefaultColorScale, RGB{}, SchemeUnknown); got != color.Default {
		t.Fatalf("in-set Bayer = %v, want Default", got)
	}
	// At minimum edge shade (EdgeShadeFloor = 0.55), Bayer dithering preserves
	// roughly half the pixels instead of erasing dense deep-zoom filaments to Default.
	lit, blank := 0, 0
	for y := range 8 {
		for x := range 8 {
			if pal.ColorForSmoothBayerScheme(10, EdgeShadeFloor, x, y, Mode16, DefaultColorScale, RGB{}, SchemeUnknown) == color.Default {
				blank++
			} else {
				lit++
			}
		}
	}
	if lit == 0 || blank == 0 {
		t.Fatalf("Bayer at EdgeShadeFloor should dither to a mix of lit and Default, got lit=%d blank=%d", lit, blank)
	}

	// PairForSmooth returns adjacent stops and frac in [0, 1); in-set returns Default.
	bgIn, fgIn, fracIn := pal.PairForSmooth(-1, Mode256, DefaultColorScale, SchemeUnknown)
	if bgIn != color.Default || fgIn != color.Default || fracIn != 0 {
		t.Fatalf("in-set PairForSmooth = (%v, %v, %v), want (Default, Default, 0)", bgIn, fgIn, fracIn)
	}
	bg, fg, frac := pal.PairForSmooth(12.5, Mode256, DefaultColorScale, SchemeUnknown)
	if bg == color.Default || fg == color.Default || bg == fg || frac < 0 || frac >= 1 {
		t.Fatalf("escaped PairForSmooth = (%v, %v, %v), want distinct indexed pair and frac in [0,1)", bg, fg, frac)
	}
}

func TestQuadrantBlockCell(t *testing.T) {
	if ch, bg, fg := QuadrantBlockCellBG(color.Blue, color.Blue, color.Blue, color.Blue, RGB{}); ch != " " || bg != color.Blue || fg != color.Blue {
		t.Fatalf("uniform quadrant = (%q, %v, %v)", ch, bg, fg)
	}
	ch, bg, fg := QuadrantBlockCellBG(color.Black, color.White, color.Black, color.Black, RGB{})
	if ch != "▝" || bg != color.Black || fg != color.White {
		t.Fatalf("UR quadrant = (%q, %v, %v), want (▝, Black, White)", ch, bg, fg)
	}
	ch, bg, fg = QuadrantBlockCellBG(color.White, color.Black, color.Black, color.White, RGB{})
	if ch != "▞" || bg != color.White || fg != color.Black {
		t.Fatalf("diag quadrant = (%q, %v, %v), want (▞, White, Black)", ch, bg, fg)
	}
	if !GlyphQuad.IsQuadrant() || GlyphHalf.IsQuadrant() || GlyphBraille.IsQuadrant() {
		t.Fatalf("IsQuadrant returned unexpected result")
	}
	if sx, sy := GlyphBraille.SubpixelScale(); sx != 2 || sy != 4 {
		t.Fatalf("GlyphBraille.SubpixelScale() = (%d,%d), want (2,4)", sx, sy)
	}
	// color.Default must always be placed in the bg slot (never fg) so it renders as SGR 49.
	ch, bg, fg = QuadrantBlockCellBG(color.Blue, color.Default, color.Blue, color.Blue, RGB{})
	if bg != color.Default || fg != color.Blue || ch != "▙" {
		t.Fatalf("Default-in-UR quadrant = (%q, bg=%v, fg=%v), want (▙, Default, Blue)", ch, bg, fg)
	}
	// Light-theme bg resolves color.Default to the light RGB instead of uint8(-1) or black.
	lightBG := RGB{0xfd, 0xf6, 0xe3}
	nearLight := color.NewRGBColor(0xf8, 0xf0, 0xdd)
	darkBlue := color.NewRGBColor(0x09, 0x0c, 0x2e)
	ch, bg, fg = QuadrantBlockCellBG(color.Default, nearLight, darkBlue, darkBlue, lightBG)
	if bg != color.Default || fg != darkBlue || ch != "▄" {
		t.Fatalf("light-bg quadrant = (%q, bg=%v, fg=%v), want (▄, Default, darkBlue)", ch, bg, fg)
	}
}

func TestColorForSmoothBayerQuincunx(t *testing.T) {
	pal := At(IndexByName("Ocean"))
	bg := RGB{10, 20, 30}
	allOnes := [4]float64{1, 1, 1, 1}

	// All 5 samples in-set -> color.Default.
	if got := pal.ColorForSmoothBayerQuincunx(-1, 1, [4]float32{-1, -1, -1, -1}, allOnes, 2, 3, DefaultColorScale, bg, SchemeDark); got != color.Default {
		t.Fatalf("all in-set = %v, want Default", got)
	}

	// All 5 samples escaped -> matches center ColorForSmoothBayerScheme directly (no blur).
	wantEsc := pal.ColorForSmoothBayerScheme(12.5, 1, 2, 3, ModeTrueColor, DefaultColorScale, bg, SchemeDark)
	gotEsc := pal.ColorForSmoothBayerQuincunx(12.5, 1, [4]float32{25, 30, 35, 40}, allOnes, 2, 3, DefaultColorScale, bg, SchemeDark)
	if gotEsc != wantEsc {
		t.Fatalf("all escaped = %v, want center Bayer color %v", gotEsc, wantEsc)
	}

	// Mixed boundary (center escaped weight 4/8, all 4 corners in-set weight 4/8) -> midpoint toward bg.
	gotMix := pal.ColorForSmoothBayerQuincunx(12.5, 1, [4]float32{-1, -1, -1, -1}, allOnes, 2, 3, DefaultColorScale, bg, SchemeDark)
	er, eg, eb := wantEsc.RGB()
	mr, mg, mb := gotMix.RGB()
	wantR, wantG, wantB := (er*4+bg.R*4+4)/8, (eg*4+bg.G*4+4)/8, (eb*4+bg.B*4+4)/8
	if mr != wantR || mg != wantG || mb != wantB {
		t.Fatalf("mixed boundary RGB = (%d,%d,%d), want (%d,%d,%d)", mr, mg, mb, wantR, wantG, wantB)
	}
}

func TestColorForSmoothDiscreteAndMonotonicQuincunx(t *testing.T) {
	cga := At(IndexByName("CGA"))
	bg := RGB{12, 12, 18}
	allOnes := [4]float64{1, 1, 1, 1}

	if got := cga.ColorForSmoothDiscreteQuincunx(-1, 1, [4]float32{-1, -1, -1, -1}, allOnes, DefaultColorScale, bg, SchemeDark); got != color.Default {
		t.Fatalf("discrete all in-set = %v, want Default", got)
	}
	wantDisc := cga.ColorForSmoothDiscreteScheme(10.0, DefaultColorScale, SchemeDark)
	if got := cga.ColorForSmoothDiscreteQuincunx(10.0, 1, [4]float32{20, 30, 40, 50}, allOnes, DefaultColorScale, bg, SchemeDark); got != wantDisc {
		t.Fatalf("discrete all escaped = %v, want %v", got, wantDisc)
	}

	gb := At(IndexByName("GameBoy"))
	wantIn := gb.InteriorColor(ModeTrueColor, SchemeDark)
	if got := gb.ColorForSmoothMonotonicQuincunx(-1, 1, [4]float32{-1, -1, -1, -1}, allOnes, 0, 0, 0, 8, true, bg, SchemeDark); got != wantIn {
		t.Fatalf("GameBoy all in-set = %v, want interior %v", got, wantIn)
	}
	wantGB := gb.ColorForSmoothMonotonic(4.0, 1, 0, 0, 0, 8, false, ModeTrueColor, SchemeDark)
	if got := gb.ColorForSmoothMonotonicQuincunx(4.0, 1, [4]float32{5, 6, 7, 8}, allOnes, 0, 0, 0, 8, false, bg, SchemeDark); got != wantGB {
		t.Fatalf("GameBoy all escaped = %v, want %v", got, wantGB)
	}
}

func TestSmoothDiscreteBayerUsesFlatPlateaus(t *testing.T) {
	nord := At(IndexByName("Nord"))
	nordWide := nord.WithSmoothDiscrete(true)
	bg := RGB{0, 0, 0}

	// Pick a smooth value whose fractional position inside a stop is ~0.2 (inside
	// the flat 1/3 plateau band at wideStopWidth = 1.5, where wide mode must not
	// dither regardless of Bayer threshold, while discrete mode does).
	n := float64(nord.rampLen(ModeTrueColor, SchemeDark))
	targetT := 0.2 / n // inside flat third of stop 0
	smooth := float32(math.Exp2(targetT/LogColorFreq) - 1.0)

	stop0 := nord.rampColorAt(0, ModeTrueColor, SchemeDark)
	var sawDiscreteDither bool
	for y := range 8 {
		for x := range 8 {
			if got := nordWide.ColorForSmoothBayerScheme(smooth, 1.0, x, y, ModeTrueColor, DefaultColorScale, bg, SchemeDark); got != stop0 {
				t.Fatalf("smoothDiscrete Bayer at (%d,%d) inside flat plateau = %v, want stop0 %v", x, y, got, stop0)
			}
			if got := nord.ColorForSmoothBayerScheme(smooth, 1.0, x, y, ModeTrueColor, DefaultColorScale, bg, SchemeDark); got != stop0 {
				sawDiscreteDither = true
			}
		}
	}
	if !sawDiscreteDither {
		t.Fatal("expected discrete Nord Bayer to dither at mid-stop position")
	}
}
