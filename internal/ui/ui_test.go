// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

const eps = 1e-9

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= eps
}

// mockScreen is a minimal in-memory tcell.Screen for testing cell presentation
// without relying on removed tcell v2 SimulationScreen.
type mockScreen struct {
	tcell.Screen
	w, h   int
	colors int
	cells  []mockCell
}

type mockCell struct {
	str   string
	style tcell.Style
}

func newMockScreen(w, h, colors int) *mockScreen {
	m := &mockScreen{colors: colors}
	m.SetSize(w, h)
	return m
}

func (m *mockScreen) SetSize(w, h int) {
	m.w, m.h = w, h
	m.cells = make([]mockCell, w*h)
}

func (m *mockScreen) Size() (int, int) {
	return m.w, m.h
}

func (m *mockScreen) Colors() int {
	return m.colors
}

func (m *mockScreen) Put(x, y int, str string, style tcell.Style) (string, int) {
	if x >= 0 && x < m.w && y >= 0 && y < m.h {
		m.cells[y*m.w+x] = mockCell{str: str, style: style}
	}
	return "", 1
}

func (m *mockScreen) Get(x, y int) (string, tcell.Style, int) {
	if x >= 0 && x < m.w && y >= 0 && y < m.h {
		c := m.cells[y*m.w+x]
		return c.str, c.style, 1
	}
	return "", tcell.StyleDefault, 0
}

func (m *mockScreen) Show() {}

func TestPrimaryClickCentersAndZoomsOneLevel(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	clickX, clickY := 20, 6

	origVP := app.ViewportSnapshot()
	targetRe, targetIm := origVP.CellToComplex(clickX, clickY, w, h)

	if app.HandleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected press alone not to change viewport")
	}
	if app.HandleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected duplicate press at same cell not to change viewport")
	}
	if !app.HandleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonNone, tcell.ModNone), w, h) {
		t.Fatalf("expected click release to change viewport")
	}

	got := app.ViewportSnapshot()
	gotCenterRe := (got.X0 + got.X1) / 2.0
	gotCenterIm := (got.Y0 + got.Y1) / 2.0

	if !almostEqual(gotCenterRe, targetRe) || !almostEqual(gotCenterIm, targetIm) {
		t.Errorf("click did not center target: got center (%v, %v), want (%v, %v)", gotCenterRe, gotCenterIm, targetRe, targetIm)
	}
	if !almostEqual(got.Width(), origVP.Width()/clickZoomFactor) {
		t.Errorf("click width = %v, want %v", got.Width(), origVP.Width()/clickZoomFactor)
	}
	if !almostEqual(got.Height(), origVP.Height()/clickZoomFactor) {
		t.Errorf("click height = %v, want %v", got.Height(), origVP.Height()/clickZoomFactor)
	}
}

