// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"testing"

	"github.com/gdamore/tcell/v3/color"
)

func TestPalettesAcrossColorModes(t *testing.T) {
	modes := []ColorMode{Mode16, Mode256, ModeTrueColor}
	for i := range Count() {
		pal := At(i)
		for _, mode := range modes {
			if got := pal.ColorForSmoothShaded(-1.0, 1.0, mode, DefaultColorScale, RGB{}); got != color.Default {
				t.Fatalf("palette %s (%s): converged color = %v, want Default", pal.Name, mode, got)
			}
			c := pal.ColorForSmoothShaded(12.5, 1.0, mode, DefaultColorScale, RGB{})
			if c == color.Default {
				t.Fatalf("palette %s (%s): unexpected default color for escaped point", pal.Name, mode)
			}
		}
	}

	if idx, ok := FindIndex("sunset"); !ok || At(idx).Name != "Sunset" {
		t.Fatalf("FindIndex('sunset') = (%d, %v)", idx, ok)
	}

	// Verify 16-color terminals default to ANSI16, 256/truecolor default to Sunset.
	if DefaultIndexForMode(Mode16) != IndexByName("ANSI16") {
		t.Fatalf("expected Mode16 default palette ANSI16")
	}
	if DefaultIndexForMode(ModeTrueColor) != IndexByName("Sunset") {
		t.Fatalf("expected ModeTrueColor default palette Sunset")
	}

	// Verify WithSmoothDiscrete widens non-monotonic discrete palettes and respects light scheme.
	nord := At(IndexByName("Nord"))
	if !nord.IsDiscrete() {
		t.Fatalf("expected Nord to be discrete by default")
	}
	nordWide := nord.WithSmoothDiscrete(true)
	if nordWide.IsDiscrete() {
		t.Fatalf("expected Nord with SmoothDiscrete to report IsDiscrete()=false")
	}
	darkC := nordWide.WithScheme(SchemeDark).ColorForSmoothShaded(0.5, 1.0, ModeTrueColor, DefaultColorScale, RGB{})
	lightC := nordWide.WithScheme(SchemeLight).ColorForSmoothShaded(0.5, 1.0, ModeTrueColor, DefaultColorScale, RGB{})
	if darkC == lightC {
		t.Fatalf("expected Nord wide-stop dark and light schemes to differ, both got %v", darkC)
	}
	// Monotonic discrete palettes stay discrete even when SmoothDiscrete is toggled on.
	if !At(IndexByName("GameBoy")).WithSmoothDiscrete(true).IsDiscrete() {
		t.Fatalf("expected GameBoy to stay discrete when SmoothDiscrete is enabled")
	}

	// RandomIndexForMode keeps Mode16 on ANSI16 and excludes Grayscale otherwise.
	for range 50 {
		if got := RandomIndexForMode(Mode16); got != IndexByName("ANSI16") {
			t.Fatalf("RandomIndexForMode(Mode16) = %s, want ANSI16", At(got).Name)
		}
		if got := RandomIndexForMode(ModeTrueColor); At(got).Name == "Grayscale" {
			t.Fatalf("RandomIndexForMode(ModeTrueColor) unexpectedly picked Grayscale")
		}
		if got := RandomIndexForMode(Mode256); At(got).Name == "Grayscale" {
			t.Fatalf("RandomIndexForMode(Mode256) unexpectedly picked Grayscale")
		}
	}

	// ParseColorMode override check.
	c16 := ParseColorMode("16", TerminalCaps{Colors: 1 << 24, ColorMode: ModeTrueColor})
	if c16.ColorMode != Mode16 || c16.Colors != 16 {
		t.Fatalf("ParseColorMode('16') = %+v", c16)
	}
	for _, alias := range []string{"mono", "none", "off", "0", "1", "2"} {
		cm := ParseColorMode(alias, TerminalCaps{Colors: 1 << 24, ColorMode: ModeTrueColor})
		if cm.ColorMode != ModeMono || cm.Colors != 1 {
			t.Fatalf("ParseColorMode(%q) = %+v, want ModeMono", alias, cm)
		}
	}

	// RGB averaging of mixed converged + escaped sub-samples produces a blended intermediate color.
	mixed := [4]float32{-1.0, -1.0, 10.0, 10.0}
	ones := [4]float64{1, 1, 1, 1}
	cMixed := At(0).ColorForSmoothQuincunx(10.0, 1.0, mixed, ones, DefaultColorScale, RGB{})
	cFull := At(0).ColorForSmoothShaded(10.0, 1.0, ModeTrueColor, DefaultColorScale, RGB{})
	if cMixed == color.Black || cMixed == cFull {
		t.Fatalf("expected blended intermediate RGB color, got %v (full=%v)", cMixed, cFull)
	}
}

