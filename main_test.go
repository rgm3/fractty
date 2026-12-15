package main

import (
	"math"
	"testing"

	"github.com/gdamore/tcell/v2"
)

const eps = 1e-9

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= eps
}

func TestCellToComplexMatchesSubpixelCenters(t *testing.T) {
	vp := defaultViewport()
	w, h := 80, 24

	for _, tc := range [][2]int{{0, 0}, {39, 11}, {40, 12}, {79, 23}} {
		cx, cy := tc[0], tc[1]
		re, im := vp.cellToComplex(cx, cy, w, h)
		gotRe := vp.subpixelXToReal(cx, w)
		topIm := vp.subpixelYToImag(cy*2, h*2)
		botIm := vp.subpixelYToImag(cy*2+1, h*2)
		midIm := (topIm + botIm) / 2.0

		if !almostEqual(re, gotRe) {
			t.Errorf("cell (%d,%d): re=%v, want %v", cx, cy, re, gotRe)
		}
		if !almostEqual(im, midIm) {
			t.Errorf("cell (%d,%d): im=%v, want midpoint %v", cx, cy, im, midIm)
		}
	}
}

func TestPrimaryClickCentersAndZoomsOneLevel(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	clickX, clickY := 20, 6

	origVP := app.viewportSnapshot()
	targetRe, targetIm := origVP.cellToComplex(clickX, clickY, w, h)

	// Press should not mutate viewport yet (could become a drag).
	if app.handleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected press alone not to change viewport")
	}
	// Duplicate press event at same cell before release should also not change viewport.
	if app.handleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected duplicate press at same cell not to change viewport")
	}
	// Release at same cell triggers click: center on tile and zoom in one level.
	if !app.handleMouseEvent(tcell.NewEventMouse(clickX, clickY, tcell.ButtonNone, tcell.ModNone), w, h) {
		t.Fatalf("expected click release to change viewport")
	}

	got := app.viewportSnapshot()
	gotCenterRe := (got.x0 + got.x1) / 2.0
	gotCenterIm := (got.y0 + got.y1) / 2.0

	if !almostEqual(gotCenterRe, targetRe) || !almostEqual(gotCenterIm, targetIm) {
		t.Errorf("click did not center target: got center (%v, %v), want (%v, %v)", gotCenterRe, gotCenterIm, targetRe, targetIm)
	}
	if !almostEqual(got.width(), origVP.width()/clickZoomFactor) {
		t.Errorf("click width = %v, want %v", got.width(), origVP.width()/clickZoomFactor)
	}
	if !almostEqual(got.height(), origVP.height()/clickZoomFactor) {
		t.Errorf("click height = %v, want %v", got.height(), origVP.height()/clickZoomFactor)
	}
}

