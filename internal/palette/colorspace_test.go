// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"math"
	"testing"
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
}

func absInt32(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}
