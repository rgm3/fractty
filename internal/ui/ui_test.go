// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/glyph"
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
	w, h      int
	colors    int
	cells     []mockCell
	locked    []bool
	showCount int
	evCh      chan tcell.Event
}

type mockCell struct {
	str   string
	style tcell.Style
}

func newMockScreen(w, h, colors int) *mockScreen {
	m := &mockScreen{colors: colors, evCh: make(chan tcell.Event, 64)}
	m.SetSize(w, h)
	return m
}

func (m *mockScreen) SetSize(w, h int) {
	m.w, m.h = w, h
	m.cells = make([]mockCell, w*h)
	m.locked = make([]bool, w*h)
}

func (m *mockScreen) SetTitle(string)                 {}
func (m *mockScreen) SetStyle(tcell.Style)            {}
func (m *mockScreen) EnableMouse(...tcell.MouseFlags) {}
func (m *mockScreen) EnableFocus()                    {}
func (m *mockScreen) EnablePaste()                    {}
func (m *mockScreen) Sync()                           {}
func (m *mockScreen) Clear() {
	for i := range m.cells {
		m.cells[i] = mockCell{str: " ", style: tcell.StyleDefault}
		m.locked[i] = false
	}
}
func (m *mockScreen) EventQ() chan tcell.Event { return m.evCh }

func (m *mockScreen) LockRegion(x, y, width, height int, lock bool) {
	for row := max(y, 0); row < min(y+height, m.h); row++ {
		for col := max(x, 0); col < min(x+width, m.w); col++ {
			m.locked[row*m.w+col] = lock
		}
	}
}

func (m *mockScreen) Size() (int, int) {
	return m.w, m.h
}

func (m *mockScreen) Colors() int {
	return m.colors
}

func (m *mockScreen) Put(x, y int, str string, style tcell.Style) (string, int) {
	if str == "" {
		return "", 0
	}
	_, size := utf8.DecodeRuneInString(str)
	if x >= 0 && x < m.w && y >= 0 && y < m.h {
		m.cells[y*m.w+x] = mockCell{str: str[:size], style: style}
	}
	return str[size:], 1
}

func (m *mockScreen) Get(x, y int) (string, tcell.Style, int) {
	if x >= 0 && x < m.w && y >= 0 && y < m.h {
		c := m.cells[y*m.w+x]
		return c.str, c.style, 1
	}
	return "", tcell.StyleDefault, 0
}

func (m *mockScreen) Show() { m.showCount++ }

func TestPrimaryClickCentersAndZoomsOneLevel(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	clickX, clickY := 20, 6

	origVP := app.ViewportSnapshot()
	targetRe, targetIm := origVP.CellToComplex(clickX, clickY, w, h)

	if app.HandleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonPrimary, tcell.ModNone), w, h) != DirtyNone {
		t.Fatalf("expected press alone not to change viewport")
	}
	if app.HandleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonPrimary, tcell.ModNone), w, h) != DirtyNone {
		t.Fatalf("expected duplicate press at same cell not to change viewport")
	}
	if !app.HandleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonNone, tcell.ModNone), w, h).Has(DirtyView) {
		t.Fatalf("expected click release to trigger zoom tween")
	}
	snap := app.Snapshot()
	if !snap.Animating || snap.AnimDuration != clickZoomAnimDuration {
		t.Fatalf("expected click zoom tween (%v), got animating=%v dur=%v", clickZoomAnimDuration, snap.Animating, snap.AnimDuration)
	}
	app.FinishAnimationWithColorScale(snap.AnimID, 0)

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
	if !app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonPrimary, tcell.ModNone), w, h).Has(DirtyView) {
		t.Fatalf("expected drag motion to pan viewport")
	}
	if !app.HandleMouseEvent(tcell.NewEventMouse(endX, endY, tcell.ButtonPrimary, tcell.ModNone), w, h).Has(DirtyView) {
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

	// Dragging out and back restores the exact viewport without click-zooming.
	app2 := NewState()
	orig2 := app2.ViewportSnapshot()
	app2.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(15, 12, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonNone, tcell.ModNone), w, h)
	if got := app2.ViewportSnapshot(); got != orig2 {
		t.Errorf("drag out and back should restore exact viewport without zooming: got %+v, want %+v", got, orig2)
	}

	// Press + release at different cells still pans even without intermediate motion events.
	app3 := NewState()
	orig3 := app3.ViewportSnapshot()
	gRe, gIm := orig3.CellToComplex(10, 5, w, h)
	app3.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if !app3.HandleMouseEvent(tcell.NewEventMouse(25, 11, tcell.ButtonNone, tcell.ModNone), w, h).Has(DirtyView) {
		t.Fatalf("expected press+release at different cells to pan")
	}
	got3 := app3.ViewportSnapshot()
	aRe, aIm := got3.CellToComplex(25, 11, w, h)
	if !almostEqual(aRe, gRe) || !almostEqual(aIm, gIm) || !almostEqual(got3.Width(), orig3.Width()) {
		t.Errorf("press+release pan mismatch: got (%v, %v) w=%v, want (%v, %v) w=%v", aRe, aIm, got3.Width(), gRe, gIm, orig3.Width())
	}
}

func TestScrollWheelZoomsAtPointerAndInverts(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	px, py := 60, 18

	origVP := app.ViewportSnapshot()
	anchorRe, anchorIm := origVP.CellToComplex(px, py, w, h)

	if !app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.WheelUp, tcell.ModNone), w, h).Has(DirtyView) {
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

	if !app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.WheelDown, tcell.ModNone), w, h).Has(DirtyView) {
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

	// Space pins the HUD on screen without bumping viewport generation.
	gen := app.Generation()
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone), w, h)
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

	// Second Space hides the HUD.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.HUD != "" || !strings.Contains(ov.Status, "HUD: off") {
		t.Fatalf("after second Space: status=%q hud=%q", ov.Status, ov.HUD)
	}
}

func TestSecondaryClickZoomsOutAtPointer(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	px, py := 15, 8
	orig := app.ViewportSnapshot()
	anchorRe, anchorIm := orig.CellToComplex(px, py, w, h)

	app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonSecondary, tcell.ModNone), w, h)
	if app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonSecondary, tcell.ModNone), w, h) != DirtyNone {
		t.Fatalf("expected held secondary button not to spam zoom")
	}
	if !app.HandleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonNone, tcell.ModNone), w, h).Has(DirtyView) {
		t.Fatalf("expected secondary release to trigger zoom-out tween")
	}
	snap := app.Snapshot()
	if !snap.Animating || snap.AnimDuration != clickZoomAnimDuration {
		t.Fatalf("expected secondary click zoom-out tween, got animating=%v dur=%v", snap.Animating, snap.AnimDuration)
	}
	app.FinishAnimationWithColorScale(snap.AnimID, 0)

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
		ShadingState: ShadingState{
			PaletteIdx: 0,
			ColorMode:  palette.Mode256,
			ColorScale: palette.DefaultColorScale,
		},
	}
	PresentBuffer(scr, buf, overlay)

	w, h := scr.Size()
	pal := palette.At(0)
	for x := range w {
		for row := range h {
			str, style, _ := scr.Get(x, row)
			bg := style.GetBackground()
			fg := style.GetForeground()

			topIdx := (row*2)*w + x
			botIdx := (row*2+1)*w + x
			wantBg := shadedPixelColor(buf.Vals[topIdx], buf.Dists[topIdx], buf.States[topIdx], pal, palette.Mode256, palette.DefaultColorScale, palette.RGB{})
			wantFg := shadedPixelColor(buf.Vals[botIdx], buf.Dists[botIdx], buf.States[botIdx], pal, palette.Mode256, palette.DefaultColorScale, palette.RGB{})

			wantCh := "▄"
			if wantBg == color.Default && wantFg == color.Default {
				wantCh = " "
			} else if wantFg == color.Default {
				wantCh = "▀"
				wantBg, wantFg = color.Default, wantBg
			}
			if str != wantCh || bg != wantBg || fg != wantFg {
				t.Fatalf("cell (%d,%d): got (%q, bg=%v, fg=%v), want (%q, bg=%v, fg=%v)", x, row, str, bg, fg, wantCh, wantBg, wantFg)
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

	dirty, shouldQuit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), termW, termH)
	if !dirty.Has(DirtyView) || shouldQuit {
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
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "0", tcell.ModNone), w, h)
	snap := app.Snapshot()
	wantReset := fractal.DefaultViewportForSize(w, h, fractal.DefaultCharAspect)
	if !snap.Animating || snap.AnimTo != wantReset {
		t.Fatalf("expected '0' to fly to overview %+v, got animating=%v to=%+v", wantReset, snap.Animating, snap.AnimTo)
	}
	app.FinishAnimationWithColorScale(snap.AnimID, 0)
	if app.ViewportSnapshot() != wantReset {
		t.Fatalf("expected '0' flight to land on %+v, got %+v", wantReset, app.ViewportSnapshot())
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone), w, h)
	snapHome := app.Snapshot()
	if !snapHome.Animating || snapHome.AnimTo != wantReset {
		t.Fatalf("expected Home to fly to overview")
	}
	app.FinishAnimationWithColorScale(snapHome.AnimID, 0)
	if app.ViewportSnapshot() != wantReset {
		t.Fatalf("expected Home flight to land on overview")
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

	if app.HandleMouseEvent(tcell.NewEventMouse(30, 4, tcell.ButtonPrimary, tcell.ModAlt), w, h) != DirtyChrome {
		t.Fatalf("expected Alt+Left press to activate marquee")
	}
	if app.HandleMouseEvent(tcell.NewEventMouse(35, 19, tcell.ButtonPrimary, tcell.ModAlt), w, h) != DirtyChrome {
		t.Fatalf("expected Alt+Left drag to update marquee")
	}
	sel := app.OverlaySnapshot().Selection
	if !sel.Active || sel.X0 != 30 || sel.Y0 != 4 || sel.X1 != 35 || sel.Y1 != 19 {
		t.Fatalf("unexpected marquee state: %+v", sel)
	}

	scr := newMockScreen(w, h, 256)
	buf := fractal.NewFrameBuffer(w, h*2, orig)
	PresentBuffer(scr, buf, OverlayState{
		ChromeState: ChromeState{Selection: sel},
		ShadingState: ShadingState{
			PaletteIdx: 0,
			ColorMode:  palette.Mode256,
			ColorScale: palette.DefaultColorScale,
		},
	})
	if ch, _, _ := scr.Get(30, 4); ch != "┌" {
		t.Fatalf("expected marquee top-left '┌' at (30,4), got %q", ch)
	}
	if ch, _, _ := scr.Get(35, 19); ch != "┘" {
		t.Fatalf("expected marquee bottom-right '┘' at (35,19), got %q", ch)
	}

	if !app.HandleMouseEvent(tcell.NewEventMouse(35, 19, tcell.ButtonNone, tcell.ModAlt), w, h).Has(DirtyView) {
		t.Fatalf("expected Alt+Left release to zoom into box")
	}
	if app.OverlaySnapshot().Selection.Active {
		t.Fatalf("expected marquee to clear on release")
	}

	snap := app.Snapshot()
	if !snap.Animating || snap.AnimDuration != clickZoomAnimDuration {
		t.Fatalf("expected box zoom tween (%v), got animating=%v dur=%v", clickZoomAnimDuration, snap.Animating, snap.AnimDuration)
	}
	got := snap.AnimTo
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

	snap2 := app2.Snapshot()
	if !snap2.Animating || snap2.AnimDuration != clickZoomAnimDuration {
		t.Fatalf("expected right-drag box zoom tween (%v), got animating=%v dur=%v", clickZoomAnimDuration, snap2.Animating, snap2.AnimDuration)
	}
	got2 := snap2.AnimTo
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

	// First '+' clamps cleanly onto MinViewportSpan; once at the bound, '+' and
	// WheelUp report the max-zoom alert.
	if dirty, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), w, h); dirty != (DirtyView | DirtyChrome) {
		t.Fatalf("expected initial zoom-in to clamp to MinViewportSpan (DirtyView|DirtyChrome), got %v", dirty)
	}
	if vp := app.ViewportSnapshot(); vp.SpanY != fractal.MinViewportSpan {
		t.Fatalf("expected clamped SpanY == MinViewportSpan (%v), got %v", fractal.MinViewportSpan, vp.SpanY)
	}

	dirty, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), w, h)
	if dirty != DirtyChrome {
		t.Fatalf("expected DirtyChrome to show max zoom alert, got %v", dirty)
	}
	if ov := app.OverlaySnapshot(); !strings.Contains(ov.Status, "Max zoom") {
		t.Fatalf("expected max zoom status alert on key zoom, got %q", ov.Status)
	}

	app.mu.Lock()
	app.statusMsg = ""
	app.mu.Unlock()
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelUp, tcell.ModNone), w, h); got != DirtyChrome {
		t.Fatalf("expected DirtyChrome to show max zoom alert on WheelUp, got %v", got)
	}
	if ov := app.OverlaySnapshot(); !strings.Contains(ov.Status, "Max zoom") {
		t.Fatalf("expected max zoom status alert on WheelUp, got %q", ov.Status)
	}

	// Sub-screen box zoom at max zoom is a no-op and notifies "Max zoom".
	app.mu.Lock()
	app.statusMsg = ""
	app.userMoved = true
	origVP := app.vp
	app.mu.Unlock()
	app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonSecondary, tcell.ModNone), w, h)
	if got := app.HandleMouseEvent(tcell.NewEventMouse(50, 18, tcell.ButtonNone, tcell.ModNone), w, h); got != DirtyChrome {
		t.Fatalf("expected DirtyChrome on box zoom at max zoom, got %v", got)
	}
	if app.ViewportSnapshot() != origVP || app.Snapshot().Animating {
		t.Fatalf("expected box zoom at max zoom to be a no-op")
	}
	if got := app.OverlaySnapshot().Status; got != "Max zoom" {
		t.Fatalf("status = %q, want %q", got, "Max zoom")
	}

	// Full-axis box zoom at 1x does not report "Max zoom".
	app2 := NewState()
	app2.ResetForSize(w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(0, 10, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(w-1, 10, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app2.HandleMouseEvent(tcell.NewEventMouse(w-1, 10, tcell.ButtonNone, tcell.ModNone), w, h)
	if st := app2.OverlaySnapshot().Status; strings.Contains(st, "Max zoom") {
		t.Fatalf("full-width box zoom at 1x erroneously reported %q", st)
	}
}

func TestPaletteCyclingColorDensityIterationsAndStartupOptions(t *testing.T) {
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	gen0 := app.Generation()
	sunsetIdx := palette.IndexByName("Sunset")
	if app.OverlaySnapshot().PaletteIdx != sunsetIdx {
		t.Fatalf("expected truecolor default palette Sunset (%d), got %d", sunsetIdx, app.OverlaySnapshot().PaletteIdx)
	}

	dirty, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), 80, 24)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayPalettes {
		t.Fatalf("expected 'c' to open OverlayPalettes without quitting, got dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}
	if app.Generation() != gen0 {
		t.Fatalf("opening palette picker should not bump viewport generation")
	}

	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), 80, 24)
	if dirty != DirtyShading|DirtyChrome || quit {
		t.Fatalf("expected Down in picker to trigger shading+chrome live preview, got dirty=%v quit=%v", dirty, quit)
	}
	wantNext := (sunsetIdx + 1) % palette.Count()
	if ov := app.OverlaySnapshot(); ov.PaletteIdx != wantNext || ov.ColorMode != palette.ModeTrueColor {
		t.Fatalf("after Down in picker: palIdx=%d want %d (%+v)", ov.PaletteIdx, wantNext, ov)
	}

	// Esc closes the picker and keeps the selected palette.
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), 80, 24)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayNone {
		t.Fatalf("after Esc: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}
	if app.OverlaySnapshot().PaletteIdx != wantNext {
		t.Fatalf("after Esc: palIdx=%d, want %d", app.OverlaySnapshot().PaletteIdx, wantNext)
	}

	// Re-open, step back to the original palette, and confirm with Enter.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "C", tcell.ModNone), 80, 24)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone), 80, 24)
	dirty, quit = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), 80, 24)
	wantStatus := "Palette: " + palette.At(sunsetIdx).Name
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayNone {
		t.Fatalf("after Enter: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}
	if ov := app.OverlaySnapshot(); ov.PaletteIdx != sunsetIdx || ov.Status != wantStatus {
		t.Fatalf("after Enter: status=%q want %q (%+v)", ov.Status, wantStatus, ov)
	}

	// '.' increases color density without bumping viewport generation.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, ".", tcell.ModNone), 80, 24)
	if app.Generation() != gen0 {
		t.Fatalf("color density change should not bump viewport generation")
	}
	if ov := app.OverlaySnapshot(); !(ov.ColorScale > palette.DefaultColorScale) || !strings.Contains(ov.Status, "Color density:") {
		t.Fatalf("after '.': scale=%v status=%q", ov.ColorScale, ov.Status)
	}

	// 'n' doubles max iterations, switches to manual mode, and bumps generation.
	baseIter := app.Snapshot().MaxIter
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModNone), 80, 24)
	if app.Generation() == gen0 {
		t.Fatalf("'n' should bump viewport generation")
	}
	snap := app.Snapshot()
	if snap.MaxIter != baseIter*2 || !strings.Contains(snap.Overlay.Status, "Max iterations:") {
		t.Fatalf("after 'n': maxIter=%d status=%q", snap.MaxIter, snap.Overlay.Status)
	}
	// Manual mode ignores auto-tuning requests.
	if app.AutoTuneIterations(app.Generation(), fractal.IterStats{Total: 100, Unresolved: 100}) {
		t.Fatalf("auto-tuning should be disabled after manual 'n'")
	}

	// 'N' decrements immediately even after hitting the upper cap (no wind-up).
	for range 40 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModNone), 80, 24)
	}
	if got := app.Snapshot().MaxIter; got != fractal.MaxMaxIter {
		t.Fatalf("expected cap at %d, got %d", fractal.MaxMaxIter, got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "N", tcell.ModNone), 80, 24)
	if got := app.Snapshot().MaxIter; got != fractal.MaxMaxIter/2 {
		t.Fatalf("first 'N' after cap = %d, want %d", got, fractal.MaxMaxIter/2)
	}

	// 'n' increments immediately even after hitting the lower cap (no wind-up).
	for range 40 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "N", tcell.ModNone), 80, 24)
	}
	if got := app.Snapshot().MaxIter; got != fractal.MinManualIter {
		t.Fatalf("expected floor at %d, got %d", fractal.MinManualIter, got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModNone), 80, 24)
	if got := app.Snapshot().MaxIter; got != fractal.MinManualIter*2 {
		t.Fatalf("first 'n' after floor = %d, want %d", got, fractal.MinManualIter*2)
	}

	// Key release events (Pressed == false) are ignored.
	beforeRelease := app.Snapshot().MaxIter
	if dirty, _ := app.HandleKeyEvent(tcell.NewEventKeyEx(tcell.KeyRune, "N", tcell.ModNone, false, 0, 1), 80, 24); dirty != DirtyNone || app.Snapshot().MaxIter != beforeRelease {
		t.Fatalf("expected key release event to be ignored")
	}

	// Startup options test.
	app.ApplyStartupOptions(80, 24, config.Options{
		HasCustomCenter: true,
		CenterRe:        fractal.DDFromFloat(-0.7436),
		CenterIm:        fractal.DDFromFloat(0.1318),
		Zoom:            1000,
		PaletteIndex:    palette.IndexByName("Fire"),
		IterOverride:    3500,
	})
	snap2 := app.Snapshot()
	if !almostEqual(snap2.VP.CX.Float64(), -0.7436) || !almostEqual(snap2.VP.CY.Float64(), 0.1318) {
		t.Fatalf("unexpected startup center: (%v, %v)", snap2.VP.CX.Float64(), snap2.VP.CY.Float64())
	}
	wantH := (fractal.DefaultY1 - fractal.DefaultY0) / 1000.0
	if !almostEqual(snap2.VP.Height(), wantH) {
		t.Fatalf("unexpected startup zoom height: %v, want %v", snap2.VP.Height(), wantH)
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
	if snap.MaxIter != 2*fractal.DefaultMaxIter || snap.Generation == gen || snap.Overlay.Activity != ActivityDeepening {
		t.Fatalf("after auto-tune: maxIter=%d gen=%d activity=%v", snap.MaxIter, snap.Generation, snap.Overlay.Activity)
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

	// --iter pins the limit; bookmark 0 restores automatic mode.
	app.ApplyStartupOptions(80, 24, config.Options{PaletteIndex: -1, IterOverride: 3000})
	if app.AutoTuneIterations(app.Generation(), truncated) || app.Snapshot().MaxIter != 3000 {
		t.Fatalf("--iter should disable auto-tuning, maxIter=%d", app.Snapshot().MaxIter)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "0", tcell.ModNone), 80, 24)
	if got := app.Snapshot().MaxIter; got != fractal.DefaultMaxIter {
		t.Fatalf("reset maxIter = %d, want %d", got, fractal.DefaultMaxIter)
	}
	if !app.AutoTuneIterations(app.Generation(), truncated) {
		t.Fatalf("auto-tuning should be re-enabled after reset")
	}
}