func TestClickAndDragPansWithoutZooming(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	startX, startY := 30, 10
	endX, endY := 50, 16

	origVP := app.viewportSnapshot()
	grabRe, grabIm := origVP.cellToComplex(startX, startY, w, h)

	app.handleMouseEvent(tcell.NewEventMouse(startX, startY, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if !app.handleMouseEvent(tcell.NewEventMouse(40, 12, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected drag motion to pan viewport")
	}
	if !app.handleMouseEvent(tcell.NewEventMouse(endX, endY, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected second drag motion to pan viewport")
	}
	// Release after drag should not trigger a click-zoom.
	app.handleMouseEvent(tcell.NewEventMouse(endX, endY, tcell.ButtonNone, tcell.ModNone), w, h)

	got := app.viewportSnapshot()
	if !almostEqual(got.width(), origVP.width()) || !almostEqual(got.height(), origVP.height()) {
		t.Errorf("drag changed zoom: got (%v x %v), want (%v x %v)", got.width(), got.height(), origVP.width(), origVP.height())
	}

	// The complex point grabbed at (startX, startY) should now be under (endX, endY).
	afterRe, afterIm := got.cellToComplex(endX, endY, w, h)
	if !almostEqual(afterRe, grabRe) || !almostEqual(afterIm, grabIm) {
		t.Errorf("grabbed point drifted: at end cell got (%v, %v), want (%v, %v)", afterRe, afterIm, grabRe, grabIm)
	}
}

func TestDragOutAndBackDoesNotClickZoom(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	origVP := app.viewportSnapshot()

	app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.handleMouseEvent(tcell.NewEventMouse(15, 12, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h)
	app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonNone, tcell.ModNone), w, h)

	got := app.viewportSnapshot()
	if got != origVP {
		t.Errorf("drag out and back should restore exact viewport without zooming: got %+v, want %+v", got, origVP)
	}
}

func TestPressReleaseWithoutMotionEventsStillPans(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	origVP := app.viewportSnapshot()
	grabRe, grabIm := origVP.cellToComplex(10, 5, w, h)

	app.handleMouseEvent(tcell.NewEventMouse(10, 5, tcell.ButtonPrimary, tcell.ModNone), w, h)
	if !app.handleMouseEvent(tcell.NewEventMouse(25, 11, tcell.ButtonNone, tcell.ModNone), w, h) {
		t.Fatalf("expected press+release at different cells to pan")
	}

	got := app.viewportSnapshot()
	afterRe, afterIm := got.cellToComplex(25, 11, w, h)
	if !almostEqual(afterRe, grabRe) || !almostEqual(afterIm, grabIm) {
		t.Errorf("press+release pan mismatch: got (%v, %v), want (%v, %v)", afterRe, afterIm, grabRe, grabIm)
	}
	if !almostEqual(got.width(), origVP.width()) {
		t.Errorf("press+release pan should not zoom")
	}
}

func TestScrollWheelZoomsAtPointerAndInverts(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	px, py := 60, 18

	origVP := app.viewportSnapshot()
	anchorRe, anchorIm := origVP.cellToComplex(px, py, w, h)

	// WheelUp zooms IN anchored at (px, py).
	if !app.handleMouseEvent(tcell.NewEventMouse(px, py, tcell.WheelUp, tcell.ModNone), w, h) {
		t.Fatalf("expected WheelUp to change viewport")
	}
	zoomedIn := app.viewportSnapshot()
	if !(zoomedIn.width() < origVP.width()) {
		t.Errorf("expected WheelUp to zoom in: new width %v >= orig %v", zoomedIn.width(), origVP.width())
	}
	gotRe, gotIm := zoomedIn.cellToComplex(px, py, w, h)
	if !almostEqual(gotRe, anchorRe) || !almostEqual(gotIm, anchorIm) {
		t.Errorf("WheelUp moved anchor point: got (%v, %v), want (%v, %v)", gotRe, gotIm, anchorRe, anchorIm)
	}

	// WheelDown at same pointer zooms OUT and restores original viewport.
	if !app.handleMouseEvent(tcell.NewEventMouse(px, py, tcell.WheelDown, tcell.ModNone), w, h) {
		t.Fatalf("expected WheelDown to change viewport")
	}
	restored := app.viewportSnapshot()
	if !almostEqual(restored.x0, origVP.x0) || !almostEqual(restored.x1, origVP.x1) ||
		!almostEqual(restored.y0, origVP.y0) || !almostEqual(restored.y1, origVP.y1) {
		t.Errorf("WheelUp followed by WheelDown did not restore viewport: got %+v, want %+v", restored, origVP)
	}
}

func TestScrollWheelModifiersAndHorizontalScroll(t *testing.T) {
	w, h := 80, 24

	// Shift + WheelUp pans left without changing zoom.
	app := newAppState()
	orig := app.viewportSnapshot()
	app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.WheelUp, tcell.ModShift), w, h)
	shifted := app.viewportSnapshot()
	if !almostEqual(shifted.width(), orig.width()) || !almostEqual(shifted.height(), orig.height()) {
		t.Errorf("Shift+WheelUp changed zoom")
	}
	if !(shifted.x0 < orig.x0) {
		t.Errorf("Shift+WheelUp should pan left: x0 %v not < %v", shifted.x0, orig.x0)
	}

	// Shift + WheelDown pans right back to original.
	app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.WheelDown, tcell.ModShift), w, h)
	back := app.viewportSnapshot()
	if !almostEqual(back.x0, orig.x0) || !almostEqual(back.x1, orig.x1) {
		t.Errorf("Shift+WheelDown did not invert Shift+WheelUp: got %+v, want %+v", back, orig)
	}

	// WheelLeft / WheelRight pan horizontally without changing zoom.
	app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.WheelRight, tcell.ModNone), w, h)
	right := app.viewportSnapshot()
	if !(right.x0 > orig.x0) || !almostEqual(right.width(), orig.width()) {
		t.Errorf("WheelRight did not pan right at constant zoom: got %+v", right)
	}
	app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.WheelLeft, tcell.ModNone), w, h)
	back = app.viewportSnapshot()
	if !almostEqual(back.x0, orig.x0) {
		t.Errorf("WheelLeft did not invert WheelRight: got %+v, want %+v", back, orig)
	}

	// Alt + WheelUp zooms faster than plain WheelUp.
	appPlain := newAppState()
	appFast := newAppState()
	appPlain.handleMouseEvent(tcell.NewEventMouse(20, 10, tcell.WheelUp, tcell.ModNone), w, h)
	appFast.handleMouseEvent(tcell.NewEventMouse(20, 10, tcell.WheelUp, tcell.ModAlt), w, h)
	if !(appFast.viewportSnapshot().width() < appPlain.viewportSnapshot().width()) {
		t.Errorf("Alt+WheelUp should zoom faster than plain WheelUp")
	}
}

func TestSecondaryClickZoomsOutAtPointer(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	px, py := 15, 8
	orig := app.viewportSnapshot()
	anchorRe, anchorIm := orig.cellToComplex(px, py, w, h)

	app.handleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonSecondary, tcell.ModNone), w, h)
	// Repeated press/motion while held should not zoom yet.
	if app.handleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonSecondary, tcell.ModNone), w, h) {
		t.Fatalf("expected held secondary button not to spam zoom")
	}
	if !app.handleMouseEvent(tcell.NewEventMouse(px, py, tcell.ButtonNone, tcell.ModNone), w, h) {
		t.Fatalf("expected secondary release to zoom out")
	}

	got := app.viewportSnapshot()
	if !almostEqual(got.width(), orig.width()*clickZoomFactor) {
		t.Errorf("secondary click width = %v, want %v", got.width(), orig.width()*clickZoomFactor)
	}
	gotRe, gotIm := got.cellToComplex(px, py, w, h)
	if !almostEqual(gotRe, anchorRe) || !almostEqual(gotIm, anchorIm) {
		t.Errorf("secondary click moved anchor: got (%v, %v), want (%v, %v)", gotRe, gotIm, anchorRe, anchorIm)
	}
}

func TestDrawScreenUsesCorrectSubpixelRows(t *testing.T) {
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatalf("sim.Init failed: %v", err)
	}
	defer sim.Fini()
	sim.SetSize(10, 6)

	vp := defaultViewport()
	drawScreen(sim, vp)

	// Verify top and bottom subpixel colors of cell (x, row) match subpixels 2*row and 2*row+1.
	w, h := sim.Size()
	caps := detectTerminalCaps(sim)
	for x := 0; x < w; x++ {
		r := vp.subpixelXToReal(x, w)
		for row := 0; row < h; row++ {
			mainc, _, style, _ := sim.GetContent(x, row)
			if mainc != '▄' {
				t.Fatalf("cell (%d,%d) rune = %q, want '▄'", x, row, mainc)
			}
			fg, bg, _ := style.Decompose()

			wantBg := pixelColor(evalMandelbrot(r, vp.subpixelYToImag(row*2, h*2), maxIter), pixelExact, palettes[0], caps.colorMode, defaultColorScale)
			wantFg := pixelColor(evalMandelbrot(r, vp.subpixelYToImag(row*2+1, h*2), maxIter), pixelExact, palettes[0], caps.colorMode, defaultColorScale)

			if bg != wantBg || fg != wantFg {
				t.Fatalf("cell (%d,%d): got (bg=%v, fg=%v), want (bg=%v, fg=%v)", x, row, bg, fg, wantBg, wantFg)
			}
		}
	}
}