func TestClickAndDragPansWithoutZooming(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	startX, startY := 30, 10
	endX, endY := 50, 16

	origVP := app.ViewportSnapshot()
	grabRe, grabIm := origVP.CellToComplex(startX, startY, w, h)

	app.HandleMouseEvent(tcell.NewEventMouse(startX, startY, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if !app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected drag motion to pan viewport")
	}
	if !app.HandleMouseEvent(tcell.NewEventMouse(endX, endY, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected second drag motion to pan viewport")
	}
	app.HandleMouseEvent(tcell.NewEventMouse(endX, endY, tcell.ButtonNone, tcell.ModNone), w, h)

	got := app.ViewportSnapshot()
	if !almostEqual(got.Width(), origVP.Width()) || !almostEqual(got.Height(), origVP.Height()) {
		t.Errorf("drag changed zoom: got (%v x %v), want (%v x %v)", got.Width(), got.Height(), origVP.Width(), origVP.Height())
	}

	afterRe, afterIm := got.CellToComplex(endX, endY, w, h)
	if !almostEqual(afterRe, grabRe) || !almostEqual(afterIm, grabIm) {
		t.Errorf("grabbed point drifted: at end cell got (%v, %v), want (%v, %v)", afterRe, afterIm, grabRe, grabIm)
	}
}

func TestDragOutAndBackDoesNotClickZoom(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	origVP := app.ViewportSnapshot()

	app.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(15, 12, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonNone, tcell.ModNone), w, h)

	got := app.ViewportSnapshot()
	if got != origVP {
		t.Errorf("drag out and back should restore exact viewport without zooming: got %+v, want %+v", got, origVP)
	}
}

func TestPressReleaseWithoutMotionEventsStillPans(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	origVP := app.ViewportSnapshot()
	grabRe, grabIm := origVP.CellToComplex(10, 5, w, h)

	app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if !app.HandleMouseEvent(tcell.NewEventMouse(25, 11, tcell.ButtonNone, tcell.ModNone), w, h) {
		t.Fatalf("expected press+release at different cells to pan")
	}

	got := app.ViewportSnapshot()
	afterRe, afterIm := got.CellToComplex(25, 11, w, h)
	if !almostEqual(afterRe, grabRe) || !almostEqual(afterIm, grabIm) {
		t.Errorf("press+release pan mismatch: got (%v, %v), want (%v, %v)", afterRe, afterIm, grabRe, grabIm)
	}
	if !almostEqual(got.Width(), origVP.Width()) {
		t.Errorf("press+release pan should not zoom")
	}
}

func TestScrollWheelZoomsAtPointerAndInverts(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	px, py := 60, 18

	origVP := app.ViewportSnapshot()
	anchorRe, anchorIm := origVP.CellToComplex(px, py, w, h)

	if !app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.WheelUp, tcell.ModNone), w, h) {
		t.Fatalf("expected WheelUp to change viewport")
	}
	zoomedIn := app.ViewportSnapshot()
	if !(zoomedIn.Width() < origVP.Width()) {
		t.Errorf("expected WheelUp to zoom in: new width %v >= orig %v", zoomedIn.Width(), origVP.Width())
	}
	gotRe, gotIm := zoomedIn.CellToComplex(px, py, w, h)
	if !almostEqual(gotRe, anchorRe) || !almostEqual(gotIm, anchorIm) {
		t.Errorf("WheelUp moved anchor point: got (%v, %v), want (%v, %v)", gotRe, gotIm, anchorRe, anchorIm)
	}

	if !app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.WheelDown, tcell.ModNone), w, h) {
		t.Fatalf("expected WheelDown to change viewport")
	}
	restored := app.ViewportSnapshot()
	if !almostEqual(restored.X0, origVP.X0) || !almostEqual(restored.X1, origVP.X1) ||
		!almostEqual(restored.Y0, origVP.Y0) || !almostEqual(restored.Y1, origVP.Y1) {
		t.Errorf("WheelUp followed by WheelDown did not restore viewport: got %+v, want %+v", restored, origVP)
	}
}

func TestCoordStatusAndHUDToggle(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	app.ApplyStartupOptions(w, h, config.Options{PaletteIndex: -1})

	// View change sets a transient coordinate/zoom status message.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), w, h)
	ov := app.OverlaySnapshot()
	if ov.HUD != "" || !strings.Contains(ov.Status, "1.20x") {
		t.Fatalf("after '+': status=%q hud=%q", ov.Status, ov.HUD)
	}

	// 'h' pins the HUD on screen without bumping viewport generation.
	gen := app.Generation()
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone), w, h)
	if app.Generation() != gen {
		t.Fatalf("toggling HUD should not bump viewport generation")
	}
	ov = app.OverlaySnapshot()
	if ov.HUD == "" || !strings.Contains(ov.HUD, "1.20x") || ov.Status != "" {
		t.Fatalf("with HUD pinned: status=%q hud=%q", ov.Status, ov.HUD)
	}

	// Zooming out past MaxViewportSpan clamps cleanly and alerts the user.
	for range 30 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModNone), w, h)
	}
	if vp := app.ViewportSnapshot(); vp.Width() > fractal.MaxViewportSpan || vp.Height() > fractal.MaxViewportSpan {
		t.Fatalf("viewport exceeded MaxViewportSpan: %vx%v", vp.Width(), vp.Height())
	}
	if ov := app.OverlaySnapshot(); !strings.Contains(ov.Status, "Max zoom-out reached") {
		t.Fatalf("expected max zoom-out alert, got %q", ov.Status)
	}

	// Second 'h' hides the HUD.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.HUD != "" || !strings.Contains(ov.Status, "HUD: off") {
		t.Fatalf("after second 'h': status=%q hud=%q", ov.Status, ov.HUD)
	}
}