func TestBookmarksOverlayAndAnimation(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	app.ResetForSize(w, h)

	if app.ActiveOverlay() == OverlayBookmarks {
		t.Fatalf("bookmarks overlay should start closed")
	}

	dirty, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	if dirty != DirtyChrome || quit || app.ActiveOverlay() != OverlayBookmarks {
		t.Fatalf("expected 'b' to open bookmarks overlay: dirty=%v quit=%v overlay=%v", dirty, quit, app.ActiveOverlay())
	}

	// Render into mockScreen and verify upper-left corner shows Bookmarks title.
	scr := newMockScreen(w, h, 256)
	buf := fractal.NewFrameBuffer(w, h*2, app.ViewportSnapshot())
	PresentBuffer(scr, buf, app.OverlaySnapshot())
	var topRow strings.Builder
	for x := range 30 {
		ch, _, _ := scr.Get(x, 1)
		topRow.WriteString(ch)
	}
	if !strings.Contains(topRow.String(), "Bookmarks") {
		t.Fatalf("expected upper-left bookmarks title on row 1, got %q", topRow.String())
	}

	// Navigate list with Down / Up and confirm bookmark 1 (seahorse) with Enter.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if got := app.OverlaySnapshot().BookmarkIdx; got != 1 {
		t.Fatalf("after Down: BookmarkIdx=%d, want 1", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone), w, h)
	if got := app.OverlaySnapshot().BookmarkIdx; got != 0 {
		t.Fatalf("after Up: BookmarkIdx=%d, want 0", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)

	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), w, h)
	if app.ActiveOverlay() == OverlayBookmarks {
		t.Fatalf("Enter should close bookmarks overlay")
	}
	snap := app.Snapshot()
	if !snap.Animating {
		t.Fatalf("Enter should start bookmark animation")
	}
	bm1 := config.BuiltinBookmarks[1]
	wantTo := fractal.ViewportFromCenterZoom(bm1.Re, bm1.Im, bm1.Zoom, w, h, app.CharAspectRatio())
	if !almostEqual(snap.AnimTo.CX.Float64(), wantTo.CX.Float64()) || !almostEqual(snap.AnimTo.SpanY, wantTo.SpanY) {
		t.Fatalf("AnimTo = %+v, want %+v", snap.AnimTo, wantTo)
	}

	if !app.FinishAnimationWithColorScale(snap.AnimID, 0) {
		t.Fatalf("FinishAnimation should succeed for matching AnimID")
	}
	if app.Snapshot().Animating {
		t.Fatalf("Animating should be false after FinishAnimation")
	}
	if got := app.ViewportSnapshot(); !almostEqual(got.CX.Float64(), wantTo.CX.Float64()) || !almostEqual(got.SpanY, wantTo.SpanY) {
		t.Fatalf("final viewport = %+v, want %+v", got, wantTo)
	}

	// Number key '2' jumps directly to bookmark 2; '0' flies back to overview; Esc closes without animating.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h)
	if app.ActiveOverlay() == OverlayBookmarks || app.Snapshot().Animating {
		t.Fatalf("Esc should close bookmarks without starting animation")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "2", tcell.ModNone), w, h)
	snap2 := app.Snapshot()
	if !snap2.Animating || snap2.Overlay.BookmarkIdx != 2 {
		t.Fatalf("expected '2' to animate to bookmark 2: animating=%v idx=%d", snap2.Animating, snap2.Overlay.BookmarkIdx)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModNone), w, h)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "0", tcell.ModNone), w, h)
	snap0 := app.Snapshot()
	wantOverview := fractal.DefaultViewportForSize(w, h, app.CharAspectRatio())
	if !snap0.Animating || snap0.Overlay.BookmarkIdx != 0 || snap0.AnimTo != wantOverview {
		t.Fatalf("expected '0' in bookmarks to fly to overview: animating=%v idx=%d to=%+v", snap0.Animating, snap0.Overlay.BookmarkIdx, snap0.AnimTo)
	}
	app.FinishAnimationWithColorScale(snap0.AnimID, 0)

	// Number keys 1-9 also jump directly to bookmarks from the main view.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "9", tcell.ModNone), w, h)
	snap9 := app.Snapshot()
	if !snap9.Animating || snap9.Overlay.BookmarkIdx != 9 {
		t.Fatalf("expected direct '9' to animate to bookmark 9: animating=%v idx=%d", snap9.Animating, snap9.Overlay.BookmarkIdx)
	}

	// Mid-flight AdvanceAnimation lets user takeover continue from the live frame rather than snapping back.
	midVP := fractal.FlightViewport(snap9.AnimFrom, snap9.AnimOverview, snap9.AnimTo, 0.5)
	app.AdvanceAnimation(snap9.AnimID, midVP, 3.0)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), w, h)
	if app.Snapshot().Animating || !almostEqual(app.ViewportSnapshot().SpanY, midVP.SpanY) {
		t.Fatalf("expected mid-flight pan to continue from live midVP SpanY=%v, got %v", midVP.SpanY, app.ViewportSnapshot().SpanY)
	}
}

func TestColorDensityGentleRepeatRamp(t *testing.T) {
	app := NewState()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Single tap is always an exact +0.01 additive step, regardless of current scale.
	app.mu.Lock()
	app.adjustColorDensityLocked(1, 0, now)
	app.mu.Unlock()
	if got := app.OverlaySnapshot().ColorScale; !almostEqual(got, palette.DefaultColorScale+palette.ColorScaleStep) {
		t.Fatalf("single tap scale = %v, want %v", got, palette.DefaultColorScale+palette.ColorScaleStep)
	}
	app.mu.Lock()
	app.colorScale = 5.0
	app.adjustColorDensityLocked(1, 0, now.Add(time.Second))
	app.mu.Unlock()
	if got := app.OverlaySnapshot().ColorScale; !almostEqual(got, 5.0+palette.ColorScaleStep) {
		t.Fatalf("single tap at 5.0 scale = %v, want %v", got, 5.0+palette.ColorScaleStep)
	}

	// Simulate holding '.' at 30 Hz (33ms per repeat) for 4.5s: should not hit
	// MaxColorScale (16x) yet, and no single step may exceed MaxColorScaleStep.
	app = NewState()
	prev := app.OverlaySnapshot().ColorScale
	curTime := now
	for range 135 { // ~4.45s at 33ms
		app.mu.Lock()
		app.adjustColorDensityLocked(1, 2, curTime)
		app.mu.Unlock()
		got := app.OverlaySnapshot().ColorScale
		if step := got - prev; step > palette.MaxColorScaleStep+1e-9 {
			t.Fatalf("step delta %v exceeded MaxColorScaleStep (%v)", step, palette.MaxColorScaleStep)
		}
		prev = got
		curTime = curTime.Add(33 * time.Millisecond)
	}
	if prev >= palette.MaxColorScale {
		t.Fatalf("reached MaxColorScale too early (under 4.5s): scale=%v", prev)
	}
	// Continuing to ~6s should reach MaxColorScale.
	for range 50 {
		app.mu.Lock()
		app.adjustColorDensityLocked(1, 2, curTime)
		app.mu.Unlock()
		curTime = curTime.Add(33 * time.Millisecond)
	}
	if got := app.OverlaySnapshot().ColorScale; !almostEqual(got, palette.MaxColorScale) {
		t.Fatalf("after ~6.1s hold: scale = %v, want %v", got, palette.MaxColorScale)
	}
}

func TestAltWheelColorDensityAndAltMiddleReset(t *testing.T) {
	app := NewState()
	const w, h = 80, 24
	origVP := app.ViewportSnapshot()
	gen0 := app.Generation()

	// Alt+WheelUp increases density without changing viewport or generation.
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelUp, tcell.ModAlt), w, h); got != DirtyShading|DirtyChrome {
		t.Fatalf("expected Alt+WheelUp to trigger shading+chrome redraw, got %v", got)
	}
	if app.Generation() != gen0 || app.ViewportSnapshot() != origVP {
		t.Fatalf("Alt+WheelUp should not change viewport or generation")
	}
	afterUp := app.OverlaySnapshot()
	if !almostEqual(afterUp.ColorScale, palette.DefaultColorScale*wheelDensityBaseFactor) {
		t.Fatalf("after Alt+WheelUp scale = %v, want %v", afterUp.ColorScale, palette.DefaultColorScale*wheelDensityBaseFactor)
	}
	if !strings.Contains(afterUp.Status, "Color density:") {
		t.Fatalf("after Alt+WheelUp status = %q, want Color density", afterUp.Status)
	}

	// Alt+WheelDown reverses the direction and uses the base factor.
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelDown, tcell.ModAlt), w, h); got != DirtyShading|DirtyChrome {
		t.Fatalf("expected Alt+WheelDown to trigger shading+chrome redraw, got %v", got)
	}
	if app.Generation() != gen0 || app.ViewportSnapshot() != origVP {
		t.Fatalf("Alt+WheelDown should not change viewport or generation")
	}
	if got := app.OverlaySnapshot().ColorScale; !almostEqual(got, palette.DefaultColorScale) {
		t.Fatalf("after Alt+WheelDown scale = %v, want %v", got, palette.DefaultColorScale)
	}

	// Multiplicative scaling stays proportional at higher densities and burst ramps stay capped.
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	app.mu.Lock()
	app.colorScale = 8.0
	app.lastWheelDensityDir = 0
	app.lastWheelDensityAt = time.Time{}
	app.adjustColorDensityWheelLocked(1, now)
	afterHighSingle := app.colorScale
	app.mu.Unlock()
	if !almostEqual(afterHighSingle, 8.0*wheelDensityBaseFactor) {
		t.Fatalf("single wheel tick at 8.0x = %v, want %v", afterHighSingle, 8.0*wheelDensityBaseFactor)
	}
	curTime := now
	prev := afterHighSingle
	for range 12 {
		curTime = curTime.Add(50 * time.Millisecond)
		app.mu.Lock()
		app.adjustColorDensityWheelLocked(1, curTime)
		got := app.colorScale
		app.mu.Unlock()
		if got/prev > wheelDensityMaxFactor+1e-9 {
			t.Fatalf("burst ratio %v exceeded wheelDensityMaxFactor (%v)", got/prev, wheelDensityMaxFactor)
		}
		prev = got
	}
	if !almostEqual(prev, palette.MaxColorScale) && !(prev > afterHighSingle*1.5) {
		t.Fatalf("expected burst ticks to accelerate density meaningfully, got %v from %v", prev, afterHighSingle)
	}

	// Meta+WheelUp also adjusts density (some terminals report Alt as Meta).
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelUp, tcell.ModMeta), w, h); got != DirtyShading|DirtyChrome {
		t.Fatalf("expected Meta+WheelUp to trigger shading+chrome redraw, got %v", got)
	}
	if got := app.OverlaySnapshot().ColorScale; !(got > palette.DefaultColorScale) {
		t.Fatalf("after Meta+WheelUp scale = %v, want > %v", got, palette.DefaultColorScale)
	}

	// Alt+Middle resets density back to default (auto).
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonMiddle, tcell.ModAlt), w, h); got != DirtyShading|DirtyChrome {
		t.Fatalf("expected Alt+Middle to trigger shading+chrome redraw, got %v", got)
	}
	if app.Generation() != gen0 || app.ViewportSnapshot() != origVP {
		t.Fatalf("Alt+Middle should not change viewport or generation")
	}
	afterReset := app.OverlaySnapshot()
	if !almostEqual(afterReset.ColorScale, palette.DefaultColorScale) {
		t.Fatalf("after Alt+Middle scale = %v, want %v", afterReset.ColorScale, palette.DefaultColorScale)
	}
	if !strings.Contains(afterReset.Status, "auto") {
		t.Fatalf("after Alt+Middle status = %q, want auto", afterReset.Status)
	}

	// Unmodified middle click does not reset density (it resets rotation instead).
	app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelUp, tcell.ModAlt), w, h)
	beforePlainMid := app.OverlaySnapshot().ColorScale
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonMiddle, tcell.ModNone), w, h); got != DirtyChrome {
		t.Fatalf("expected unmodified middle press to return DirtyChrome, got %v", got)
	}
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonNone, tcell.ModNone), w, h); got != DirtyChrome {
		t.Fatalf("expected unmodified middle release (at 0°) to return DirtyChrome, got %v", got)
	}
	if got := app.OverlaySnapshot().ColorScale; !almostEqual(got, beforePlainMid) {
		t.Fatalf("unmodified middle click changed scale from %v to %v", beforePlainMid, got)
	}
}

