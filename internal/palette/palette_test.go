// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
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
			if got := pal.ColorForSmooth(-1.0, mode, DefaultColorScale); got != color.Black {
				t.Fatalf("palette %s (%s): converged color = %v, want Black", pal.Name, mode, got)
			}
			c := pal.ColorForSmooth(12.5, mode, DefaultColorScale)
			if c == color.Default {
				t.Fatalf("palette %s (%s): unexpected default color for escaped point", pal.Name, mode)
			}
		}
	}

	if idx, ok := FindIndex("sunset"); !ok || At(idx).Name != "Sunset" {
		t.Fatalf("FindIndex('sunset') = (%d, %v)", idx, ok)
	}

	// Verify 16-color terminals default to Ocean, 256/truecolor default to Aurora.
	if DefaultIndexForMode(Mode16) != IndexByName("Ocean") {
		t.Fatalf("expected Mode16 default palette Ocean")
	}
	if DefaultIndexForMode(ModeTrueColor) != IndexByName("Aurora") {
		t.Fatalf("expected ModeTrueColor default palette Aurora")
	}

	// ParseColorMode override check.
	c16 := ParseColorMode("16", TerminalCaps{Colors: 1 << 24, ColorMode: ModeTrueColor})
	if c16.ColorMode != Mode16 || c16.Colors != 16 {
		t.Fatalf("ParseColorMode('16') = %+v", c16)
	}

	// RGB averaging of mixed converged + escaped sub-samples produces a blended intermediate color.
	mixed := [4]float32{-1.0, -1.0, 10.0, 10.0}
	cMixed := At(0).ColorForSmoothSS(mixed, DefaultColorScale)
	cFull := At(0).ColorForSmooth(10.0, ModeTrueColor, DefaultColorScale)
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
	full := pal.ColorForSmoothShaded(10, 1, ModeTrueColor, DefaultColorScale)
	dim := pal.ColorForSmoothShaded(10, 0.5, ModeTrueColor, DefaultColorScale)
	fr, fg, fb := full.RGB()
	dr, dg, db := dim.RGB()
	if dr > fr || dg > fg || db > fb || dr+dg+db >= fr+fg+fb {
		t.Fatalf("shaded truecolor %v should be darker than %v", dim, full)
	}
	// Indexed modes cannot dim, so heavily shaded pixels go black.
	if got := pal.ColorForSmoothShaded(10, EdgeShadeFloor, Mode256, DefaultColorScale); got != color.Black {
		t.Fatalf("256-color near-boundary pixel = %v, want Black", got)
	}
	if got := pal.ColorForSmoothShaded(10, 1, Mode256, DefaultColorScale); got != pal.ColorForSmooth(10, Mode256, DefaultColorScale) {
		t.Fatalf("unshaded 256-color pixel changed: %v", got)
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
}
