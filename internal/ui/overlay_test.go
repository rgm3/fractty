// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func screenRow(scr *mockScreen, y int) string {
	var sb strings.Builder
	w, _ := scr.Size()
	for x := range w {
		ch, _, _ := scr.Get(x, y)
		sb.WriteString(ch)
	}
	return sb.String()
}

func TestOverlayKindTransitions(t *testing.T) {
	app := NewState()
	const w, h = 80, 24

	if got := app.ActiveOverlay(); got != OverlayNone {
		t.Fatalf("initial overlay = %v, want OverlayNone", got)
	}

	// Start a box-zoom drag; opening an overlay must clear the active drag.
	app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModAlt), w, h)
	if !app.ChromeSnapshot().Selection.Active {
		t.Fatalf("expected active selection marquee before opening overlay")
	}

	dirty, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayHelp {
		t.Fatalf("after '?': dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}
	if app.ChromeSnapshot().Selection.Active {
		t.Fatalf("expected opening OverlayHelp to clear active drag selection")
	}

	// Switch directly from Help -> Bookmarks via 'b'.
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayBookmarks {
		t.Fatalf("after 'b' from help: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Switch directly from Bookmarks -> Palettes via 'c'.
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayPalettes {
		t.Fatalf("after 'c' from bookmarks: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Clicking the Reverse checkbox toggles reverse without closing the picker,
	// and held-button jitter motion does not double-toggle it.
	ry, rx0, _, ok := paletteReverseRect(w, h, app.ShadingSnapshot().PaletteIdx, palette.Count())
	if !ok {
		t.Fatal("expected paletteReverseRect to fit on 80x24")
	}
	wasRev := app.ShadingSnapshot().ReversePalette
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(rx0+2, ry, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != DirtyShading|DirtyChrome || app.ActiveOverlay() != OverlayPalettes {
		t.Fatalf("clicking Reverse checkbox: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	if app.ShadingSnapshot().ReversePalette == wasRev {
		t.Fatal("clicking Reverse checkbox did not toggle ReversePalette")
	}
	// Simulated jitter while primary button stays held must be swallowed.
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(rx0+3, ry, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != DirtyNone || app.ShadingSnapshot().ReversePalette == wasRev {
		t.Fatalf("jitter while holding on Reverse should be swallowed: dirty=%v rev=%v", dirty, app.ShadingSnapshot().ReversePalette)
	}
	// Release button, then click again to restore.
	app.HandleMouseEvent(tcell.NewEventMouse(rx0+3, ry, tcell.ButtonNone, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(rx0+2, ry, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(rx0+2, ry, tcell.ButtonNone, tcell.ModNone), w, h)

	// Clicking the Smooth checkbox on a non-monotonic discrete palette (Nord)
	// toggles SmoothDiscrete without closing the picker or altering DitherMode.
	app.applyPaletteIdxLocked(palette.IndexByName("Nord"))
	fmy, fmx0, _, ok := paletteSmoothRect(w, h, app.ShadingSnapshot().PaletteIdx, palette.Count())
	if !ok {
		t.Fatal("expected paletteSmoothRect to fit on 80x24")
	}
	wasSmooth := app.ShadingSnapshot().SmoothDiscrete
	wasDither := app.ShadingSnapshot().DitherMode
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(fmx0+2, fmy, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != DirtyShading|DirtyChrome || app.ActiveOverlay() != OverlayPalettes {
		t.Fatalf("clicking Smooth checkbox: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	if app.ShadingSnapshot().SmoothDiscrete == wasSmooth {
		t.Fatal("clicking Smooth checkbox did not toggle SmoothDiscrete")
	}
	if app.ShadingSnapshot().DitherMode != wasDither {
		t.Fatalf("toggling Smooth changed DitherMode: got %v, want %v", app.ShadingSnapshot().DitherMode, wasDither)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(fmx0+2, fmy, tcell.ButtonNone, tcell.ModNone), w, h)
	// Pressing 's' toggles SmoothDiscrete back off.
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "s", tcell.ModNone), w, h)
	if dirty != DirtyShading|DirtyChrome || quit || app.ShadingSnapshot().SmoothDiscrete != wasSmooth {
		t.Fatalf("pressing 's' did not restore SmoothDiscrete: dirty=%v smooth=%v", dirty, app.ShadingSnapshot().SmoothDiscrete)
	}

	// Clicking the Dither checkbox toggles DitherMode without closing the picker.
	dy, dx0, _, ok := paletteDitherRect(w, h, app.ShadingSnapshot().PaletteIdx, palette.Count())
	if !ok {
		t.Fatal("expected paletteDitherRect to fit on 80x24")
	}
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(dx0+2, dy, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != DirtyShading|DirtyChrome || app.ActiveOverlay() != OverlayPalettes {
		t.Fatalf("clicking Dither checkbox: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	if app.ShadingSnapshot().DitherMode == wasDither {
		t.Fatal("clicking Dither checkbox did not toggle DitherMode")
	}
	app.HandleMouseEvent(tcell.NewEventMouse(dx0+2, dy, tcell.ButtonNone, tcell.ModNone), w, h)
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone), w, h)
	if dirty != DirtyShading|DirtyChrome || quit || app.ShadingSnapshot().DitherMode != wasDither {
		t.Fatalf("pressing 'd' in picker did not restore DitherMode: dirty=%v dither=%v", dirty, app.ShadingSnapshot().DitherMode)
	}

	// Dragging the Density slider updates colorScale across multiple motion
	// events even after moving vertically off the slider row.
	sy, tx0, tx1, ok := paletteDensitySliderRect(w, h, app.ShadingSnapshot().PaletteIdx, palette.Count())
	if !ok {
		t.Fatal("expected paletteDensitySliderRect to fit on 80x24")
	}
	mid := (tx0 + tx1 - 1) / 2
	app.HandleMouseEvent(tcell.NewEventMouse(mid, sy, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if !app.ChromeSnapshot().DraggingDensity {
		t.Fatal("expected DraggingDensity=true on slider press")
	}
	s1 := app.OverlaySnapshot().ColorScale
	app.HandleMouseEvent(tcell.NewEventMouse(mid+2, sy-3, tcell.ButtonPrimary, tcell.ModNone), w, h)
	s2 := app.OverlaySnapshot().ColorScale
	app.HandleMouseEvent(tcell.NewEventMouse(mid+4, sy-5, tcell.ButtonPrimary, tcell.ModNone), w, h)
	s3 := app.OverlaySnapshot().ColorScale
	if !(s2 > s1 && s3 > s2) {
		t.Fatalf("expected density to keep increasing across off-row drag: s1=%v s2=%v s3=%v", s1, s2, s3)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(mid+4, sy-5, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ChromeSnapshot().DraggingDensity {
		t.Fatal("expected DraggingDensity=false after release")
	}

	// Switch directly from Palettes -> Bookmarks via 'b'.
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayBookmarks {
		t.Fatalf("after 'b' from palettes: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Switch directly from Bookmarks -> Help via F1.
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyF1, "", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayHelp {
		t.Fatalf("after F1 from bookmarks: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// F1 again toggles Help closed.
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyF1, "", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayNone {
		t.Fatalf("after second F1: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Open Bookmarks, switch to Help via 'h', close via Enter.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayBookmarks {
		t.Fatalf("expected OverlayBookmarks, got %v", app.ActiveOverlay())
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayHelp {
		t.Fatalf("expected OverlayHelp after 'h', got %v", app.ActiveOverlay())
	}
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayNone {
		t.Fatalf("after Enter in help: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Open Bookmarks, close via 'b'.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayNone {
		t.Fatalf("after second 'b': dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Open Bookmarks, dismiss via mouse click outside the dialog.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if d := app.HandleMouseEvent(tcell.NewEventMouse(70, 20, tcell.ButtonPrimary, tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("expected DirtyChrome on click dismissal, got %v", d)
	}
	if app.ActiveOverlay() != OverlayNone {
		t.Fatalf("expected mouse click to dismiss bookmarks, got %v", app.ActiveOverlay())
	}
}

func TestHandleListKey(t *testing.T) {
	tests := []struct {
		name       string
		ev         *tcell.EventKey
		curIdx     int
		count      int
		wantIdx    int
		wantAction listKeyAction
	}{
		{
			name:       "up wraps from zero",
			ev:         tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone),
			curIdx:     0,
			count:      5,
			wantIdx:    4,
			wantAction: listActionMove,
		},
		{
			name:       "down wraps from last",
			ev:         tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone),
			curIdx:     4,
			count:      5,
			wantIdx:    0,
			wantAction: listActionMove,
		},
		{
			name:       "k moves up",
			ev:         tcell.NewEventKey(tcell.KeyRune, "k", tcell.ModNone),
			curIdx:     2,
			count:      5,
			wantIdx:    1,
			wantAction: listActionMove,
		},
		{
			name:       "j moves down",
			ev:         tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModNone),
			curIdx:     2,
			count:      5,
			wantIdx:    3,
			wantAction: listActionMove,
		},
		{
			name:       "home jumps to first",
			ev:         tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone),
			curIdx:     3,
			count:      5,
			wantIdx:    0,
			wantAction: listActionMove,
		},
		{
			name:       "end jumps to last",
			ev:         tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone),
			curIdx:     1,
			count:      5,
			wantIdx:    4,
			wantAction: listActionMove,
		},
		{
			name:       "enter confirms current",
			ev:         tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone),
			curIdx:     3,
			count:      5,
			wantIdx:    3,
			wantAction: listActionConfirm,
		},
		{
			name:       "space confirms current",
			ev:         tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone),
			curIdx:     2,
			count:      5,
			wantIdx:    2,
			wantAction: listActionConfirm,
		},
		{
			name:       "digit quick-pick in range",
			ev:         tcell.NewEventKey(tcell.KeyRune, "4", tcell.ModNone),
			curIdx:     0,
			count:      5,
			wantIdx:    4,
			wantAction: listActionConfirm,
		},
		{
			name:       "digit quick-pick out of range ignored",
			ev:         tcell.NewEventKey(tcell.KeyRune, "9", tcell.ModNone),
			curIdx:     2,
			count:      5,
			wantIdx:    2,
			wantAction: listActionNone,
		},
		{
			name:       "escape cancels",
			ev:         tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone),
			curIdx:     2,
			count:      5,
			wantIdx:    2,
			wantAction: listActionCancel,
		},
		{
			name:       "backspace cancels",
			ev:         tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModNone),
			curIdx:     2,
			count:      5,
			wantIdx:    2,
			wantAction: listActionCancel,
		},
		{
			name:       "ctrl-j ignored",
			ev:         tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModCtrl),
			curIdx:     2,
			count:      5,
			wantIdx:    2,
			wantAction: listActionNone,
		},
		{
			name:       "empty list down stays zero",
			ev:         tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone),
			curIdx:     0,
			count:      0,
			wantIdx:    0,
			wantAction: listActionMove,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIdx, gotAction := handleListKey(tc.ev, tc.curIdx, tc.count)
			if gotIdx != tc.wantIdx || gotAction != tc.wantAction {
				t.Fatalf("handleListKey() = (%d, %v), want (%d, %v)", gotIdx, gotAction, tc.wantIdx, tc.wantAction)
			}
		})
	}
}

func TestDrawListModalScrollsOnShortScreen(t *testing.T) {
	items := make([]listModalItem, 10)
	for i := range items {
		items[i] = listModalItem{
			Key:   fmt.Sprintf("%d", i),
			Label: fmt.Sprintf("Item%02d", i),
			Desc:  fmt.Sprintf("Desc %d", i),
		}
	}

	// Screen height 8 -> x0=1, y0=0, w=46, h=8, visible=5 item rows (rows 1..5), right border at x=46.
	const sw, sh = 50, 8
	const rightBorderX = 46

	// Selection at top (0): window [0..4], down indicator only.
	scr := newMockScreen(sw, sh, 256)
	drawListModal(scr, listModalSpec{
		Title:       " Test List ",
		Footer:      "footer",
		Items:       items,
		SelectedIdx: 0,
		BoxW:        46,
		LabelWidth:  10,
	}, 1, defaultOverlayTheme)
	if ch, _, _ := scr.Get(rightBorderX, 1); ch == "▲" {
		t.Fatalf("unexpected up indicator at top of list")
	}
	if ch, _, _ := scr.Get(rightBorderX, 5); ch != "▼" {
		t.Fatalf("expected down indicator '▼' at (%d,5), got %q", rightBorderX, ch)
	}
	if !strings.Contains(screenRow(scr, 1), "▸ 0") || !strings.Contains(screenRow(scr, 1), "Item00") {
		t.Fatalf("row 1 = %q, expected selected Item00", screenRow(scr, 1))
	}

	// Selection in middle (5): window [3..7], both ▲ and ▼ shown, Item05 centered on row 3.
	scr.Clear()
	drawListModal(scr, listModalSpec{
		Title:       " Test List ",
		Footer:      "footer",
		Items:       items,
		SelectedIdx: 5,
		BoxW:        46,
		LabelWidth:  10,
	}, 1, defaultOverlayTheme)
	if ch, _, _ := scr.Get(rightBorderX, 1); ch != "▲" {
		t.Fatalf("expected up indicator '▲' at (%d,1), got %q", rightBorderX, ch)
	}
	if ch, _, _ := scr.Get(rightBorderX, 5); ch != "▼" {
		t.Fatalf("expected down indicator '▼' at (%d,5), got %q", rightBorderX, ch)
	}
	if !strings.Contains(screenRow(scr, 1), "Item03") {
		t.Fatalf("row 1 = %q, expected Item03 at top of centered window", screenRow(scr, 1))
	}
	if !strings.Contains(screenRow(scr, 3), "▸ 5") || !strings.Contains(screenRow(scr, 3), "Item05") {
		t.Fatalf("row 3 = %q, expected centered selected Item05", screenRow(scr, 3))
	}
	if !strings.Contains(screenRow(scr, 5), "Item07") {
		t.Fatalf("row 5 = %q, expected Item07 at bottom of centered window", screenRow(scr, 5))
	}

	// Selection at bottom (9): window [5..9], up indicator only.
	scr.Clear()
	drawListModal(scr, listModalSpec{
		Title:       " Test List ",
		Footer:      "footer",
		Items:       items,
		SelectedIdx: 9,
		BoxW:        46,
		LabelWidth:  10,
	}, 1, defaultOverlayTheme)
	if ch, _, _ := scr.Get(rightBorderX, 1); ch != "▲" {
		t.Fatalf("expected up indicator '▲' at (%d,1), got %q", rightBorderX, ch)
	}
	if ch, _, _ := scr.Get(rightBorderX, 5); ch == "▼" {
		t.Fatalf("unexpected down indicator at bottom of list")
	}
	if !strings.Contains(screenRow(scr, 5), "▸ 9") || !strings.Contains(screenRow(scr, 5), "Item09") {
		t.Fatalf("row 5 = %q, expected selected Item09", screenRow(scr, 5))
	}
}

func TestPutClippedWideGlyphClippingAndLocking(t *testing.T) {
	scr := newMockScreen(10, 3, 256)
	scr.Clear()
	borderX := 5
	scr.Put(borderX, 1, "│", defaultOverlayTheme.border)

	// "ab界cd": 'a' at 1, 'b' at 2, '界' (width 2) at 3..4 fits before maxX=5,
	// then 'c' would start at 5 == maxX so it stops without touching borderX.
	putClipped(scr, 1, 1, borderX, "ab界cd", defaultOverlayTheme.desc)

	if ch, _, _ := scr.Get(1, 1); ch != "a" {
		t.Fatalf("cell (1,1) = %q, want 'a'", ch)
	}
	if ch, _, _ := scr.Get(2, 1); ch != "b" {
		t.Fatalf("cell (2,1) = %q, want 'b'", ch)
	}
	if ch, _, _ := scr.Get(3, 1); ch != "界" {
		t.Fatalf("cell (3,1) = %q, want '界'", ch)
	}
	// mockScreen.Put returns putW=1 while GlyphWidth("界")=2, so continuation
	// cell (4,1) must be blanked and locked.
	if ch, _, _ := scr.Get(4, 1); ch != " " {
		t.Fatalf("continuation cell (4,1) = %q, want ' '", ch)
	}
	if !scr.locked[1*scr.w+4] {
		t.Fatalf("expected continuation cell (4,1) to be locked")
	}
	if ch, _, _ := scr.Get(borderX, 1); ch != "│" {
		t.Fatalf("border cell (%d,1) = %q, want intact '│'", borderX, ch)
	}

	// Wide glyph that would cross maxX (only 1 cell left at col 4 before maxX=5)
	// must NOT be written at all.
	scr.Clear()
	scr.Put(borderX, 1, "│", defaultOverlayTheme.border)
	putClipped(scr, 1, 1, borderX, "abc界", defaultOverlayTheme.desc)

	if ch, _, _ := scr.Get(3, 1); ch != "c" {
		t.Fatalf("cell (3,1) = %q, want 'c'", ch)
	}
	if ch, _, _ := scr.Get(4, 1); ch != " " {
		t.Fatalf("cell (4,1) = %q, want ' ' (wide glyph must not overflow maxX)", ch)
	}
	if ch, _, _ := scr.Get(borderX, 1); ch != "│" {
		t.Fatalf("border cell (%d,1) = %q, want intact '│'", borderX, ch)
	}

	if got := textCellWidth("ab界"); got != 4 {
		t.Fatalf("textCellWidth(%q) = %d, want 4", "ab界", got)
	}
}

func TestDrawBookmarksOverlayFitsAllDescriptions(t *testing.T) {
	const sw, sh = 80, 24
	scr := newMockScreen(sw, sh, 256)
	scr.Clear()
	drawBookmarksOverlay(scr, 0, 1, defaultOverlayTheme)

	for i, bm := range config.BuiltinBookmarks {
		text := screenRow(scr, 2+i) // y0=1, top border at row 1, items start at row 2
		if !strings.Contains(text, bm.Name) {
			t.Fatalf("bookmark %d row %q missing name %q", i, text, bm.Name)
		}
		if !strings.Contains(text, bm.Desc) {
			t.Fatalf("bookmark %d row %q clipped description %q", i, text, bm.Desc)
		}
	}
}

func TestDrawHelpOverlayFitsAllDescriptions(t *testing.T) {
	scr := newMockScreen(80, 30, 256)
	scr.Clear()
	drawHelpOverlay(scr, 0, 1, defaultOverlayTheme)

	var all strings.Builder
	for y := range scr.h {
		all.WriteString(screenRow(scr, y))
		all.WriteByte('\n')
	}
	text := all.String()
	for _, entry := range helpEntries {
		if entry.key == "---" {
			continue
		}
		if !strings.Contains(text, entry.key) {
			t.Errorf("help overlay truncated key %q", entry.key)
		}
		if !strings.Contains(text, entry.desc) {
			t.Errorf("help overlay truncated description %q", entry.desc)
		}
	}
}

func TestHelpOverlayFits80x23WithoutScrolling(t *testing.T) {
	if got := len(helpEntries) + 2; got > 23 {
		t.Fatalf("help overlay height = %d rows, want <= 23 to fit 80x23 without scrolling", got)
	}
	scr := newMockScreen(80, 23, 256)
	scr.Clear()
	drawHelpOverlay(scr, 0, 1, defaultOverlayTheme)
	var all strings.Builder
	for y := range scr.h {
		all.WriteString(screenRow(scr, y))
		all.WriteByte('\n')
	}
	text := all.String()
	for _, entry := range helpEntries {
		if entry.key == "---" {
			continue
		}
		if !strings.Contains(text, entry.key) {
			t.Errorf("80x23 help overlay missing key %q", entry.key)
		}
		if !strings.Contains(text, entry.desc) {
			t.Errorf("80x23 help overlay truncated description %q", entry.desc)
		}
	}
}

func TestSmallTerminalHelpScrollCompactOverlaysAndNarrowHUD(t *testing.T) {
	// 80x12: Help scrolls and shows ▲/▼ indicators.
	app := NewState()
	app.ResetForSize(80, 12)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), 80, 12)
	scr := newMockScreen(80, 12, 256)
	scr.Clear()
	drawHelpOverlay(scr, app.ChromeSnapshot().HelpScroll, 1, defaultOverlayTheme)
	topRow := screenRow(scr, 0)
	if !strings.Contains(topRow, "fractty Help") {
		t.Fatalf("expected title in top border, got %q", topRow)
	}
	rightBorderX := strings.LastIndexFunc(topRow, func(r rune) bool { return r == '┐' })
	if rightBorderX < 0 {
		t.Fatalf("could not find right border corner in top row %q", topRow)
	}
	// Right border X in rune columns.
	rightBorderCol := len([]rune(topRow[:rightBorderX]))
	if ch, _, _ := scr.Get(rightBorderCol, 10); ch != "▼" {
		t.Fatalf("expected down indicator '▼' on 80x12 Help overlay, got %q", ch)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone), 80, 12)
	if app.ChromeSnapshot().HelpScroll <= 0 {
		t.Fatal("expected End in Help to scroll down on 80x12")
	}
	scr.Clear()
	drawHelpOverlay(scr, app.ChromeSnapshot().HelpScroll, 1, defaultOverlayTheme)
	if ch, _, _ := scr.Get(rightBorderCol, 1); ch != "▲" {
		t.Fatalf("expected up indicator '▲' after scrolling Help to bottom, got %q", ch)
	}
	if !strings.Contains(screenRow(scr, 10), "Quit") {
		t.Fatalf("expected bottom row to show Quit entry, got %q", screenRow(scr, 10))
	}

	// 15x15: Help and Bookmarks render compact borderless views; HUD shows zoom only.
	small := NewState()
	small.ResetForSize(15, 15)
	small.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone), 15, 15)
	if want := small.ViewportSnapshot().FormatZoom(); small.ChromeSnapshot().HUD != want {
		t.Fatalf("15x15 HUD = %q, want %q", small.ChromeSnapshot().HUD, want)
	}
	small.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), 15, 15)
	if small.ActiveOverlay() != OverlayBookmarks {
		t.Fatalf("expected compact Bookmarks overlay to open on 15x15")
	}
	scr15 := newMockScreen(15, 15, 256)
	scr15.Clear()
	drawBookmarksOverlay(scr15, 0, 1, defaultOverlayTheme)
	if !strings.Contains(screenRow(scr15, 0), "overview") {
		t.Fatalf("expected compact bookmarks row 0 to show overview, got %q", screenRow(scr15, 0))
	}
	scr15.Clear()
	drawHelpOverlay(scr15, 0, 1, defaultOverlayTheme)
	if ch, _, _ := scr15.Get(14, 14); ch != "▼" {
		t.Fatalf("expected down indicator '▼' on 15x15 compact Help, got %q", ch)
	}

	// Tiny unusable pane (< 10x3): refuses overlay and flashes status instead of trapping keys.
	tiny := NewState()
	tiny.ResetForSize(8, 2)
	tiny.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), 8, 2)
	if tiny.ActiveOverlay() != OverlayNone {
		t.Fatalf("expected Help overlay refused on 8x2, got %v", tiny.ActiveOverlay())
	}
	if got := tiny.ChromeSnapshot().Status; got != "Too small" {
		t.Fatalf("status on 8x2 Help = %q, want %q", got, "Too small")
	}
}

func TestMonoOverlayThemeEmitsNoColor(t *testing.T) {
	scr := newMockScreen(60, 12, 1)
	ov := OverlayState{
		ShadingState: ShadingState{ColorMode: palette.ModeMono},
		ChromeState: ChromeState{
			Overlay:    OverlayHelp,
			HelpScroll: 2,
			Status:     "Zoom 2.00x",
		},
	}
	PresentOverlays(scr, ov)
	w, h := scr.Size()
	for y := range h {
		for x := range w {
			_, st, _ := scr.Get(x, y)
			if fg := st.GetForeground(); fg != color.Default && fg != color.None {
				t.Fatalf("mono overlay cell (%d,%d) has non-default fg %v", x, y, fg)
			}
			if bg := st.GetBackground(); bg != color.Default && bg != color.None {
				t.Fatalf("mono overlay cell (%d,%d) has non-default bg %v", x, y, bg)
			}
		}
	}
}

func TestAdjustForResizeClampsHelpScroll(t *testing.T) {
	app := NewState()
	app.ResetForSize(80, 10)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), 80, 10)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone), 80, 10)
	if app.ChromeSnapshot().HelpScroll == 0 {
		t.Fatal("expected HelpScroll > 0 on short terminal")
	}
	app.AdjustForResize(80, 40)
	if got := app.ChromeSnapshot().HelpScroll; got != 0 {
		t.Fatalf("HelpScroll after resizing taller = %d, want 0", got)
	}
}

