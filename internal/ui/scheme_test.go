// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func TestOverlayThemeLightAndDark(t *testing.T) {
	dark := overlayThemeForMode(palette.ModeTrueColor, palette.SchemeDark)
	unknown := overlayThemeForMode(palette.ModeTrueColor, palette.SchemeUnknown)
	if dark.pill != unknown.pill || dark.desc != unknown.desc {
		t.Fatalf("dark and unknown overlay themes should match")
	}
	if bg := dark.desc.GetBackground(); bg != color.Black {
		t.Fatalf("dark desc bg = %v, want Black", bg)
	}

	for _, mode := range []palette.ColorMode{palette.Mode16, palette.Mode256, palette.ModeTrueColor} {
		light := overlayThemeForMode(mode, palette.SchemeLight)
		if bg := light.desc.GetBackground(); bg != color.Default {
			t.Fatalf("mode %v light desc bg = %v, want Default", mode, bg)
		}
		if fg := light.key.GetForeground(); fg == color.Yellow {
			t.Fatalf("mode %v light key fg should not use low-contrast Yellow", mode)
		}
		if mode == palette.Mode16 {
			if light.pill != tcell.StyleDefault.Reverse(true).Bold(true) {
				t.Fatalf("mode 16 light pill = %v, want reverse+bold", light.pill)
			}
			if fg := light.itemLabel.GetForeground(); fg != color.Default {
				t.Fatalf("mode 16 light itemLabel fg = %v, want Default", fg)
			}
		} else if bg := light.selLabel.GetBackground(); bg == color.Default {
			t.Fatalf("mode %v light selLabel bg should contrast with Default", mode)
		}
	}

	monoLight := overlayThemeForMode(palette.ModeMono, palette.SchemeLight)
	if monoLight.title != tcell.StyleDefault.Bold(true) {
		t.Fatalf("mono light title = %v, want bold", monoLight.title)
	}
	if monoLight.footer != tcell.StyleDefault.Dim(true) {
		t.Fatalf("mono light footer = %v, want dim", monoLight.footer)
	}
}

func TestApplyStartupOptionsColorScheme(t *testing.T) {
	st := NewState()
	bg := palette.RGB{R: 0xfd, G: 0xf6, B: 0xe3}
	st.ApplyStartupOptions(80, 24, config.Options{
		Background:    bg,
		HasBackground: true,
		ColorScheme:   palette.SchemeLight,
		PaletteIndex:  -1,
	})
	sh := st.ShadingSnapshot()
	if sh.ColorScheme != palette.SchemeLight || sh.Background != bg {
		t.Fatalf("ShadingSnapshot mismatch: %+v", sh)
	}
}