func TestShouldHalfResPreview(t *testing.T) {
	shallow := fractal.NewFrameBufferWithIter(80, 48, fractal.DefaultViewport(), 500)
	if shouldHalfResPreview(shallow) {
		t.Fatalf("expected small shallow buffer not to trigger half-res preview")
	}

	highIter := fractal.NewFrameBufferWithIter(80, 48, fractal.DefaultViewport(), 1500)
	if !shouldHalfResPreview(highIter) {
		t.Fatalf("expected high-iter empty buffer to trigger half-res preview")
	}
	// Once mostly exact (e.g. after a small pan), skip half-res preview.
	for i := range highIter.States {
		highIter.States[i] = fractal.PixelExact
	}
	if shouldHalfResPreview(highIter) {
		t.Fatalf("expected mostly-exact buffer not to trigger half-res preview")
	}

	deepVP := fractal.ViewportFromCenterZoom(-0.7436, 0.1318, 1e13, 80, 24, fractal.DefaultCharAspect)
	deep := fractal.NewFrameBufferWithIter(80, 48, deepVP, 500)
	if !shouldHalfResPreview(deep) {
		t.Fatalf("expected deep-zoom buffer to trigger half-res preview")
	}

	dense := fractal.NewFrameBufferWithIter(200, 110, fractal.DefaultViewport(), 500)
	if !shouldHalfResPreview(dense) {
		t.Fatalf("expected high-density buffer to trigger half-res preview")
	}

	huge := fractal.NewFrameBufferWithIter(400, 260, fractal.DefaultViewport(), 200)
	if !shouldHalfResPreview(huge) {
		t.Fatalf("expected huge canvas buffer to trigger half-res preview even at low MaxIter")
	}

	// Reprojected zoom-in/out frame covered by PixelApprox should skip CoarsePreview
	// so 2x2 splats don't overwrite the smoother reprojection.
	for i := range highIter.States {
		highIter.States[i] = fractal.PixelApprox
	}
	if shouldHalfResPreview(highIter) {
		t.Fatalf("expected fully reprojected PixelApprox buffer to skip half-res preview")
	}

	// However, a completely unresolved (black) PixelApprox buffer with zero
	// escaped pixels should run CoarsePreview so it fills quickly instead of
	// painting the outer ring then tiles.
	for i := range highIter.Vals {
		highIter.Vals[i] = fractal.SmoothUnresolved
		highIter.States[i] = fractal.PixelApprox
	}
	if !shouldHalfResPreview(highIter) {
		t.Fatalf("expected all-SmoothUnresolved PixelApprox buffer to trigger half-res preview")
	}
}

func TestAutoColorScaleAdaptsToSpreadAndStaysPanInvariant(t *testing.T) {
	app := NewState()
	w, h := 40, 20
	app.ResetForSize(w, h)

	// Narrow high-iteration spread at deep zoom boosts AutoColorScale.
	deepVP := fractal.ViewportFromCenterZoom(-1.26911050373, -0.180228435089, 3.5e10, w, h, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBufferWithIter(w, h*2, deepVP, 3000)
	for i := range buf.Vals {
		buf.States[i] = fractal.PixelExact
		buf.Vals[i] = 1500 + float32(i%1000)
	}
	app.mu.Lock()
	app.vp = deepVP
	app.mu.Unlock()
	app.UpdateAutoColorScale(app.Generation(), buf)

	boosted := app.OverlaySnapshot().AutoColorScale
	if !(boosted > 4.0) {
		t.Fatalf("expected AutoColorScale boost for narrow deep spread, got %v", boosted)
	}

	// Panning at the same zoom keeps AutoColorScale locked (pan-invariant).
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), w, h)
	panVP := app.ViewportSnapshot()
	panBuf := fractal.NewFrameBufferWithIter(w, h*2, panVP, 3000)
	for i := range panBuf.Vals {
		panBuf.States[i] = fractal.PixelExact
		panBuf.Vals[i] = 10 + float32(i%500) // wide spread if recomputed
	}
	app.UpdateAutoColorScale(app.Generation(), panBuf)
	if got := app.OverlaySnapshot().AutoColorScale; got != boosted {
		t.Fatalf("AutoColorScale changed on pan: got %v, want %v", got, boosted)
	}

	// Small wheel zoom damps changes smoothly rather than jumping straight to 1.0.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), w, h)
	zoomVP := app.ViewportSnapshot()
	zoomBuf := fractal.NewFrameBufferWithIter(w, h*2, zoomVP, 3000)
	for i := range zoomBuf.Vals {
		zoomBuf.States[i] = fractal.PixelExact
		zoomBuf.Vals[i] = 10 + float32(i%500) // wide spread -> target 1.0
	}
	app.UpdateAutoColorScale(app.Generation(), zoomBuf)
	damped := app.OverlaySnapshot().AutoColorScale
	if !(damped > 1.0 && damped < boosted) {
		t.Fatalf("small zoom AutoColorScale = %v, want damped between 1.0 and %v", damped, boosted)
	}

	// Repeated small zoom steps where target == 1.0 converge cleanly to exact 1.0 without getting stuck above the deadband.
	app.mu.Lock()
	app.vp = fractal.DefaultViewportForSize(w, h, fractal.DefaultCharAspect)
	app.autoColor.spanY = app.vp.SpanY
	app.autoColor.fullRes = true
	app.mu.Unlock()
	for range 12 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModNone), w, h)
		vp := app.ViewportSnapshot()
		b := fractal.NewFrameBufferWithIter(w, h*2, vp, 500)
		for i := range b.Vals {
			b.States[i] = fractal.PixelExact
			b.Vals[i] = float32(int(1) << (i % 10)) // ~8-9 octave spread -> target 1.0
		}
		app.UpdateAutoColorScale(app.Generation(), b)
	}
	if got := app.OverlaySnapshot().AutoColorScale; got != 1.0 {
		t.Fatalf("AutoColorScale after zooming out = %v, want exact 1.0", got)
	}

	// Probing seahorse-deep ahead of flight returns a boosted scale and animColorScale glides smoothly.
	probed := probeAutoColorScale(deepVP, w, h*2, nil)
	if !(probed > 1.0) {
		t.Fatalf("probeAutoColorScale(seahorse-deep) = %v, want > 1.0", probed)
	}
	defVP := fractal.DefaultViewportForSize(w, h, fractal.DefaultCharAspect)
	mid := animColorScale(1.0, probed, defVP, defVP, deepVP, 0.5)
	if !(mid > 1.0 && mid < probed) {
		t.Fatalf("animColorScale midpoint = %v, want between 1.0 and %v", mid, probed)
	}

	// Deeper flights get longer duration than shallow hops, capped at bookmarkAnimMaxDuration.
	shallowVP := fractal.ViewportFromCenterZoom(-1.768, 0.0, 50, w, h, fractal.DefaultCharAspect)
	dShallow := bookmarkFlightDuration(defVP, defVP, shallowVP)
	dDeep := bookmarkFlightDuration(defVP, defVP, deepVP)
	if !(dDeep > dShallow && dDeep <= bookmarkAnimMaxDuration && dShallow >= bookmarkAnimMinDuration) {
		t.Fatalf("flight durations: shallow=%v deep=%v", dShallow, dDeep)
	}
}

func TestBoxZoomFreezesAnimationAndClearsOnOverlayDismiss(t *testing.T) {
	app := NewState()
	w, h := 80, 24
	app.ResetForSize(w, h)

	// Start a bookmark animation and advance it mid-flight.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "1", tcell.ModNone), w, h)
	snap := app.Snapshot()
	if !snap.Animating {
		t.Fatalf("expected bookmark 1 to start animation")
	}
	midVP := fractal.FlightViewport(snap.AnimFrom, snap.AnimOverview, snap.AnimTo, 0.5)
	app.AdvanceAnimation(snap.AnimID, midVP, 1.0)

	// Right-drag start must freeze the animation and anchor the box to midVP.
	if got := app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonSecondary, tcell.ModNone), w, h); got != DirtyView|DirtyChrome {
		t.Fatalf("expected secondary press mid-flight to return DirtyView|DirtyChrome, got %v", got)
	}
	if app.Snapshot().Animating {
		t.Fatalf("expected box-zoom press to freeze active animation")
	}
	// Even if a stale AdvanceAnimation arrives from the render loop, viewport stays frozen.
	otherVP := fractal.FlightViewport(snap.AnimFrom, snap.AnimOverview, snap.AnimTo, 0.9)
	app.AdvanceAnimation(snap.AnimID, otherVP, 1.0)
	if app.ViewportSnapshot() != midVP {
		t.Fatalf("expected viewport to stay frozen at midVP during box zoom")
	}

	app.HandleMouseEvent(tcell.NewEventMouse(60, 18, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(60, 18, tcell.ButtonNone, tcell.ModNone), w, h)
	want := midVP.ZoomToBox(20, 6, 60, 18, w, h, app.CharAspectRatio())
	snap2 := app.Snapshot()
	if !snap2.Animating || snap2.AnimFrom != midVP || snap2.AnimTo != want {
		t.Fatalf("box zoom during animation = animating:%v from:%+v to:%+v, want from:%+v to:%+v",
			snap2.Animating, snap2.AnimFrom, snap2.AnimTo, midVP, want)
	}

	// Opening an overlay mid-drag and clicking to dismiss must clear Selection.Active.
	app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModAlt), w, h)
	if !app.OverlaySnapshot().Selection.Active {
		t.Fatalf("expected Alt+Left press to activate marquee")
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if app.ActiveOverlay() == OverlayHelp || app.OverlaySnapshot().Selection.Active {
		t.Fatalf("expected overlay dismissal to clear active selection marquee")
	}
}

func TestAutoColorPreviewRefinedByFullResWithoutDoubleBlend(t *testing.T) {
	app := NewState()
	w, h := 40, 20
	app.ResetForSize(w, h)

	// Start at deep zoom with a high committed scale.
	deepVP := fractal.ViewportFromCenterZoom(-1.26911050373, -0.180228435089, 3.5e10, w, h, fractal.DefaultCharAspect)
	app.mu.Lock()
	app.vp = deepVP
	app.mu.Unlock()
	deepBuf := fractal.NewFrameBufferWithIter(w, h*2, deepVP, 3000)
	for i := range deepBuf.Vals {
		deepBuf.States[i] = fractal.PixelExact
		deepBuf.Vals[i] = 1500 + float32(i%1000)
	}
	app.UpdateAutoColorScale(app.Generation(), deepBuf)
	startScale := app.OverlaySnapshot().AutoColorScale

	// Small zoom step: preview runs first, then full-res refines at the same SpanY.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), w, h)
	zoomVP := app.ViewportSnapshot()

	previewBuf := fractal.NewFrameBufferWithIter(w/2, h, zoomVP, 3000)
	for i := range previewBuf.Vals {
		previewBuf.States[i] = fractal.PixelExact
		previewBuf.Vals[i] = 10 + float32(i%200) // identical spread for preview & full
	}
	app.UpdateAutoColorScalePreview(app.Generation(), previewBuf)
	afterPreview := app.OverlaySnapshot().AutoColorScale
	if !(afterPreview > 1.0 && afterPreview < startScale) {
		t.Fatalf("expected damped preview scale between 1.0 and %v, got %v", startScale, afterPreview)
	}

	// Full-res with the exact same spread must compute the exact same blended value
	// (no double-blending toward target).
	fullBuf := fractal.NewFrameBufferWithIter(w, h*2, zoomVP, 3000)
	for i := range fullBuf.Vals {
		fullBuf.States[i] = fractal.PixelExact
		fullBuf.Vals[i] = 10 + float32(i%200)
	}
	app.UpdateAutoColorScale(app.Generation(), fullBuf)
	afterFullSame := app.OverlaySnapshot().AutoColorScale
	if !almostEqual(afterFullSame, afterPreview) {
		t.Fatalf("full-res double-blended preview: preview=%v full=%v (start=%v)", afterPreview, afterFullSame, startScale)
	}

	// Panning after full-res refinement must remain 100% invariant.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), w, h)
	panBuf := fractal.NewFrameBufferWithIter(w, h*2, app.ViewportSnapshot(), 3000)
	for i := range panBuf.Vals {
		panBuf.States[i] = fractal.PixelExact
		panBuf.Vals[i] = 2000 + float32(i%50)
	}
	app.UpdateAutoColorScale(app.Generation(), panBuf)
	if got := app.OverlaySnapshot().AutoColorScale; got != afterFullSame {
		t.Fatalf("expected pan after full-res to stay invariant: got %v, want %v", got, afterFullSame)
	}
}