func TestBookmarksMouseClickSelectsOrDismisses(t *testing.T) {
	const w, h = 80, 24
	if len(config.BuiltinBookmarks) < 3 {
		t.Fatal("expected at least 3 built-in bookmarks")
	}

	// Open bookmarks; box sits at x0=1, y0=1, top border at y=1, items start at y=2.
	// Clicking bookmark 2's number (col 4, row 4) selects it and starts flight animation.
	app := NewState()
	app.ResetForSize(w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	dirty := app.HandleMouseEvent(tcell.NewEventMouse(4, 4, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != (DirtyView | DirtyChrome) {
		t.Fatalf("left click on bookmark number: dirty=%v, want DirtyView|DirtyChrome", dirty)
	}
	if app.ActiveOverlay() != OverlayNone {
		t.Fatalf("expected overlay to close after clicking bookmark, got %v", app.ActiveOverlay())
	}
	if got := app.ChromeSnapshot().BookmarkIdx; got != 2 {
		t.Fatalf("BookmarkIdx after clicking row 2 = %d, want 2", got)
	}
	if !app.Snapshot().Animating {
		t.Fatal("expected bookmark click to start animation")
	}

	// Clicking bookmark 1's name (col 8, row 3) selects it.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(8, 3, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != (DirtyView | DirtyChrome) {
		t.Fatalf("left click on bookmark name: dirty=%v, want DirtyView|DirtyChrome", dirty)
	}
	if got := app.ChromeSnapshot().BookmarkIdx; got != 1 {
		t.Fatalf("BookmarkIdx after clicking row 1 = %d, want 1", got)
	}

	// Right-clicking a bookmark row dismisses instead of selecting.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(8, 4, tcell.ButtonSecondary, tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayNone {
		t.Fatalf("right click in bookmarks: dirty=%v overlay=%v, want DirtyChrome and OverlayNone", dirty, app.ActiveOverlay())
	}
	if got := app.ChromeSnapshot().BookmarkIdx; got != 1 {
		t.Fatalf("right click should not change BookmarkIdx: got %d, want 1", got)
	}

	// Clicking outside the box dismisses without changing selection.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(70, 20, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayNone {
		t.Fatalf("outside click in bookmarks: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	if got := app.ChromeSnapshot().BookmarkIdx; got != 1 {
		t.Fatalf("outside click should not change BookmarkIdx: got %d, want 1", got)
	}

	// Clicking on a scrolled compact bookmark list picks the visible item, not the raw row index.
	const cw, ch = 15, 5
	compact := NewState()
	compact.ResetForSize(cw, ch)
	compact.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), cw, ch)
	// Scroll down to the last bookmark so the window shifts.
	compact.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone), cw, ch)
	lastIdx := len(config.BuiltinBookmarks) - 1
	layout, ok := computeListModalLayout(cw, ch, bookmarksBoxW, len(config.BuiltinBookmarks), lastIdx)
	if !ok || layout.start == 0 {
		t.Fatalf("expected scrolled compact bookmarks layout, got ok=%v start=%d", ok, layout.start)
	}
	dirty = compact.HandleMouseEvent(tcell.NewEventMouse(3, 0, tcell.ButtonPrimary, tcell.ModNone), cw, ch)
	if dirty != (DirtyView | DirtyChrome) {
		t.Fatalf("compact click: dirty=%v, want DirtyView|DirtyChrome", dirty)
	}
	if got := compact.ChromeSnapshot().BookmarkIdx; got != layout.start {
		t.Fatalf("compact click BookmarkIdx = %d, want %d", got, layout.start)
	}
}

