// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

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

func TestStateSetColorScheme(t *testing.T) {
	st := NewState()
	fg := palette.RGB{R: 0x65, G: 0x7b, B: 0x83}
	bg := palette.RGB{R: 0xfd, G: 0xf6, B: 0xe3}
	if d := st.SetColorScheme(palette.SchemeLight, fg, bg, true, true); d != (DirtyShading | DirtyChrome) {
		t.Fatalf("first SetColorScheme dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if st.ColorScheme() != palette.SchemeLight {
		t.Fatalf("ColorScheme = %v, want light", st.ColorScheme())
	}
	if d := st.SetColorScheme(palette.SchemeLight, fg, bg, true, true); d != DirtyNone {
		t.Fatalf("idempotent SetColorScheme dirty = %v, want DirtyNone", d)
	}
	sh := st.ShadingSnapshot()
	if sh.ColorScheme != palette.SchemeLight || sh.Foreground != fg || sh.Background != bg {
		t.Fatalf("ShadingSnapshot mismatch: %+v", sh)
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