func TestSecondaryClickZoomsOutAtPointer(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	px, py := 15, 8
	orig := app.ViewportSnapshot()
	anchorRe, anchorIm := orig.CellToComplex(px, py, w, h)

	app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonSecondary, tcell.ModNone), w, h)
	if app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonSecondary, tcell.ModNone), w, h) {
		t.Fatalf("expected held secondary button not to spam zoom")
	}
	if !app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonNone, tcell.ModNone), w, h) {
		t.Fatalf("expected secondary release to zoom out")
	}

	got := app.ViewportSnapshot()
	if !almostEqual(got.Width(), orig.Width()*clickZoomFactor) {
		t.Errorf("secondary click width = %v, want %v", got.Width(), orig.Width()*clickZoomFactor)
	}
	gotRe, gotIm := got.CellToComplex(px, py, w, h)
	if !almostEqual(gotRe, anchorRe) || !almostEqual(gotIm, anchorIm) {
		t.Errorf("secondary click moved anchor: got (%v, %v), want (%v, %v)", gotRe, gotIm, anchorRe, anchorIm)
	}
}

func TestPresentBufferUsesCorrectSubpixelRows(t *testing.T) {
	scr := newMockScreen(10, 6, 256)
	vp := fractal.DefaultViewport()
	buf := fractal.NewFrameBuffer(10, 12, vp)
	fractal.RefineBuffer(buf, nil, nil)

	overlay := OverlayState{
		PaletteIdx: 0,
		ColorMode:  palette.Mode256,
		ColorScale: palette.DefaultColorScale,
	}
	PresentBuffer(scr, buf, overlay)

	w, h := scr.Size()
	pal := palette.At(0)
	for x := range w {
		r := vp.SubpixelXToReal(x, w)
		for row := range h {
			str, style, _ := scr.Get(x, row)
			if str != "▄" {
				t.Fatalf("cell (%d,%d) str = %q, want '▄'", x, row, str)
			}
			bg := style.GetBackground()
			fg := style.GetForeground()

			wantBg := pixelColor(fractal.Eval(r, vp.SubpixelYToImag(row*2, h*2), fractal.DefaultMaxIter), fractal.PixelExact, pal, palette.Mode256, palette.DefaultColorScale)
			wantFg := pixelColor(fractal.Eval(r, vp.SubpixelYToImag(row*2+1, h*2), fractal.DefaultMaxIter), fractal.PixelExact, pal, palette.Mode256, palette.DefaultColorScale)

			if bg != wantBg || fg != wantFg {
				t.Fatalf("cell (%d,%d): got (bg=%v, fg=%v), want (bg=%v, fg=%v)", x, row, bg, fg, wantBg, wantFg)
			}
		}
	}
}

func TestKeyboardPanReusesBufferExactly(t *testing.T) {
	app := NewState()
	termW, termH := 40, 20
	subH := termH * 2

	buf1 := fractal.NewFrameBuffer(termW, subH, app.ViewportSnapshot())
	fractal.RefineBuffer(buf1, nil, nil)

	changed, shouldQuit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), termW, termH)
	if !changed || shouldQuit {
		t.Fatalf("expected KeyRight to change viewport without quitting")
	}

	buf2 := fractal.NewFrameBuffer(termW, subH, app.ViewportSnapshot())
	buf2.ReprojectFrom(buf1)

	step := fractal.PanStepCells(termW)
	wantComputed := step * subH
	_, computed := fractal.RefineBuffer(buf2, nil, nil)
	if computed != wantComputed {
		t.Fatalf("KeyRight refine computed = %d, want %d (only newly exposed %d columns)", computed, wantComputed, step)
	}
}