func TestPanBufferOnlyRecalculatesNewlyVisiblePixels(t *testing.T) {
	termW, termH := 40, 20
	subH := termH * 2
	vp1 := defaultViewport()

	buf1 := newFrameBuffer(termW, subH, vp1)
	completed, computed1 := refineBuffer(buf1, nil, nil)
	if !completed || computed1 == 0 || computed1 > termW*subH {
		t.Fatalf("initial refine: completed=%v computed=%d, want 1..%d", completed, computed1, termW*subH)
	}

	// Pan viewport right by 3 cells and down by 1 cell (2 subpixel rows).
	vp2 := vp1.pannedByCells(-3, -1, termW, termH)
	buf2 := newFrameBuffer(termW, subH, vp2)
	populated := buf2.reprojectFrom(buf1)

	wantReused := (termW - 3) * (subH - 2)
	if populated != wantReused {
		t.Fatalf("reprojected pixels = %d, want %d", populated, wantReused)
	}

	// All reused pixels must be exact so they are not recalculated.
	exactCount := 0
	for _, st := range buf2.states {
		if st == pixelExact {
			exactCount++
		}
	}
	if exactCount != wantReused {
		t.Fatalf("exact reused pixels = %d, want %d", exactCount, wantReused)
	}

	// Refining buf2 should compute at most the newly visible strip (and fewer if Mariani-Silver fills black interiors).
	completed, computed2 := refineBuffer(buf2, nil, nil)
	maxNewlyVisible := termW*subH - wantReused
	if !completed || computed2 == 0 || computed2 > maxNewlyVisible {
		t.Fatalf("pan refine: completed=%v computed=%d, want 1..%d", completed, computed2, maxNewlyVisible)
	}

	// Final buffer must match a fresh full computation (allowing tiny float rounding on high-iteration chaotic points).
	fresh := newFrameBuffer(termW, subH, vp2)
	refineBuffer(fresh, nil, nil)
	for i := range buf2.vals {
		if buf2.states[i] != pixelExact || (buf2.vals[i] < 0) != (fresh.vals[i] < 0) || math.Abs(float64(buf2.vals[i]-fresh.vals[i])) > 0.1 {
			t.Fatalf("pixel %d mismatch after pan: got (val=%v, state=%v), want (val=%v, state=exact)",
				i, buf2.vals[i], buf2.states[i], fresh.vals[i])
		}
	}
}

func TestZoomInRendersPreviewThenRefinesToExact(t *testing.T) {
	termW, termH := 32, 16
	subH := termH * 2
	vp1 := defaultViewport()

	buf1 := newFrameBuffer(termW, subH, vp1)
	refineBuffer(buf1, nil, nil)

	// Zoom in 2x on an off-center tile.
	vp2 := vp1.centerAndZoom(10, 6, termW, termH, 1.0/clickZoomFactor)
	buf2 := newFrameBuffer(termW, subH, vp2)
	populated := buf2.reprojectFrom(buf1)

	// Every pixel in the zoomed-in view falls inside the previous view -> 100% immediate preview.
	if populated != termW*subH {
		t.Fatalf("zoom-in preview populated = %d, want %d", populated, termW*subH)
	}
	for i, st := range buf2.states {
		if st != pixelApprox {
			t.Fatalf("pixel %d state after zoom-in reproject = %v, want pixelApprox", i, st)
		}
	}

	// Verify refinement flushes at least once and produces exact high-res results.
	flushes := 0
	completed, computed := refineBuffer(buf2, func() { flushes++ }, nil)
	if !completed {
		t.Fatalf("expected zoom-in refinement to complete")
	}
	if computed == 0 || computed > termW*subH {
		t.Fatalf("zoom-in refinement computed = %d, want 1..%d", computed, termW*subH)
	}
	if flushes < 1 {
		t.Fatalf("expected at least 1 flush during zoom-in refinement, got %d", flushes)
	}

	fresh := newFrameBuffer(termW, subH, vp2)
	refineBuffer(fresh, nil, nil)
	for i := range buf2.vals {
		if buf2.vals[i] != fresh.vals[i] || buf2.states[i] != pixelExact {
			t.Fatalf("pixel %d mismatch after zoom refine: got (val=%v, state=%v), want (val=%v, state=exact)",
				i, buf2.vals[i], buf2.states[i], fresh.vals[i])
		}
	}
}

func TestRefineCancellationAndChainedZoomPreview(t *testing.T) {
	termW, termH := 32, 16
	subH := termH * 2
	vp1 := defaultViewport()

	buf1 := newFrameBuffer(termW, subH, vp1)
	refineBuffer(buf1, nil, nil)

	vp2 := vp1.zoomAtCenter(0.5)
	buf2 := newFrameBuffer(termW, subH, vp2)
	buf2.reprojectFrom(buf1)

	// Cancel refinement after a few column checks.
	checks := 0
	completed, computed := refineBuffer(buf2, nil, func() bool {
		checks++
		return checks > 5
	})
	if completed {
		t.Fatalf("expected refinement to cancel early")
	}
	if computed >= termW*subH {
		t.Fatalf("expected partial refinement, got %d/%d", computed, termW*subH)
	}

	// Chaining another zoom from partially refined buf2 still produces a full preview.
	vp3 := vp2.zoomAtCenter(0.5)
	buf3 := newFrameBuffer(termW, subH, vp3)
	if got := buf3.reprojectFrom(buf2); got != termW*subH {
		t.Fatalf("chained zoom preview populated = %d, want %d", got, termW*subH)
	}
}