func TestDitherModes(t *testing.T) {
	w, h := 80, 24

	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 16, ColorMode: palette.Mode16})
	if got := app.OverlaySnapshot().DitherMode; got != palette.DitherBayer {
		t.Fatalf("Mode16 default dither = %v, want bayer", got)
	}
	gen := app.Generation()
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.DitherMode != palette.DitherNone || !strings.Contains(ov.Status, "Dither:") {
		t.Fatalf("after 'd' in Mode16: %+v", ov)
	}
	if app.Generation() != gen {
		t.Fatalf("toggling dither should not bump viewport generation")
	}

	// Truecolor defaults to none, honors --dither, and lets d/D toggle Bayer dithering on smooth palettes.
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(w, h, config.Options{PaletteIndex: -1, DitherMode: palette.DitherBayer, HasDitherMode: true})
	if got := app.OverlaySnapshot().DitherMode; got != palette.DitherBayer {
		t.Fatalf("truecolor should honor --dither bayer, got %v", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.DitherMode != palette.DitherNone || !strings.Contains(ov.Status, "Dither:") {
		t.Fatalf("after 'd' in truecolor: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.DitherMode != palette.DitherBayer || !strings.Contains(ov.Status, "Dither:") {
		t.Fatalf("after second 'd' in truecolor: %+v", ov)
	}
}

func TestGlyphModes(t *testing.T) {
	w, h := 80, 24

	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 16, ColorMode: palette.Mode16})
	if got := app.OverlaySnapshot().GlyphMode; got != palette.GlyphHalf {
		t.Fatalf("Mode16 default glyphs = %v, want half", got)
	}
	app.SetCaps(palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256})
	if got := app.OverlaySnapshot().GlyphMode; got != palette.GlyphQuad {
		t.Fatalf("Mode256 default glyphs = %v, want quad", got)
	}
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	if got := app.OverlaySnapshot().GlyphMode; got != palette.GlyphQuad {
		t.Fatalf("ModeTrueColor default glyphs = %v, want quad", got)
	}

	gen := app.Generation()
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.Overlay != OverlayGlyphs || ov.GlyphMode != palette.GlyphQuad {
		t.Fatalf("after 'g' open picker from quad: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphMosaic || !strings.Contains(ov.Status, "Glyphs:") {
		t.Fatalf("after first KeyDown from quad: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphBraille {
		t.Fatalf("after second KeyDown from mosaic: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphShade {
		t.Fatalf("after third KeyDown from braille: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphASCII {
		t.Fatalf("after fourth KeyDown from shade: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphASCIIFine {
		t.Fatalf("after fifth KeyDown from ascii: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphASCIIHD {
		t.Fatalf("after sixth KeyDown from ascii-fine: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphMetro {
		t.Fatalf("after seventh KeyDown from ascii-hd: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphPCB {
		t.Fatalf("after eighth KeyDown from line: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphHalftone {
		t.Fatalf("after ninth KeyDown from pcb: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphHatch {
		t.Fatalf("after tenth KeyDown from halftone: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphBars {
		t.Fatalf("after eleventh KeyDown from hatch: %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); ov.GlyphMode != palette.GlyphHalf {
		t.Fatalf("after twelfth KeyDown from bars (no custom ramp/bag): %+v", ov)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayNone {
		t.Fatalf("expected Escape to close OverlayGlyphs, got %v", app.ActiveOverlay())
	}
	if app.Generation() != gen {
		t.Fatalf("toggling glyphs should not bump viewport generation")
	}

	// 'i' toggles invert without bumping generation.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "i", tcell.ModNone), w, h)
	if ov := app.OverlaySnapshot(); !ov.Invert || !strings.Contains(ov.Status, "Invert: on") {
		t.Fatalf("after 'i': %+v", ov)
	}
	if app.Generation() != gen {
		t.Fatalf("toggling invert should not bump viewport generation")
	}

	// Mono mode with custom ramp renders plain StyleDefault characters.
	scr := newMockScreen(10, 6, 1)
	buf := fractal.NewFrameBuffer(10, 6, fractal.DefaultViewportForSize(10, 6, fractal.DefaultCharAspect))
	fractal.RefineBuffer(buf, nil, nil)
	PresentBuffer(scr, buf, OverlayState{
		ShadingState: ShadingState{
			ColorMode:    palette.ModeMono,
			GlyphMode:    palette.GlyphCustom,
			CustomGlyphs: " .:*",
		},
	})
	for y := range 6 {
		for x := range 10 {
			ch, style, _ := scr.Get(x, y)
			if style != tcell.StyleDefault {
				t.Fatalf("mono cell (%d,%d) had non-default style %v", x, y, style)
			}
			if !strings.ContainsRune(" .:*", []rune(ch)[0]) {
				t.Fatalf("mono cell (%d,%d) = %q, not in custom ramp", x, y, ch)
			}
		}
	}

	// Mono mode with half-blocks emits binary silhouette glyphs (not all '▄').
	halfBuf := fractal.NewFrameBuffer(10, 12, fractal.DefaultViewportForSize(10, 6, fractal.DefaultCharAspect))
	fractal.RefineBuffer(halfBuf, nil, nil)
	PresentBuffer(scr, halfBuf, OverlayState{
		ShadingState: ShadingState{
			ColorMode: palette.ModeMono,
			GlyphMode: palette.GlyphHalf,
		},
	})
	seenHalf := map[string]bool{}
	for y := range 6 {
		for x := range 10 {
			ch, style, _ := scr.Get(x, y)
			if style != tcell.StyleDefault {
				t.Fatalf("mono half cell (%d,%d) had non-default style %v", x, y, style)
			}
			seenHalf[ch] = true
		}
	}
	if !seenHalf[" "] || !seenHalf["█"] {
		t.Fatalf("mono half silhouette should contain both ' ' and '█', saw %v", seenHalf)
	}

	// Mono mode with quad emits direct binary quadrant silhouettes (including '█' and ' ').
	quadBuf := fractal.NewFrameBuffer(20, 12, fractal.DefaultViewportForSize(10, 6, fractal.DefaultCharAspect))
	fractal.RefineBuffer(quadBuf, nil, nil)
	PresentBuffer(scr, quadBuf, OverlayState{
		ShadingState: ShadingState{
			ColorMode: palette.ModeMono,
			GlyphMode: palette.GlyphQuad,
		},
	})
	seenQuad := map[string]bool{}
	for y := range 6 {
		for x := range 10 {
			ch, style, _ := scr.Get(x, y)
			if style != tcell.StyleDefault {
				t.Fatalf("mono quad cell (%d,%d) had non-default style %v", x, y, style)
			}
			seenQuad[ch] = true
		}
	}
	if !seenQuad[" "] || !seenQuad["█"] {
		t.Fatalf("mono quad silhouette should contain both ' ' and '█', saw %v", seenQuad)
	}
}

func TestColorModeCyclingRespectsMaxCaps(t *testing.T) {
	w, h := 80, 24
	app := NewState()
	// Simulate launching with --color 16 on a truecolor terminal.
	app.SetCaps(palette.TerminalCaps{Colors: 16, ColorMode: palette.Mode16})
	app.SetMaxCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})

	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h)
	if got := app.OverlaySnapshot().ColorMode; got != palette.Mode256 {
		t.Fatalf("after first 'm' from 16 (max truecolor): got %v, want 256", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h)
	if got := app.OverlaySnapshot().ColorMode; got != palette.ModeTrueColor {
		t.Fatalf("after second 'm': got %v, want truecolor", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h)
	if got := app.OverlaySnapshot().ColorMode; got != palette.ModeMono {
		t.Fatalf("after wrap 'm': got %v, want mono", got)
	}

	// Cycling through Mode16 preserves the user's selected palette.
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	sunsetIdx := palette.IndexByName("Sunset")
	app.ApplyStartupOptions(w, h, config.Options{PaletteIndex: sunsetIdx})
	for range 4 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h)
	}
	if got := app.OverlaySnapshot().PaletteIdx; got != sunsetIdx {
		t.Fatalf("cycling m across Mode16 clobbered palette: got %d, want Sunset (%d)", got, sunsetIdx)
	}

	// On a 16-color ceiling, 'm' only toggles between mono and 16.
	app.SetCaps(palette.TerminalCaps{Colors: 16, ColorMode: palette.Mode16})
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h)
	if got := app.OverlaySnapshot().ColorMode; got != palette.ModeMono {
		t.Fatalf("on 16-color ceiling, 'm' from 16 got %v, want mono", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h)
	if got := app.OverlaySnapshot().ColorMode; got != palette.Mode16 {
		t.Fatalf("on 16-color ceiling, 'm' from mono got %v, want 16", got)
	}
}

func TestBookmark0MatchesStartupViewportAndAutoColorScale(t *testing.T) {
	w, h := 80, 24

	// Startup frame.
	startup := NewState()
	startup.ApplyStartupOptions(w, h, config.Options{PaletteIndex: -1})
	startupBuf := fractal.NewFrameBuffer(w, h*2, startup.ViewportSnapshot())
	fractal.RefineBuffer(startupBuf, nil, nil)
	startup.UpdateAutoColorScale(startup.Generation(), startupBuf)
	wantVP := startup.ViewportSnapshot()
	wantScale := startup.OverlaySnapshot().AutoColorScale
	if !(wantScale > 1.0) {
		t.Fatalf("expected overview auto color scale > 1.0, got %v", wantScale)
	}

	// Zoom away, then fly back to bookmark 0 and refine.
	app := NewState()
	app.ApplyStartupOptions(w, h, config.Options{PaletteIndex: -1})
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "1", tcell.ModNone), w, h)
	app.FinishAnimationWithColorScale(app.Snapshot().AnimID, 1.5)

	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "0", tcell.ModNone), w, h)
	snap := app.Snapshot()
	if !snap.Animating || !snap.AnimToDefault || snap.AnimTo != wantVP {
		t.Fatalf("bookmark 0 AnimTo = %+v, want exact startup VP %+v", snap.AnimTo, wantVP)
	}
	probed := probeAutoColorScale(snap.AnimTo, w, h*2, nil)
	app.FinishAnimationWithColorScale(snap.AnimID, probed)
	retBuf := fractal.NewFrameBuffer(w, h*2, app.ViewportSnapshot())
	fractal.RefineBuffer(retBuf, nil, nil)
	app.UpdateAutoColorScale(app.Generation(), retBuf)

	if gotVP := app.ViewportSnapshot(); gotVP != wantVP {
		t.Fatalf("bookmark 0 landed on %+v, want %+v", gotVP, wantVP)
	}
	if gotScale := app.OverlaySnapshot().AutoColorScale; !almostEqual(gotScale, wantScale) {
		t.Fatalf("bookmark 0 autoColorScale = %v, want startup %v", gotScale, wantScale)
	}
}

func TestWorldBayerOffsetPanInvariantShallowAndDeep(t *testing.T) {
	const w, subH = 40, 40
	for _, span := range []float64{2.5, 1e-20} {
		vp1 := fractal.NewViewportCenter(
			fractal.DDFromFloat(-0.7436438870371587),
			fractal.DDFromFloat(0.13182590420531197),
			span, span,
		)
		// Pan viewport right by 3 subpixels and down by 2 subpixels (1 cell = 2 vertical subpixels).
		vp2 := vp1.PannedByCells(-3, -1, w, subH/2)

		offX1, offY1 := worldBayerOffset(vp1, w, subH)
		offX2, offY2 := worldBayerOffset(vp2, w, subH)

		for y := range subH - 2 {
			for x := range w - 3 {
				th1 := palette.BayerThreshold(x+3+offX1, y+2+offY1)
				th2 := palette.BayerThreshold(x+offX2, y+offY2)
				if th1 != th2 {
					t.Fatalf("span=%e pixel (%d,%d): Bayer threshold drifted on pan (%v vs %v, off1=(%d,%d) off2=(%d,%d))",
						span, x, y, th1, th2, offX1, offY1, offX2, offY2)
				}
			}
		}
	}
}

func TestPresentBufferCrossResolutionGlyphModes(t *testing.T) {
	const sw, sh = 12, 6
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	// Test every glyph mode against buffers of every other mode's dimensions
	// (1x1, 1x2, 2x2, 2x4) to verify full-screen coverage without panics or blank rows.
	bufDims := [][2]int{{sw, sh}, {sw, sh * 2}, {sw * 2, sh * 2}, {sw * 2, sh * 4}}
	modes := []palette.GlyphMode{palette.GlyphHalf, palette.GlyphQuad, palette.GlyphMosaic, palette.GlyphBraille, palette.GlyphShade, palette.GlyphASCII, palette.GlyphASCIIFine, palette.GlyphASCIIHD, palette.GlyphMetro, palette.GlyphPCB}

	for _, dim := range bufDims {
		buf := fractal.NewFrameBuffer(dim[0], dim[1], vp)
		fractal.RefineBuffer(buf, nil, nil)
		for _, gm := range modes {
			scr := newMockScreen(sw, sh, 256)
			PresentBuffer(scr, buf, OverlayState{
				ShadingState: ShadingState{
					PaletteIdx: 0,
					ColorMode:  palette.Mode256,
					GlyphMode:  gm,
					ColorScale: palette.DefaultColorScale,
				},
			})
			for y := range sh {
				for x := range sw {
					ch, _, _ := scr.Get(x, y)
					if ch == "" {
						t.Fatalf("buf=%dx%d mode=%v left cell (%d,%d) unwritten", dim[0], dim[1], gm, x, y)
					}
				}
			}
		}
	}
}

func TestSkinToneWidthLockingAndOverlayUnlock(t *testing.T) {
	// mockScreen.Put returns width 1 (matching tcell/displaywidth on ✌🏼), while
	// palette.GlyphWidth("✌🏼") == 2: PresentBuffer must lock the continuation
	// cell (x+1, row) and unlock overlay regions (status pill / help box).
	const sw, sh = 24, 10
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBuffer(sw, sh, vp)
	fractal.RefineBuffer(buf, nil, nil)

	scr := newMockScreen(sw, sh, 1<<24)
	PresentBuffer(scr, buf, OverlayState{
		ShadingState: ShadingState{
			PaletteIdx:   0,
			ColorMode:    palette.ModeTrueColor,
			GlyphMode:    palette.GlyphCustom,
			CustomGlyphs: " ✌🏼",
			ColorScale:   palette.DefaultColorScale,
		},
		ChromeState: ChromeState{
			Status: "Invert: off",
		},
	})
	lockedCount := 0
	for y := range sh - 1 {
		for x := 0; x < sw-1; x += 2 {
			if scr.locked[y*sw+x+1] {
				lockedCount++
			}
		}
	}
	if lockedCount == 0 {
		t.Fatalf("expected skin-tone continuation cells to be locked in interactive screen")
	}
	// Status pill row (sh-1) across columns 0..12 (" Invert: off ", len 13) must be unlocked
	// and bisected wide cell [12, 13] cleared.
	for x := range 14 {
		if scr.locked[(sh-1)*sw+x] {
			t.Fatalf("status pill column %d on bottom row remained locked", x)
		}
	}
	if ch, _, _ := scr.Get(13, sh-1); ch != " " {
		t.Fatalf("bisected wide cell right half at col 13 = %q, want cleared space", ch)
	}
}

func TestNonSpaceInteriorRampGlyphUsesVisibleDefaultFG(t *testing.T) {
	const sw, sh = 20, 10
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBuffer(sw, sh, vp)
	fractal.RefineBuffer(buf, nil, nil)

	scr := newMockScreen(sw, sh, 1<<24)
	PresentBuffer(scr, buf, OverlayState{
		ShadingState: ShadingState{
			PaletteIdx:   0,
			ColorMode:    palette.ModeTrueColor,
			GlyphMode:    palette.GlyphCustom,
			CustomGlyphs: ".X",
			Invert:       true,
			ColorScale:   palette.DefaultColorScale,
		},
	})
	foundInterior := false
	for y := range sh {
		for x := range sw {
			if buf.Vals[y*sw+x] < 0 {
				foundInterior = true
				ch, style, _ := scr.Get(x, y)
				if ch != "." || style.GetForeground() != color.Default || style.GetBackground() != color.Default {
					t.Fatalf("interior cell (%d,%d) = (%q, fg=%v, bg=%v), want ('.', Default, Default)",
						x, y, ch, style.GetForeground(), style.GetBackground())
				}
			}
		}
	}
	if !foundInterior {
		t.Fatalf("expected at least one interior cell")
	}
}

func TestMonoBayerDitheringRendersAllEscapedDeepZoom(t *testing.T) {
	bm, ok := config.FindBookmark("seahorse-deep")
	if !ok {
		t.Fatal("seahorse-deep bookmark missing")
	}
	const sw, sh = 24, 10
	vp := fractal.ViewportFromCenterZoom(bm.Re, bm.Im, bm.Zoom, sw, sh, fractal.DefaultCharAspect)

	for _, gm := range []palette.GlyphMode{palette.GlyphHalf, palette.GlyphQuad, palette.GlyphBraille} {
		sx, sy := gm.SubpixelScale()
		buf := fractal.NewFrameBuffer(sw*sx, sh*sy, vp)
		fractal.RefineBuffer(buf, nil, nil)

		scr := newMockScreen(sw, sh, 1)
		PresentBuffer(scr, buf, OverlayState{
			ShadingState: ShadingState{
				ColorMode:  palette.ModeMono,
				DitherMode: palette.DitherBayer,
				GlyphMode:  gm,
			},
		})
		seen := map[string]bool{}
		for y := range sh {
			for x := range sw {
				ch, style, _ := scr.Get(x, y)
				if style != tcell.StyleDefault {
					t.Fatalf("%s mono cell (%d,%d) had non-default style %v", gm, x, y, style)
				}
				seen[ch] = true
			}
		}
		if len(seen) < 3 {
			t.Fatalf("%s mono Bayer on seahorse-deep should show tonal detail, saw only %v", gm, seen)
		}
	}

	// Verify d/D toggles dithering in ModeMono (defaulting to DitherBayer).
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono})
	if got := app.OverlaySnapshot().DitherMode; got != palette.DitherBayer {
		t.Fatalf("mono default dither = %v, want DitherBayer", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone), sw, sh)
	if got := app.OverlaySnapshot().DitherMode; got != palette.DitherNone {
		t.Fatalf("mono dither after 'd' = %v, want DitherNone", got)
	}
}

func TestPresentOverlaysDrawsHelpWithoutClearingBackground(t *testing.T) {
	scr := newMockScreen(80, 24, 1<<24)
	scr.Put(0, 0, "X", tcell.StyleDefault)
	scr.Show()

	PresentOverlays(scr, OverlayState{ChromeState: ChromeState{Overlay: OverlayHelp}})

	// Existing background cell outside the help box must stay intact.
	ch, _, _ := scr.Get(0, 0)
	if ch != "X" {
		t.Fatalf("cell (0,0) = %q, want %q (background should be preserved)", ch, "X")
	}
	// Help box title should appear inside the screen.
	found := false
	for y := range 24 {
		var row string
		for x := range 80 {
			c, _, _ := scr.Get(x, y)
			row += c
		}
		if strings.Contains(row, "Help") || strings.Contains(row, "fractty") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected PresentOverlays to draw help overlay")
	}
}

func TestFractalLayerRestoresCellsOnOverlayAndBoxZoomUpdates(t *testing.T) {
	const sw, sh = 40, 16
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBuffer(sw, sh*2, vp)
	fractal.RefineBuffer(buf, nil, nil)

	scr := newMockScreen(sw, sh, 1<<24)
	var layer fractalLayer
	baseOv := OverlayState{ShadingState: ShadingState{ColorMode: palette.ModeTrueColor, GlyphMode: palette.GlyphHalf}}
	if wr := renderFractalLayerCells(scr, &layer, buf, baseOv.ShadingState); wr > 0 {
		layer.lastSel = baseOv.Selection
		drawOverlays(scr, baseOv, wr, true)
		scr.Show()
	}

	// Record a snapshot of the clean fractal screen.
	orig := make([]string, sw*sh)
	for y := range sh {
		for x := range sw {
			orig[y*sw+x], _, _ = scr.Get(x, y)
		}
	}

	// Draw box-zoom marquee, move it, then dismiss it via presentOverlayFast.
	ov1 := baseOv
	ov1.Selection = SelectionBox{Active: true, X0: 2, Y0: 2, X1: 12, Y1: 8}
	presentOverlayFast(scr, &layer, ov1)

	ov2 := baseOv
	ov2.Selection = SelectionBox{Active: true, X0: 15, Y0: 4, X1: 28, Y1: 12}
	presentOverlayFast(scr, &layer, ov2)

	// Old marquee corner (2,2) must already be restored to the original fractal cell.
	if ch, _, _ := scr.Get(2, 2); ch != orig[2*sw+2] {
		t.Fatalf("old marquee corner (2,2) = %q, want restored %q", ch, orig[2*sw+2])
	}

	// Open help, then close it; every cell must match orig again.
	ovHelp := baseOv
	ovHelp.Overlay = OverlayHelp
	presentOverlayFast(scr, &layer, ovHelp)
	presentOverlayFast(scr, &layer, baseOv)
	for y := range sh {
		for x := range sw {
			if ch, _, _ := scr.Get(x, y); ch != orig[y*sw+x] {
				t.Fatalf("cell (%d,%d) after help close = %q, want %q", x, y, ch, orig[y*sw+x])
			}
		}
	}
}

func TestCoalesceMouseEvent(t *testing.T) {
	ch := make(chan tcell.Event, 8)
	first := tcell.NewEventMouse(1, 1, tcell.ButtonPrimary, tcell.ModNone)
	ch <- tcell.NewEventMouse(2, 1, tcell.ButtonPrimary, tcell.ModNone)
	ch <- tcell.NewEventMouse(5, 3, tcell.ButtonPrimary, tcell.ModNone)
	release := tcell.NewEventMouse(5, 3, tcell.ButtonNone, tcell.ModNone)
	ch <- release

	latest, pending := coalesceMouseEvent(ch, first)
	lx, ly := latest.Position()
	if lx != 5 || ly != 3 {
		t.Fatalf("coalesced pos = (%d,%d), want (5,3)", lx, ly)
	}
	if pending != release {
		t.Fatalf("expected release event as pending, got %v", pending)
	}

	// Wheel events must never be coalesced.
	wheel1 := tcell.NewEventMouse(1, 1, tcell.WheelUp, tcell.ModNone)
	wheel2 := tcell.NewEventMouse(1, 1, tcell.WheelUp, tcell.ModNone)
	ch <- wheel2
	got, pend := coalesceMouseEvent(ch, wheel1)
	if got != wheel1 || pend != nil || len(ch) != 1 {
		t.Fatalf("expected wheel event not to be coalesced: got=%v pend=%v len=%d", got, pend, len(ch))
	}
}

func TestPresentSelectionDeltaMovesAndClearsWithoutGhosting(t *testing.T) {
	const sw, sh = 40, 16
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBuffer(sw, sh*2, vp)
	fractal.RefineBuffer(buf, nil, nil)

	scr := newMockScreen(sw, sh, 1<<24)
	var layer fractalLayer
	baseOv := OverlayState{ShadingState: ShadingState{ColorMode: palette.ModeTrueColor, GlyphMode: palette.GlyphHalf}}
	if wr := renderFractalLayerCells(scr, &layer, buf, baseOv.ShadingState); wr > 0 {
		layer.lastSel = baseOv.Selection
		drawOverlays(scr, baseOv, wr, true)
		scr.Show()
	}

	orig := make([]string, sw*sh)
	for y := range sh {
		for x := range sw {
			orig[y*sw+x], _, _ = scr.Get(x, y)
		}
	}

	// Draw box 1, move to box 2, then clear.
	ch1 := baseOv.ChromeState
	ch1.Selection = SelectionBox{Active: true, X0: 3, Y0: 2, X1: 14, Y1: 9}
	if !presentSelectionDelta(scr, &layer, ch1) {
		t.Fatal("expected presentSelectionDelta to succeed for box 1")
	}
	ch2 := baseOv.ChromeState
	ch2.Selection = SelectionBox{Active: true, X0: 10, Y0: 5, X1: 26, Y1: 13}
	if !presentSelectionDelta(scr, &layer, ch2) {
		t.Fatal("expected presentSelectionDelta to succeed for box 2")
	}
	// Old top-left corner (3,2) must be restored.
	if ch, _, _ := scr.Get(3, 2); ch != orig[2*sw+3] {
		t.Fatalf("old corner (3,2) = %q, want %q", ch, orig[2*sw+3])
	}
	// Clear marquee; entire screen must match orig.
	if !presentSelectionDelta(scr, &layer, baseOv.ChromeState) {
		t.Fatal("expected presentSelectionDelta to succeed when clearing")
	}
	for y := range sh {
		for x := range sw {
			if ch, _, _ := scr.Get(x, y); ch != orig[y*sw+x] {
				t.Fatalf("cell (%d,%d) = %q after clear, want %q", x, y, ch, orig[y*sw+x])
			}
		}
	}
}

func TestSelectionCellStyleTransparencyAndContrast(t *testing.T) {
	darkBG := palette.RGB{R: 16, G: 16, B: 24}
	lightBG := palette.RGB{R: 253, G: 246, B: 227}

	tests := []struct {
		name    string
		underCh string
		underSt tcell.Style
		mode    palette.ColorMode
		termBG  palette.RGB
		wantBG  color.Color
		wantFG  color.Color
		wantRev bool
	}{
		{
			name:    "dark rgb bg keeps bg and uses yellow fg",
			underCh: "▄",
			underSt: tcell.StyleDefault.Background(color.NewRGBColor(10, 20, 60)).Foreground(color.White),
			mode:    palette.ModeTrueColor,
			termBG:  darkBG,
			wantBG:  color.NewRGBColor(10, 20, 60),
			wantFG:  color.Yellow,
		},
		{
			name:    "bright yellow bg keeps bg and flips to true black fg",
			underCh: "▄",
			underSt: tcell.StyleDefault.Background(color.NewRGBColor(240, 220, 40)).Foreground(color.Black),
			mode:    palette.ModeTrueColor,
			termBG:  darkBG,
			wantBG:  color.NewRGBColor(240, 220, 40),
			wantFG:  color.NewRGBColor(0, 0, 0),
		},
		{
			name:    "warm orange bg flips to true black fg",
			underCh: "▄",
			underSt: tcell.StyleDefault.Background(color.NewRGBColor(255, 140, 0)),
			mode:    palette.ModeTrueColor,
			termBG:  darkBG,
			wantBG:  color.NewRGBColor(255, 140, 0),
			wantFG:  color.NewRGBColor(0, 0, 0),
		},
		{
			name:    "default bg on dark theme stays transparent with yellow fg",
			underCh: " ",
			underSt: tcell.StyleDefault,
			mode:    palette.ModeTrueColor,
			termBG:  darkBG,
			wantBG:  color.Default,
			wantFG:  color.Yellow,
		},
		{
			name:    "default bg on light theme stays transparent with true black fg",
			underCh: " ",
			underSt: tcell.StyleDefault,
			mode:    palette.ModeTrueColor,
			termBG:  lightBG,
			wantBG:  color.Default,
			wantFG:  color.NewRGBColor(0, 0, 0),
		},
		{
			name:    "16-color bright bg on dark theme flips to ANSI black fg",
			underCh: "▄",
			underSt: tcell.StyleDefault.Background(color.White).Foreground(color.Navy),
			mode:    palette.Mode16,
			termBG:  darkBG,
			wantBG:  color.White,
			wantFG:  color.Black,
		},
		{
			name:    "16-color default bg on light theme uses default fg ink",
			underCh: " ",
			underSt: tcell.StyleDefault,
			mode:    palette.Mode16,
			termBG:  lightBG,
			wantBG:  color.Default,
			wantFG:  color.Default,
		},
		{
			name:    "mono empty cell is bold non-reversed",
			underCh: " ",
			underSt: tcell.StyleDefault,
			mode:    palette.ModeMono,
			termBG:  darkBG,
			wantBG:  color.Default,
			wantFG:  color.Default,
			wantRev: false,
		},
		{
			name:    "mono full block cell is bold reversed",
			underCh: "█",
			underSt: tcell.StyleDefault,
			mode:    palette.ModeMono,
			termBG:  darkBG,
			wantBG:  color.Default,
			wantFG:  color.Default,
			wantRev: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := selectionCellStyle(tc.underCh, tc.underSt, tc.mode, tc.termBG)
			if got.GetBackground() != tc.wantBG {
				t.Errorf("bg = %v, want %v", got.GetBackground(), tc.wantBG)
			}
			if got.GetForeground() != tc.wantFG {
				t.Errorf("fg = %v, want %v", got.GetForeground(), tc.wantFG)
			}
			if got.HasBold() != true {
				t.Errorf("expected bold style")
			}
			if got.HasReverse() != tc.wantRev {
				t.Errorf("reverse = %v, want %v", got.HasReverse(), tc.wantRev)
			}
		})
	}
}

func TestDrawSelectionBoxInheritsUnderlyingBackgrounds(t *testing.T) {
	scr := newMockScreen(10, 6, 1<<24)
	darkCell := tcell.StyleDefault.Background(color.NewRGBColor(10, 10, 40)).Foreground(color.White)
	brightCell := tcell.StyleDefault.Background(color.NewRGBColor(250, 240, 180)).Foreground(color.Black)
	scr.Put(2, 1, "▄", darkCell)
	scr.Put(3, 1, "▄", brightCell)
	scr.Put(4, 1, " ", tcell.StyleDefault)

	drawSelectionBox(scr, SelectionBox{Active: true, X0: 2, Y0: 1, X1: 4, Y1: 3}, 1, palette.ModeTrueColor, palette.RGB{R: 255, G: 255, B: 255})

	if _, st, _ := scr.Get(2, 1); st.GetBackground() != color.NewRGBColor(10, 10, 40) || st.GetForeground() != color.Yellow {
		t.Fatalf("dark corner (2,1) style = bg:%v fg:%v, want bg:(10,10,40) fg:yellow", st.GetBackground(), st.GetForeground())
	}
	if _, st, _ := scr.Get(3, 1); st.GetBackground() != color.NewRGBColor(250, 240, 180) || st.GetForeground() != color.NewRGBColor(0, 0, 0) {
		t.Fatalf("bright edge (3,1) style = bg:%v fg:%v, want bg:(250,240,180) fg:rgb(0,0,0)", st.GetBackground(), st.GetForeground())
	}
	if _, st, _ := scr.Get(4, 1); st.GetBackground() != color.Default || st.GetForeground() != color.NewRGBColor(0, 0, 0) {
		t.Fatalf("light-theme default corner (4,1) style = bg:%v fg:%v, want bg:default fg:rgb(0,0,0)", st.GetBackground(), st.GetForeground())
	}
}

func TestDirtyFlagsClassification(t *testing.T) {
	const w, h = 80, 24
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.SetMaxCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(w, h, config.Options{PaletteIndex: -1})

	// Pure chrome interactions: Help, Bookmarks, HUD, box-zoom drag.
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("'?' dirty = %v, want DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("Esc closing help dirty = %v, want DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("Space HUD dirty = %v, want DirtyChrome", d)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(5, 5, tcell.ButtonSecondary, tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("secondary press dirty = %v, want DirtyChrome", d)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 12, tcell.ButtonSecondary, tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("secondary drag dirty = %v, want DirtyChrome", d)
	}
	// Release box zoom -> DirtyView | DirtyChrome.
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 12, tcell.ButtonNone, tcell.ModNone), w, h); d != DirtyView|DirtyChrome {
		t.Fatalf("box zoom release dirty = %v, want DirtyView|DirtyChrome", d)
	}

	// Shading-only interactions (plus status pill): palette picker preview, invert, density.
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("'c' dirty = %v, want DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("picker Down dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("picker Enter dirty = %v, want DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "i", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("'i' dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, ".", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("'.' dirty = %v, want DirtyShading|DirtyChrome", d)
	}

	// Glyph switch changing subpixel scale (Quad 2x2 -> Mosaic 2x4) requires DirtyView;
	// Mosaic (2x4) -> Braille (2x4) keeps the same scale (no compute); Braille (2x4) -> Shade (1x1) requires DirtyView.
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone), w, h); d != DirtyChrome {
		t.Fatalf("'g' open OverlayGlyphs dirty = %v, want DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h); d != DirtyView|DirtyShading|DirtyChrome {
		t.Fatalf("Quad->Mosaic KeyDown dirty = %v, want DirtyView|DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("Mosaic->Braille KeyDown dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h); d != DirtyView|DirtyShading|DirtyChrome {
		t.Fatalf("Braille->Shade KeyDown dirty = %v, want DirtyView|DirtyShading|DirtyChrome", d)
	}
	// Same subpixel scale (Shade 1x1 -> ASCII 1x1 -> ASCIIFine 1x1) needs only DirtyShading|DirtyChrome (no compute).
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("Shade->ASCII KeyDown dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("ASCII->ASCIIFine KeyDown dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	// ASCIIFine (1x1) -> ASCIIHD (2x4) requires DirtyView.
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone), w, h); d != DirtyView|DirtyShading|DirtyChrome {
		t.Fatalf("ASCIIFine->ASCIIHD KeyDown dirty = %v, want DirtyView|DirtyShading|DirtyChrome", d)
	}

	// Leaving truecolor (truecolor -> mono -> 16 -> 256) needs only shading+chrome;
	// entering truecolor on a non-ramp glyph also triggers DirtyView for SS.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone), w, h)   // jump to Half
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h) // close OverlayGlyphs
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("TrueColor->Mono 'm' dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("Mono->16 'm' dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h); d != DirtyShading|DirtyChrome {
		t.Fatalf("16->256 'm' dirty = %v, want DirtyShading|DirtyChrome", d)
	}
	if d, _ := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h); d != DirtyView|DirtyShading|DirtyChrome {
		t.Fatalf("256->TrueColor (Half) 'm' dirty = %v, want DirtyView|DirtyShading|DirtyChrome", d)
	}
}