func TestHelpOverlayToggleAndDismissal(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	origGen := app.Generation()

	// '?' opens help without bumping viewport generation.
	redraw, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	if !redraw || quit || !app.HelpVisible() {
		t.Fatalf("expected '?' to open help: redraw=%v quit=%v visible=%v", redraw, quit, app.HelpVisible())
	}
	if app.Generation() != origGen {
		t.Fatalf("toggling help should not bump viewport generation")
	}

	// Esc dismisses help instead of quitting.
	redraw, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h)
	if !redraw || quit || app.HelpVisible() {
		t.Fatalf("expected Esc to dismiss help without quitting: redraw=%v quit=%v visible=%v", redraw, quit, app.HelpVisible())
	}

	// Esc when help is closed quits the app.
	_, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h)
	if !quit {
		t.Fatalf("expected Esc to quit when help is closed")
	}

	// F1 opens, Backspace dismisses (tcell v3 delivers KeyBackspace).
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyF1, "", tcell.ModNone), w, h)
	if !app.HelpVisible() {
		t.Fatalf("expected F1 to open help")
	}
	redraw, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModNone), w, h)
	if !redraw || quit || app.HelpVisible() {
		t.Fatalf("expected Backspace to dismiss help")
	}

	// '?' opens, mouse click dismisses without modifying viewport.
	origVP := app.ViewportSnapshot()
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	if !app.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected mouse click to dismiss help")
	}
	if app.HelpVisible() || app.ViewportSnapshot() != origVP {
		t.Fatalf("expected mouse click to dismiss help without changing viewport")
	}

	// 'q' quits even while help is open.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	_, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone), w, h)
	if !quit {
		t.Fatalf("expected 'q' to quit while help is open")
	}

	// Ctrl+C in both legacy (KeyCtrlC) and advanced (KeyRune "c" + ModCtrl) modes quits.
	_, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyCtrlC, "", tcell.ModCtrl), w, h)
	if !quit {
		t.Fatalf("expected KeyCtrlC to quit")
	}
	_, quit = app.HandleKeyEvent(tcell.NewEventKeyEx(tcell.KeyRune, "c", tcell.ModCtrl, true, 0, 1), w, h)
	if !quit {
		t.Fatalf("expected Kitty/extended Ctrl+C to quit")
	}
}

func TestExtendedKeyboardShortcuts(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	orig := app.ViewportSnapshot()

	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), w, h)
	if !almostEqual(app.ViewportSnapshot().Width(), orig.Width()/keyZoomFactor) {
		t.Fatalf("expected '+' to zoom in by %vx", keyZoomFactor)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModNone), w, h)
	if !almostEqual(app.ViewportSnapshot().Width(), orig.Width()) {
		t.Fatalf("expected '-' to invert '+'")
	}

	// PgUp / PgDn and Home work as quiet aliases.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyPgUp, "", tcell.ModNone), w, h)
	if !almostEqual(app.ViewportSnapshot().Width(), orig.Width()/keyZoomFactor) {
		t.Fatalf("expected PgUp to zoom in")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyPgDn, "", tcell.ModNone), w, h)
	if !almostEqual(app.ViewportSnapshot().Width(), orig.Width()) {
		t.Fatalf("expected PgDn to zoom out")
	}

	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "=", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModNone), w, h)
	wantReset := fractal.DefaultViewportForSize(w, h, fractal.DefaultCharAspect)
	if app.ViewportSnapshot() != wantReset {
		t.Fatalf("expected 'r' to reset viewport to %+v, got %+v", wantReset, app.ViewportSnapshot())
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone), w, h)
	if app.ViewportSnapshot() != wantReset {
		t.Fatalf("expected Home to reset viewport")
	}

	appNormal := NewState()
	appFast := NewState()
	appNormal.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), w, h)
	appFast.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift), w, h)
	dxNormal := appNormal.ViewportSnapshot().X0 - orig.X0
	dxFast := appFast.ViewportSnapshot().X0 - orig.X0
	if !almostEqual(dxFast, dxNormal*float64(fastPanMultiplier)) {
		t.Fatalf("Shift+Right dx=%v, want %v", dxFast, dxNormal*float64(fastPanMultiplier))
	}
}