func TestOverlayClickSwallowsDragAndRelease(t *testing.T) {
	const w, h = 80, 24
	app := NewState()
	app.ResetForSize(w, h)

	// Open bookmarks and click bookmark 2, then jitter 1 cell while still
	// holding primary button before releasing. Flight must stay active.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if d := app.HandleMouseEvent(tcell.NewEventMouse(4, 4, tcell.ButtonPrimary, tcell.ModNone), w, h); d != (DirtyView | DirtyChrome) {
		t.Fatalf("bookmark click dirty = %v, want DirtyView|DirtyChrome", d)
	}
	animID := app.Snapshot().AnimID
	if d := app.HandleMouseEvent(tcell.NewEventMouse(5, 4, tcell.ButtonPrimary, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("held-button jitter after bookmark click dirty = %v, want DirtyNone", d)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(5, 4, tcell.ButtonNone, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("button release after bookmark click dirty = %v, want DirtyNone", d)
	}
	snap := app.Snapshot()
	if !snap.Animating || snap.AnimID != animID {
		t.Fatalf("bookmark flight was interrupted by post-click jitter/release: animating=%v animID=%d want %d", snap.Animating, snap.AnimID, animID)
	}

	// Open help, dismiss with an outside click + jitter + release; viewport must not change.
	app.ResetForSize(w, h)
	vpBefore := app.ViewportSnapshot()
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(70, 20, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(71, 20, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(71, 20, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ViewportSnapshot() != vpBefore || app.Snapshot().Animating {
		t.Fatalf("dismissing Help with jittery click leaked into viewport pan/zoom")
	}

	// A subsequent fresh click after release works normally.
	app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if d := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonNone, tcell.ModNone), w, h); !d.Has(DirtyView) {
		t.Fatalf("fresh click after release should zoom, got dirty=%v", d)
	}
}

func TestOverlayMouseWheelScrollsBookmarksAndHelp(t *testing.T) {
	// Help overlay on a short terminal (80x10) scrolls down and back up, clamped at both ends.
	const w, h = 80, 10
	app := NewState()
	app.ResetForSize(w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)

	if d := app.HandleMouseEvent(tcell.NewEventMouse(40, 5, tcell.WheelUp, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("WheelUp at top of Help: dirty=%v, want DirtyNone", d)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(40, 5, tcell.WheelDown, tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("WheelDown in Help: dirty=%v, want DirtyChrome", d)
	}
	if got := app.ChromeSnapshot().HelpScroll; got != 1 {
		t.Fatalf("HelpScroll after WheelDown = %d, want 1", got)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(40, 5, tcell.WheelUp, tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("WheelUp in Help: dirty=%v, want DirtyChrome", d)
	}
	if got := app.ChromeSnapshot().HelpScroll; got != 0 {
		t.Fatalf("HelpScroll after WheelUp = %d, want 0", got)
	}
	// Horizontal wheel does not leak through to rotate the fractal behind the overlay.
	vpBefore := app.ViewportSnapshot()
	if d := app.HandleMouseEvent(tcell.NewEventMouse(40, 5, tcell.WheelLeft, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("WheelLeft in Help: dirty=%v, want DirtyNone", d)
	}
	if app.ViewportSnapshot() != vpBefore {
		t.Fatal("WheelLeft rotated viewport while Help overlay was open")
	}

	// Bookmarks overlay wheel moves selection and clamps at 0 and len-1.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if d := app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.WheelUp, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("WheelUp at first bookmark: dirty=%v, want DirtyNone", d)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.WheelDown, tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("WheelDown in Bookmarks: dirty=%v, want DirtyChrome", d)
	}
	if got := app.ChromeSnapshot().BookmarkIdx; got != 1 {
		t.Fatalf("BookmarkIdx after WheelDown = %d, want 1", got)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.WheelUp, tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("WheelUp in Bookmarks: dirty=%v, want DirtyChrome", d)
	}
	if got := app.ChromeSnapshot().BookmarkIdx; got != 0 {
		t.Fatalf("BookmarkIdx after WheelUp = %d, want 0", got)
	}
	// Clamp at the last bookmark, simulating spaced wheel notches past the coalescing window.
	lastIdx := len(config.BuiltinBookmarks) - 1
	for range lastIdx + 3 {
		app.mu.Lock()
		app.lastOverlayWheelAt = time.Time{}
		app.mu.Unlock()
		app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.WheelDown, tcell.ModNone), w, h)
	}
	if got := app.ChromeSnapshot().BookmarkIdx; got != lastIdx {
		t.Fatalf("BookmarkIdx after repeated WheelDown = %d, want clamped %d", got, lastIdx)
	}
	// Confirm viewport did not zoom behind the bookmarks menu.
	if app.ViewportSnapshot() != vpBefore {
		t.Fatal("wheel event zoomed viewport while Bookmarks overlay was open")
	}
}

func TestOverlayWheelCoalescesBurst(t *testing.T) {
	const w, h = 80, 10
	app := NewState()
	app.ResetForSize(w, h)
	base := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)

	// Simulate a 3-event Windows wheel notch arriving within 2ms in Bookmarks.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	app.mu.Lock()
	if !app.allowOverlayWheelLocked(OverlayBookmarks, 1, base) {
		app.mu.Unlock()
		t.Fatal("first wheel event in burst should be allowed")
	}
	if app.allowOverlayWheelLocked(OverlayBookmarks, 1, base.Add(time.Millisecond)) {
		app.mu.Unlock()
		t.Fatal("second wheel event inside coalescing window should be suppressed")
	}
	if app.allowOverlayWheelLocked(OverlayBookmarks, 1, base.Add(2*time.Millisecond)) {
		app.mu.Unlock()
		t.Fatal("third wheel event inside coalescing window should be suppressed")
	}
	// Reversing direction responds immediately.
	if !app.allowOverlayWheelLocked(OverlayBookmarks, -1, base.Add(3*time.Millisecond)) {
		app.mu.Unlock()
		t.Fatal("direction reversal should bypass coalescing window")
	}
	// Once the window elapses, the next same-direction event is allowed.
	if app.allowOverlayWheelLocked(OverlayBookmarks, -1, base.Add(3*time.Millisecond+overlayWheelCoalesceWindow/2)) {
		app.mu.Unlock()
		t.Fatal("same-direction event before window expiry should be suppressed")
	}
	if !app.allowOverlayWheelLocked(OverlayBookmarks, -1, base.Add(3*time.Millisecond+overlayWheelCoalesceWindow)) {
		app.mu.Unlock()
		t.Fatal("same-direction event at window expiry should be allowed")
	}
	app.mu.Unlock()
}

func TestGlyphOverlayLifecycleCrossSwitchAndKeys(t *testing.T) {
	const w, h = 80, 24
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ResetForSize(w, h)

	// 'g' opens OverlayGlyphs.
	dirty, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("after 'g': dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Cross-overlay switching: Glyphs -> Palettes ('c') -> Glyphs ('G') -> Bookmarks ('b') -> Glyphs ('g') -> Help ('?').
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayPalettes {
		t.Fatalf("Glyphs -> Palettes: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "G", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("Palettes -> Glyphs: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayBookmarks {
		t.Fatalf("Glyphs -> Bookmarks: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("Bookmarks -> Glyphs: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayHelp {
		t.Fatalf("Glyphs -> Help: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("Help -> Glyphs: dirty=%v overlay=%v", dirty, app.ActiveOverlay())
	}

	// Mono mode respects 'c' check inside OverlayGlyphs.
	app.SetCaps(palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono})
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayGlyphs || !strings.Contains(app.OverlaySnapshot().Status, "mono") {
		t.Fatalf("mono 'c' in Glyphs: dirty=%v overlay=%v status=%q", dirty, app.ActiveOverlay(), app.OverlaySnapshot().Status)
	}
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})

	// Navigation live-applies glyph modes and returns appropriate DirtyFlags.
	// Default for TrueColor is GlyphQuad (2x2). Moving down to Mosaic (2x4) requires DirtyView.
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if dirty != DirtyView|DirtyShading|DirtyChrome || app.OverlaySnapshot().GlyphMode != palette.GlyphMosaic {
		t.Fatalf("KeyDown Quad->Mosaic: dirty=%v mode=%v", dirty, app.OverlaySnapshot().GlyphMode)
	}
	// Down to Braille (2x4) keeps same scale -> DirtyShading|DirtyChrome.
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModNone), w, h)
	if dirty != DirtyShading|DirtyChrome || app.OverlaySnapshot().GlyphMode != palette.GlyphBraille {
		t.Fatalf("'j' Mosaic->Braille: dirty=%v mode=%v", dirty, app.OverlaySnapshot().GlyphMode)
	}
	// 'k' back up to Mosaic: Braille->Mosaic enables quincunx SS in TrueColor -> DirtyView.
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "k", tcell.ModNone), w, h)
	if dirty != DirtyView|DirtyShading|DirtyChrome || app.OverlaySnapshot().GlyphMode != palette.GlyphMosaic {
		t.Fatalf("'k' Braille->Mosaic: dirty=%v mode=%v", dirty, app.OverlaySnapshot().GlyphMode)
	}
	// Home jumps to Half (first mode), End jumps to Bars (last mode without custom).
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone), w, h)
	if app.OverlaySnapshot().GlyphMode != palette.GlyphHalf {
		t.Fatalf("Home mode = %v, want Half", app.OverlaySnapshot().GlyphMode)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone), w, h)
	if app.OverlaySnapshot().GlyphMode != palette.GlyphBars {
		t.Fatalf("End mode = %v, want Bars", app.OverlaySnapshot().GlyphMode)
	}

	// Close with 'g', Enter, Space, Esc.
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)
	if dirty != DirtyChrome || app.ActiveOverlay() != OverlayNone || !strings.Contains(app.OverlaySnapshot().Status, "Glyphs:") {
		t.Fatalf("close with 'g': dirty=%v overlay=%v status=%q", dirty, app.ActiveOverlay(), app.OverlaySnapshot().Status)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "G", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayGlyphs {
		t.Fatal("expected 'G' to open OverlayGlyphs")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayNone {
		t.Fatal("expected Enter to close OverlayGlyphs")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayNone {
		t.Fatal("expected Space to close OverlayGlyphs")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayNone {
		t.Fatal("expected Escape to close OverlayGlyphs")
	}
}

func TestGlyphOverlayAspectSliderKeyboardMouseWheelAndToggles(t *testing.T) {
	const w, h = 80, 24
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ResetForSize(w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)

	// Keyboard Left/Right and [/] adjust charAspect and clamp to [MinCharAspect, MaxCharAspect].
	orig := app.CharAspectRatio()
	dirty, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), w, h)
	if dirty != DirtyView|DirtyChrome || !almostEqual(app.CharAspectRatio(), orig+fractal.CharAspectStep) {
		t.Fatalf("KeyRight aspect: dirty=%v aspect=%v", dirty, app.CharAspectRatio())
	}
	dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone), w, h)
	if dirty != DirtyView|DirtyChrome || !almostEqual(app.CharAspectRatio(), orig) {
		t.Fatalf("KeyLeft aspect: dirty=%v aspect=%v", dirty, app.CharAspectRatio())
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "]", tcell.ModNone), w, h)
	if !almostEqual(app.CharAspectRatio(), orig+fractal.CharAspectStep) {
		t.Fatalf("']' aspect = %v, want %v", app.CharAspectRatio(), orig+fractal.CharAspectStep)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "[", tcell.ModNone), w, h)
	if !almostEqual(app.CharAspectRatio(), orig) {
		t.Fatalf("'[' aspect = %v, want %v", app.CharAspectRatio(), orig)
	}

	// Mouse slider midpoint -> exact 0.50, left edge -> 0.25, right edge -> 1.00, drag continues off-row.
	modes := app.availableGlyphModesLocked()
	curIdx := glyphModeIndex(modes, app.OverlaySnapshot().GlyphMode)
	sy, tx0, tx1, ok := glyphAspectSliderRect(w, h, curIdx, len(modes))
	if !ok {
		t.Fatal("expected glyphAspectSliderRect to fit on 80x24")
	}
	mid := tx0 + (tx1-tx0-1)/2
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(tx0, sy, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if dirty != DirtyView|DirtyChrome || !app.ChromeSnapshot().DraggingAspect {
		t.Fatalf("slider press: dirty=%v dragging=%v", dirty, app.ChromeSnapshot().DraggingAspect)
	}
	if app.CharAspectRatio() != fractal.MinCharAspect {
		t.Fatalf("left edge aspect = %v, want %v", app.CharAspectRatio(), fractal.MinCharAspect)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(mid, sy-3, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if app.CharAspectRatio() != fractal.DefaultCharAspect {
		t.Fatalf("midpoint off-row drag aspect = %v, want %v", app.CharAspectRatio(), fractal.DefaultCharAspect)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(tx1-1, sy+2, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if app.CharAspectRatio() != fractal.MaxCharAspect {
		t.Fatalf("right edge off-row drag aspect = %v, want %v", app.CharAspectRatio(), fractal.MaxCharAspect)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(tx1-1, sy+2, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ChromeSnapshot().DraggingAspect {
		t.Fatal("expected DraggingAspect=false after release")
	}

	// Wheel over aspect slider row steps charAspect; wheel over list scrolls glyph mode.
	app.HandleMouseEvent(tcell.NewEventMouse(mid, sy, tcell.WheelDown, tcell.ModNone), w, h)
	if !almostEqual(app.CharAspectRatio(), fractal.MaxCharAspect-fractal.CharAspectStep) {
		t.Fatalf("wheel down on slider = %v, want %v", app.CharAspectRatio(), fractal.MaxCharAspect-fractal.CharAspectStep)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(mid, sy, tcell.WheelUp, tcell.ModNone), w, h)
	if !almostEqual(app.CharAspectRatio(), fractal.MaxCharAspect) {
		t.Fatalf("wheel up on slider = %v, want %v", app.CharAspectRatio(), fractal.MaxCharAspect)
	}
	prevMode := app.OverlaySnapshot().GlyphMode
	app.mu.Lock()
	app.lastOverlayWheelAt = time.Time{}
	app.mu.Unlock()
	app.HandleMouseEvent(tcell.NewEventMouse(10, 3, tcell.WheelDown, tcell.ModNone), w, h)
	if app.OverlaySnapshot().GlyphMode == prevMode {
		t.Fatal("wheel down on glyph list did not advance glyph mode")
	}

	// Move to Braille (which supports Glow) before testing Attrs, Glow, Invert toggles.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	// Clicking Attrs, Glow, Invert toggles without closing overlay.
	curIdx = glyphModeIndex(modes, app.OverlaySnapshot().GlyphMode)
	rects, ok := glyphToggleRects(w, h, curIdx, len(modes))
	if !ok {
		t.Fatal("expected glyphToggleRects to fit on 80x24")
	}
	wasAttrs := app.ShadingSnapshot().UseAttrs
	app.HandleMouseEvent(tcell.NewEventMouse(rects[0].x0+1, rects[0].y, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(rects[0].x0+1, rects[0].y, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ShadingSnapshot().UseAttrs == wasAttrs || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("clicking Attrs: useAttrs=%v overlay=%v", app.ShadingSnapshot().UseAttrs, app.ActiveOverlay())
	}

	wasGlow := app.ShadingSnapshot().GlowMode
	app.HandleMouseEvent(tcell.NewEventMouse(rects[1].x0+1, rects[1].y, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(rects[1].x0+1, rects[1].y, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ShadingSnapshot().GlowMode == wasGlow || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("clicking Glow: glowMode=%v overlay=%v", app.ShadingSnapshot().GlowMode, app.ActiveOverlay())
	}

	wasInvert := app.ShadingSnapshot().Invert
	app.HandleMouseEvent(tcell.NewEventMouse(rects[2].x0+1, rects[2].y, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(rects[2].x0+1, rects[2].y, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ShadingSnapshot().Invert == wasInvert || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("clicking Invert: invert=%v overlay=%v", app.ShadingSnapshot().Invert, app.ActiveOverlay())
	}

	// Keyboard a/f/i inside OverlayGlyphs toggle the same flags.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModNone), w, h)
	if app.ShadingSnapshot().UseAttrs != wasAttrs {
		t.Fatal("'a' in OverlayGlyphs did not restore UseAttrs")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModNone), w, h)
	if app.ShadingSnapshot().GlowMode != palette.GlowOn {
		t.Fatalf("'l' from GlowOff should flip to GlowOn, got %v", app.ShadingSnapshot().GlowMode)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModNone), w, h)
	if app.ShadingSnapshot().GlowMode != palette.GlowOff {
		t.Fatalf("'l' from GlowOn should flip to GlowOff, got %v", app.ShadingSnapshot().GlowMode)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "L", tcell.ModNone), w, h)
	if app.ShadingSnapshot().GlowMode != palette.GlowAuto {
		t.Fatalf("'L' should reset GlowMode to GlowAuto, got %v", app.ShadingSnapshot().GlowMode)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "i", tcell.ModNone), w, h)
	if app.ShadingSnapshot().Invert != wasInvert {
		t.Fatal("'i' in OverlayGlyphs did not restore Invert")
	}

	// Clicking a glyph row selects that mode; clicking outside closes the overlay.
	layout, _, ok := computeGlyphModalLayout(w, h, len(modes), curIdx)
	if !ok {
		t.Fatal("expected computeGlyphModalLayout to succeed")
	}
	app.HandleMouseEvent(tcell.NewEventMouse(layout.x0+4, layout.itemY0, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(layout.x0+4, layout.itemY0, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.OverlaySnapshot().GlyphMode != modes[0] || app.ActiveOverlay() != OverlayGlyphs {
		t.Fatalf("clicking first row: mode=%v overlay=%v", app.OverlaySnapshot().GlyphMode, app.ActiveOverlay())
	}
	app.HandleMouseEvent(tcell.NewEventMouse(w-1, h-1, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayNone {
		t.Fatalf("clicking outside did not dismiss OverlayGlyphs: overlay=%v", app.ActiveOverlay())
	}
}

func TestGlyphOverlayCustomModesAndRenderingVariants(t *testing.T) {
	// Custom ramp and custom bag modes appear in availableGlyphModes and render.
	rampModes := availableGlyphModes(" .:#", palette.GlyphCustom)
	if rampModes[len(rampModes)-1] != palette.GlyphCustom {
		t.Fatalf("expected GlyphCustom at end, got %v", rampModes)
	}
	bagModes := availableGlyphModes(" .=#", palette.GlyphCustomBag)
	if bagModes[len(bagModes)-1] != palette.GlyphCustomBag {
		t.Fatalf("expected GlyphCustomBag at end, got %v", bagModes)
	}

	// Normal 80x24 render with custom ramp.
	scr := newMockScreen(80, 24, 256)
	scr.Clear()
	sh := ShadingState{
		ColorMode:       palette.ModeTrueColor,
		GlyphMode:       palette.GlyphCustom,
		CustomGlyphs:    " .:#",
		CustomGlyphMode: palette.GlyphCustom,
		UseAttrs:        true,
	}
	drawGlyphsOverlay(scr, sh, 0.50, false, 1, defaultOverlayTheme)
	var all strings.Builder
	for y := range scr.h {
		all.WriteString(screenRow(scr, y))
		all.WriteByte('\n')
	}
	text := all.String()
	for _, want := range []string{"Glyphs", "half", "quad", "custom", "Aspect", "0.50", "Attrs", "Glow", "Invert"} {
		if !strings.Contains(text, want) {
			t.Errorf("normal glyph overlay missing %q", want)
		}
	}

	// Compact pane fallback.
	compact := newMockScreen(20, 6, 256)
	compact.Clear()
	drawGlyphsOverlay(compact, sh, 0.50, false, 1, defaultOverlayTheme)
	if got := screenRow(compact, 0); strings.TrimSpace(got) == "" {
		t.Fatal("compact glyph overlay rendered empty first row")
	}

	// Mono + light scheme render without panic.
	monoScr := newMockScreen(80, 24, 1)
	monoScr.Clear()
	monoSh := ShadingState{
		ColorMode:   palette.ModeMono,
		GlyphMode:   palette.GlyphASCII,
		ColorScheme: palette.SchemeLight,
	}
	drawGlyphsOverlay(monoScr, monoSh, 0.50, true, 1, overlayThemeForMode(palette.ModeMono, palette.SchemeLight))
	if !strings.Contains(screenRow(monoScr, 1), "Glyphs") {
		t.Fatal("mono light-scheme glyph overlay missing title")
	}
}

func TestPaletteModalDividerDoesNotOverwriteSlider(t *testing.T) {
	w, h := 80, 24
	scr := newMockScreen(w, h, 1<<24)
	scr.Clear()
	sh := ShadingState{
		PaletteIdx: 0,
		ColorMode:  palette.ModeTrueColor,
		ColorScale: palette.DefaultColorScale,
	}
	drawPalettesOverlay(scr, sh, false, 1, defaultOverlayTheme)

	layout, sliderY, ok := computePaletteModalLayout(w, h, palette.Count(), sh.PaletteIdx)
	if !ok || sliderY < 0 {
		t.Fatalf("expected palette modal layout with slider, ok=%v sliderY=%d", ok, sliderY)
	}
	divY := sliderY - 1
	if got := scr.cells[divY*w+layout.x0].str; got != "├" {
		t.Fatalf("divider left border at y=%d got %q, want ├", divY, got)
	}
	if got := scr.cells[divY*w+layout.x0+layout.w-1].str; got != "┤" {
		t.Fatalf("divider right border at y=%d got %q, want ┤", divY, got)
	}
	if got := scr.cells[sliderY*w+layout.x0].str; got != "│" {
		t.Fatalf("slider row left border at y=%d got %q, want │ (divider overwrote slider)", sliderY, got)
	}
	if got := scr.cells[sliderY*w+layout.x0+layout.w-1].str; got != "│" {
		t.Fatalf("slider row right border at y=%d got %q, want │ (divider overwrote slider)", sliderY, got)
	}
}

func TestExplicitDitherSurvivesPaletteScroll(t *testing.T) {
	w, h := 80, 24
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(w, h, config.Options{PaletteIndex: palette.IndexByName("Sunset")})

	// User explicitly enables Dither on a smooth palette.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone), w, h)
	if app.ShadingSnapshot().DitherMode != palette.DitherBayer {
		t.Fatal("expected DitherBayer after pressing 'd'")
	}

	// Open palette picker and move to a discrete palette, then back to a smooth one.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), w, h)
	app.mu.Lock()
	app.applyPaletteIdxLocked(palette.IndexByName("GameBoy"))
	app.applyPaletteIdxLocked(palette.IndexByName("Viridis"))
	app.mu.Unlock()

	if got := app.ShadingSnapshot().DitherMode; got != palette.DitherBayer {
		t.Fatalf("explicit DitherBayer was overwritten when scrolling palettes: got %v", got)
	}
}

func TestDualFreqAppliesToMosaicAndPCB(t *testing.T) {
	w, h := 24, 12
	for _, gm := range []palette.GlyphMode{palette.GlyphMosaic, palette.GlyphPCB} {
		sx, sy := gm.SubpixelScale()
		vp := fractal.DefaultViewportForSize(w, h, fractal.DefaultCharAspect)
		buf := fractal.NewFrameBufferWithIter(w*sx, h*sy, vp, 128)
		fractal.RefineBuffer(buf, nil, nil)

		base := ShadingState{
			PaletteIdx: palette.IndexByName("Viridis"),
			ColorMode:  palette.ModeTrueColor,
			GlyphMode:  gm,
			ColorScale: 1.0,
		}
		df := base
		df.DualFreq = true

		sBase := newMockScreen(w, h, 1<<24)
		sDF := newMockScreen(w, h, 1<<24)
		PresentBuffer(sBase, buf, OverlayState{ShadingState: base})
		PresentBuffer(sDF, buf, OverlayState{ShadingState: df})

		diffs := 0
		for i := range sBase.cells {
			if sBase.cells[i] != sDF.cells[i] {
				diffs++
			}
		}
		if diffs == 0 {
			t.Fatalf("glyph mode %s produced identical output with DualFreq=false vs DualFreq=true", gm)
		}
	}
}

func TestDirtyBlockRenderInvalidatesOnDualFreqRangeShift(t *testing.T) {
	w, h := 16, 8
	gm := palette.GlyphHalf
	sx, sy := gm.SubpixelScale()
	vp := fractal.DefaultViewportForSize(w, h, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBufferWithIter(w*sx, h*sy, vp, 128)
	fractal.RefineBuffer(buf, nil, nil)

	sh := ShadingState{
		PaletteIdx: palette.IndexByName("Viridis"),
		ColorMode:  palette.ModeTrueColor,
		GlyphMode:  gm,
		DualFreq:   true,
		ColorScale: 1.0,
	}
	scr := newMockScreen(w, h, 1<<24)
	layer := &fractalLayer{}
	renderFractalLayerCells(scr, layer, buf, sh)

	// Simulate a new high-escape pixel shifting buf.LogEscapeRange() on a dirty update.
	origHi := layer.monoHi
	buf.Vals[0] = 50000
	buf.States[0] = fractal.PixelExact
	dirtyW := (buf.W + fractal.DirtyBlockSize - 1) / fractal.DirtyBlockSize
	dirtyH := (buf.H + fractal.DirtyBlockSize - 1) / fractal.DirtyBlockSize
	dirty := make([]bool, dirtyW*dirtyH)
	dirty[0] = true

	renderFractalLayerCellsDirty(scr, layer, buf, sh, dirty, dirtyW, dirtyH)
	if layer.monoHi == origHi {
		t.Fatalf("expected dirty render to detect LogEscapeRange shift in DualFreq mode (monoHi stayed %.3f)", layer.monoHi)
	}
}
