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
		wantBG := color.Default
		if mode == palette.ModeTrueColor {
			wantBG = color.NewRGBColor(240, 242, 245)
		} else if mode == palette.Mode256 {
			wantBG = color.PaletteColor(254)
		}
		if bg := light.desc.GetBackground(); bg != wantBG {
			t.Fatalf("mode %v light desc bg = %v, want %v", mode, bg, wantBG)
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

func TestShadeGlyphLightAndMonotonic(t *testing.T) {
	const sw, sh = 20, 10
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBufferWithIter(sw, sh, vp, 100)
	fractal.RefineBuffer(buf, nil, nil)

	lightBG := palette.RGB{R: 0xfd, G: 0xf6, B: 0xe3}
	wantInvLight := color.NewRGBColor(255-lightBG.R, 255-lightBG.G, 255-lightBG.B)

	// CGA on truecolor light terminal with GlyphShade + Invert uses dark inverted
	// interior (not ANSI White) and light-mode stops on escaped cells.
	scrCGA := newMockScreen(sw, sh, 1<<24)
	PresentBuffer(scrCGA, buf, OverlayState{ShadingState: ShadingState{
		PaletteIdx:  palette.IndexByName("CGA"),
		ColorMode:   palette.ModeTrueColor,
		DitherMode:  palette.DitherBayer,
		GlyphMode:   palette.GlyphShade,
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
				t.Fatalf("CGA light GlyphShade+Invert used ANSI White bg at (%d,%d)", x, y)
			}
			if st.GetBackground() == wantInvLight {
				sawInvInterior = true
			}
		}
	}
	if !sawInvInterior {
		t.Fatalf("expected inverted light interior color %v in CGA GlyphShade", wantInvLight)
	}

	// GameBoy GlyphShade flips interior polarity on Invert.
	gbLight := newMockScreen(sw, sh, 1<<24)
	gbLightInv := newMockScreen(sw, sh, 1<<24)
	gbBase := ShadingState{
		PaletteIdx:  palette.IndexByName("GameBoy"),
		ColorMode:   palette.ModeTrueColor,
		DitherMode:  palette.DitherBayer,
		GlyphMode:   palette.GlyphShade,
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
		t.Fatalf("GameBoy light GlyphShade interior = %v, want %v", st.GetBackground(), wantLightest)
	}
	if _, st, _ := gbLightInv.Get(inX, inY); st.GetBackground() != wantDarkest {
		t.Fatalf("GameBoy light GlyphShade+Invert interior = %v, want %v", st.GetBackground(), wantDarkest)
	}

	// Non-monotonic GlyphShade+Invert flips interior polarity while preserving
	// continuous exterior transitions (no fg/bg swap sawtooth on escaped cells).
	cgaNorm := newMockScreen(sw, sh, 1<<24)
	cgaInv := newMockScreen(sw, sh, 1<<24)
	cgaSh := ShadingState{
		PaletteIdx:  palette.IndexByName("CGA"),
		ColorMode:   palette.ModeTrueColor,
		DitherMode:  palette.DitherBayer,
		GlyphMode:   palette.GlyphShade,
		UseAttrs:    true,
		ColorScale:  1.0,
		Background:  palette.RGB{R: 16, G: 16, B: 20},
		ColorScheme: palette.SchemeDark,
	}
	PresentBuffer(cgaNorm, buf, OverlayState{ShadingState: cgaSh})
	cgaSh.Invert = true
	PresentBuffer(cgaInv, buf, OverlayState{ShadingState: cgaSh})
	for y := range sh {
		for x := range sw {
			if buf.Vals[y*buf.W+x] < 0 {
				continue
			}
			chN, stN, _ := cgaNorm.Get(x, y)
			chI, stI, _ := cgaInv.Get(x, y)
			if chN != chI || stN != stI {
				t.Fatalf("CGA GlyphShade escaped cell (%d,%d) changed under Invert: (%q,%v) -> (%q,%v)", x, y, chN, stN, chI, stI)
			}
		}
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

	// Indexed Braille with DitherNone + Invert keeps colored stippled exterior
	// dots instead of turning off all escaped subpixels.
	escapedBuf := fractal.NewFrameBufferWithIter(sw*2, sh*4, vp, 100)
	for i := range escapedBuf.Vals {
		escapedBuf.States[i] = fractal.PixelExact
		escapedBuf.Vals[i] = float32(2 + (i % 40))
		escapedBuf.Dists[i] = 1.0
	}
	for _, mode := range []palette.ColorMode{palette.Mode16, palette.Mode256} {
		scr := newMockScreen(sw, sh, 256)
		PresentBuffer(scr, escapedBuf, OverlayState{ShadingState: ShadingState{
			PaletteIdx:  palette.IndexByName("Ocean"),
			ColorMode:   mode,
			DitherMode:  palette.DitherNone,
			GlyphMode:   palette.GlyphBraille,
			Invert:      true,
			ColorScale:  1.0,
			ColorScheme: palette.SchemeDark,
		}})
		litCells := 0
		for y := range sh {
			for x := range sw {
				ch, _, _ := scr.Get(x, y)
				if ch != " " {
					litCells++
				}
			}
		}
		if litCells == 0 {
			t.Fatalf("%s Braille DitherNone+Invert erased all escaped cells", mode)
		}
	}

	// Truecolor Braille + Invert does not apply a bright interior-weighted bg
	// box to boundary cells with 7 interior dots + 1 dark escaped dot.
	boundBuf := fractal.NewFrameBufferWithIter(2, 4, vp, 100)
	for i := range boundBuf.Vals {
		boundBuf.States[i] = fractal.PixelExact
		boundBuf.Vals[i] = -1
		boundBuf.Dists[i] = 0
	}
	// One escaped subpixel with low t (so after Invert t=1-t -> lit) and small
	// distPx (tests that edge shading blends toward dark bg, not inverted white).
	boundBuf.Vals[0] = 1.0
	boundBuf.Dists[0] = 0.01
	scrBound := newMockScreen(1, 1, 1<<24)
	PresentBuffer(scrBound, boundBuf, OverlayState{ShadingState: ShadingState{
		PaletteIdx:  palette.IndexByName("Ocean"),
		ColorMode:   palette.ModeTrueColor,
		DitherMode:  palette.DitherNone,
		GlyphMode:   palette.GlyphBraille,
		Invert:      true,
		ColorScale:  1.0,
		Background:  palette.RGB{R: 0, G: 0, B: 0},
		ColorScheme: palette.SchemeDark,
	}})
	_, stBound, _ := scrBound.Get(0, 0)
	br, bgC, bb := stBound.GetBackground().RGB()
	if br > 15 || bgC > 15 || bb > 15 {
		t.Fatalf("truecolor Braille Invert boundary cell bg = (%d,%d,%d), expected faint dark tint (<=15)", br, bgC, bb)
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

func TestCellGlowToggleAndRendering(t *testing.T) {
	const sw, sh = 20, 10
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBufferWithIter(sw, sh, vp, 100)
	fractal.RefineBuffer(buf, nil, nil)

	// In Mode256 + ASCII: GlowAuto is off (clean default bg); pressing 'f' turns
	// GlowOn and emits indexed 256-color tinted backgrounds (never 24-bit RGB).
	st := NewState()
	st.SetCaps(palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256})
	st.ApplyStartupOptions(sw, sh, config.Options{
		PaletteIndex: palette.IndexByName("Ocean"),
		GlyphMode:    palette.GlyphASCII,
		HasGlyphMode: true,
	})
	scrOff := newMockScreen(sw, sh, 256)
	PresentBuffer(scrOff, buf, st.OverlaySnapshot())
	for y := range sh {
		for x := range sw {
			_, cellSt, _ := scrOff.Get(x, y)
			if cellSt.GetBackground() != color.Default {
				t.Fatalf("Mode256 ASCII GlowAuto cell (%d,%d) had bg %v, want Default", x, y, cellSt.GetBackground())
			}
		}
	}

	d, _ := st.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModNone), sw, sh)
	if d != (DirtyShading|DirtyChrome) || st.ShadingSnapshot().GlowMode != palette.GlowOn {
		t.Fatalf("after 'f' in Mode256 ASCII: dirty=%v glow=%v", d, st.ShadingSnapshot().GlowMode)
	}
	scrOn := newMockScreen(sw, sh, 256)
	PresentBuffer(scrOn, buf, OverlayState{ShadingState: st.ShadingSnapshot()})
	sawTinted := false
	for y := range sh {
		for x := range sw {
			_, cellSt, _ := scrOn.Get(x, y)
			bg := cellSt.GetBackground()
			if bg.IsRGB() {
				t.Fatalf("Mode256 ASCII GlowOn leaked 24-bit RGB bg %v at (%d,%d)", bg, x, y)
			}
			if bg != color.Default {
				sawTinted = true
			}
		}
	}
	if !sawTinted {
		t.Fatal("expected tinted 256-color backgrounds in Mode256 ASCII with GlowOn")
	}

	// In ModeTrueColor + Braille: GlowAuto is on; pressing 'f' turns GlowOff
	// and keeps all cell backgrounds transparent (color.Default).
	stTC := NewState()
	stTC.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	stTC.ApplyStartupOptions(sw, sh, config.Options{
		PaletteIndex: palette.IndexByName("Ocean"),
		GlyphMode:    palette.GlyphBraille,
		HasGlyphMode: true,
	})
	stTC.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModNone), sw, sh)
	if stTC.ShadingSnapshot().GlowMode != palette.GlowOff {
		t.Fatalf("expected GlowOff after 'l' in truecolor Braille, got %v", stTC.ShadingSnapshot().GlowMode)
	}
	bufB := fractal.NewFrameBufferWithIter(sw*2, sh*4, vp, 100)
	fractal.RefineBuffer(bufB, nil, nil)
	scrTC := newMockScreen(sw, sh, 1<<24)
	PresentBuffer(scrTC, bufB, OverlayState{ShadingState: stTC.ShadingSnapshot()})
	for y := range sh {
		for x := range sw {
			_, cellSt, _ := scrTC.Get(x, y)
			if cellSt.GetBackground() != color.Default {
				t.Fatalf("truecolor Braille GlowOff cell (%d,%d) had bg %v, want Default", x, y, cellSt.GetBackground())
			}
		}
	}

	// In Mode16 or GlyphHalf: 'f' is a status-only no-op.
	st16 := NewState()
	st16.SetCaps(palette.TerminalCaps{Colors: 16, ColorMode: palette.Mode16})
	if d, _ := st16.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModNone), sw, sh); d != DirtyChrome {
		t.Fatalf("'f' in Mode16 dirty = %v, want DirtyChrome", d)
	}
}