func TestDrawHelpOverlayRendersBoxAndTitle(t *testing.T) {
	scr := newMockScreen(80, 24, 256)
	buf := fractal.NewFrameBuffer(80, 48, fractal.DefaultViewport())
	PresentBuffer(scr, buf, OverlayState{
		ShowHelp:   true,
		PaletteIdx: 0,
		ColorMode:  palette.Mode256,
		ColorScale: palette.DefaultColorScale,
	})

	x0, y0 := (80-54)/2, (24-(len(helpEntries)+4))/2
	ch, _, _ := scr.Get(x0, y0)
	if ch != "┌" {
		t.Fatalf("expected top-left border '┌' at (%d,%d), got %q", x0, y0, ch)
	}

	var topRow strings.Builder
	for x := x0; x < x0+54; x++ {
		s, _, _ := scr.Get(x, y0)
		topRow.WriteString(s)
	}
	if !strings.Contains(topRow.String(), "fractty Help") {
		t.Fatalf("expected title in top border, got %q", topRow.String())
	}

	// Very small screen should not panic.
	scr.SetSize(10, 5)
	drawHelpOverlay(scr)
}

func TestAspectRatioInteractiveTuningAndResize(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	app.ResetForSize(w, h)
	origAspect := app.CharAspectRatio()

	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "]", tcell.ModNone), w, h)
	if !almostEqual(app.CharAspectRatio(), origAspect+fractal.CharAspectStep) {
		t.Fatalf("']' charAspect = %v, want %v", app.CharAspectRatio(), origAspect+fractal.CharAspectStep)
	}
	vp := app.ViewportSnapshot()
	wantScreenAspect := (float64(w) / float64(h)) * app.CharAspectRatio()
	if !almostEqual(vp.Width()/vp.Height(), wantScreenAspect) {
		t.Fatalf("viewport aspect after ']' = %v, want %v", vp.Width()/vp.Height(), wantScreenAspect)
	}
	if ov := app.OverlaySnapshot(); !strings.Contains(ov.Status, "Char aspect:") {
		t.Fatalf("expected status pill after ']', got %q", ov.Status)
	}

	beforeCenterRe := (vp.X0 + vp.X1) / 2.0
	beforeCenterIm := (vp.Y0 + vp.Y1) / 2.0
	app.AdjustForResize(100, 40)
	after := app.ViewportSnapshot()
	if !almostEqual((after.X0+after.X1)/2.0, beforeCenterRe) || !almostEqual((after.Y0+after.Y1)/2.0, beforeCenterIm) {
		t.Fatalf("resize shifted viewport center")
	}
	wantResizeAspect := (100.0 / 40.0) * app.CharAspectRatio()
	if !almostEqual(after.Width()/after.Height(), wantResizeAspect) {
		t.Fatalf("resize viewport aspect = %v, want %v", after.Width()/after.Height(), wantResizeAspect)
	}
}

func TestBoxZoomClampsToLargerDimensionAndDrawsMarquee(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	app.ResetForSize(w, h)
	orig := app.ViewportSnapshot()

	if !app.HandleMouseEvent(tcell.NewEventMouse(30, 4, tcell.ButtonPrimary, tcell.ModAlt), w, h) {
		t.Fatalf("expected Alt+Left press to activate marquee")
	}
	if !app.HandleMouseEvent(tcell.NewEventMouse(35, 19, tcell.ButtonPrimary, tcell.ModAlt), w, h) {
		t.Fatalf("expected Alt+Left drag to update marquee")
	}
	sel := app.OverlaySnapshot().Selection
	if !sel.Active || sel.X0 != 30 || sel.Y0 != 4 || sel.X1 != 35 || sel.Y1 != 19 {
		t.Fatalf("unexpected marquee state: %+v", sel)
	}

	scr := newMockScreen(w, h, 256)
	buf := fractal.NewFrameBuffer(w, h*2, orig)
	PresentBuffer(scr, buf, OverlayState{
		Selection:  sel,
		PaletteIdx: 0,
		ColorMode:  palette.Mode256,
		ColorScale: palette.DefaultColorScale,
	})
	if ch, _, _ := scr.Get(30, 4); ch != "┌" {
		t.Fatalf("expected marquee top-left '┌' at (30,4), got %q", ch)
	}
	if ch, _, _ := scr.Get(35, 19); ch != "┘" {
		t.Fatalf("expected marquee bottom-right '┘' at (35,19), got %q", ch)
	}

	if !app.HandleMouseEvent(tcell.NewEventMouse(35, 19, tcell.ButtonNone, tcell.ModAlt), w, h) {
		t.Fatalf("expected Alt+Left release to zoom into box")
	}
	if app.OverlaySnapshot().Selection.Active {
		t.Fatalf("expected marquee to clear on release")
	}

	got := app.ViewportSnapshot()
	wantBoxH := (float64(19-4+1) / float64(h)) * orig.Height()
	wantAspect := (float64(w) / float64(h)) * app.CharAspectRatio()
	if !almostEqual(got.Height(), wantBoxH) {
		t.Fatalf("tall box zoom height = %v, want %v", got.Height(), wantBoxH)
	}
	if !almostEqual(got.Width()/got.Height(), wantAspect) {
		t.Fatalf("tall box zoom aspect = %v, want %v", got.Width()/got.Height(), wantAspect)
	}

	app2 := NewState()
	app2.ResetForSize(w, h)
	orig2 := app2.ViewportSnapshot()
	app2.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(50, 12, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(50, 12, tcell.ButtonNone, tcell.ModNone), w, h)

	got2 := app2.ViewportSnapshot()
	wantBoxW := (float64(50-10+1) / float64(w)) * orig2.Width()
	if !almostEqual(got2.Width(), wantBoxW) {
		t.Fatalf("wide right-drag box zoom width = %v, want %v", got2.Width(), wantBoxW)
	}
	if !almostEqual(got2.Width()/got2.Height(), wantAspect) {
		t.Fatalf("wide right-drag box zoom aspect = %v, want %v", got2.Width()/got2.Height(), wantAspect)
	}
}