func TestKeyboardPanReusesBufferExactly(t *testing.T) {
	app := newAppState()
	termW, termH := 40, 20
	subH := termH * 2

	buf1 := newFrameBuffer(termW, subH, app.viewportSnapshot())
	refineBuffer(buf1, nil, nil)

	changed, shouldQuit := app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModNone), termW, termH)
	if !changed || shouldQuit {
		t.Fatalf("expected KeyRight to change viewport without quitting")
	}

	buf2 := newFrameBuffer(termW, subH, app.viewportSnapshot())
	buf2.reprojectFrom(buf1)

	step := panStepCells(termW)
	wantComputed := step * subH
	_, computed := refineBuffer(buf2, nil, nil)
	if computed != wantComputed {
		t.Fatalf("KeyRight refine computed = %d, want %d (only newly exposed %d columns)", computed, wantComputed, step)
	}
}

func TestHelpOverlayToggleAndDismissal(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	origGen := app.generation()

	// '?' opens help without bumping viewport generation.
	redraw, quit := app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone), w, h)
	if !redraw || quit || !app.helpVisible() {
		t.Fatalf("expected '?' to open help: redraw=%v quit=%v visible=%v", redraw, quit, app.helpVisible())
	}
	if app.generation() != origGen {
		t.Fatalf("toggling help should not bump viewport generation")
	}

	// Esc dismisses help instead of quitting.
	redraw, quit = app.handleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), w, h)
	if !redraw || quit || app.helpVisible() {
		t.Fatalf("expected Esc to dismiss help without quitting: redraw=%v quit=%v visible=%v", redraw, quit, app.helpVisible())
	}

	// Esc when help is closed quits the app.
	_, quit = app.handleKeyEvent(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), w, h)
	if !quit {
		t.Fatalf("expected Esc to quit when help is closed")
	}

	// F1 opens, Backspace dismisses.
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyF1, 0, tcell.ModNone), w, h)
	if !app.helpVisible() {
		t.Fatalf("expected F1 to open help")
	}
	redraw, quit = app.handleKeyEvent(tcell.NewEventKey(tcell.KeyBackspace2, 0, tcell.ModNone), w, h)
	if !redraw || quit || app.helpVisible() {
		t.Fatalf("expected Backspace to dismiss help")
	}

	// '?' opens, mouse click dismisses without modifying viewport.
	origVP := app.viewportSnapshot()
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone), w, h)
	if !app.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonPrimary, tcell.ModNone), w, h) {
		t.Fatalf("expected mouse click to dismiss help")
	}
	if app.helpVisible() || app.viewportSnapshot() != origVP {
		t.Fatalf("expected mouse click to dismiss help without changing viewport")
	}

	// 'q' quits even while help is open.
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, '?', tcell.ModNone), w, h)
	_, quit = app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone), w, h)
	if !quit {
		t.Fatalf("expected 'q' to quit while help is open")
	}
}

func TestExtendedKeyboardShortcuts(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	orig := app.viewportSnapshot()

	// WASD pan right ('d') then left ('a') restores viewport.
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'd', tcell.ModNone), w, h)
	if !(app.viewportSnapshot().x0 > orig.x0) {
		t.Fatalf("expected 'd' to pan right")
	}
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone), w, h)
	if !almostEqual(app.viewportSnapshot().x0, orig.x0) {
		t.Fatalf("expected 'a' to invert 'd'")
	}

	// Fast zoom in ('Z') zooms 2x, 'r' resets to aspect-fitted default.
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'Z', tcell.ModShift), w, h)
	if !almostEqual(app.viewportSnapshot().width(), orig.width()/fastKeyZoomFactor) {
		t.Fatalf("expected 'Z' to fast zoom by %vx", fastKeyZoomFactor)
	}
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'r', tcell.ModNone), w, h)
	wantReset := defaultViewportForSize(w, h, defaultCharAspect)
	if app.viewportSnapshot() != wantReset {
		t.Fatalf("expected 'r' to reset viewport to %+v, got %+v", wantReset, app.viewportSnapshot())
	}

	// Fast pan ('Shift+Right') moves fastPanMultiplier times farther than 'Right'.
	appNormal := newAppState()
	appFast := newAppState()
	appNormal.handleKeyEvent(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModNone), w, h)
	appFast.handleKeyEvent(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift), w, h)
	dxNormal := appNormal.viewportSnapshot().x0 - orig.x0
	dxFast := appFast.viewportSnapshot().x0 - orig.x0
	if !almostEqual(dxFast, dxNormal*float64(fastPanMultiplier)) {
		t.Fatalf("Shift+Right dx=%v, want %v", dxFast, dxNormal*float64(fastPanMultiplier))
	}
}

func TestDrawHelpOverlayRendersBoxAndTitle(t *testing.T) {
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatalf("sim.Init failed: %v", err)
	}
	defer sim.Fini()
	sim.SetSize(80, 24)

	buf := newFrameBuffer(80, 48, defaultViewport())
	presentBuffer(sim, buf, true, "", selectionBox{}, palettes[0], colorMode256, defaultColorScale)

	// Verify top-left corner of centered 54x18 box is at (13, 3).
	x0, y0 := (80-54)/2, (24-(len(helpEntries)+4))/2
	ch, _, _, _ := sim.GetContent(x0, y0)
	if ch != '┌' {
		t.Fatalf("expected top-left border '┌' at (%d,%d), got %q", x0, y0, ch)
	}

	// Check title text appears on top border row.
	var topRow []rune
	for x := x0; x < x0+54; x++ {
		r, _, _, _ := sim.GetContent(x, y0)
		topRow = append(topRow, r)
	}
	if !containsSubstr(string(topRow), "fractty Help") {
		t.Fatalf("expected title in top border, got %q", string(topRow))
	}

	// Very small screen should not panic.
	sim.SetSize(10, 5)
	drawHelpOverlay(sim)
}

