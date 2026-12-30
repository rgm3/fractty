// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"testing"

	"github.com/gdamore/tcell/v3/color"
)

func TestColorSchemeFromRGB(t *testing.T) {
	if got := SchemeFromRGB(RGB{R: 0xfd, G: 0xf6, B: 0xe3}); got != SchemeLight {
		t.Fatalf("Solarized Light bg: got %v, want light", got)
	}
	if got := SchemeFromRGB(RGB{R: 0x00, G: 0x2b, B: 0x36}); got != SchemeDark {
		t.Fatalf("Solarized Dark bg: got %v, want dark", got)
	}
	if got := SchemeFromRGB(RGB{R: 0x00, G: 0x00, B: 0x00}); got != SchemeDark {
		t.Fatalf("black bg: got %v, want dark", got)
	}
	if SchemeUnknown.String() != "unknown" || SchemeDark.String() != "dark" || SchemeLight.String() != "light" {
		t.Fatalf("unexpected ColorScheme strings")
	}
}

func TestDiscreteSchemeAdaptation(t *testing.T) {
	gb := At(IndexByName("GameBoy"))

	// GameBoy uses authentic DMG stops normalized monotonically with an opaque
	// interior derived from the ramp endpoints:
	//   - Light terminals: #9bbc0f interior, #0f380f halo, outer #9bbc0f -> #0f380f
	//   - Dark terminals:  #0f380f interior, #9bbc0f halo, outer #0f380f -> #9bbc0f
	wantLightest := color.NewRGBColor(155, 188, 15)
	wantDarkest := color.NewRGBColor(15, 56, 15)
	if !gb.IsMonotonic() {
		t.Fatalf("GameBoy should be monotonic")
	}
	if c := gb.ColorForSmoothMonotonic(-1, 1.0, 0, 0, 1, 5, true, ModeTrueColor, SchemeLight); c != wantLightest {
		t.Fatalf("GameBoy light interior = %v, want %v", c, wantLightest)
	}
	if c := gb.ColorForSmoothMonotonic(1, 0.0, 0, 0, 1, 5, true, ModeTrueColor, SchemeLight); c != wantDarkest {
		t.Fatalf("GameBoy light edge = %v, want %v", c, wantDarkest)
	}
	if c := gb.ColorForSmoothMonotonic(1, 1.0, 0, 0, 1, 5, false, ModeTrueColor, SchemeLight); c != wantLightest {
		t.Fatalf("GameBoy light outer field = %v, want lightest %v", c, wantLightest)
	}
	if c := gb.ColorForSmoothMonotonic(31, 1.0, 0, 0, 1, 5, false, ModeTrueColor, SchemeLight); c != wantDarkest {
		t.Fatalf("GameBoy light bulb halo = %v, want darkest %v", c, wantDarkest)
	}
	if c := gb.ColorForSmoothMonotonic(-1, 1.0, 0, 0, 1, 5, true, ModeTrueColor, SchemeDark); c != wantDarkest {
		t.Fatalf("GameBoy dark interior = %v, want darkest %v", c, wantDarkest)
	}
	if c := gb.ColorForSmoothMonotonic(1, 0.0, 0, 0, 1, 5, true, ModeTrueColor, SchemeDark); c != wantLightest {
		t.Fatalf("GameBoy dark edge = %v, want lightest %v", c, wantLightest)
	}
	if c := gb.ColorForSmoothMonotonic(1, 1.0, 0, 0, 1, 5, false, ModeTrueColor, SchemeDark); c != wantDarkest {
		t.Fatalf("GameBoy dark outer field = %v, want darkest %v", c, wantDarkest)
	}
	if c := gb.ColorForSmoothMonotonic(31, 1.0, 0, 0, 1, 5, false, ModeTrueColor, SchemeDark); c != wantLightest {
		t.Fatalf("GameBoy dark bulb halo = %v, want lightest %v", c, wantLightest)
	}
	// Reversing flips interior, edge, and ramp polarity together.
	gbRev := gb.WithReversed(true)
	if c := gbRev.ColorForSmoothMonotonic(-1, 1.0, 0, 0, 1, 5, true, ModeTrueColor, SchemeLight); c != wantDarkest {
		t.Fatalf("GameBoy reversed light interior = %v, want darkest %v", c, wantDarkest)
	}
	if c := gbRev.ColorForSmoothMonotonic(-1, 1.0, 0, 0, 1, 5, true, ModeTrueColor, SchemeDark); c != wantLightest {
		t.Fatalf("GameBoy reversed dark interior = %v, want lightest %v", c, wantLightest)
	}
	// InteriorColor mirrors the same polarity across color modes.
	if c := gb.InteriorColor(Mode16, SchemeLight); c != color.Lime {
		t.Fatalf("GameBoy Mode16 light interior = %v, want Lime", c)
	}
	if c := gb.InteriorColor(Mode16, SchemeDark); c != color.Black {
		t.Fatalf("GameBoy Mode16 dark interior = %v, want Black", c)
	}
	if c := gb.InteriorColor(Mode256, SchemeLight); c != color.PaletteColor(148) {
		t.Fatalf("GameBoy Mode256 light interior = %v, want PaletteColor(148)", c)
	}
	if c := gb.InteriorColor(Mode256, SchemeDark); c != color.PaletteColor(22) {
		t.Fatalf("GameBoy Mode256 dark interior = %v, want PaletteColor(22)", c)
	}

	// CGA uses authentic dark-mode stops on dark terminals and its light-mode
	// variant on light terminals, with color.Default interior in both.
	cga := At(IndexByName("CGA"))
	wantCGALight := color.NewRGBColor(245, 245, 245)
	wantCGADark := color.NewRGBColor(0, 0, 0)
	if c := cga.ColorForSmoothDiscreteScheme(-1, 1.0, SchemeLight); c != color.Default {
		t.Fatalf("CGA light interior = %v, want Default", c)
	}
	if c := cga.ColorForSmoothDiscreteScheme(0.0, 1.0, SchemeLight); c != wantCGALight {
		t.Fatalf("CGA light stop 0 = %v, want %v", c, wantCGALight)
	}
	if c := cga.ColorForSmoothDiscreteScheme(0.0, 1.0, SchemeDark); c != wantCGADark {
		t.Fatalf("CGA dark stop 0 = %v, want %v", c, wantCGADark)
	}
	// Every discrete palette defines either lightStopsRGB or opaqueInterior.
	for _, name := range Names() {
		p := At(IndexByName(name))
		if !p.IsDiscrete() {
			continue
		}
		if len(p.lightStopsRGB) == 0 && !p.opaqueInterior {
			t.Fatalf("palette %q: discrete palette missing both lightStopsRGB and opaqueInterior", name)
		}
	}

	// Non-dithered monotonic mapping distributes all 4 GameBoy stops evenly
	// across [lo, hi] (so t = 0.75 reaches the top stop instead of starving it).
	if c := gb.ColorForSmoothMonotonic(15, 1.0, 0, 0, 1, 5, false, ModeTrueColor, SchemeLight); c != wantDarkest {
		t.Fatalf("GameBoy non-dithered t=0.75 light = %v, want darkest %v", c, wantDarkest)
	}
	if c := gb.ColorForSmoothMonotonic(15, 1.0, 0, 0, 1, 5, false, ModeTrueColor, SchemeDark); c != wantLightest {
		t.Fatalf("GameBoy non-dithered t=0.75 dark = %v, want lightest %v", c, wantLightest)
	}

	// Reversed discrete palettes have no discontinuity at smooth == 0.
	cgaRev := cga.WithReversed(true)
	wantCGAWhite := color.NewRGBColor(255, 255, 255)
	if c := cgaRev.ColorForSmoothDiscreteScheme(0.0, 1.0, SchemeDark); c != wantCGAWhite {
		t.Fatalf("CGA reversed smooth=0 dark = %v, want white %v", c, wantCGAWhite)
	}
	if c := cgaRev.ColorForSmoothDiscreteScheme(0.001, 1.0, SchemeDark); c != wantCGAWhite {
		t.Fatalf("CGA reversed smooth=0.001 dark = %v, want white %v", c, wantCGAWhite)
	}
	if c := cgaRev.ColorForSmoothBayerScheme(0.0, 1.0, 0, 0, ModeTrueColor, 1.0, RGB{}, SchemeDark); c != wantCGAWhite {
		t.Fatalf("CGA reversed Bayer smooth=0 dark = %v, want white %v", c, wantCGAWhite)
	}
	if c := cgaRev.ColorForSmoothShaded(0.0, 1.0, Mode16, 1.0, RGB{}); c != color.White {
		t.Fatalf("CGA reversed Mode16 smooth=0 = %v, want White", c)
	}

	// PairForSmooth honors lightStopsRGB on truecolor light terminals, and
	// PairForSmoothMonotonic matches GameBoy's monotonic dark/light endpoints.
	bgL, _, _ := cga.PairForSmooth(0.0, ModeTrueColor, 1.0, SchemeLight)
	if bgL != wantCGALight {
		t.Fatalf("CGA PairForSmooth light stop 0 = %v, want %v", bgL, wantCGALight)
	}
	gbBgL, _, _ := gb.PairForSmoothMonotonic(1, 1, 5, ModeTrueColor, SchemeLight)
	if gbBgL != wantLightest {
		t.Fatalf("GameBoy PairForSmoothMonotonic light outer = %v, want %v", gbBgL, wantLightest)
	}
	gbBgD, _, _ := gb.PairForSmoothMonotonic(1, 1, 5, ModeTrueColor, SchemeDark)
	if gbBgD != wantDarkest {
		t.Fatalf("GameBoy PairForSmoothMonotonic dark outer = %v, want %v", gbBgD, wantDarkest)
	}
}