func TestFrameExchangePublishReuseAndSSRelease(t *testing.T) {
	var fe frameExchange
	vp := fractal.DefaultViewport()
	src := fractal.NewFrameBufferWithIter(8, 8, vp, 200)
	src.Vals[0] = 12.5
	src.States[0] = fractal.PixelExact
	src.EnsureSS()
	src.HasSS[0] = true
	src.CornerVals[0] = 1
	src.CornerStates[0] = fractal.PixelExact

	if !fe.publish(src, true) {
		t.Fatal("expected initial forced publish to succeed")
	}
	if fe.Version() != 1 {
		t.Fatalf("version = %d, want 1", fe.Version())
	}
	firstBuf := fe.buf
	if len(fe.buf.HasSS) != 64 || !fe.buf.HasSS[0] || fe.buf.CornerVals[0] != src.CornerVals[0] {
		t.Fatalf("expected SS data copied into exchange buffer")
	}

	// Non-forced publish while locked must skip cleanly without blocking.
	fe.mu.Lock()
	if fe.publish(src, false) {
		fe.mu.Unlock()
		t.Fatal("expected non-forced publish to skip when locked")
	}
	fe.mu.Unlock()
	if fe.Version() != 1 {
		t.Fatalf("version changed after skipped publish: %d", fe.Version())
	}

	// Publishing a same-size base-only buffer reuses the base allocation and
	// releases SS slices so steady-state RAM drops when SS isn't active.
	baseOnly := fractal.NewFrameBufferWithIter(8, 8, vp, 200)
	baseOnly.Vals[0] = 42
	baseOnly.States[0] = fractal.PixelExact
	if !fe.publish(baseOnly, true) {
		t.Fatal("expected base-only publish to succeed")
	}
	if fe.buf != firstBuf {
		t.Fatal("expected same-size publish to reuse FrameBuffer struct in place")
	}
	if len(fe.buf.HasSS) != 0 || fe.buf.CornerVals != nil || fe.buf.CornerDists != nil || fe.buf.CornerStates != nil {
		t.Fatal("expected SS slices to be released on base-only publish")
	}
	if fe.buf.Vals[0] != 42 || fe.Version() != 2 {
		t.Fatalf("unexpected exchanged state: val=%v ver=%d", fe.buf.Vals[0], fe.Version())
	}
}

func TestPresenterFramePacingAndViewDeferral(t *testing.T) {
	const sw, sh = 24, 10
	scr := newMockScreen(sw, sh, 1<<24)
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(sw, sh, config.Options{PaletteIndex: 0})

	var fe frameExchange
	buf := fractal.NewFrameBuffer(sw*2, sh*2, app.ViewportSnapshot())
	fractal.RefineBuffer(buf, nil, nil)
	fe.publish(buf, true)

	curTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	wakeCount := 0
	p := &uiPresenter{
		s:            scr,
		app:          app,
		frames:       &fe,
		wakeCompute:  func() { wakeCount++ },
		paceInterval: 16 * time.Millisecond,
		now:          func() time.Time { return curTime },
	}

	// Initial frame presents immediately (0ms delay).
	p.dirty = DirtyShading | DirtyChrome
	if _, needArm := p.tryPresent(false); needArm {
		t.Fatal("expected initial frame to present immediately without arming pace timer")
	}
	if scr.showCount != 1 {
		t.Fatalf("showCount = %d, want 1", scr.showCount)
	}

	// A burst chrome update 4ms later is paced to the remaining 12ms.
	curTime = curTime.Add(4 * time.Millisecond)
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), sw, sh)
	p.dirty = DirtyChrome
	delay, needArm := p.tryPresent(false)
	if !needArm || delay != 12*time.Millisecond {
		t.Fatalf("paced delay = (%v, %v), want (12ms, true)", delay, needArm)
	}
	if scr.showCount != 1 {
		t.Fatalf("expected paced update not to call Show yet, showCount=%d", scr.showCount)
	}

	// Timer firing presents the deferred help overlay.
	curTime = curTime.Add(12 * time.Millisecond)
	if _, needArm := p.tryPresent(true); needArm {
		t.Fatal("expected timer-triggered present to flush immediately")
	}
	if scr.showCount != 2 {
		t.Fatalf("showCount after timer = %d, want 2", scr.showCount)
	}
	// Close help and advance past paceInterval so presenter is idle.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), sw, sh)
	curTime = curTime.Add(50 * time.Millisecond)
	p.dirty = DirtyChrome
	p.tryPresent(false)
	if scr.showCount != 3 {
		t.Fatalf("showCount after help close = %d, want 3", scr.showCount)
	}

	// Pan (DirtyView | DirtyChrome with coordinate-status-only chrome) defers
	// briefly for the reprojected frame instead of burning a Show() on stale cells.
	curTime = curTime.Add(50 * time.Millisecond)
	p.dirty, _ = app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone), sw, sh)
	p.viewPending = true
	if delay, needArm := p.tryPresent(false); !needArm || delay != 16*time.Millisecond {
		t.Fatalf("expected DirtyView pan to defer up to paceInterval, got (%v, %v)", delay, needArm)
	}
	if scr.showCount != 3 {
		t.Fatalf("expected no stale-fractal Show() before reprojection, showCount=%d", scr.showCount)
	}

	// Once compute publishes the reprojected frame 2ms later, presenter flushes immediately.
	curTime = curTime.Add(2 * time.Millisecond)
	buf2 := fractal.NewFrameBuffer(sw*2, sh*2, app.ViewportSnapshot())
	buf2.ReprojectFrom(buf)
	fe.publish(buf2, true)
	p.viewPending = false
	p.dirty |= DirtyShading | DirtyChrome
	if _, needArm := p.tryPresent(false); needArm {
		t.Fatal("expected arriving reprojected frame to present immediately")
	}
	if scr.showCount != 4 {
		t.Fatalf("showCount after reprojected frame = %d, want 4", scr.showCount)
	}
}

