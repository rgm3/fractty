// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package glyph

import (
	"testing"

	"github.com/gdamore/tcell/v3/color"
	"github.com/rgm3/fractty/internal/palette"
)

func TestGlyphBagFitMonoAndColor(t *testing.T) {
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
	redL := palette.ColorLinearRGB(color.Red, palette.RGB{})
	yelL := palette.ColorLinearRGB(color.Yellow, palette.RGB{})
	var midTarget [8][3]float64
	for k := range 8 {
		midTarget[k] = [3]float64{
			redL[0] + (yelL[0]-redL[0])*0.22,
			redL[1] + (yelL[1]-redL[1])*0.22,
			redL[2] + (yelL[2]-redL[2])*0.22,
		}
	}
	ch, bg, fg := mixBag.FitColor(midTarget, []ColorPair{{BG: color.Red, FG: color.Yellow}}, palette.RGB{})
	if ch == " " || bg != color.Red || fg != color.Yellow {
		t.Fatalf("FitColor smooth red->yellow 22%% = (%q, bg=%v, fg=%v), want non-space fg=Yellow on bg=Red", ch, bg, fg)
	}
	// Never put color.Default in fg.
	var edgeTarget [8][3]float64
	for k := range 4 {
		edgeTarget[k] = palette.ColorLinearRGB(color.Default, palette.RGB{})
	}
	for k := 4; k < 8; k++ {
		edgeTarget[k] = yelL
	}
	_, _, edgeFG := mixBag.FitColor(edgeTarget, []ColorPair{{BG: color.Yellow, FG: color.Default}}, palette.RGB{})
	if edgeFG == color.Default {
		t.Fatalf("FitColor placed color.Default in fg")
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
	ch, bg, fg := halfBag.FitTrueColor(target, palette.RGB{}, false)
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
	_, gbg, gfg := DefaultASCIIFitBag.FitTrueColor(grad, palette.RGB{}, false)
	loSRGB, hiSRGB := linToSRGB(0.20), linToSRGB(0.25)
	for name, c := range map[string]color.Color{"bg": gbg, "fg": gfg} {
		r, g, b := c.RGB()
		if r < loSRGB || r > hiSRGB || g < loSRGB || g > hiSRGB || b < loSRGB || b > hiSRGB {
			t.Fatalf("gentle gradient %s=(%d,%d,%d) outside [%d,%d]", name, r, g, b, loSRGB, hiSRGB)
		}
	}

	// 3. preserveDefaultBG keeps color.Default on bg (and never on fg) when optimal bg matches termBG.
	termBG := palette.RGB{R: 0x18, G: 0x18, B: 0x20}
	bgLin := palette.ColorLinearRGB(color.Default, termBG)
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
	fch, _, _ := DefaultASCIIFitBag.FitTrueColor(flat, palette.RGB{}, false)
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
	termBG := palette.RGB{R: 0x12, G: 0x12, B: 0x18}
	bgLin := palette.ColorLinearRGB(color.Default, termBG)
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

	// 2b. FitMosaicColorPolarity keeps darker stop in bg when bgPolarity < 0
	// and lighter stop in bg when bgPolarity > 0.
	darkStop := color.NewRGBColor(15, 56, 15)
	brightStop := color.NewRGBColor(155, 188, 15)
	gbPairs := []ColorPair{{BG: brightStop, FG: darkStop}}
	var mostlyBright [64][3]float64
	brightL := palette.ColorLinearRGB(brightStop, termBG)
	darkL := palette.ColorLinearRGB(darkStop, termBG)
	for i := range 64 {
		if i < 52 {
			mostlyBright[i] = brightL
		} else {
			mostlyBright[i] = darkL
		}
	}
	_, pbg, pfg := DefaultASCII8x8Set.FitMosaicColorPolarity(mostlyBright, gbPairs, termBG, -1)
	if pbg != darkStop || pfg != brightStop {
		t.Fatalf("bgPolarity=-1: got bg=%v fg=%v, want dark bg / bright fg", pbg, pfg)
	}
	_, lbg, lfg := DefaultASCII8x8Set.FitMosaicColorPolarity(mostlyBright, gbPairs, termBG, 1)
	if lbg != brightStop || lfg != darkStop {
		t.Fatalf("bgPolarity=+1: got bg=%v fg=%v, want bright bg / dark fg", lbg, lfg)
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

func TestDefaultLineSet(t *testing.T) {
	if len(DefaultLineSet.Symbols) < 40 {
		t.Fatalf("DefaultLineSet has %d symbols, want >= 40", len(DefaultLineSet.Symbols))
	}
	seen := make(map[uint64]string, len(DefaultLineSet.Symbols))
	for _, sym := range DefaultLineSet.Symbols {
		if prev, ok := seen[sym.Bits]; ok {
			t.Fatalf("duplicate 8x8 bitmap between %q and %q", prev, sym.Ch)
		}
		seen[sym.Bits] = sym.Ch
	}
	if m := DefaultLineSet.FitMosaicMono(0); m != " " {
		t.Fatalf("DefaultLineSet mono empty = %q, want space", m)
	}
	if m := DefaultLineSet.FitMosaicMono(^uint64(0)); m == "█" {
		t.Fatalf("DefaultLineSet must not emit full block in mono")
	}
	// Exact diagonal slash.
	var slash uint64
	for i := range 8 {
		slash |= mosaicBit(7-i, i)
	}
	if m := DefaultLineSet.FitMosaicMono(slash); m != "╱" {
		t.Fatalf("DefaultLineSet slash = %q, want ╱", m)
	}
}