func TestEdgeShade(t *testing.T) {
	if got := EdgeShade(0); got != EdgeShadeFloor {
		t.Fatalf("EdgeShade(0) = %v, want floor %v", got, EdgeShadeFloor)
	}
	if got := EdgeShade(EdgeShadeWidthPx); got != 1 {
		t.Fatalf("EdgeShade(width) = %v, want 1", got)
	}
	if a, b := EdgeShade(0.1), EdgeShade(0.3); !(a < b) {
		t.Fatalf("EdgeShade should increase with distance: %v >= %v", a, b)
	}

	pal := At(0)
	full := pal.ColorForSmoothShaded(10, 1, ModeTrueColor, DefaultColorScale, RGB{})
	dim := pal.ColorForSmoothShaded(10, 0.5, ModeTrueColor, DefaultColorScale, RGB{})
	fr, fg, fb := full.RGB()
	dr, dg, db := dim.RGB()
	if dr > fr || dg > fg || db > fb || dr+dg+db >= fr+fg+fb {
		t.Fatalf("shaded truecolor %v should be darker than %v", dim, full)
	}
	// Undithered indexed modes keep their palette stop at EdgeShadeFloor so dense
	// deep-zoom filaments stay visible instead of erasing to color.Default.
	if got := pal.ColorForSmoothShaded(10, EdgeShadeFloor, Mode256, DefaultColorScale, RGB{}); got != pal.ColorForSmoothShaded(10, 1.0, Mode256, DefaultColorScale, RGB{}) {
		t.Fatalf("256-color near-boundary pixel = %v, want palette stop %v", got, pal.ColorForSmoothShaded(10, 1.0, Mode256, DefaultColorScale, RGB{}))
	}
	if got := pal.ColorForSmoothShaded(10, 1, Mode256, DefaultColorScale, RGB{}); got != pal.ColorForSmoothShaded(10, 1.0, Mode256, DefaultColorScale, RGB{}) {
		t.Fatalf("unshaded 256-color pixel changed: %v", got)
	}
}

