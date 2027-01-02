// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"math"
	"testing"

	"github.com/gdamore/tcell/v3/color"
)

func TestOklabRoundTrip(t *testing.T) {
	cases := []rgbStop{
		{0, 0, 0},
		{255, 255, 255},
		{255, 0, 0},
		{0, 255, 0},
		{0, 0, 255},
		{68, 1, 84},     // Viridis dark
		{253, 231, 37},  // Viridis bright
		{188, 55, 84},   // Inferno mid
		{248, 149, 64},  // Plasma warm
		{128, 128, 128}, // neutral gray
	}
	for _, c := range cases {
		r, g, b := oklabToRGB(rgbToOklab(c.r, c.g, c.b))
		if absInt32(r-int32(c.r)) > 1 || absInt32(g-int32(c.g)) > 1 || absInt32(b-int32(c.b)) > 1 {
			t.Errorf("round-trip %v -> (%d,%d,%d)", c, r, g, b)
		}
	}
}

func TestOklabInterpolationLightnessMidpoint(t *testing.T) {
	stops := []rgbStop{{0, 0, 0}, {255, 255, 255}}
	r, g, b := sampleOklabValues(stops, 0.5)
	mid := rgbToOklab(uint8(r), uint8(g), uint8(b))
	if math.Abs(mid.L-0.5) > 0.02 {
		t.Fatalf("Oklab midpoint of black->white has L=%.3f (rgb=%d,%d,%d), want ~0.5", mid.L, r, g, b)
	}
	// Endpoint preservation.
	r0, g0, b0 := sampleOklabValues(stops, 0)
	if r0 != 0 || g0 != 0 || b0 != 0 {
		t.Fatalf("t=0 got (%d,%d,%d), want (0,0,0)", r0, g0, b0)
	}
	r1, g1, b1 := sampleOklabValues(stops, 1)
	if r1 != 255 || g1 != 255 || b1 != 255 {
		t.Fatalf("t=1 got (%d,%d,%d), want (255,255,255)", r1, g1, b1)
	}
}

func TestPlateauOklabInterpolation(t *testing.T) {
	stops := []rgbStop{{0, 0, 0}, {255, 255, 255}}
	// Inside the flat plateau of stop 0 (t=0.1, width=2.8 -> sub=0.56 < 1.8).
	r, g, b := samplePlateauOklabValues(stops, wideStopWidth, 0.1)
	if r != 0 || g != 0 || b != 0 {
		t.Fatalf("plateau interior got (%d,%d,%d), want (0,0,0)", r, g, b)
	}
	// Halfway through the transition band (sub = 1.8 + 0.5 = 2.3 -> frac = 2.3 / 2.8).
	frac := 2.3 / wideStopWidth
	r, g, b = samplePlateauOklabValues(stops, wideStopWidth, frac/2.0)
	mid := rgbToOklab(uint8(r), uint8(g), uint8(b))
	if math.Abs(mid.L-0.5) > 0.02 {
		t.Fatalf("plateau transition midpoint has L=%.3f, want ~0.5", mid.L)
	}
	// Monotonic plateau must stay at the final stop instead of wrapping back to stop 0.
	r, g, b = samplePlateauOklabMonotonic(stops, wideStopWidth, 0.99)
	if r != 255 || g != 255 || b != 255 {
		t.Fatalf("monotonic plateau end got (%d,%d,%d), want (255,255,255)", r, g, b)
	}
}

func absInt32(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}