func containsSubstr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestAspectRatioFittingAndInteractiveTuning(t *testing.T) {
	// Tall terminal (80x40) with 0.50 char aspect has physical aspect 1.0 (< 1.5):
	// should expand Y so the canonical [-2, 1] x [-1, 1] box fits without vertical stretching.
	vpTall := defaultViewportForSize(80, 40, 0.50)
	if !almostEqual(vpTall.width()/vpTall.height(), (80.0/40.0)*0.50) {
		t.Fatalf("tall viewport aspect = %v, want 1.0", vpTall.width()/vpTall.height())
	}
	if vpTall.x0 > -2.0+eps || vpTall.x1 < 1.0-eps || vpTall.y0 > -1.0+eps || vpTall.y1 < 1.0-eps {
		t.Fatalf("tall viewport does not contain canonical Mandelbrot bounds: %+v", vpTall)
	}

	// Wide terminal (120x24) with 0.50 char aspect has physical aspect 2.5 (> 1.5):
	// should expand X while keeping Y = [-1, 1].
	vpWide := defaultViewportForSize(120, 24, 0.50)
	if !almostEqual(vpWide.width()/vpWide.height(), (120.0/24.0)*0.50) {
		t.Fatalf("wide viewport aspect = %v, want 2.5", vpWide.width()/vpWide.height())
	}
	if !almostEqual(vpWide.y0, -1.0) || !almostEqual(vpWide.y1, 1.0) {
		t.Fatalf("wide viewport should preserve Y=[-1,1], got [%v,%v]", vpWide.y0, vpWide.y1)
	}

	// Interactive '[' and ']' adjust charAspect, update viewport aspect, and set status pill.
	app := newAppState()
	w, h := 80, 24
	app.resetForSize(w, h)
	origAspect := app.charAspectRatio()

	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, ']', tcell.ModNone), w, h)
	if !almostEqual(app.charAspectRatio(), origAspect+charAspectStep) {
		t.Fatalf("']' charAspect = %v, want %v", app.charAspectRatio(), origAspect+charAspectStep)
	}
	vp := app.viewportSnapshot()
	wantScreenAspect := (float64(w) / float64(h)) * app.charAspectRatio()
	if !almostEqual(vp.width()/vp.height(), wantScreenAspect) {
		t.Fatalf("viewport aspect after ']' = %v, want %v", vp.width()/vp.height(), wantScreenAspect)
	}
	if _, status, _, _, _, _ := app.overlayState(); !containsSubstr(status, "Char aspect:") {
		t.Fatalf("expected status pill after ']', got %q", status)
	}

	// Resize adapts viewport aspect ratio while preserving center.
	beforeCenterRe := (vp.x0 + vp.x1) / 2.0
	beforeCenterIm := (vp.y0 + vp.y1) / 2.0
	app.adjustForResize(100, 40)
	after := app.viewportSnapshot()
	if !almostEqual((after.x0+after.x1)/2.0, beforeCenterRe) || !almostEqual((after.y0+after.y1)/2.0, beforeCenterIm) {
		t.Fatalf("resize shifted viewport center")
	}
	wantResizeAspect := (100.0 / 40.0) * app.charAspectRatio()
	if !almostEqual(after.width()/after.height(), wantResizeAspect) {
		t.Fatalf("resize viewport aspect = %v, want %v", after.width()/after.height(), wantResizeAspect)
	}
}

func naiveIsConvergent(ca, cb float64) (bool, int) {
	var a, b float64
	for i := 0; i < maxIter; i++ {
		as, bs := a*a, b*b
		if as+bs > 16 {
			return false, i
		}
		a, b = as-bs+ca, 2*a*b+cb
	}
	return true, maxIter
}

func TestCardioidBulbAndPeriodicityMatchReference(t *testing.T) {
	vp := defaultViewport()
	const grid = 60
	for x := 0; x < grid; x++ {
		ca := vp.subpixelXToReal(x, grid)
		for y := 0; y < grid; y++ {
			cb := vp.subpixelYToImag(y, grid)
			gotConv, gotIter := isConvergent(ca, cb)
			wantConv, wantIter := naiveIsConvergent(ca, cb)
			if gotConv != wantConv || gotIter != wantIter {
				t.Fatalf("point (%v, %v): got (%v, %d), want (%v, %d)", ca, cb, gotConv, gotIter, wantConv, wantIter)
			}
		}
	}
}

func TestMarianiSilverSkipsBlackInterior(t *testing.T) {
	// Fully inside the main cardioid: only the perimeter pixels should be evaluated.
	w, h := 40, 40
	vpInterior := NewViewport(-0.5, 0.0, -0.2, 0.2)
	buf := newFrameBuffer(w, h, vpInterior)
	completed, computed := refineBuffer(buf, nil, nil)
	if !completed {
		t.Fatalf("expected interior refine to complete")
	}

	wantPerimeter := 2*w + 2*(h-2)
	if computed != wantPerimeter {
		t.Fatalf("black interior computed = %d, want only perimeter %d (out of %d total)", computed, wantPerimeter, w*h)
	}
	for i := range buf.vals {
		if buf.vals[i] >= 0 || buf.states[i] != pixelExact {
			t.Fatalf("pixel %d: got (val=%v, state=%v), want (<0, exact)", i, buf.vals[i], buf.states[i])
		}
	}

	// Zoomed-out view that encloses the entire Mandelbrot set must NOT erase the set.
	vpWide := NewViewport(-5.0, 5.0, -5.0, 5.0)
	wideBuf := newFrameBuffer(40, 40, vpWide)
	refineBuffer(wideBuf, nil, nil)
	convergentFound := false
	for _, v := range wideBuf.vals {
		if v < 0 {
			convergentFound = true
			break
		}
	}
	if !convergentFound {
		t.Fatalf("zoomed-out view erroneously erased the Mandelbrot set")
	}
}