func TestDitherMixLightAndMonotonic(t *testing.T) {
	const sw, sh = 20, 10
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBufferWithIter(sw, sh, vp, 100)
	fractal.RefineBuffer(buf, nil, nil)

	lightBG := palette.RGB{R: 0xfd, G: 0xf6, B: 0xe3}
	wantInvLight := color.NewRGBColor(255-lightBG.R, 255-lightBG.G, 255-lightBG.B)

	// CGA on truecolor light terminal with DitherMix + Invert uses dark inverted
	// interior (not ANSI White) and light-mode stops on escaped cells.
	scrCGA := newMockScreen(sw, sh, 1<<24)
	PresentBuffer(scrCGA, buf, OverlayState{ShadingState: ShadingState{
		PaletteIdx:  palette.IndexByName("CGA"),
		ColorMode:   palette.ModeTrueColor,
		DitherMode:  palette.DitherMix,
		GlyphMode:   palette.GlyphASCII,
		Invert:      true,
		ColorScale:  1.0,
		Background:  lightBG,
		ColorScheme: palette.SchemeLight,
	}})
	sawInvInterior := false
	for y := range sh {
		for x := range sw {
			_, st, _ := scrCGA.Get(x, y)
			if st.GetBackground() == color.White {
				t.Fatalf("CGA light DitherMix+Invert used ANSI White bg at (%d,%d)", x, y)
			}
			if st.GetBackground() == wantInvLight {
				sawInvInterior = true
			}
		}
	}
	if !sawInvInterior {
		t.Fatalf("expected inverted light interior color %v in CGA DitherMix", wantInvLight)
	}

	// GameBoy DitherMix flips interior polarity on Invert.
	gbLight := newMockScreen(sw, sh, 1<<24)
	gbLightInv := newMockScreen(sw, sh, 1<<24)
	gbBase := ShadingState{
		PaletteIdx:  palette.IndexByName("GameBoy"),
		ColorMode:   palette.ModeTrueColor,
		DitherMode:  palette.DitherMix,
		GlyphMode:   palette.GlyphASCII,
		ColorScale:  1.0,
		Background:  lightBG,
		ColorScheme: palette.SchemeLight,
	}
	PresentBuffer(gbLight, buf, OverlayState{ShadingState: gbBase})
	gbBase.Invert = true
	PresentBuffer(gbLightInv, buf, OverlayState{ShadingState: gbBase})
	wantLightest := color.NewRGBColor(155, 188, 15)
	wantDarkest := color.NewRGBColor(15, 56, 15)
	// Find an in-set cell (cardioid center) and confirm interior flipped.
	inX, inY := -1, -1
	for y := range sh {
		for x := range sw {
			if buf.Vals[y*buf.W+x] < 0 {
				inX, inY = x, y
				break
			}
		}
		if inX >= 0 {
			break
		}
	}
	if inX < 0 {
		t.Fatalf("expected at least one in-set cell")
	}
	if _, st, _ := gbLight.Get(inX, inY); st.GetBackground() != wantLightest {
		t.Fatalf("GameBoy light DitherMix interior = %v, want %v", st.GetBackground(), wantLightest)
	}
	if _, st, _ := gbLightInv.Get(inX, inY); st.GetBackground() != wantDarkest {
		t.Fatalf("GameBoy light DitherMix+Invert interior = %v, want %v", st.GetBackground(), wantDarkest)
	}
}