func TestMaxZoomReachedAlert(t *testing.T) {
	app := NewState()
	w, h := 80, 24

	app.mu.Lock()
	app.vp = fractal.NewViewportCenter(fractal.DDFromFloat(-0.5), fractal.DDFromFloat(0.0), fractal.MinViewportSpan*1.1, fractal.MinViewportSpan*1.1)
	app.mu.Unlock()

	redraw, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), w, h)
	if !redraw {
		t.Fatalf("expected redraw to show max zoom alert")
	}
	if ov := app.OverlaySnapshot(); !strings.Contains(ov.Status, "Max zoom reached") {
		t.Fatalf("expected max zoom status alert on key zoom, got %q", ov.Status)
	}

	app.mu.Lock()
	app.statusMsg = ""
	app.mu.Unlock()
	if !app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelUp, tcell.ModNone), w, h) {
		t.Fatalf("expected redraw to show max zoom alert on WheelUp")
	}
	if ov := app.OverlaySnapshot(); !strings.Contains(ov.Status, "Max zoom reached") {
		t.Fatalf("expected max zoom status alert on WheelUp, got %q", ov.Status)
	}
}

func TestPaletteCyclingColorDensityIterationsAndStartupOptions(t *testing.T) {
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	gen0 := app.Generation()
	auroraIdx := palette.IndexByName("Aurora")
	if app.OverlaySnapshot().PaletteIdx != auroraIdx {
		t.Fatalf("expected truecolor default palette Aurora (%d), got %d", auroraIdx, app.OverlaySnapshot().PaletteIdx)
	}

	redraw, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), 80, 24)
	if !redraw || quit {
		t.Fatalf("expected 'c' to trigger redraw without quitting")
	}
	if app.Generation() != gen0 {
		t.Fatalf("cycling palette should not bump viewport generation")
	}
	wantNext := (auroraIdx + 1) % palette.Count()
	ov := app.OverlaySnapshot()
	if ov.PaletteIdx != wantNext || ov.ColorMode != palette.ModeTrueColor || !strings.Contains(ov.Status, palette.At(wantNext).Name) {
		t.Fatalf("after 'c': %+v", ov)
	}

	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "C", tcell.ModNone), 80, 24)
	if app.OverlaySnapshot().PaletteIdx != auroraIdx {
		t.Fatalf("after 'C': palIdx=%d, want %d", app.OverlaySnapshot().PaletteIdx, auroraIdx)
	}

	// '.' increases color density without bumping viewport generation.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, ".", tcell.ModNone), 80, 24)
	if app.Generation() != gen0 {
		t.Fatalf("color density change should not bump viewport generation")
	}
	if ov := app.OverlaySnapshot(); !(ov.ColorScale > palette.DefaultColorScale) || !strings.Contains(ov.Status, "Color density:") {
		t.Fatalf("after '.': scale=%v status=%q", ov.ColorScale, ov.Status)
	}

	// 'i' doubles max iterations, switches to manual mode, and bumps generation.
	baseIter := app.Snapshot().MaxIter
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "i", tcell.ModNone), 80, 24)
	if app.Generation() == gen0 {
		t.Fatalf("'i' should bump viewport generation")
	}
	snap := app.Snapshot()
	if snap.MaxIter != baseIter*2 || !strings.Contains(snap.Overlay.Status, "Max iterations:") {
		t.Fatalf("after 'i': maxIter=%d status=%q", snap.MaxIter, snap.Overlay.Status)
	}
	// Manual mode ignores auto-tuning requests.
	if app.AutoTuneIterations(app.Generation(), fractal.IterStats{Total: 100, Unresolved: 100}) {
		t.Fatalf("auto-tuning should be disabled after manual 'i'")
	}

	// 'I' decrements immediately even after hitting the upper cap (no wind-up).
	for range 40 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "i", tcell.ModNone), 80, 24)
	}
	if got := app.Snapshot().MaxIter; got != fractal.MaxMaxIter {
		t.Fatalf("expected cap at %d, got %d", fractal.MaxMaxIter, got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "I", tcell.ModNone), 80, 24)
	if got := app.Snapshot().MaxIter; got != fractal.MaxMaxIter/2 {
		t.Fatalf("first 'I' after cap = %d, want %d", got, fractal.MaxMaxIter/2)
	}

	// 'i' increments immediately even after hitting the lower cap (no wind-up).
	for range 40 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "I", tcell.ModNone), 80, 24)
	}
	if got := app.Snapshot().MaxIter; got != fractal.MinMaxIter {
		t.Fatalf("expected floor at %d, got %d", fractal.MinMaxIter, got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "i", tcell.ModNone), 80, 24)
	if got := app.Snapshot().MaxIter; got != fractal.MinMaxIter*2 {
		t.Fatalf("first 'i' after floor = %d, want %d", got, fractal.MinMaxIter*2)
	}

	// Key release events (Pressed == false) are ignored.
	beforeRelease := app.Snapshot().MaxIter
	if redraw, _ := app.HandleKeyEvent(tcell.NewEventKeyEx(tcell.KeyRune, "I", tcell.ModNone, false, 0, 1), 80, 24); redraw || app.Snapshot().MaxIter != beforeRelease {
		t.Fatalf("expected key release event to be ignored")
	}

	// Startup options test.
	app.ApplyStartupOptions(80, 24, config.Options{
		HasCustomCenter: true,
		CenterRe:        -0.7436,
		CenterIm:        0.1318,
		Zoom:            1000,
		PaletteIndex:    palette.IndexByName("Fire"),
		IterOverride:    3500,
	})
	snap2 := app.Snapshot()
	if !almostEqual(snap2.VP.CX.Float64(), -0.7436) || !almostEqual(snap2.VP.CY.Float64(), 0.1318) {
		t.Fatalf("unexpected startup center: (%v, %v)", snap2.VP.CX.Float64(), snap2.VP.CY.Float64())
	}
	if !almostEqual(snap2.VP.Height(), 2.0/1000.0) {
		t.Fatalf("unexpected startup zoom height: %v, want %v", snap2.VP.Height(), 2.0/1000.0)
	}
	if palette.At(snap2.Overlay.PaletteIdx).Name != "Fire" || snap2.MaxIter != 3500 {
		t.Fatalf("unexpected startup palette/iter: pal=%s iter=%d", palette.At(snap2.Overlay.PaletteIdx).Name, snap2.MaxIter)
	}
}

