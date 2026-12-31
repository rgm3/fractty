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

	// GlyphBag FitMono picks rising diagonal '/' over '\' for a rising edge.
	diagBag, err := CompileGlyphBag(` /\`)
	if err != nil {
		t.Fatalf("CompileGlyphBag: %v", err)
	}
	rising := [8]float64{
		0, 1,
		0, 1,
		1, 0,
		1, 0,
	}
	if ch := diagBag.FitMono(rising); ch != "/" {
		t.Fatalf("FitMono rising diagonal = %q, want '/'", ch)
	}

	// GlyphBag FitColor bridges a smooth intermediate color between red and yellow
	// using a mid-density glyph rather than solid red or solid yellow, and never
	// places color.Default in fg.
	mixBag, err := CompileGlyphBag(" .:=#@")
	if err != nil {
		t.Fatalf("CompileGlyphBag mixBag: %v", err)
	}
	redL := ColorLinearRGB(color.Red, RGB{})
	yelL := ColorLinearRGB(color.Yellow, RGB{})
	var midTarget [8][3]float64
	for k := range 8 {
		midTarget[k] = [3]float64{
			redL[0] + (yelL[0]-redL[0])*0.22,
			redL[1] + (yelL[1]-redL[1])*0.22,
			redL[2] + (yelL[2]-redL[2])*0.22,
		}
	}
	ch, bg, fg := mixBag.FitColor(midTarget, []ColorPair{{BG: color.Red, FG: color.Yellow}}, RGB{})
	if ch == " " || bg != color.Red || fg != color.Yellow {
		t.Fatalf("FitColor smooth red->yellow 22%% = (%q, bg=%v, fg=%v), want non-space fg=Yellow on bg=Red", ch, bg, fg)
	}
	// Never put color.Default in fg.
	var edgeTarget [8][3]float64
	for k := range 4 {
		edgeTarget[k] = ColorLinearRGB(color.Default, RGB{})
	}
	for k := 4; k < 8; k++ {
		edgeTarget[k] = yelL
	}
	_, _, edgeFG := mixBag.FitColor(edgeTarget, []ColorPair{{BG: color.Yellow, FG: color.Default}}, RGB{})
	if edgeFG == color.Default {
		t.Fatalf("FitColor placed color.Default in fg")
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

func TestGlyphBagFitTrueColor(t *testing.T) {
	// 1. Binary half-block bag: FitTrueColor must recover exact per-region mean
	// colors rather than picking the two most distant outlier subpixels.
	halfBag, err := CompileGlyphBag(" ▀▄")
	if err != nil {
		t.Fatalf("CompileGlyphBag: %v", err)
	}
	// Top 4 subpixels average to 0.25 linear; bottom 4 average to 0.75 linear.
	var target [8][3]float64
	topVals := [4]float64{0.10, 0.40, 0.20, 0.30}
	botVals := [4]float64{0.60, 0.90, 0.70, 0.80}
	for k := range 4 {
		target[k] = [3]float64{topVals[k], topVals[k], topVals[k]}
		target[4+k] = [3]float64{botVals[k], botVals[k], botVals[k]}
	}
	ch, bg, fg := halfBag.FitTrueColor(target, RGB{}, false)
	if ch != "▀" && ch != "▄" {
		t.Fatalf("half-block FitTrueColor ch = %q, want ▀ or ▄", ch)
	}
	wantTop := linToSRGB(0.25)
	wantBot := linToSRGB(0.75)
	br, _, _ := bg.RGB()
	fr, _, _ := fg.RGB()
	if ch == "▀" {
		if fr != wantTop || br != wantBot {
			t.Fatalf("▀ colors: fg=%d bg=%d, want fg=%d bg=%d", fr, br, wantTop, wantBot)
		}
	} else {
		if fr != wantBot || br != wantTop {
			t.Fatalf("▄ colors: fg=%d bg=%d, want fg=%d bg=%d", fr, br, wantBot, wantTop)
		}
	}

	// 2. Gentle gradient on DefaultASCIIFitBag: fg/bg must stay within cell bounds.
	var grad [8][3]float64
	for k := range 8 {
		v := 0.20 + 0.05*float64(k)/7.0
		grad[k] = [3]float64{v, v, v}
	}
	_, gbg, gfg := DefaultASCIIFitBag.FitTrueColor(grad, RGB{}, false)
	loSRGB, hiSRGB := linToSRGB(0.20), linToSRGB(0.25)
	for name, c := range map[string]color.Color{"bg": gbg, "fg": gfg} {
		r, g, b := c.RGB()
		if r < loSRGB || r > hiSRGB || g < loSRGB || g > hiSRGB || b < loSRGB || b > hiSRGB {
			t.Fatalf("gentle gradient %s=(%d,%d,%d) outside [%d,%d]", name, r, g, b, loSRGB, hiSRGB)
		}
	}

	// 3. preserveDefaultBG keeps color.Default on bg (and never on fg) when optimal bg matches termBG.
	termBG := RGB{0x18, 0x18, 0x20}
	bgLin := ColorLinearRGB(color.Default, termBG)
	bright := [3]float64{0.9, 0.4, 0.1}
	halfEdge := [8][3]float64{bgLin, bgLin, bgLin, bgLin, bright, bright, bright, bright}
	_, ebg, efg := halfBag.FitTrueColor(halfEdge, termBG, true)
	if ebg != color.Default {
		t.Fatalf("preserveDefaultBG (halfBag) bg = %v, want color.Default", ebg)
	}
	if efg == color.Default {
		t.Fatalf("preserveDefaultBG fg must never be color.Default")
	}

	// 4. Uniform cell selects space.
	var flat [8][3]float64
	for k := range 8 {
		flat[k] = [3]float64{0.3, 0.5, 0.7}
	}
	fch, _, _ := DefaultASCIIFitBag.FitTrueColor(flat, RGB{}, false)
	if fch != " " {
		t.Fatalf("uniform cell ch = %q, want space", fch)
	}
}

func TestMosaicSetFitting(t *testing.T) {
	if len(DefaultMosaicSet.Symbols) < 120 {
		t.Fatalf("DefaultMosaicSet has %d symbols, expected >= 120", len(DefaultMosaicSet.Symbols))
	}

	// 1. Diagonal wedge: lower-left triangle filled bright, upper-right dark.
	// Must select a smooth diagonal wedge (U+1FB3C..U+1FB6F), not a boxy quadrant.
	var diag [64][3]float64
	termBG := RGB{0x12, 0x12, 0x18}
	bgLin := ColorLinearRGB(color.Default, termBG)
	fgLin := [3]float64{0.9, 0.5, 0.1}
	for py := range 8 {
		y := (float64(py) + 0.5) / 8.0
		for px := range 8 {
			x := (float64(px) + 0.5) / 8.0
			if y >= 1.0/3.0+(2.0/3.0)*x {
				diag[py*8+px] = fgLin
			} else {
				diag[py*8+px] = bgLin
			}
		}
	}
	ch, bg, fg := DefaultMosaicSet.FitMosaicTrueColor(diag, termBG, true)
	r := []rune(ch)[0]
	if r < 0x1fb3c || r > 0x1fb6f {
		t.Fatalf("diagonal wedge FitMosaicTrueColor = %q (U+%04X), want smooth wedge U+1FB3C..U+1FB6F", ch, r)
	}
	if bg != color.Default {
		t.Fatalf("diagonal wedge bg = %v, want color.Default", bg)
	}
	if fg == color.Default {
		t.Fatalf("diagonal wedge fg must never be color.Default")
	}

	// 2. Indexed FitMosaicColor keeps color.Default strictly out of fg.
	pairs := []ColorPair{{BG: color.Default, FG: color.PaletteColor(208)}}
	ich, ibg, ifg := DefaultMosaicSet.FitMosaicColor(diag, pairs, termBG)
	if ich == " " || ibg != color.Default || ifg != color.PaletteColor(208) {
		t.Fatalf("indexed FitMosaicColor = (%q, bg=%v, fg=%v), want wedge with (Default, 208)", ich, ibg, ifg)
	}

	// 3. Monochrome FitMosaicMono matches exact bitmaps (empty, full, top half).
	if m := DefaultMosaicSet.FitMosaicMono(0); m != " " {
		t.Fatalf("mono empty = %q, want space", m)
	}
	if m := DefaultMosaicSet.FitMosaicMono(^uint64(0)); m != "█" {
		t.Fatalf("mono full = %q, want █", m)
	}
	if m := DefaultMosaicSet.FitMosaicMono(0xffffffff00000000); m != "▀" {
		t.Fatalf("mono top half = %q, want ▀", m)
	}
}

func TestDefaultASCII8x8Set(t *testing.T) {
	if len(DefaultASCII8x8Set.Symbols) != len(DefaultASCIIFitChars) {
		t.Fatalf("DefaultASCII8x8Set has %d symbols, want %d", len(DefaultASCII8x8Set.Symbols), len(DefaultASCIIFitChars))
	}
	seen := make(map[uint64]string, len(DefaultASCII8x8Set.Symbols))
	for _, sym := range DefaultASCII8x8Set.Symbols {
		if len(sym.Ch) != 1 || sym.Ch[0] < 0x20 || sym.Ch[0] > 0x7e {
			t.Fatalf("non-printable-ASCII symbol %q in DefaultASCII8x8Set", sym.Ch)
		}
		if prev, ok := seen[sym.Bits]; ok {
			t.Fatalf("duplicate 8x8 bitmap between %q and %q", prev, sym.Ch)
		}
		seen[sym.Bits] = sym.Ch
	}
	// Pure ASCII mode must never emit the full-block Unicode glyph.
	if m := DefaultASCII8x8Set.FitMosaicMono(^uint64(0)); m != "@" {
		t.Fatalf("DefaultASCII8x8Set mono full = %q, want @", m)
	}
	if m := DefaultASCII8x8Set.FitMosaicMono(0); m != " " {
		t.Fatalf("DefaultASCII8x8Set mono empty = %q, want space", m)
	}
}