func TestBoxZoomClampsToLargerDimensionAndDrawsMarquee(t *testing.T) {
	app := newAppState()
	w, h := 80, 24
	app.resetForSize(w, h)
	orig := app.viewportSnapshot()

	// Alt + Left-drag a tall, narrow box from (30, 4) to (35, 19).
	// Expected: center matches box center, height matches dragged height,
	// width expands to preserve viewport aspect ratio.
	if !app.handleMouseEvent(tcell.NewEventMouse(30, 4, tcell.ButtonPrimary, tcell.ModAlt), w, h) {
		t.Fatalf("expected Alt+Left press to activate marquee")
	}
	if !app.handleMouseEvent(tcell.NewEventMouse(35, 19, tcell.ButtonPrimary, tcell.ModAlt), w, h) {
		t.Fatalf("expected Alt+Left drag to update marquee")
	}
	_, _, sel, _, _, _ := app.overlayState()
	if !sel.active || sel.x0 != 30 || sel.y0 != 4 || sel.x1 != 35 || sel.y1 != 19 {
		t.Fatalf("unexpected marquee state: %+v", sel)
	}

	// Render marquee to SimulationScreen and verify box corners.
	sim := tcell.NewSimulationScreen("UTF-8")
	if err := sim.Init(); err != nil {
		t.Fatalf("sim.Init failed: %v", err)
	}
	defer sim.Fini()
	sim.SetSize(w, h)
	buf := newFrameBuffer(w, h*2, orig)
	presentBuffer(sim, buf, false, "", sel, palettes[0], colorMode256, defaultColorScale)
	if ch, _, _, _ := sim.GetContent(30, 4); ch != '┌' {
		t.Fatalf("expected marquee top-left '┌' at (30,4), got %q", ch)
	}
	if ch, _, _, _ := sim.GetContent(35, 19); ch != '┘' {
		t.Fatalf("expected marquee bottom-right '┘' at (35,19), got %q", ch)
	}

	// Release completes box zoom and clears marquee.
	if !app.handleMouseEvent(tcell.NewEventMouse(35, 19, tcell.ButtonNone, tcell.ModAlt), w, h) {
		t.Fatalf("expected Alt+Left release to zoom into box")
	}
	_, _, selAfter, _, _, _ := app.overlayState()
	if selAfter.active {
		t.Fatalf("expected marquee to clear on release")
	}

	got := app.viewportSnapshot()
	wantBoxH := (float64(19-4+1) / float64(h)) * orig.height()
	wantAspect := (float64(w) / float64(h)) * app.charAspectRatio()
	if !almostEqual(got.height(), wantBoxH) {
		t.Fatalf("tall box zoom height = %v, want %v", got.height(), wantBoxH)
	}
	if !almostEqual(got.width()/got.height(), wantAspect) {
		t.Fatalf("tall box zoom aspect = %v, want %v", got.width()/got.height(), wantAspect)
	}

	// Right-drag also triggers box zoom (wide box: width is larger dimension).
	app2 := newAppState()
	app2.resetForSize(w, h)
	orig2 := app2.viewportSnapshot()
	app2.handleMouseEvent(tcell.NewEventMouse(10, 10, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app2.handleMouseEvent(tcell.NewEventMouse(50, 12, tcell.ButtonSecondary, tcell.ModNone), w, h)
	app2.handleMouseEvent(tcell.NewEventMouse(50, 12, tcell.ButtonNone, tcell.ModNone), w, h)

	got2 := app2.viewportSnapshot()
	wantBoxW := (float64(50-10+1) / float64(w)) * orig2.width()
	if !almostEqual(got2.width(), wantBoxW) {
		t.Fatalf("wide right-drag box zoom width = %v, want %v", got2.width(), wantBoxW)
	}
	if !almostEqual(got2.width()/got2.height(), wantAspect) {
		t.Fatalf("wide right-drag box zoom aspect = %v, want %v", got2.width()/got2.height(), wantAspect)
	}
}

func TestMaxZoomReachedAlert(t *testing.T) {
	app := newAppState()
	w, h := 80, 24

	// Position viewport right at the minimum double-double span limit.
	app.mu.Lock()
	app.vp = newViewportCenter(ddFromFloat(-0.5), ddFromFloat(0.0), minViewportSpan*1.1, minViewportSpan*1.1)
	app.mu.Unlock()

	// Keyboard zoom-in should clamp and surface the max-zoom status alert.
	redraw, _ := app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'z', tcell.ModNone), w, h)
	if !redraw {
		t.Fatalf("expected redraw to show max zoom alert")
	}
	if _, status, _, _, _, _ := app.overlayState(); !containsSubstr(status, "Max zoom reached") {
		t.Fatalf("expected max zoom status alert on key zoom, got %q", status)
	}

	// WheelUp at max zoom should also trigger the alert.
	app.mu.Lock()
	app.statusMsg = ""
	app.mu.Unlock()
	if !app.handleMouseEvent(tcell.NewEventMouse(40, 12, tcell.WheelUp, tcell.ModNone), w, h) {
		t.Fatalf("expected redraw to show max zoom alert on WheelUp")
	}
	if _, status, _, _, _, _ := app.overlayState(); !containsSubstr(status, "Max zoom reached") {
		t.Fatalf("expected max zoom status alert on WheelUp, got %q", status)
	}
}