func TestDualFreqSeparatesLuminanceAndInterior(t *testing.T) {
	pal := At(IndexByName("Viridis"))
	bg := RGB{}

	// Interior always returns color.Default.
	if got := pal.ColorForSmoothDualFreq(-1, 0, 0, 1, 10, 1.0, false, ModeTrueColor, SchemeDark); got != color.Default {
		t.Fatalf("in-set dual-freq = %v, want Default", got)
	}
	if got := pal.ColorForSmoothDualFreqQuincunx(-1, [4]float32{-1, -1, -1, -1}, 0, 0, 1, 10, 1.0, false, bg, SchemeDark); got != color.Default {
		t.Fatalf("all-in-set dual-freq SS = %v, want Default", got)
	}

	// Half a cycle apart in fast phase (tFast=0 peak vs tFast=0.5 trough) should produce a
	// clear Oklab lightness swing while staying within the palette's hue family.
	sPeak := float32(math.Exp2(2.0/LogColorFreq) - 1.0)
	sTrough := float32(math.Exp2(2.5/LogColorFreq) - 1.0)
	// Place both samples near the bright peak of Viridis (tSlow*0.5 ~ 0.5 -> tSlow ~ 1.0).
	lo := math.Log2(float64(sPeak)+1.0) - 10.0
	hi := math.Log2(float64(sPeak)+1.0) + 0.01
	c0 := pal.ColorForSmoothDualFreq(sTrough, 0, 0, lo, hi, 1.0, false, ModeTrueColor, SchemeDark)
	c1 := pal.ColorForSmoothDualFreq(sPeak, 0, 0, lo, hi, 1.0, false, ModeTrueColor, SchemeDark)
	r0, g0, b0 := c0.RGB()
	r1, g1, b1 := c1.RGB()
	l0 := rgbToOklab(uint8(r0), uint8(g0), uint8(b0)).L
	l1 := rgbToOklab(uint8(r1), uint8(g1), uint8(b1)).L
	if l1-l0 < 0.40 {
		t.Fatalf("expected wide HF lightness swing: trough L=%.3f, peak L=%.3f", l0, l1)
	}
	// Mode256 quantizes dual-freq output to xterm-256 while preserving trough vs peak contrast.
	c256Trough := pal.ColorForSmoothDualFreq(sTrough, 0, 0, lo, hi, 1.0, false, Mode256, SchemeDark)
	c256Peak := pal.ColorForSmoothDualFreq(sPeak, 0, 0, lo, hi, 1.0, false, Mode256, SchemeDark)
	if c256Trough.IsRGB() || c256Peak.IsRGB() {
		t.Fatalf("Mode256 dual-freq must return xterm-256 palette colors, got %v / %v", c256Trough, c256Peak)
	}
	if c256Trough == c256Peak {
		t.Fatalf("expected Mode256 dual-freq trough and peak to map to distinct colors, both got %v", c256Peak)
	}
	// Outer dark stop {0, 0, 4} of Inferno should stay dark, never lift into ice blue.
	inf := At(IndexByName("Inferno"))
	cDark := inf.ColorForSmoothDualFreq(sPeak, 0, 0, math.Log2(float64(sPeak)+1.0), math.Log2(float64(sPeak)+1.0)+10.0, 1.0, false, ModeTrueColor, SchemeDark)
	dr, dg, db := cDark.RGB()
	if dr > 20 || dg > 20 || db > 20 {
		t.Fatalf("dark Inferno outer stop lifted to (%d,%d,%d), expected near-black", dr, dg, db)
	}
	// Asymmetric palettes (e.g. Toxic) must keep their full [0, 1) range so
	// hues in the second half (cyan) remain reachable.
	tox := At(IndexByName("Toxic"))
	if tox.symmetricStops {
		t.Fatalf("Toxic should not be classified as symmetric")
	}
	gray := At(IndexByName("Grayscale"))
	if !pal.symmetricStops || !inf.symmetricStops || !gray.symmetricStops {
		t.Fatalf("Viridis, Inferno, and Grayscale should be classified as symmetric")
	}
	// Opaque-interior monotonic palettes (e.g. GameBoy) preserve their interior color.
	gb := At(IndexByName("GameBoy"))
	wantGB := gb.InteriorColor(ModeTrueColor, SchemeDark)
	if got := gb.ColorForSmoothDualFreq(-1, 0, 0, 1, 10, 1.0, false, ModeTrueColor, SchemeDark); got != wantGB {
		t.Fatalf("GameBoy in-set dual-freq = %v, want %v", got, wantGB)
	}
	if got := gb.ColorForSmoothDualFreqQuincunx(-1, [4]float32{-1, -1, -1, -1}, 0, 0, 1, 10, 1.0, false, bg, SchemeDark); got != wantGB {
		t.Fatalf("GameBoy all-in-set dual-freq SS = %v, want %v", got, wantGB)
	}
}