func TestAutoIterations(t *testing.T) {
	app := NewState()
	app.ApplyStartupOptions(80, 24, config.Options{PaletteIndex: -1})
	if got := app.Snapshot().MaxIter; got != fractal.DefaultMaxIter {
		t.Fatalf("launch maxIter = %d, want %d", got, fractal.DefaultMaxIter)
	}

	// A bigger terminal (smaller font) resolves finer detail and gets more iterations.
	big := NewState()
	big.ApplyStartupOptions(320, 100, config.Options{PaletteIndex: -1})
	if got := big.Snapshot().MaxIter; !(got > fractal.DefaultMaxIter) {
		t.Fatalf("high-res launch maxIter = %d, want > %d", got, fractal.DefaultMaxIter)
	}

	truncated := fractal.IterStats{Total: 1000, Escaped: 800, NearLimit: 50}
	healthy := fractal.IterStats{Total: 1000, Escaped: 800}

	// Stale generations and healthy frames do not change anything.
	gen := app.Generation()
	if app.AutoTuneIterations(gen-1, truncated) || app.AutoTuneIterations(gen, healthy) {
		t.Fatalf("auto-tune should ignore stale generations and healthy frames")
	}

	// An under-iterated frame doubles the limit and bumps the generation.
	if !app.AutoTuneIterations(gen, truncated) {
		t.Fatalf("expected auto-tune to raise the limit")
	}
	snap := app.Snapshot()
	if snap.MaxIter != 2*fractal.DefaultMaxIter || snap.Generation == gen || !strings.Contains(snap.Overlay.Status, "Auto iterations") {
		t.Fatalf("after auto-tune: maxIter=%d gen=%d status=%q", snap.MaxIter, snap.Generation, snap.Overlay.Status)
	}
	app.AutoTuneIterations(app.Generation(), truncated)
	if got := app.Snapshot().MaxIter; got != 4*fractal.DefaultMaxIter {
		t.Fatalf("second auto-tune maxIter = %d, want %d", got, 4*fractal.DefaultMaxIter)
	}

	// The boost survives small zoom-outs but is dropped after zooming out >10x.
	app.ApplyStartupOptions(80, 24, config.Options{PaletteIndex: -1, Zoom: 1000})
	app.AutoTuneIterations(app.Generation(), truncated)
	app.AutoTuneIterations(app.Generation(), truncated)
	for range 3 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModNone), 80, 24)
	}
	if got := app.Snapshot().MaxIter; got <= fractal.BaseMaxIter(app.ViewportSnapshot(), 80, 48) {
		t.Fatalf("boost should survive a small zoom-out, maxIter=%d", got)
	}
	for range 12 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModNone), 80, 24)
	}
	if got, base := app.Snapshot().MaxIter, fractal.BaseMaxIter(app.ViewportSnapshot(), 80, 48); got != base {
		t.Fatalf("boost should be dropped after zooming out >10x: maxIter=%d, base=%d", got, base)
	}

	// --iter pins the limit; reset restores automatic mode.
	app.ApplyStartupOptions(80, 24, config.Options{PaletteIndex: -1, IterOverride: 3000})
	if app.AutoTuneIterations(app.Generation(), truncated) || app.Snapshot().MaxIter != 3000 {
		t.Fatalf("--iter should disable auto-tuning, maxIter=%d", app.Snapshot().MaxIter)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModNone), 80, 24)
	if got := app.Snapshot().MaxIter; got != fractal.DefaultMaxIter {
		t.Fatalf("reset maxIter = %d, want %d", got, fractal.DefaultMaxIter)
	}
	if !app.AutoTuneIterations(app.Generation(), truncated) {
		t.Fatalf("auto-tuning should be re-enabled after reset")
	}
}

func TestEdgeShadingToggle(t *testing.T) {
	app := NewState()
	app.ApplyStartupOptions(80, 24, config.Options{PaletteIndex: -1})
	if !app.OverlaySnapshot().EdgeShading {
		t.Fatalf("edge shading should be on by default")
	}
	gen := app.Generation()
	redraw, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "e", tcell.ModNone), 80, 24)
	ov := app.OverlaySnapshot()
	if !redraw || ov.EdgeShading || !strings.Contains(ov.Status, "Edge shading: off") {
		t.Fatalf("after 'e': redraw=%v shading=%v status=%q", redraw, ov.EdgeShading, ov.Status)
	}
	// Shading is presentation-only: distances are always computed, so no recalculation.
	if app.Generation() != gen {
		t.Fatalf("toggling edge shading should not bump the viewport generation")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "e", tcell.ModNone), 80, 24)
	if !app.OverlaySnapshot().EdgeShading {
		t.Fatalf("second 'e' should re-enable edge shading")
	}
}