func TestParseHexColor(t *testing.T) {
	cases := map[string]RGB{
		"282828":  {0x28, 0x28, 0x28},
		"#1e1E2e": {0x1e, 0x1e, 0x2e},
		"#abc":    {0xaa, 0xbb, 0xcc},
	}
	for in, want := range cases {
		got, err := ParseHexColor(in)
		if err != nil || got != want {
			t.Fatalf("ParseHexColor(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "12345", "zzzzzz", "#1234567"} {
		if _, err := ParseHexColor(bad); err == nil {
			t.Fatalf("ParseHexColor(%q) expected error", bad)
		}
	}
}

func TestEdgeBlendTowardBackground(t *testing.T) {
	pal := At(0)
	bg := RGB{0x28, 0x28, 0x28}

	// Shade 0 lands exactly on the background color; shade 1 is unchanged.
	if got := pal.ColorForSmoothShaded(10, 0, ModeTrueColor, DefaultColorScale, bg); got != color.NewRGBColor(bg.R, bg.G, bg.B) {
		t.Fatalf("shade 0 = %v, want bg %+v", got, bg)
	}
	if a, b := pal.ColorForSmoothShaded(10, 1, ModeTrueColor, DefaultColorScale, bg), pal.ColorForSmoothShaded(10, 1.0, ModeTrueColor, DefaultColorScale, RGB{}); a != b {
		t.Fatalf("shade 1 changed with bg: %v vs %v", a, b)
	}
	// Interior stays color.Default so it follows the terminal theme on both dark and light backgrounds.
	if got := pal.ColorForSmoothShaded(-1, 1, ModeTrueColor, DefaultColorScale, bg); got != color.Default {
		t.Fatalf("in-set with bg = %v, want Default", got)
	}

	// Supersampled: all in-set -> color.Default; mixed blends toward bg, not black.
	if got := pal.ColorForSmoothQuincunx(-1, 1, [4]float32{-1, -1, -1, -1}, [4]float64{1, 1, 1, 1}, DefaultColorScale, bg); got != color.Default {
		t.Fatalf("all-in-set SS = %v, want Default", got)
	}
	mixed := [4]float32{-1, -1, 10, 10}
	ones := [4]float64{1, 1, 1, 1}
	withBG := pal.ColorForSmoothQuincunx(10, 1, mixed, ones, DefaultColorScale, bg)
	noBG := pal.ColorForSmoothQuincunx(10, 1, mixed, ones, DefaultColorScale, RGB{})
	br, bgc, bb := withBG.RGB()
	nr, ng, nb := noBG.RGB()
	if br+bgc+bb <= nr+ng+nb {
		t.Fatalf("mixed SS with grey bg %v should be lighter than black-blended %v", withBG, noBG)
	}
}

func TestHSVInterpolationShortestArcAndZoomDamping(t *testing.T) {
	// Interpolating from 350 deg (red-pink) to 20 deg (orange) should cross 0 deg (red),
	// not wrap the long way through green/blue.
	stops := []hsvStop{{350, 1.0, 1.0}, {20, 1.0, 1.0}}
	r, g, b := sampleHSVValues(stops, 0.5)
	if r < 240 || g > 40 || b > 40 {
		t.Fatalf("HSV midpoint (350->20) = (%d,%d,%d), expected bright red near (255,0,0)", r, g, b)
	}

	// Zoom-depth color damping decreases gently as zoom gets deeper.
	s0 := EffectiveColorScale(3.0, 2.0, 1.0)
	sDeep := EffectiveColorScale(1e-12, 1e-12, 1.0)
	if !(sDeep < s0 && sDeep > 0.3) {
		t.Fatalf("expected gentle zoom-depth damping: default=%v, deep=%v", s0, sDeep)
	}

	// AutoColorScaleForSpread leaves wide spreads at 1.0x and boosts narrow deep spreads.
	if got := AutoColorScaleForSpread(3.0, 2.0, 5.0); got != 1.0 {
		t.Fatalf("wide spread auto scale = %v, want 1.0", got)
	}
	if got := AutoColorScaleForSpread(1e-10, 1e-10, 0.85); !(got > 4.0 && got <= maxAutoColorScale) {
		t.Fatalf("narrow deep spread auto scale = %v, want in (4, %v]", got, maxAutoColorScale)
	}
	// Very deep narrow basins should boost beyond 10x so they don't wash out.
	if got := AutoColorScaleForSpread(1e-18, 1e-18, 0.25); !(got > 15.0 && got <= maxAutoColorScale) {
		t.Fatalf("ultra-deep narrow spread auto scale = %v, want in (15, %v]", got, maxAutoColorScale)
	}
}

func TestANSI16UsesAllColors(t *testing.T) {
	pal := At(IndexByName("ANSI16"))
	if pal.Name != "ANSI16" {
		t.Fatalf("expected ANSI16 palette, got %s", pal.Name)
	}
	seen := make(map[color.Color]bool, len(pal.ramp16))
	for _, c := range pal.ramp16 {
		if c == color.Black {
			t.Fatalf("ANSI16 ramp16 should reserve Black for interior/edge shading")
		}
		if seen[c] {
			t.Fatalf("ANSI16 ramp16 contains duplicate color %v", c)
		}
		seen[c] = true
	}
	if len(seen) != 15 {
		t.Fatalf("ANSI16 ramp16 has %d unique non-black colors, want 15", len(seen))
	}
}

func TestGeneratedRamp256(t *testing.T) {
	for i := range Count() {
		p := At(i)
		if !p.IsDiscrete() && len(p.ramp256) < 15 {
			t.Fatalf("palette %s: ramp256 too short (%d)", p.Name, len(p.ramp256))
		}
		if p.Name == "ANSI16" {
			continue
		}
		for j := range p.ramp256 {
			next := p.ramp256[(j+1)%len(p.ramp256)]
			if p.ramp256[j] == next {
				t.Fatalf("palette %s: duplicate adjacent ramp256 entry %d at %d", p.Name, next, j)
			}
		}
		t.Logf("%-10s ramp256 len=%d", p.Name, len(p.ramp256))
	}
}