func TestBrailleColorStippling(t *testing.T) {
	const sw, sh = 20, 10
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBufferWithIter(sw*2, sh*4, vp, 100)
	fractal.RefineBuffer(buf, nil, nil)

	indexedCases := []struct {
		name string
		sh   ShadingState
	}{
		{
			name: "Mode16 GameBoy",
			sh: ShadingState{
				PaletteIdx:  palette.IndexByName("GameBoy"),
				ColorMode:   palette.Mode16,
				DitherMode:  palette.DitherBayer,
				GlyphMode:   palette.GlyphBraille,
				ColorScale:  1.0,
				ColorScheme: palette.SchemeDark,
			},
		},
		{
			name: "Mode256 Ocean Invert",
			sh: ShadingState{
				PaletteIdx:  palette.IndexByName("Ocean"),
				ColorMode:   palette.Mode256,
				DitherMode:  palette.DitherBayer,
				GlyphMode:   palette.GlyphBraille,
				Invert:      true,
				ColorScale:  1.0,
				ColorScheme: palette.SchemeDark,
			},
		},
	}
	solidFull := string(rune(0x2800 | 0xff))
	for _, tc := range indexedCases {
		t.Run(tc.name, func(t *testing.T) {
			scr := newMockScreen(sw, sh, 256)
			PresentBuffer(scr, buf, OverlayState{ShadingState: tc.sh})
			sawPartial := false
			for y := range sh {
				for x := range sw {
					ch, st, _ := scr.Get(x, y)
					if st.GetBackground() != color.Default {
						t.Fatalf("cell (%d,%d) indexed Braille bg = %v, want Default", x, y, st.GetBackground())
					}
					if st.GetForeground().IsRGB() {
						t.Fatalf("cell (%d,%d) leaked 24-bit RGB fg in %s: %v", x, y, tc.sh.ColorMode, st.GetForeground())
					}
					if ch != " " && ch != solidFull {
						sawPartial = true
					}
				}
			}
			if !sawPartial {
				t.Fatalf("expected partial Braille dot masks in %s", tc.name)
			}
		})
	}

	// Truecolor Braille always Bayer-stipples dots even with DitherNone, keeps
	// empty interior cells transparent, and tints escaped cell backgrounds softly.
	scrTC := newMockScreen(sw, sh, 1<<24)
	PresentBuffer(scrTC, buf, OverlayState{ShadingState: ShadingState{
		PaletteIdx:  palette.IndexByName("Ocean"),
		ColorMode:   palette.ModeTrueColor,
		DitherMode:  palette.DitherNone,
		GlyphMode:   palette.GlyphBraille,
		ColorScale:  1.0,
		Background:  palette.RGB{R: 20, G: 20, B: 24},
		ColorScheme: palette.SchemeDark,
	}})
	sawBlank, sawPartial, sawTintedBG := false, false, false
	for y := range sh {
		for x := range sw {
			ch, st, _ := scrTC.Get(x, y)
			if ch == " " {
				if st != tcell.StyleDefault {
					t.Fatalf("blank truecolor Braille cell (%d,%d) had style %v, want StyleDefault", x, y, st)
				}
				sawBlank = true
				continue
			}
			if ch != solidFull {
				sawPartial = true
			}
			if st.GetBackground().IsRGB() {
				sawTintedBG = true
			}
		}
	}
	if !sawBlank || !sawPartial || !sawTintedBG {
		t.Fatalf("truecolor Braille expected blank, partial dots, and tinted bg (blank=%v partial=%v tintedBG=%v)", sawBlank, sawPartial, sawTintedBG)
	}
}

func TestBookmarkSameKeyNoOp(t *testing.T) {
	const w, h = 80, 24
	st := NewState()
	st.ResetForSize(w, h)
	// Jump to bookmark 7 and finish the flight.
	d, _ := st.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "7", tcell.ModNone), w, h)
	if !d.Has(DirtyView) {
		t.Fatalf("first press of bookmark 7 should set DirtyView, got %v", d)
	}
	snap := st.Snapshot()
	st.FinishAnimationWithColorScale(snap.AnimID, 1.0)
	genAfterLanding := st.Generation()

	// Pressing bookmark 7 again while already at its viewport keeps the
	// buffer and iterations untouched and refreshes the bookmark status pill.
	d2, _ := st.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "7", tcell.ModNone), w, h)
	if d2 != DirtyChrome {
		t.Fatalf("second press of bookmark 7 dirty = %v, want DirtyChrome", d2)
	}
	if st.Generation() != genAfterLanding {
		t.Fatalf("second press of bookmark 7 bumped generation %d -> %d", genAfterLanding, st.Generation())
	}
	if st.Snapshot().Animating {
		t.Fatalf("second press of bookmark 7 unexpectedly started an animation")
	}
	if got, want := st.ChromeSnapshot().Status, "Bookmark: feigenbaum"; got != want {
		t.Fatalf("second press status = %q, want %q", got, want)
	}
}

func TestReversePaletteKey(t *testing.T) {
	st := NewState()
	d, _ := st.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModNone), 80, 24)
	if d != (DirtyShading | DirtyChrome) {
		t.Fatalf("'v' dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if !st.ShadingSnapshot().ReversePalette {
		t.Fatalf("expected ReversePalette to be true after 'v'")
	}
	if got := st.ChromeSnapshot().Status; got != "Palette order: reversed" {
		t.Fatalf("status = %q, want 'Palette order: reversed'", got)
	}
	st.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "V", tcell.ModNone), 80, 24)
	if st.ShadingSnapshot().ReversePalette {
		t.Fatalf("expected ReversePalette to be false after second 'V'")
	}
}