func TestDoubleDoublePrecisionAndDeepZoom(t *testing.T) {
	// Verify double-double preserves 1e-22 offset added to 1.0 (impossible in float64).
	one := ddFromFloat(1.0)
	tiny := 1e-22
	sum := ddAddFloat(one, tiny)
	diff := ddSub(sum, one).float64()
	if math.Abs(diff-tiny) > 1e-30 {
		t.Fatalf("dd (1 + 1e-22) - 1 = %e, want %e", diff, tiny)
	}

	// Verify isConvergentDD matches float64 isConvergent across a test grid.
	vp := defaultViewport()
	for x := 0; x < 20; x++ {
		re := vp.subpixelXToReal(x, 20)
		for y := 0; y < 20; y++ {
			im := vp.subpixelYToImag(y, 20)
			c1, i1 := isConvergent(re, im)
			c2, i2 := isConvergentDD(ddFromFloat(re), ddFromFloat(im))
			if c1 != c2 || i1 != i2 {
				t.Fatalf("dd mismatch at (%v,%v): dd=(%v,%d) vs f64=(%v,%d)", re, im, c2, i2, c1, i1)
			}
		}
	}

	// Verify deep zoom at span=1e-20 resolves distinct subpixels and reprojects cleanly on pan.
	deepVP := newViewportCenter(ddFromFloat(-0.7436438870371587), ddFromFloat(0.13182590420531197), 1e-20, 1e-20)
	if !deepVP.needsDeepPrecision() {
		t.Fatalf("expected needsDeepPrecision() true at span 1e-20")
	}
	p0 := deepVP.subpixelXToRealDD(0, 20)
	p1 := deepVP.subpixelXToRealDD(1, 20)
	step := ddSub(p1, p0).float64()
	if math.Abs(step-1e-20/20.0) > 1e-30 {
		t.Fatalf("deep subpixel step = %e, want %e", step, 1e-20/20.0)
	}

	buf1 := newFrameBuffer(16, 16, deepVP)
	completed, _ := refineBuffer(buf1, nil, nil)
	if !completed {
		t.Fatalf("expected deep zoom refine to complete")
	}

	panned := deepVP.pannedByCells(-2, 0, 16, 8)
	buf2 := newFrameBuffer(16, 16, panned)
	reused := buf2.reprojectFrom(buf1)
	if reused != 14*16 {
		t.Fatalf("deep zoom pan reused = %d, want %d", reused, 14*16)
	}
}

func TestPalettesAndSmoothColoringAcrossColorModes(t *testing.T) {
	// Escaping point should yield a continuous non-negative smooth value.
	v1 := evalMandelbrot(0.5, 0.5, maxIter)
	v2 := evalMandelbrot(0.55, 0.5, maxIter)
	if v1 < 0 || v2 < 0 {
		t.Fatalf("expected escaping points to have smooth >= 0, got %v, %v", v1, v2)
	}
	if v1 == v2 {
		t.Fatalf("expected smooth escape to distinguish divergence speed: both %v", v1)
	}

	// Converged point should yield < 0 and always render black in every palette and mode.
	vc := evalMandelbrot(-0.5, 0.0, maxIter)
	if vc >= 0 {
		t.Fatalf("expected converged point < 0, got %v", vc)
	}

	modes := []colorMode{colorMode16, colorMode256, colorModeTrueColor}
	for _, pal := range palettes {
		for _, mode := range modes {
			if got := pal.colorForSmooth(vc, mode, defaultColorScale); got != tcell.ColorBlack {
				t.Fatalf("palette %s (%s): converged color = %v, want Black", pal.name, mode, got)
			}
			c := pal.colorForSmooth(v1, mode, defaultColorScale)
			if c == tcell.ColorDefault {
				t.Fatalf("palette %s (%s): unexpected default color for escaped point", pal.name, mode)
			}
		}
	}

	// Verify 'c' / 'C' cycles palettes without bumping viewport generation.
	app := newAppState()
	app.setCaps(terminalCaps{colors: 1 << 24, colorMode: colorModeTrueColor})
	gen0 := app.generation()
	auroraIdx := paletteIndexByName("Aurora")
	_, _, _, startPal, _, _ := app.overlayState()
	if startPal != auroraIdx {
		t.Fatalf("expected truecolor default palette Aurora (%d), got %d", auroraIdx, startPal)
	}

	redraw, quit := app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'c', tcell.ModNone), 80, 24)
	if !redraw || quit {
		t.Fatalf("expected 'c' to trigger redraw without quitting")
	}
	if app.generation() != gen0 {
		t.Fatalf("cycling palette should not bump viewport generation")
	}
	wantNext := (auroraIdx + 1) % len(palettes)
	_, status, _, palIdx, mode, _ := app.overlayState()
	if palIdx != wantNext || mode != colorModeTrueColor || !containsSubstr(status, palettes[wantNext].name) {
		t.Fatalf("after 'c': palIdx=%d mode=%s status=%q", palIdx, mode, status)
	}

	// 'C' cycles backward to Aurora.
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'C', tcell.ModShift), 80, 24)
	_, _, _, palIdx2, _, _ := app.overlayState()
	if palIdx2 != auroraIdx {
		t.Fatalf("after 'C': palIdx=%d, want %d", palIdx2, auroraIdx)
	}

	// Verify 16-color terminals default to Ocean and -color flag overrides work.
	c16 := parseColorModeFlag("16", terminalCaps{colors: 1 << 24, colorMode: colorModeTrueColor})
	app.setCaps(c16)
	_, _, _, pal16, mode16, _ := app.overlayState()
	if mode16 != colorMode16 || pal16 != paletteIndexByName("Ocean") {
		t.Fatalf("16-color default: mode=%s pal=%d", mode16, pal16)
	}
}

func TestParallelRefineMatchesSequential(t *testing.T) {
	vp := defaultViewport()
	w, h := 80, 60

	seq := newFrameBuffer(w, h, vp)
	okSeq, _ := refineBufferParallel(seq, 1, nil, nil)
	if !okSeq {
		t.Fatalf("sequential refine did not complete")
	}

	par := newFrameBuffer(w, h, vp)
	flushes := 0
	okPar, _ := refineBufferParallel(par, 4, func() { flushes++ }, nil)
	if !okPar {
		t.Fatalf("parallel refine did not complete")
	}
	if flushes < 1 {
		t.Fatalf("expected at least 1 flush from parallel refine")
	}

	for i := range seq.vals {
		if seq.vals[i] != par.vals[i] || par.states[i] != pixelExact {
			t.Fatalf("pixel %d mismatch: par=(%v,%v), seq=(%v,%v)", i, par.vals[i], par.states[i], seq.vals[i], seq.states[i])
		}
	}
}