func TestRunEndToEndHelpPanBoxZoomAndQuit(t *testing.T) {
	scr := newMockScreen(24, 10, 1<<24)
	done := make(chan struct{})
	go func() {
		Run(scr, config.Options{PaletteIndex: 0})
		close(done)
	}()

	// Exercise Help toggle, box-zoom drag, pan drag, resize, and quit.
	scr.evCh <- tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone)
	scr.evCh <- tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone)
	scr.evCh <- tcell.NewEventMouse(4, 2, tcell.ButtonSecondary, tcell.ModNone)
	scr.evCh <- tcell.NewEventMouse(14, 7, tcell.ButtonSecondary, tcell.ModNone)
	scr.evCh <- tcell.NewEventMouse(14, 7, tcell.ButtonNone, tcell.ModNone)
	scr.evCh <- tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModNone)
	scr.evCh <- tcell.NewEventMouse(12, 6, tcell.ButtonPrimary, tcell.ModNone)
	scr.evCh <- tcell.NewEventMouse(12, 6, tcell.ButtonNone, tcell.ModNone)
	scr.evCh <- tcell.NewEventResize(24, 10)

	// Give the background compute + presenter loop a brief moment to draw at least one frame.
	time.Sleep(40 * time.Millisecond)
	scr.evCh <- tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not exit cleanly after quit event")
	}
	if scr.showCount == 0 {
		t.Fatal("expected Run to present at least one frame")
	}
}

func TestComputeWorkerDragPanPreservesCacheAndAA(t *testing.T) {
	const sw, sh = 32, 16
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(sw, sh, config.Options{
		PaletteIndex: 0,
		HasGlyphMode: true,
		GlyphMode:    palette.GlyphQuad,
		IterOverride: 200,
	})

	quit := make(chan struct{})
	defer close(quit)
	worker := &computeWorker{
		app:      app,
		frames:   &frameExchange{},
		quit:     quit,
		notifyUI: func() {},
		cache:    fractal.NewFrameCache(fractal.DefaultFrameCacheBytes),
	}

	sx, sy := palette.GlyphQuad.SubpixelScale()
	bufW, subH := sw*sx, sh*sy

	// 1. Render initial position A to completion (base + Quincunx AA).
	if !worker.renderStaticFrame(app.Snapshot(), bufW, subH) {
		t.Fatal("initial render A did not complete")
	}
	if !worker.curBuf.IsComplete() || !worker.curBuf.SSDone {
		t.Fatalf("expected A complete with SSDone, got complete=%v SSDone=%v", worker.curBuf.IsComplete(), worker.curBuf.SSDone)
	}
	if worker.cache.Len() != 1 {
		t.Fatalf("cache.Len() after A = %d, want 1", worker.cache.Len())
	}

	// 2. Simulate rapid intermediate drag steps (each immediately superseded before refine).
	app.HandleMouseEvent(tcell.NewEventMouse(0, 8, tcell.ButtonPrimary, tcell.ModNone), sw, sh)
	for step := 1; step <= 14; step++ {
		app.HandleMouseEvent(tcell.NewEventMouse(step, 8, tcell.ButtonPrimary, tcell.ModNone), sw, sh)
		staleSnap := app.Snapshot()
		// Bump generation before rendering to simulate immediate drag cancellation.
		app.HandleMouseEvent(tcell.NewEventMouse(step+1, 8, tcell.ButtonPrimary, tcell.ModNone), sw, sh)
		worker.renderStaticFrame(staleSnap, bufW, subH)
	}
	// None of the zero-work transient drag frames should have polluted the cache.
	if worker.cache.Len() != 1 {
		t.Fatalf("transient drag frames polluted cache: len=%d, want 1", worker.cache.Len())
	}

	// 3. Release at half-screen drag B (dx = 16) and render B to completion.
	app.HandleMouseEvent(tcell.NewEventMouse(16, 8, tcell.ButtonNone, tcell.ModNone), sw, sh)
	if !worker.renderStaticFrame(app.Snapshot(), bufW, subH) {
		t.Fatal("render B did not complete")
	}
	if !worker.curBuf.IsComplete() || !worker.curBuf.SSDone {
		t.Fatalf("expected B complete with SSDone, got complete=%v SSDone=%v", worker.curBuf.IsComplete(), worker.curBuf.SSDone)
	}
	if worker.cache.Len() != 2 {
		t.Fatalf("cache.Len() after B = %d, want 2", worker.cache.Len())
	}

	// 4. Drag back across the strip between B and A: must require 0 new base
	// pixels, 0 new AA corners, and never trigger CoarsePreview.
	app.HandleMouseEvent(tcell.NewEventMouse(16, 8, tcell.ButtonPrimary, tcell.ModNone), sw, sh)
	for _, x := range []int{12, 8, 4, 0} {
		buttons := tcell.ButtonPrimary
		if x == 0 {
			buttons = tcell.ButtonNone
		}
		app.HandleMouseEvent(tcell.NewEventMouse(x, 8, buttons, tcell.ModNone), sw, sh)
		if !worker.renderStaticFrame(app.Snapshot(), bufW, subH) {
			t.Fatalf("return render at x=%d did not complete", x)
		}
		if worker.curBufComputed != 0 {
			t.Fatalf("x=%d recomputed %d base pixels on already-cached strip, want 0", x, worker.curBufComputed)
		}
		if worker.curBufSSComputed != 0 {
			t.Fatalf("x=%d recomputed %d AA corners on already-cached strip, want 0", x, worker.curBufSSComputed)
		}
		if shouldHalfResPreview(worker.curBuf) {
			t.Fatalf("x=%d unexpectedly triggered shouldHalfResPreview", x)
		}
	}
}

func TestDirtyBlockPublishAndIncrementalPresent(t *testing.T) {
	const sw, sh = 40, 20
	scr := newMockScreen(sw, sh, 1<<24)
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(sw, sh, config.Options{
		PaletteIndex: 0,
		HasGlyphMode: true,
		GlyphMode:    palette.GlyphQuad,
		IterOverride: 200,
	})
	sx, sy := palette.GlyphQuad.SubpixelScale()
	bufW, subH := sw*sx, sh*sy

	src := fractal.NewFrameBufferWithIter(bufW, subH, app.ViewportSnapshot(), 200)
	src.EnableDirtyTracking()
	fractal.RefineBuffer(src, nil, nil)

	var fe frameExchange
	if !fe.publish(src, true) {
		t.Fatal("initial publish failed")
	}

	p := &uiPresenter{
		s:           scr,
		app:         app,
		frames:      &fe,
		wakeCompute: func() {},
		now:         time.Now,
	}
	p.dirty = DirtyShading
	p.present()
	if !fe.fullDirty == false {
		t.Fatal("expected fullDirty cleared after initial present")
	}

	// Mutate a single subpixel inside block (1, 1) and publish incrementally.
	// Only the 8x8 quad cell block corresponding to subpixels [16,32)x[16,32)
	// should be dirty.
	px, py := 20, 20
	src.Vals[py*bufW+px] = 42.5
	src.Dists[py*bufW+px] = 2.0
	src.States[py*bufW+px] = fractal.PixelExact
	src.MarkDirtyPixel(px, py)
	if !fe.publish(src, true) {
		t.Fatal("incremental publish failed")
	}
	if fe.fullDirty {
		t.Fatal("expected incremental publish not to set fullDirty")
	}
	// Mutate a second block (3, 0) before presenting to confirm accumulation.
	src.Vals[2*bufW+50] = 99.0
	src.Dists[2*bufW+50] = 2.0
	src.States[2*bufW+50] = fractal.PixelExact
	src.MarkDirtyPixel(50, 2)
	if !fe.publish(src, true) {
		t.Fatal("second incremental publish failed")
	}

	dirtyCount := 0
	for _, d := range fe.dirtyBlocks {
		if d {
			dirtyCount++
		}
	}
	if dirtyCount != 2 {
		t.Fatalf("expected 2 accumulated dirty blocks, got %d", dirtyCount)
	}

	// Present incrementally, then compare cell-by-cell against a full render.
	p.present()
	for _, d := range fe.dirtyBlocks {
		if d {
			t.Fatal("expected dirtyBlocks cleared after incremental present")
		}
	}
	ref := newMockScreen(sw, sh, 1<<24)
	renderFractalCells(ref, src, app.ShadingSnapshot())
	for y := range sh {
		for x := range sw {
			gotCh, gotSt := scr.cells[y*sw+x].str, scr.cells[y*sw+x].style
			wantCh, wantSt := ref.cells[y*sw+x].str, ref.cells[y*sw+x].style
			if gotCh != wantCh || gotSt != wantSt {
				t.Fatalf("cell (%d,%d) mismatch: got (%q, %v), want (%q, %v)", x, y, gotCh, gotSt, wantCh, wantSt)
			}
		}
	}
}

func TestIncrementalPresentClearsClosedOverlayChrome(t *testing.T) {
	const sw, sh = 48, 24
	scr := newMockScreen(sw, sh, 1<<24)
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(sw, sh, config.Options{
		PaletteIndex: 0,
		HasGlyphMode: true,
		GlyphMode:    palette.GlyphQuad,
		IterOverride: 200,
	})
	sx, sy := palette.GlyphQuad.SubpixelScale()
	bufW, subH := sw*sx, sh*sy

	src := fractal.NewFrameBufferWithIter(bufW, subH, app.ViewportSnapshot(), 200)
	src.EnableDirtyTracking()
	fractal.RefineBuffer(src, nil, nil)

	var fe frameExchange
	if !fe.publish(src, true) {
		t.Fatal("initial publish failed")
	}

	p := &uiPresenter{
		s:           scr,
		app:         app,
		frames:      &fe,
		wakeCompute: func() {},
		now:         time.Now,
	}

	// Open Help overlay and present the initial frame.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), sw, sh)
	p.dirty = DirtyShading | DirtyChrome
	p.present()

	// Dismiss Help AND publish a single incremental dirty block in the corner
	// (simulating a coalesced progressive flush + overlay close).
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), sw, sh)
	src.Vals[0] = 42.5
	src.Dists[0] = 2.0
	src.States[0] = fractal.PixelExact
	src.MarkDirtyPixel(0, 0)
	if !fe.publish(src, true) {
		t.Fatal("incremental publish failed")
	}

	p.dirty = DirtyShading | DirtyChrome
	p.present()

	// Screen must match a clean fractal render with zero Help modal ghosts.
	ref := newMockScreen(sw, sh, 1<<24)
	renderFractalCells(ref, src, app.ShadingSnapshot())
	for y := range sh {
		for x := range sw {
			gotCh, gotSt := scr.cells[y*sw+x].str, scr.cells[y*sw+x].style
			wantCh, wantSt := ref.cells[y*sw+x].str, ref.cells[y*sw+x].style
			if gotCh != wantCh || gotSt != wantSt {
				t.Fatalf("cell (%d,%d) mismatch after closing Help during incremental flush: got (%q, %v), want (%q, %v)",
					x, y, gotCh, gotSt, wantCh, wantSt)
			}
		}
	}
}

func TestPreviewAutoIterBoostDoesNotPolluteCache(t *testing.T) {
	const sw, sh = 24, 12
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(sw, sh, config.Options{
		PaletteIndex: 0,
		HasGlyphMode: true,
		GlyphMode:    palette.GlyphHalf,
	})
	sx, sy := palette.GlyphHalf.SubpixelScale()
	bufW, subH := sw*sx, sh*sy

	worker := &computeWorker{
		app:      app,
		frames:   &frameExchange{},
		quit:     make(chan struct{}),
		notifyUI: func() {},
		cache:    fractal.NewFrameCache(fractal.DefaultFrameCacheBytes),
	}

	// Simulate an outgoing under-iterated CoarsePreview buffer immediately
	// followed by a same-viewport auto-iter boost.
	vp := app.ViewportSnapshot()
	lowIter := app.Snapshot().MaxIter
	previewBuf := fractal.NewFrameBufferWithIter(bufW, subH, vp, lowIter)
	ok, computed := fractal.CoarsePreview(previewBuf, 0, nil)
	if !ok || computed == 0 {
		t.Fatalf("CoarsePreview failed: ok=%v computed=%d", ok, computed)
	}
	worker.curBuf = previewBuf
	worker.curBufComputed = computed
	worker.previewBoosted = true

	// Raise MaxIter for the same viewport and run renderStaticFrame.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModNone), sw, sh)
	snap := app.Snapshot()
	if snap.MaxIter <= lowIter {
		t.Fatalf("expected MaxIter > %d after 'n', got %d", lowIter, snap.MaxIter)
	}
	if !worker.renderStaticFrame(snap, bufW, subH) {
		t.Fatal("renderStaticFrame did not complete")
	}

	// Only the completed high-MaxIter frame should be cached; the partial
	// low-MaxIter preview must not have been inserted.
	if worker.cache.Len() != 1 {
		t.Fatalf("cache.Len() = %d, want 1", worker.cache.Len())
	}
	if _, hit := worker.cache.RestoreExact(fractal.NewFrameBufferWithIter(bufW, subH, vp, lowIter)); hit {
		t.Fatal("partial low-MaxIter CoarsePreview should not be cached on sameVPBoost")
	}
	if _, hit := worker.cache.RestoreExact(fractal.NewFrameBufferWithIter(bufW, subH, vp, snap.MaxIter)); !hit {
		t.Fatal("expected completed boosted frame to be cached")
	}
}

func TestSupersampleCancelledOnColorModeSwitch(t *testing.T) {
	const sw, sh = 40, 20
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.SetMaxCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.ApplyStartupOptions(sw, sh, config.Options{
		HasGlyphMode: true,
		GlyphMode:    palette.GlyphHalf,
	})

	worker := &computeWorker{
		app:  app,
		quit: make(chan struct{}),
	}
	snap := app.Snapshot()
	scaleKey := packSubpixelScale(snap.Overlay.GlyphMode)
	isSSCancelled := worker.cancelledForSS(snap.Generation, scaleKey)
	if isSSCancelled() {
		t.Fatal("expected cancelledForSS() == false in truecolor mode")
	}

	// Switch away from truecolor via 'm' -> AA must cancel immediately without
	// bumping viewport generation or subpixel scale.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), sw, sh)
	if app.Generation() != snap.Generation || app.SubpixelScaleKey() != scaleKey {
		t.Fatal("color mode switch should not bump generation or subpixel scale")
	}
	if !isSSCancelled() {
		t.Fatal("expected cancelledForSS() == true after switching away from truecolor")
	}
}

func BenchmarkPresentFullVsDirty270x80Quad(b *testing.B) {
	const sw, sh = 270, 80
	sx, sy := palette.GlyphQuad.SubpixelScale()
	bufW, subH := sw*sx, sh*sy
	vp := fractal.ViewportFromCenterZoom(-1.2691100071853839, -0.1802283045907726, 1.02e+12, sw, sh, fractal.DefaultCharAspect)
	buf := fractal.NewFrameBufferWithIter(bufW, subH, vp, 500)
	fractal.RefineBuffer(buf, nil, nil)
	fractal.SupersampleEdges(buf, 4, nil, nil)

	shading := ShadingState{
		PaletteIdx: palette.IndexByName("Ocean"),
		ColorMode:  palette.ModeTrueColor,
		GlyphMode:  palette.GlyphQuad,
		ColorScale: 1.0,
	}
	scr := newMockScreen(sw, sh, 1<<24)
	var layer fractalLayer
	renderFractalLayerCells(scr, &layer, buf, shading)

	// Mark ~5% of blocks (17 of 340) as dirty, typical of a 33ms progressive AA flush.
	dw := (bufW + fractal.DirtyBlockSize - 1) / fractal.DirtyBlockSize
	dh := (subH + fractal.DirtyBlockSize - 1) / fractal.DirtyBlockSize
	dirty := make([]bool, dw*dh)
	for i := 0; i < len(dirty); i += 20 {
		dirty[i] = true
	}

	b.Run("FullReshade", func(b *testing.B) {
		for b.Loop() {
			renderFractalLayerCells(scr, &layer, buf, shading)
		}
	})
	b.Run("DirtyBlocks5Pct", func(b *testing.B) {
		for b.Loop() {
			renderFractalLayerCellsDirty(scr, &layer, buf, shading, dirty, dw, dh)
		}
	})
}