func TestDualFreqBrightBiasedWavePreservesWhiteHighlights(t *testing.T) {
	cga := At(IndexByName("CGA")).WithSmoothDiscrete(true)

	// Sample 100 phases across a full HF cycle at the white end of CGA.
	const steps = 100
	baseLog := 2.0 / LogColorFreq
	lo := baseLog - 10.0
	hi := baseLog + 1.0/LogColorFreq
	var sumL float64
	for k := range steps {
		phase := float64(k) / float64(steps)
		s := float32(math.Exp2(baseLog+phase/LogColorFreq) - 1.0)
		c := cga.ColorForSmoothDualFreq(s, 0, 0, lo, hi, 1.0, false, ModeTrueColor, SchemeDark)
		r, g, b := c.RGB()
		sumL += rgbToOklab(uint8(r), uint8(g), uint8(b)).L
	}
	meanL := sumL / float64(steps)
	if meanL < 0.78 {
		t.Fatalf("expected bright-biased HF wave to average L>=0.78 on white, got %.3f", meanL)
	}
}

func TestSmoothDiscreteDualFreqAndSwatchDoNotWrapToBlack(t *testing.T) {
	cga := At(IndexByName("CGA")).WithSmoothDiscrete(true)

	// At tSlow -> 1.0 (HF peak), CGA + Smooth + Dual-freq must end on white,
	// not wrap back to stops[0] (black).
	sPeak := float32(math.Exp2(2.0/LogColorFreq) - 1.0)
	lo := math.Log2(float64(sPeak)+1.0) - 10.0
	hi := math.Log2(float64(sPeak) + 1.0)
	cEnd := cga.ColorForSmoothDualFreq(sPeak, 0, 0, lo, hi, 1.0, false, ModeTrueColor, SchemeDark)
	r, g, b := cEnd.RGB()
	if r < 240 || g < 240 || b < 240 {
		t.Fatalf("CGA Smooth+DualFreq at tSlow=1.0 got (%d,%d,%d), want near-white (no wrap-back to black)", r, g, b)
	}

	// SwatchColor at the right edge (t=0.98) must also end on white.
	sw := cga.SwatchColor(0.98, ModeTrueColor, SchemeDark)
	sr, sg, sb := sw.RGB()
	if sr < 240 || sg < 240 || sb < 240 {
		t.Fatalf("CGA Smooth SwatchColor(0.98) got (%d,%d,%d), want near-white", sr, sg, sb)
	}
}

func TestDualFreqMode16BrightDimPairs(t *testing.T) {
	cga := At(IndexByName("CGA"))
	if got := cga.ColorForSmoothDualFreq(-1, 0, 0, 1, 10, 1.0, false, Mode16, SchemeDark); got != color.Default {
		t.Fatalf("CGA Mode16 in-set = %v, want Default", got)
	}
	sPeak := float32(math.Exp2(2.0/LogColorFreq) - 1.0)
	sTrough := float32(math.Exp2(2.5/LogColorFreq) - 1.0)
	// Place sample at the white end of CGA (tSlow ~ 0.95).
	lo := math.Log2(float64(sPeak)+1.0) - 10.0
	hi := math.Log2(float64(sPeak)+1.0) + 0.01
	if got := cga.ColorForSmoothDualFreq(sPeak, 0, 0, lo, hi, 1.0, false, Mode16, SchemeDark); got != color.White {
		t.Fatalf("CGA Mode16 white peak = %v, want White", got)
	}
	if got := cga.ColorForSmoothDualFreq(sTrough, 0, 0, lo, hi, 1.0, false, Mode16, SchemeDark); got != color.Gray {
		t.Fatalf("CGA Mode16 white trough = %v, want Gray", got)
	}
	// Place both peak and trough in the Aqua band (tSlow ~ 0.35).
	midLog := math.Log2(float64(sPeak) + 1.0)
	loAqua := midLog - 35.0
	hiAqua := midLog + 65.0
	if got := cga.ColorForSmoothDualFreq(sPeak, 0, 0, loAqua, hiAqua, 1.0, false, Mode16, SchemeDark); got != color.Aqua {
		t.Fatalf("CGA Mode16 aqua peak = %v, want Aqua", got)
	}
	if got := cga.ColorForSmoothDualFreq(sTrough, 0, 0, loAqua, hiAqua, 1.0, false, Mode16, SchemeDark); got != color.Teal {
		t.Fatalf("CGA Mode16 aqua trough = %v, want Teal", got)
	}
}