func TestAdaptiveMaxIterAndColorDensity(t *testing.T) {
	baseIter := effectiveMaxIter(defaultViewport(), 0)
	deepVP := newViewportCenter(ddFromFloat(-0.7436), ddFromFloat(0.1318), 1e-12, 1e-12)
	deepIter := effectiveMaxIter(deepVP, 0)
	if !(deepIter > baseIter) {
		t.Fatalf("expected deeper zoom to increase maxIter: deep=%d <= base=%d", deepIter, baseIter)
	}

	app := newAppState()
	gen0 := app.generation()

	// '.' increases color density without bumping viewport generation.
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, '.', tcell.ModNone), 80, 24)
	if app.generation() != gen0 {
		t.Fatalf("color density change should not bump viewport generation")
	}
	_, status, _, _, _, scale := app.overlayState()
	if !(scale > defaultColorScale) || !containsSubstr(status, "Color density:") {
		t.Fatalf("after '.': scale=%v status=%q", scale, status)
	}

	// 'i' increases max iterations and bumps generation.
	app.handleKeyEvent(tcell.NewEventKey(tcell.KeyRune, 'i', tcell.ModNone), 80, 24)
	if app.generation() == gen0 {
		t.Fatalf("'i' should bump viewport generation to re-evaluate converged pixels")
	}
	_, _, targetIter, _, iterStatus, _, _, _, _ := app.snapshotState()
	if targetIter != baseIter+iterStep || !containsSubstr(iterStatus, "Max iterations:") {
		t.Fatalf("after 'i': targetIter=%d status=%q", targetIter, iterStatus)
	}
}

func TestAdaptiveEdgeSupersampling(t *testing.T) {
	vp := defaultViewport()
	w, h := 40, 40
	buf := newFrameBuffer(w, h, vp)
	refineBuffer(buf, nil, nil)

	completed, ssCount := supersampleEdges(buf, 4, nil, nil)
	if !completed || !buf.ssDone {
		t.Fatalf("expected supersampleEdges to complete")
	}
	if ssCount == 0 || ssCount >= w*h {
		t.Fatalf("expected only edge subset to be supersampled, got %d/%d", ssCount, w*h)
	}

	// Second call is a no-op once ssDone is true.
	_, ssAgain := supersampleEdges(buf, 4, nil, nil)
	if ssAgain != 0 {
		t.Fatalf("expected 0 work on repeated supersampleEdges, got %d", ssAgain)
	}

	// Panning reuses existing supersampled edge pixels.
	vp2 := vp.pannedByCells(-2, 0, w, h/2)
	buf2 := newFrameBuffer(w, h, vp2)
	buf2.reprojectFrom(buf)
	reusedSS := 0
	for _, ok := range buf2.hasSS {
		if ok {
			reusedSS++
		}
	}
	if reusedSS == 0 {
		t.Fatalf("expected pan reprojection to reuse supersampled edge pixels")
	}

	// RGB averaging of mixed converged + escaped sub-samples produces a blended intermediate color.
	mixed := [4]float32{smoothConverged, smoothConverged, 10.0, 10.0}
	cMixed := palettes[0].colorForSmoothSS(mixed, defaultColorScale)
	cFull := palettes[0].colorForSmooth(10.0, colorModeTrueColor, defaultColorScale)
	if cMixed == tcell.ColorBlack || cMixed == cFull {
		t.Fatalf("expected blended intermediate RGB color, got %v (full=%v)", cMixed, cFull)
	}
}

func TestHSVInterpolationShortestArc(t *testing.T) {
	// Interpolating from 350 deg (red-pink) to 20 deg (orange) should cross 0 deg (red),
	// not wrap the long way through green/blue.
	stops := []hsvStop{{350, 1.0, 1.0}, {20, 1.0, 1.0}}
	r, g, b := sampleHSVValues(stops, 0.5)
	if r < 240 || g > 40 || b > 40 {
		t.Fatalf("HSV midpoint (350->20) = (%d,%d,%d), expected bright red near (255,0,0)", r, g, b)
	}

	// Zoom-depth color damping decreases gently as zoom gets deeper.
	s0 := effectiveColorScale(defaultViewport(), 1.0)
	sDeep := effectiveColorScale(newViewportCenter(ddFromFloat(-0.74), ddFromFloat(0.13), 1e-12, 1e-12), 1.0)
	if !(sDeep < s0 && sDeep > 0.3) {
		t.Fatalf("expected gentle zoom-depth damping: default=%v, deep=%v", s0, sDeep)
	}
}

func TestCLIFlagHelpersAndStartupOptions(t *testing.T) {
	re, im, err := parseCenterFlag(" -0.7436438870371587 , 0.13182590420531197 ")
	if err != nil || !almostEqual(re, -0.7436438870371587) || !almostEqual(im, 0.13182590420531197) {
		t.Fatalf("parseCenterFlag failed: re=%v im=%v err=%v", re, im, err)
	}
	if _, _, err := parseCenterFlag("bad"); err == nil {
		t.Fatalf("expected parseCenterFlag error on malformed input")
	}

	if idx, ok := findPaletteIndex("sunset"); !ok || palettes[idx].name != "Sunset" {
		t.Fatalf("findPaletteIndex('sunset') = (%d, %v)", idx, ok)
	}
	if bm, ok := findBookmark("SEAHORSE"); !ok || bm.name != "seahorse" {
		t.Fatalf("findBookmark('SEAHORSE') = (%+v, %v)", bm, ok)
	}

	app := newAppState()
	app.setCaps(terminalCaps{colors: 1 << 24, colorMode: colorModeTrueColor})
	app.applyStartupOptions(80, 24, true, -0.7436, 0.1318, 1000, paletteIndexByName("Fire"), 3500)
	_, _, targetIter, _, _, _, palIdx, _, _ := app.snapshotState()
	vp := app.viewportSnapshot()
	if !almostEqual(vp.cx.float64(), -0.7436) || !almostEqual(vp.cy.float64(), 0.1318) {
		t.Fatalf("unexpected startup center: (%v, %v)", vp.cx.float64(), vp.cy.float64())
	}
	if !almostEqual(vp.height(), 2.0/1000.0) {
		t.Fatalf("unexpected startup zoom height: %v, want %v", vp.height(), 2.0/1000.0)
	}
	if palettes[palIdx].name != "Fire" || targetIter != 3500 {
		t.Fatalf("unexpected startup palette/iter: pal=%s iter=%d", palettes[palIdx].name, targetIter)
	}
}