func TestFocusEventsSuppressClickToFocus(t *testing.T) {
	app := NewState()
	const w, h = 80, 24
	origVP := app.ViewportSnapshot()

	// Active drag is cancelled when focus is lost.
	app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModAlt), w, h)
	if !app.ChromeSnapshot().Selection.Active {
		t.Fatalf("expected active selection marquee before blur")
	}
	if d := app.HandleFocusEvent(tcell.NewEventFocus(false)); d != DirtyChrome {
		t.Fatalf("HandleFocusEvent(false) = %v, want DirtyChrome", d)
	}
	if app.ChromeSnapshot().Selection.Active {
		t.Fatalf("expected blur to clear active selection marquee")
	}

	// Click while unfocused is ignored.
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonPrimary, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("expected click press while unfocused to be ignored, got %v", d)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonNone, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("expected click release while unfocused to be ignored, got %v", d)
	}
	if app.ViewportSnapshot() != origVP || app.Snapshot().Animating {
		t.Fatalf("click while unfocused mutated viewport")
	}

	// Click immediately after focus gain (within grace window) is ignored.
	app.HandleFocusEvent(tcell.NewEventFocus(true))
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonPrimary, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("expected click press during focus grace window to be ignored, got %v", d)
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonNone, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("expected click release during focus grace window to be ignored, got %v", d)
	}
	if app.ViewportSnapshot() != origVP || app.Snapshot().Animating {
		t.Fatalf("click during focus grace window mutated viewport")
	}

	// Help overlay is also protected from click-to-focus dismissal.
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone), w, h)
	if app.ActiveOverlay() != OverlayHelp {
		t.Fatalf("expected help overlay to open")
	}
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonPrimary, tcell.ModNone), w, h); d != DirtyNone {
		t.Fatalf("expected overlay click during focus grace window to be ignored, got %v", d)
	}
	if app.ActiveOverlay() != OverlayHelp {
		t.Fatalf("expected help overlay to remain open during focus grace window")
	}

	// After the grace window expires, clicks work normally again.
	app.mu.Lock()
	app.focusGainedAt = time.Now().Add(-focusClickGrace - time.Millisecond)
	app.mu.Unlock()
	app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ActiveOverlay() == OverlayHelp {
		t.Fatalf("expected overlay click after focus grace window to dismiss help")
	}
	app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if d := app.HandleMouseEvent(tcell.NewEventMouse(20, 6, tcell.ButtonNone, tcell.ModNone), w, h); !d.Has(DirtyView) {
		t.Fatalf("expected click after focus grace window to zoom, got %v", d)
	}
}

func TestRestoreSelectionBorderWideCorners(t *testing.T) {
	const sw, sh = 10, 5
	scr := newMockScreen(sw, sh, 256)
	scr.Clear()

	var layer fractalLayer
	layer.resize(sw, sh)
	layer.wideRamp = 2
	for y := range sh {
		for x := 0; x < sw; x += 2 {
			layer.set(x, y, "🌑", tcell.StyleDefault, false)
			layer.set(x+1, y, " ", tcell.StyleDefault, true)
		}
	}
	layer.valid = true

	// Selection with odd left edge x0=3 (touches wide cell [2,3]) and even
	// right edge x1=6 (touches wide cell [6,7]). Clearing must restore both
	// outer half-cells on the top and bottom rows, not just interior rows.
	sel := SelectionBox{Active: true, X0: 3, Y0: 1, X1: 6, Y1: 3}
	drawSelectionBox(scr, sel, 2, palette.ModeTrueColor, palette.RGB{})
	layer.restoreSelectionBorder(scr, sel)

	for _, y := range []int{1, 2, 3} {
		if ch, _, _ := scr.Get(2, y); ch != "🌑" {
			t.Fatalf("row %d col 2 = %q, want restored wide glyph '🌑'", y, ch)
		}
		if ch, _, _ := scr.Get(6, y); ch != "🌑" {
			t.Fatalf("row %d col 6 = %q, want restored wide glyph '🌑'", y, ch)
		}
	}
}

func TestRenderStaticFrameNotifiesUIWhenAutoColorScaleChangesWithoutDirtyBlocks(t *testing.T) {
	const sw, sh = 20, 10
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256})
	// Narrow deep-zoom viewport with a small escape spread so AutoColorScale
	// boosts above 1.0x when UpdateAutoColorScale runs after refine.
	app.ApplyStartupOptions(sw, sh, config.Options{
		HasCustomCenter: true,
		CenterRe:        fractal.DDFromFloat(-0.7436438870371587),
		CenterIm:        fractal.DDFromFloat(0.13182590420531197),
		Zoom:            1e4,
		IterOverride:    1000,
	})
	snap := app.Snapshot()
	sx, sy := snap.Overlay.GlyphMode.SubpixelScale()
	bufW, subH := sw*sx, sh*sy

	buf := fractal.NewFrameBufferWithIter(bufW, subH, snap.VP, snap.MaxIter)
	fractal.RefineBuffer(buf, nil, nil)
	buf.EnableDirtyTracking()
	frames := &frameExchange{}
	if !frames.publish(buf, true) {
		t.Fatal("initial publish failed")
	}
	// Simulate RefineBufferParallel's final progressive flush having already
	// published and cleared DirtyBlocks before UpdateAutoColorScale runs.
	buf.ClearDirty()

	notified := 0
	worker := &computeWorker{
		app:      app,
		frames:   frames,
		quit:     make(chan struct{}),
		notifyUI: func() { notified++ },
		cache:    fractal.NewFrameCache(fractal.DefaultFrameCacheBytes),
		curBuf:   buf,
	}

	if !worker.renderStaticFrame(snap, bufW, subH) {
		t.Fatal("renderStaticFrame did not complete")
	}
	if app.ShadingSnapshot().AutoColorScale <= 1.0 {
		t.Skip("viewport spread did not trigger AutoColorScale > 1.0")
	}
	if notified == 0 {
		t.Fatal("expected notifyUI() to be called when AutoColorScale changed even though frames.publish returned false")
	}
}

func TestAdjustForResizeClearsDragGuardsZeroAndRefitsDefaultFlight(t *testing.T) {
	app := NewState()
	const w, h = 80, 24
	app.ResetForSize(w, h)
	origVP := app.ViewportSnapshot()
	origGen := app.Generation()

	// Non-positive resize is ignored without clobbering the overview viewport or bumping gen.
	app.AdjustForResize(0, 0)
	app.AdjustForResize(80, -5)
	if app.ViewportSnapshot() != origVP || app.Generation() != origGen {
		t.Fatalf("non-positive resize mutated state: vp=%+v (want %+v), gen=%d (want %d)",
			app.ViewportSnapshot(), origVP, app.Generation(), origGen)
	}

	// Active drag session is cleared on resize so stale anchorVP/coords cannot leak.
	app.HandleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModAlt), w, h)
	if !app.ChromeSnapshot().Selection.Active {
		t.Fatal("expected active selection before resize")
	}
	app.AdjustForResize(100, 30)
	if app.ChromeSnapshot().Selection.Active {
		t.Fatal("expected AdjustForResize to clear active drag session")
	}

	// Resizing mid-flight to bookmark 0 (overview) across aspect regimes must
	// refit AnimTo via DefaultViewportForSize rather than keeping the old SpanY.
	app.ApplyStartupOptions(100, 30, config.Options{
		HasCustomCenter: true,
		CenterRe:        fractal.DDFromFloat(-0.75),
		CenterIm:        fractal.DDFromFloat(0.1),
		Zoom:            100,
	})
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "0", tcell.ModNone), 100, 30)
	if !app.Snapshot().Animating || !app.Snapshot().AnimToDefault {
		t.Fatal("expected flight to bookmark 0 to be active")
	}
	app.AdjustForResize(30, 40) // narrow/tall: width-limited overview
	wantTo := fractal.DefaultViewportForSize(30, 40, app.CharAspectRatio())
	if got := app.Snapshot().AnimTo; got != wantTo {
		t.Fatalf("AnimTo after resize = %+v, want DefaultViewportForSize %+v", got, wantTo)
	}
}

func TestSetMaxCapsPreservesExplicitHigherColorOverride(t *testing.T) {
	const w, h = 80, 24
	app := NewState()
	// Simulate --color truecolor on a terminal that reports 256 colors.
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.SetMaxCaps(palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256})

	// Cycling m through all 4 modes must return to ModeTrueColor.
	seen := make(map[palette.ColorMode]bool)
	for range 4 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone), w, h)
		seen[app.OverlaySnapshot().ColorMode] = true
	}
	if !seen[palette.ModeTrueColor] {
		t.Fatalf("expected --color truecolor override to remain reachable when cycling m, saw %v", seen)
	}
}

func TestDiscretePaletteRunsSupersampling(t *testing.T) {
	const w, h = 20, 10
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	app.SetMaxCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	cgaIdx := palette.IndexByName("CGA")
	app.ApplyStartupOptions(w, h, config.Options{
		PaletteIndex: cgaIdx,
		GlyphMode:    palette.GlyphHalf,
		HasGlyphMode: true,
	})

	snap := app.Snapshot()
	frames := &frameExchange{}
	worker := &computeWorker{
		app:      app,
		frames:   frames,
		quit:     make(chan struct{}),
		notifyUI: func() {},
		cache:    fractal.NewFrameCache(fractal.DefaultFrameCacheBytes),
	}
	if !worker.renderStaticFrame(snap, w, h*2) {
		t.Fatal("renderStaticFrame did not complete")
	}
	if !worker.curBuf.SSDone {
		t.Fatal("expected SupersampleEdges to run for discrete truecolor palette")
	}
}

func TestIncrementalDirtyFlushPreservesMonoSelectionHighlight(t *testing.T) {
	const w, h = 32, 16
	scr := newMockScreen(w, h, 1)
	app := NewState()
	app.SetCaps(palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono})
	app.ApplyStartupOptions(w, h, config.Options{
		GlyphMode:     palette.GlyphHalf,
		HasGlyphMode:  true,
		DitherMode:    palette.DitherNone,
		HasDitherMode: true,
		Invert:        true, // interior/escaped polarity produces solid '█' cells
	})

	snap := app.Snapshot()
	buf := fractal.NewFrameBufferWithIter(w, h*2, snap.VP, 100)
	fractal.RefineBuffer(buf, nil, nil)
	buf.EnableDirtyTracking()

	frames := &frameExchange{}
	frames.publish(buf, true)

	// Activate a selection box spanning the center where '█' cells sit.
	app.HandleMouseEvent(tcell.NewEventMouse(4, 4, tcell.ButtonPrimary, tcell.ModAlt), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(12, 10, tcell.ButtonPrimary, tcell.ModAlt), w, h)

	p := &uiPresenter{
		s:      scr,
		app:    app,
		frames: frames,
		now:    time.Now,
	}
	if !p.present() {
		t.Fatal("initial present returned false")
	}

	// Find a border cell on top edge y=4 whose underlying fractal cell is '█'.
	checkX := -1
	for x := 5; x < 12; x++ {
		if p.layer.cells[4*w+x].ch == "█" {
			checkX = x
			break
		}
	}
	if checkX < 0 {
		t.Skip("no '█' cell on selection border")
	}
	_, stBefore, _ := scr.Get(checkX, 4)
	if !stBefore.HasReverse() {
		t.Fatalf("expected Reverse(true) on mono selection border over '█' before dirty flush")
	}

	// Simulate an incremental dirty-block update far away from the selection border.
	buf.MarkDirtyPixel(w-1, h*2-1)
	frames.publish(buf, true)
	if !p.present() {
		t.Fatal("incremental present returned false")
	}
	_, stAfter, _ := scr.Get(checkX, 4)
	if !stAfter.HasReverse() {
		t.Fatalf("expected Reverse(true) to persist on mono selection border over '█' after incremental dirty flush")
	}
}

func TestPresenterIgnoresKeysDuringPaste(t *testing.T) {
	scr := newMockScreen(80, 24, 1<<24)
	app := NewState()
	caps := palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}
	app.SetCaps(caps)
	app.SetMaxCaps(caps)
	origMode := app.OverlaySnapshot().ColorMode
	origGlyph := app.OverlaySnapshot().GlyphMode

	p := &uiPresenter{s: scr, app: app, now: time.Now}

	// Simulate pasting "mgq" (which would otherwise cycle color mode, glyph mode, and quit).
	if d, quit := p.handleEvent(tcell.NewEventPaste(true)); d != DirtyNone || quit {
		t.Fatalf("paste start = (%v, %v), want (DirtyNone, false)", d, quit)
	}
	for _, r := range "mgq" {
		if d, quit := p.handleEvent(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone)); d != DirtyNone || quit {
			t.Fatalf("pasted key %q = (%v, %v), want (DirtyNone, false)", r, d, quit)
		}
	}
	if d, quit := p.handleEvent(tcell.NewEventPaste(false)); d != DirtyNone || quit {
		t.Fatalf("paste end = (%v, %v), want (DirtyNone, false)", d, quit)
	}
	if ov := app.OverlaySnapshot(); ov.ColorMode != origMode || ov.GlyphMode != origGlyph {
		t.Fatalf("paste mutated state: got (%v, %v), want (%v, %v)", ov.ColorMode, ov.GlyphMode, origMode, origGlyph)
	}

	// Normal keyboard handling resumes after paste ends.
	if d, quit := p.handleEvent(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone)); !d.Has(DirtyShading) || quit {
		t.Fatalf("post-paste 'm' = (%v, %v), want DirtyShading and quit=false", d, quit)
	}
	if got := app.OverlaySnapshot().ColorMode; got == origMode {
		t.Fatalf("expected post-paste 'm' to change color mode from %v", origMode)
	}
}

// TestClickZoomAtDeepMinibrotReprojectsWithoutBlackFlash reproduces clicking into
// a deep minibrot where BaseMaxIter (~5.7k) is far below the escape threshold
// (~23k-46k) so a fresh BaseMaxIter frame is 100% SmoothUnresolved black.
// Click-zoom tweens must reproject the already-rendered high-iteration frame
// instead of flashing black and overwriting the cache on landing.
func TestClickZoomAtDeepMinibrotReprojectsWithoutBlackFlash(t *testing.T) {
	re, err := fractal.ParseDD("-1.78644025556362516")
	if err != nil {
		t.Fatalf("failed to parse real coordinate: %v", err)
	}
	im, err := fractal.ParseDD("-0.00000000000000092")
	if err != nil {
		t.Fatalf("failed to parse imag coordinate: %v", err)
	}

	const scrW, scrH = 40, 12
	bufW, bufH := scrW, scrH*subpixelsPerRow

	app := NewState()
	app.ApplyStartupOptions(scrW, scrH, config.Options{
		HasCustomCenter: true,
		CenterRe:        re,
		CenterIm:        im,
		Zoom:            5.98e13,
		IterOverride:    45920,
	})

	// Seed a completed high-iteration minibrot frame (where BaseMaxIter alone
	// would be 100% SmoothUnresolved black).
	initialSnap := app.Snapshot()
	seedBuf := fractal.NewFrameBufferWithIter(bufW, bufH, initialSnap.VP, initialSnap.MaxIter)
	for i := range seedBuf.Vals {
		seedBuf.Vals[i] = 32000.0
		seedBuf.Dists[i] = 1.0
		seedBuf.States[i] = fractal.PixelExact
	}

	frames := &frameExchange{}
	quit := make(chan struct{})
	wake := make(chan struct{}, 1)
	worker := &computeWorker{
		app:       app,
		frames:    frames,
		wake:      wake,
		quit:      quit,
		notifyUI:  func() {},
		statusClr: newStatusTimer(func() {}),
		curBuf:    seedBuf,
		cache:     fractal.NewFrameCache(fractal.DefaultFrameCacheBytes),
	}

	// Trigger a primary click at center to start a click-zoom tween.
	app.HandleMouseEvent(tcell.NewEventMouse(scrW/2, scrH/2, tcell.ButtonPrimary, tcell.ModNone), scrW, scrH)
	app.HandleMouseEvent(tcell.NewEventMouse(scrW/2, scrH/2, tcell.ButtonNone, tcell.ModNone), scrW, scrH)

	snap := app.Snapshot()
	if !snap.Animating {
		t.Fatal("expected click to start zoom tween")
	}
	// Advance AnimStart slightly so t > 0 produces an intermediate viewport.
	snap.AnimStart = time.Now().Add(-clickZoomAnimDuration / 2)

	if !worker.renderAnimFrame(snap, bufW, bufH) {
		t.Fatal("renderAnimFrame returned false unexpectedly")
	}

	frames.mu.Lock()
	published := frames.buf
	escaped := 0
	if published != nil {
		for i, st := range published.States {
			if st != fractal.PixelEmpty && published.Vals[i] >= 0 {
				escaped++
			}
		}
	}
	frames.mu.Unlock()
	if published == nil || escaped != bufW*bufH {
		t.Fatalf("expected click-zoom animation frame to reproject all %d escaped pixels, got %d", bufW*bufH, escaped)
	}

	// After the animation finishes, reprojecting into the static destination
	// frame must also preserve escaped pixels without flashing black.
	app.FinishAnimationWithColorScale(snap.AnimID, 0)
	finalSnap := app.Snapshot()
	dst := fractal.NewFrameBufferWithIter(bufW, bufH, finalSnap.VP, finalSnap.MaxIter)
	pop := worker.cache.ReprojectInto(dst, worker.curBuf)
	if pop != bufW*bufH {
		t.Fatalf("post-anim reproject populated = %d, want %d", pop, bufW*bufH)
	}
	for i, v := range dst.Vals {
		if v < 0 {
			t.Fatalf("post-anim pixel %d was black (%v), expected escaped reprojection", i, v)
		}
	}
}

