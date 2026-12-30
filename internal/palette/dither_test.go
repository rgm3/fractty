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
		{"mix", DitherMix, false},
	}
	for _, tc := range ditherCases {
		got, isAuto, err := ParseDitherMode(tc.in)
		if err != nil || got != tc.want || isAuto != tc.isAuto {
			t.Fatalf("ParseDitherMode(%q) = (%v, auto=%v, %v), want (%v, auto=%v, nil)", tc.in, got, isAuto, err, tc.want, tc.isAuto)
		}
	}
	for _, bad := range []string{"bogus", "shade", "quad", "quad-bayer", "fs", "atkinson"} {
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
		{"ascii", GlyphASCII, "", false},
		{"tty", GlyphASCII, "", false},
		{"ascii-fine", GlyphASCIIFine, "", false},
		{"fine", GlyphASCIIFine, "", false},
		{"[ .:*]", GlyphCustom, " .:*", false},
		{`[.oO*\]0+]`, GlyphCustom, ".oO*]0+", false},
		{"[🌑🌒🌓🌔🌕]", GlyphCustom, "🌑🌒🌓🌔🌕", false},
		{"[ ❤️👨‍👩‍👧]", GlyphCustom, " ❤️👨‍👩‍👧", false},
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
	for _, bad := range []string{"bogus", "shade", "[]", "[a]", "[❤️]", `[abc\]`, "[ \n]", "[ \t]", "[ \x1b]"} {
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

	if ch, swap := MixRampCell(0.499, DefaultASCIIRamp, true); ch != "@" || swap {
		t.Fatalf("MixRampCell(0.499) = (%q, %v), want ('@', false)", ch, swap)
	}
	if ch, swap := MixRampCell(1.0, DefaultASCIIRamp, true); ch != " " || !swap {
		t.Fatalf("MixRampCell(1.0) = (%q, %v), want (' ', true)", ch, swap)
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

func TestBrailleBlockCell(t *testing.T) {
	allBlue := [8]color.Color{color.Blue, color.Blue, color.Blue, color.Blue, color.Blue, color.Blue, color.Blue, color.Blue}
	if ch, bg, fg := BrailleBlockCellBG(allBlue, RGB{}); ch != " " || bg != color.Blue || fg != color.Blue {
		t.Fatalf("uniform braille = (%q, %v, %v)", ch, bg, fg)
	}
	// Only top-left (dot 1 = 0x01) and bottom-right (dot 8 = 0x80) set -> U+2881 ('⢁').
	diag := [8]color.Color{
		color.White, color.Black,
		color.Black, color.Black,
		color.Black, color.Black,
		color.Black, color.White,
	}
	ch, bg, fg := BrailleBlockCellBG(diag, RGB{})
	want := string(rune(0x2800 | 0x01 | 0x80))
	if ch != want || bg != color.Black || fg != color.White {
		t.Fatalf("diag braille = (%q, %v, %v), want (%q, Black, White)", ch, bg, fg, want)
	}
	// Even when color.Default is the minority, it must stay in bg (SGR 49), never fg (SGR 39).
	mostlyBlue := [8]color.Color{
		color.Default, color.Blue,
		color.Blue, color.Blue,
		color.Blue, color.Blue,
		color.Blue, color.Blue,
	}
	ch, bg, fg = BrailleBlockCellBG(mostlyBlue, RGB{})
	if bg != color.Default || fg != color.Blue || ch != string(rune(0x2800|0xfe)) {
		t.Fatalf("Default-minority braille = (%q, bg=%v, fg=%v), want (%q, Default, Blue)", ch, bg, fg, string(rune(0x2800|0xfe)))
	}
	// Multi-color gradient cell: linear-RGB clustering isolates the single bright
	// highlight as the minority dot while averaging the 7 remaining pixels into a
	// smooth intermediate background instead of snapping them to cDark.
	cDark := color.NewRGBColor(20, 20, 80)
	cMid1 := color.NewRGBColor(80, 90, 140)
	cMid2 := color.NewRGBColor(140, 160, 200)
	cBright := color.NewRGBColor(240, 245, 255)
	grad := [8]color.Color{cDark, cMid1, cMid1, cMid1, cMid2, cMid2, cMid2, cBright}
	_, bgMean, fgMean := BrailleBlockCellBG(grad, RGB{})
	if bgMean == cDark || bgMean == cMid1 || fgMean != cBright {
		t.Fatalf("unexpected gradient braille colors: got bg=%v fg=%v (want bg averaged away from %v/%v, fg=%v)",
			bgMean, fgMean, cDark, cMid1, cBright)
	}

	// Indexed Braille keeps only colors present in cs (never synthesizes 24-bit RGB)
	// and renders crisp dot masks for opaque-interior / inverted cells.
	indexedMix := [8]color.Color{
		color.Black, color.Green, color.Olive, color.Lime,
		color.Black, color.Black, color.Green, color.Lime,
	}
	ich, ibg, ifg := BrailleBlockCellIndexed(indexedMix, RGB{})
	if ich == " " || ich == string(rune(0x2800|0xff)) {
		t.Fatalf("expected partial Braille mask for mixed indexed cell, got %q", ich)
	}
	if ibg.IsRGB() || ifg.IsRGB() {
		t.Fatalf("BrailleBlockCellIndexed leaked 24-bit RGB colors: bg=%v fg=%v", ibg, ifg)
	}
}