func TestRotationControlsKeyboardWheelAndMiddleDrag(t *testing.T) {
	app := NewState()
	const w, h = 80, 24
	app.ResetForSize(w, h)

	// 'r' rotates CW by 15°, 'R' rotates CCW by 15°.
	dirty, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModNone), w, h)
	if dirty != DirtyView|DirtyChrome || quit {
		t.Fatalf("after 'r': dirty=%v quit=%v", dirty, quit)
	}
	if got := app.ViewportSnapshot().FormatAngle(); got != "15°" {
		t.Fatalf("after 'r': angle = %q, want 15°", got)
	}
	app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "R", tcell.ModNone), w, h)
	if got := app.ViewportSnapshot().Angle; got != 0 {
		t.Fatalf("after 'R': angle = %v, want 0", got)
	}

	// 24 presses of 'r' wrap cleanly back to exact 0.
	for range 24 {
		app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModNone), w, h)
	}
	if got := app.ViewportSnapshot().Angle; got != 0 {
		t.Fatalf("after 24x 'r': angle = %v, want exact 0", got)
	}

	// Horizontal scroll rotates in 5° steps (WheelLeft = CW, WheelRight = CCW).
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelLeft, tcell.ModNone), w, h); got != DirtyView|DirtyChrome {
		t.Fatalf("WheelLeft dirty = %v, want DirtyView|DirtyChrome", got)
	}
	if got := app.ViewportSnapshot().FormatAngle(); got != "5°" {
		t.Fatalf("after WheelLeft: angle = %q, want 5°", got)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelRight, tcell.ModNone), w, h)
	if got := app.ViewportSnapshot().Angle; got != 0 {
		t.Fatalf("after WheelRight: angle = %v, want 0", got)
	}

	// Middle-drag rotates like a turntable around center and exposes Rotating chrome flag.
	app.HandleMouseEvent(tcell.NewEventMouse(60, 12, tcell.ButtonMiddle, tcell.ModNone), w, h)
	if !app.ChromeSnapshot().Rotating {
		t.Fatal("expected Rotating=true while middle button is held")
	}
	// Off-cardinal drag rotates smoothly without snapping.
	app.HandleMouseEvent(tcell.NewEventMouse(40, 22, tcell.ButtonMiddle, tcell.ModNone), w, h)
	if got := app.ViewportSnapshot().FormatAngle(); got != "85.8°" {
		t.Fatalf("after off-cardinal middle-drag: angle = %q, want 85.8°", got)
	}
	// Release clears Rotating and preserves the angle.
	app.HandleMouseEvent(tcell.NewEventMouse(40, 22, tcell.ButtonNone, tcell.ModNone), w, h)
	if app.ChromeSnapshot().Rotating {
		t.Fatal("expected Rotating=false after release")
	}
	// Reset to 0° via plain middle-click, then drag ~91.3° CW to verify cardinal snap to 90°.
	app.HandleMouseEvent(tcell.NewEventMouse(20, 10, tcell.ButtonMiddle, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(20, 10, tcell.ButtonNone, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(60, 11, tcell.ButtonMiddle, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(40, 21, tcell.ButtonMiddle, tcell.ModNone), w, h)
	if got := app.ViewportSnapshot().FormatAngle(); got != "90°" {
		t.Fatalf("after near-cardinal middle-drag: angle = %q, want 90°", got)
	}
	app.HandleMouseEvent(tcell.NewEventMouse(40, 21, tcell.ButtonNone, tcell.ModNone), w, h)
	if got := app.ViewportSnapshot().FormatAngle(); got != "90°" {
		t.Fatalf("angle after release = %q, want 90°", got)
	}

	// Plain middle-click (no move) resets rotation back to 0°.
	app.HandleMouseEvent(tcell.NewEventMouse(20, 10, tcell.ButtonMiddle, tcell.ModNone), w, h)
	dirty = app.HandleMouseEvent(tcell.NewEventMouse(20, 10, tcell.ButtonNone, tcell.ModNone), w, h)
	if dirty != DirtyView|DirtyChrome {
		t.Fatalf("middle-click reset from 90° dirty = %v, want DirtyView|DirtyChrome", dirty)
	}
	if got := app.ViewportSnapshot().Angle; got != 0 {
		t.Fatalf("after middle-click reset: angle = %v, want 0", got)
	}

	// Startup --rotate applies angle and preserves it across resize.
	app.ApplyStartupOptions(w, h, config.Options{RotateDeg: 45})
	if got := app.ViewportSnapshot().FormatAngle(); got != "45°" {
		t.Fatalf("after ApplyStartupOptions(RotateDeg: 45): angle = %q, want 45°", got)
	}
	app.AdjustForResize(100, 30)
	if got := app.ViewportSnapshot().FormatAngle(); got != "45°" {
		t.Fatalf("after AdjustForResize: angle = %q, want 45°", got)
	}
}

func TestCellTopColorPairs(t *testing.T) {
	var buf [6]glyph.ColorPair

	// Uniform cell -> single (c, c) pair.
	uniform := [8]color.Color{color.Red, color.Red, color.Red, color.Red, color.Red, color.Red, color.Red, color.Red}
	got := cellTopColorPairs(uniform, 4, buf[:0])
	if len(got) != 1 || got[0].BG != color.Red || got[0].FG != color.Red {
		t.Fatalf("uniform: got %v, want single (Red, Red)", got)
	}

	// Two stops -> 1 pair.
	two := [8]color.Color{color.Red, color.Red, color.Blue, color.Red, color.Blue, color.Red, color.Red, color.Blue}
	got = cellTopColorPairs(two, 4, buf[:0])
	if len(got) != 1 || got[0].BG != color.Red || got[0].FG != color.Blue {
		t.Fatalf("two stops: got %v, want [(Red, Blue)]", got)
	}

	// Five distinct stops capped to top 3 by frequency -> 3 pairs (drops least frequent).
	five := [8]color.Color{color.Green, color.Green, color.Green, color.Red, color.Red, color.Blue, color.Yellow, color.White}
	got = cellTopColorPairs(five, 3, buf[:0])
	if len(got) != 3 {
		t.Fatalf("five stops capped to 3: got %d pairs (%v), want 3", len(got), got)
	}
	if got[0] != (glyph.ColorPair{BG: color.Green, FG: color.Red}) ||
		got[1] != (glyph.ColorPair{BG: color.Green, FG: color.Blue}) ||
		got[2] != (glyph.ColorPair{BG: color.Red, FG: color.Blue}) {
		t.Fatalf("five stops capped to 3: unexpected pairs %v", got)
	}

	// Same five distinct stops capped to top 4 -> 6 pairs.
	got = cellTopColorPairs(five, 4, buf[:0])
	if len(got) != 6 {
		t.Fatalf("five stops capped to 4: got %d pairs (%v), want 6", len(got), got)
	}
}

func TestBoostASCIITrueColorContrast(t *testing.T) {
	termBG := palette.RGB{R: 0x18, G: 0x18, B: 0x20}

	// Already high-contrast pair is returned unchanged.
	dark := color.NewRGBColor(10, 20, 40)
	bright := color.NewRGBColor(220, 230, 250)
	if got := boostASCIITrueColorContrast(dark, bright, termBG); got != bright {
		t.Fatalf("high-contrast pair changed: got %v, want %v", got, bright)
	}

	// Low-contrast dark pair is lifted brighter.
	lowFG := color.NewRGBColor(22, 62, 122)
	lowBG := color.NewRGBColor(20, 60, 120)
	lifted := boostASCIITrueColorContrast(lowBG, lowFG, termBG)
	lr, lg, lb := lifted.RGB()
	if lr <= 22 && lg <= 62 && lb <= 122 {
		t.Fatalf("expected dark low-contrast fg to be lightened, got (%d,%d,%d)", lr, lg, lb)
	}

	// Low-contrast near-white pair is darkened so it doesn't clip to white.
	hiBG := color.NewRGBColor(245, 245, 248)
	hiFG := color.NewRGBColor(240, 240, 244)
	darkened := boostASCIITrueColorContrast(hiBG, hiFG, termBG)
	dr, dg, db := darkened.RGB()
	if dr >= 240 && dg >= 240 && db >= 240 {
		t.Fatalf("expected bright low-contrast fg to be darkened, got (%d,%d,%d)", dr, dg, db)
	}

	// color.Default bg uses termBG instead of failing.
	defBoost := boostASCIITrueColorContrast(color.Default, color.NewRGBColor(0x1a, 0x1a, 0x22), termBG)
	if defBoost == color.Default {
		t.Fatalf("expected non-default boosted fg")
	}
}

func TestAutoColorPreviewStaysLockedWithinRefineDeadband(t *testing.T) {
	app := NewState()
	w, h := 40, 20
	app.ResetForSize(w, h)

	// Start at an existing deep zoom so baseSpanY > 0 (not a cold startup seed).
	baseVP := fractal.ViewportFromCenterZoom(-1.26911050373, -0.180228435089, 1e10, w, h, fractal.DefaultCharAspect)
	app.mu.Lock()
	app.vp = baseVP
	app.autoColor = autoColorState{scale: 2.0, spanY: baseVP.SpanY, fullRes: true}
	app.mu.Unlock()

	// Jump to a deeper zoom (outside smallZoomRatio so target commits directly).
	deepVP := fractal.ViewportFromCenterZoom(-1.2691100071850505, -0.1802283045908322, 6e12, w, h, fractal.DefaultCharAspect)
	app.mu.Lock()
	app.vp = deepVP
	app.gen.Add(1)
	app.mu.Unlock()

	preview := fractal.NewFrameBufferWithIter(w/2, h, deepVP, 2000)
	for i := range preview.Vals {
		preview.States[i] = fractal.PixelExact
		preview.Vals[i] = 100 + float32(i%900)
	}
	if !app.UpdateAutoColorScalePreview(app.Generation(), preview) {
		t.Fatal("expected initial preview to seed auto color scale")
	}
	previewScale := app.OverlaySnapshot().AutoColorScale

	// A second preview at the same span stays locked (no mid-render flashes).
	previewBoosted := fractal.NewFrameBufferWithIter(w/2, h, deepVP, 4000)
	for i := range previewBoosted.Vals {
		previewBoosted.States[i] = fractal.PixelExact
		previewBoosted.Vals[i] = 10 + float32(i%500)
	}
	if app.UpdateAutoColorScalePreview(app.Generation(), previewBoosted) {
		t.Fatal("expected same-span preview to stay locked without mid-render shifting")
	}

	// A full-res refinement whose target is within the 15% preview-refine deadband
	// (e.g. ~8% narrower 5th-95th spread) must stay locked to avoid popping on completion.
	spreadBase, _ := preview.LogEscapeSpread()
	fullSlightlyDifferent := fractal.NewFrameBufferWithIter(w, h*2, deepVP, 2000)
	for i := range fullSlightlyDifferent.Vals {
		fullSlightlyDifferent.States[i] = fractal.PixelExact
		// Divide by 0.90 because LogEscapeSpread() returns the 5th-to-95th percentile span.
		frac := float64(i%1000) / 999.0
		fullSlightlyDifferent.Vals[i] = float32(math.Exp2(frac*(spreadBase/0.90)*0.92) - 1.0)
	}
	if app.UpdateAutoColorScale(app.Generation(), fullSlightlyDifferent) {
		t.Fatalf("expected full-res refinement within 15%% deadband to stay locked (preview=%v, got=%v)",
			previewScale, app.OverlaySnapshot().AutoColorScale)
	}
}

func TestFormatActivityLabelAndConstantWidth(t *testing.T) {
	phases := []ActivityPhase{ActivityRendering, ActivityDeepening, ActivitySmoothing}
	wantLen := len(ActivityRendering.Label())
	if wantLen != 9 {
		t.Fatalf("expected 9-char label, got %q (%d)", ActivityRendering.Label(), wantLen)
	}
	for _, p := range phases {
		if len(p.Label()) != wantLen {
			t.Fatalf("phase %v label %q length = %d, want %d", p, p.Label(), len(p.Label()), wantLen)
		}
		a := formatActivityLabel(p, 0)
		b := formatActivityLabel(p, 1)
		if !strings.HasPrefix(a, p.Label()+" ") || a == b {
			t.Fatalf("unexpected activity labels for %v: %q, %q", p, a, b)
		}
		if strings.Contains(a, "…") || strings.Contains(a, "...") {
			t.Fatalf("activity label should not combine ellipsis with spinner: %q", a)
		}
		if formatActivityLabel(p, len(brailleSpinnerFrames)) != a {
			t.Fatalf("expected spinner to wrap cleanly for %v", p)
		}
	}
	if got := formatActivityLabel(ActivityIdle, 0); got != "" {
		t.Fatalf("idle activity label = %q, want empty", got)
	}
}

func TestEscapeCancelsActiveBoxZoomDragWithoutQuitting(t *testing.T) {
	app := NewState()
	const w, h = 80, 24
	app.ResetForSize(w, h)
	startVP := app.ViewportSnapshot()

	// Start a right-drag box zoom and move to draw the marquee.
	app.HandleMouseEvent(tcell.NewEventMouse(10, 4, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app.HandleMouseEvent(tcell.NewEventMouse(40, 14, tcell.ButtonSecondary, tcell.ModNone), w, h)
	if !app.OverlaySnapshot().Selection.Active {
		t.Fatal("expected selection marquee to be active during box drag")
	}

	// Pressing Esc cancels the drag without quitting.
	dirty, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h)
	if quit {
		t.Fatal("expected Esc during box drag to cancel drag, not quit")
	}
	if !dirty.Has(DirtyChrome) {
		t.Fatalf("expected DirtyChrome when cancelling box drag, got %v", dirty)
	}
	if app.OverlaySnapshot().Selection.Active {
		t.Fatal("expected Esc to clear active selection marquee")
	}

	// Releasing the mouse button afterward is swallowed (no zoom or viewport change).
	if got := app.HandleMouseEvent(tcell.NewEventMouse(40, 14, tcell.ButtonNone, tcell.ModNone), w, h); got != DirtyNone {
		t.Fatalf("expected swallowed release after Esc cancel to return DirtyNone, got %v", got)
	}
	if app.ViewportSnapshot() != startVP || app.Snapshot().Animating {
		t.Fatal("expected cancelled box drag to leave viewport untouched")
	}

	// Pressing Esc when idle is a safe no-op (so split CSI replies over SSH cannot exit).
	if _, quit := app.HandleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone), w, h); quit {
		t.Fatal("expected Esc with no active drag or overlay not to quit")
	}
}

func TestDeepStartupProbeSeedsAutoColorScale(t *testing.T) {
	const sw, sh = 40, 20
	app := NewState()
	re, _ := fractal.ParseDD("-1.2691100071850505")
	im, _ := fractal.ParseDD("-0.1802283045908322")
	app.ApplyStartupOptions(sw, sh, config.Options{
		HasCustomCenter: true,
		CenterRe:        re,
		CenterIm:        im,
		Zoom:            6e12,
		GlyphMode:       palette.GlyphMetro,
		HasGlyphMode:    true,
	})
	if app.HasAutoColorSeed() {
		t.Fatal("expected cold startup to have no auto color seed yet")
	}
	snap := app.Snapshot()
	src := fractal.NewFrameBufferWithIter(sw*2, sh*4, snap.VP, snap.MaxIter)
	probe := probeAutoColorScaleDeepBuffer(src, nil)
	if probe == nil {
		t.Fatal("expected deep startup probe to return a populated buffer")
	}
	if !app.UpdateAutoColorScalePreview(snap.Generation, probe) {
		t.Fatal("expected probe buffer to seed auto color scale")
	}
	if !app.HasAutoColorSeed() {
		t.Fatal("expected HasAutoColorSeed to be true after probe seed")
	}
}
