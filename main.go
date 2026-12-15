// fractty - Mandelbrot set explorer in your terminal
// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/gdamore/tcell/v2/encoding"
)

const (
	defaultX0 = -2.0
	defaultX1 = 1.0
	defaultY0 = -1.0
	defaultY1 = 1.0

	// Click zooms in/out by a full 2x level; wheel/key zooms smoothly.
	clickZoomFactor     = 2.0
	wheelZoomFactor     = 1.2
	fastWheelZoomFactor = 2.0
	keyZoomFactor       = 1.2
	fastKeyZoomFactor   = 2.0
	panStepFraction     = 0.1
	fastPanMultiplier   = 3

	minViewportSpan   = 1e-28
	deepZoomThreshold = 1e-12
	maxViewportSpan   = 1e6

	// Full character cell width:height ratio (0.50 = 1:2 full cell, i.e. square half-blocks).
	defaultCharAspect     = 0.50
	charAspectStep        = 0.02
	minCharAspect         = 0.25
	maxCharAspect         = 1.00
	statusDisplayDuration = 2 * time.Second

	maxIter                  = 1000
	progressiveFlushInterval = 33 * time.Millisecond
)

var quit chan struct{}

func main() {
	tcell.SetEncodingFallback(tcell.EncodingFallbackASCII)
	s, e := tcell.NewScreen()
	if e != nil {
		fmt.Fprintf(os.Stderr, "%v\n", e)
		os.Exit(1)
	}
	encoding.Register()

	if e = s.Init(); e != nil {
		fmt.Fprintf(os.Stderr, "%v\n", e)
		os.Exit(1)
	}

	s.SetStyle(tcell.StyleDefault.
		Foreground(tcell.ColorWhite).
		Background(tcell.ColorBlack))
	s.EnableMouse()
	s.Clear()

	quit = make(chan struct{})
	redraw := make(chan struct{}, 1)
	triggerRedraw := func() {
		select {
		case redraw <- struct{}{}:
		default:
		}
	}

	app := newAppState()
	w, h := s.Size()
	app.resetForSize(w, h)
	go pollEvents(s, app, triggerRedraw)

	triggerRedraw()
	go renderLoop(s, app, redraw, quit)

	<-quit
	s.Fini()
}

type viewport struct {
	x0, x1, y0, y1 float64
	cx, cy         dd
	spanX, spanY   float64
}

func newViewportCenter(cx, cy dd, spanX, spanY float64) viewport {
	halfW := spanX / 2.0
	halfH := spanY / 2.0
	return viewport{
		x0:    ddAddFloat(cx, -halfW).float64(),
		x1:    ddAddFloat(cx, halfW).float64(),
		y0:    ddAddFloat(cy, -halfH).float64(),
		y1:    ddAddFloat(cy, halfH).float64(),
		cx:    cx,
		cy:    cy,
		spanX: spanX,
		spanY: spanY,
	}
}

func NewViewport(x0, x1, y0, y1 float64) viewport {
	cx := ddFromFloat((x0 + x1) / 2.0)
	cy := ddFromFloat((y0 + y1) / 2.0)
	vp := newViewportCenter(cx, cy, x1-x0, y1-y0)
	vp.x0, vp.x1, vp.y0, vp.y1 = x0, x1, y0, y1
	return vp
}

func defaultViewport() viewport {
	return NewViewport(defaultX0, defaultX1, defaultY0, defaultY1)
}

// defaultViewportForSize fits the canonical Mandelbrot bounds [-2, 1] x [-1, 1]
// into a (w x h) terminal with character cell aspect ratio charAspect (cellWidth / cellHeight)
// without stretching either axis.
func defaultViewportForSize(w, h int, charAspect float64) viewport {
	base := defaultViewport()
	if w <= 0 || h <= 0 || charAspect <= 0 {
		return base
	}
	screenAspect := (float64(w) / float64(h)) * charAspect
	baseAspect := base.width() / base.height()

	if screenAspect >= baseAspect {
		return newViewportCenter(base.cx, base.cy, base.height()*screenAspect, base.height())
	}
	return newViewportCenter(base.cx, base.cy, base.width(), base.width()/screenAspect)
}

// withAspect adjusts the viewport's width-to-height ratio to match the terminal's
// physical aspect ratio (w/h * charAspect), keeping the center and vertical span fixed.
func (v viewport) withAspect(w, h int, charAspect float64) viewport {
	if w <= 0 || h <= 0 || charAspect <= 0 {
		return v
	}
	screenAspect := (float64(w) / float64(h)) * charAspect
	return newViewportCenter(v.cx, v.cy, v.height()*screenAspect, v.height())
}

// zoomToBox zooms into the bounding box defined by terminal cells (x0, y0) and (x1, y1).
// If the dragged box has a different aspect ratio than the viewport, it clamps to the
// larger dimension (expanding the smaller dimension) so the entire selected region fits
// without stretching.
func (v viewport) zoomToBox(x0, y0, x1, y1, w, h int, charAspect float64) viewport {
	if w <= 0 || h <= 0 {
		return v
	}
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= w {
		x1 = w - 1
	}
	if y1 >= h {
		y1 = h - 1
	}

	minFracX := float64(x0) / float64(w)
	maxFracX := float64(x1+1) / float64(w)
	minFracY := float64(y0) / float64(h)
	maxFracY := float64(y1+1) / float64(h)

	boxW := (maxFracX - minFracX) * v.spanX
	boxH := (maxFracY - minFracY) * v.spanY
	if boxW <= 0 || boxH <= 0 {
		return v
	}

	screenAspect := v.spanX / v.spanY
	if charAspect > 0 {
		screenAspect = (float64(w) / float64(h)) * charAspect
	}

	newW, newH := boxW, boxH
	if boxW/boxH >= screenAspect {
		newH = boxW / screenAspect
	} else {
		newW = boxH * screenAspect
	}

	if newW < minViewportSpan || newH < minViewportSpan {
		return v
	}

	centerOffsetX := ((minFracX+maxFracX)/2.0 - 0.5) * v.spanX
	centerOffsetY := ((minFracY+maxFracY)/2.0 - 0.5) * v.spanY
	newCX := ddAddFloat(v.cx, centerOffsetX)
	newCY := ddAddFloat(v.cy, centerOffsetY)
	return newViewportCenter(newCX, newCY, newW, newH)
}

func (v viewport) width() float64 {
	return v.spanX
}

func (v viewport) height() float64 {
	return v.spanY
}

func (v viewport) needsDeepPrecision() bool {
	return v.spanX < deepZoomThreshold || v.spanY < deepZoomThreshold
}

// subpixelXToReal maps a horizontal pixel index [0, w) to the real axis using pixel centers.
func (v viewport) subpixelXToReal(px, w int) float64 {
	return v.subpixelXToRealDD(px, w).float64()
}

// subpixelYToImag maps a vertical subpixel index [0, subH) to the imaginary axis using subpixel centers.
func (v viewport) subpixelYToImag(py, subH int) float64 {
	return v.subpixelYToImagDD(py, subH).float64()
}

func (v viewport) subpixelXToRealDD(px, w int) dd {
	return ddAddFloat(v.cx, ((float64(px)+0.5)/float64(w)-0.5)*v.spanX)
}

func (v viewport) subpixelYToImagDD(py, subH int) dd {
	return ddAddFloat(v.cy, ((float64(py)+0.5)/float64(subH)-0.5)*v.spanY)
}

// cellToComplex maps a terminal cell (x, y) to the complex coordinate at the center of that cell.
func (v viewport) cellToComplex(x, y, w, h int) (float64, float64) {
	re, im := v.cellToComplexDD(x, y, w, h)
	return re.float64(), im.float64()
}

func (v viewport) cellToComplexDD(x, y, w, h int) (dd, dd) {
	re := ddAddFloat(v.cx, ((float64(x)+0.5)/float64(w)-0.5)*v.spanX)
	im := ddAddFloat(v.cy, ((float64(y)+0.5)/float64(h)-0.5)*v.spanY)
	return re, im
}

// clampedScale clamps a multiplicative scale factor so the viewport stays within precision bounds.
func (v viewport) clampedScale(scale float64) float64 {
	if scale <= 0 {
		return 1.0
	}
	newW := v.spanX * scale
	newH := v.spanY * scale
	if newW < minViewportSpan || newH < minViewportSpan {
		return 1.0
	}
	if newW > maxViewportSpan || newH > maxViewportSpan {
		return 1.0
	}
	return scale
}

// zoomAtCenter scales the viewport around its center. scale < 1 zooms in, scale > 1 zooms out.
func (v viewport) zoomAtCenter(scale float64) viewport {
	scale = v.clampedScale(scale)
	return newViewportCenter(v.cx, v.cy, v.spanX*scale, v.spanY*scale)
}

// centerAndZoom centers the viewport on terminal cell (x, y) and scales by scale.
func (v viewport) centerAndZoom(x, y, w, h int, scale float64) viewport {
	if w <= 0 || h <= 0 {
		return v.zoomAtCenter(scale)
	}
	scale = v.clampedScale(scale)
	cx, cy := v.cellToComplexDD(x, y, w, h)
	return newViewportCenter(cx, cy, v.spanX*scale, v.spanY*scale)
}

// zoomAtCell scales the viewport while keeping the complex point under cell (x, y) fixed on screen.
// If (x, y) is outside the screen bounds, it falls back to zooming at the viewport center.
func (v viewport) zoomAtCell(x, y, w, h int, scale float64) viewport {
	if w <= 0 || h <= 0 || x < 0 || x >= w || y < 0 || y >= h {
		return v.zoomAtCenter(scale)
	}
	scale = v.clampedScale(scale)
	fx := (float64(x)+0.5)/float64(w) - 0.5
	fy := (float64(y)+0.5)/float64(h) - 0.5
	newW := v.spanX * scale
	newH := v.spanY * scale
	// Keep anchor = cx + fx*spanX == newCX + fx*newW => newCX = cx + fx*(spanX - newW)
	newCX := ddAddFloat(v.cx, fx*(v.spanX-newW))
	newCY := ddAddFloat(v.cy, fy*(v.spanY-newH))
	return newViewportCenter(newCX, newCY, newW, newH)
}

// pannedByCells shifts the viewport as if the user grabbed the canvas and dragged by (dx, dy) cells.
// Dragging right (dx > 0) moves the fractal right, so the viewport shifts left (x decreases).
func (v viewport) pannedByCells(dx, dy, w, h int) viewport {
	if w <= 0 || h <= 0 {
		return v
	}
	shiftX := float64(dx) / float64(w) * v.spanX
	shiftY := float64(dy) / float64(h) * v.spanY
	return newViewportCenter(ddAddFloat(v.cx, -shiftX), ddAddFloat(v.cy, -shiftY), v.spanX, v.spanY)
}

// pannedByFraction shifts the viewport by a fraction of its current width and height.
// Positive fx moves the viewport right; positive fy moves the viewport down.
func (v viewport) pannedByFraction(fx, fy float64) viewport {
	shiftX := fx * v.spanX
	shiftY := fy * v.spanY
	return newViewportCenter(ddAddFloat(v.cx, shiftX), ddAddFloat(v.cy, shiftY), v.spanX, v.spanY)
}

type pixelState uint8

const (
	pixelEmpty  pixelState = iota // Not yet computed for this viewport
	pixelApprox                   // Resampled/upscaled from a previous viewport; display immediately, refine later
	pixelExact                    // Computed accurately for this viewport
)

// frameBuffer caches computed Mandelbrot subpixels (w columns by 2*termH subpixel rows)
// for a specific viewport so pans only compute newly exposed regions and zooms can
// immediately display a resampled preview while full-resolution pixels fill in.
type frameBuffer struct {
	w, h   int
	vp     viewport
	vals   []int16
	states []pixelState
}

func newFrameBuffer(w, h int, vp viewport) *frameBuffer {
	if w <= 0 || h <= 0 {
		return &frameBuffer{vp: vp}
	}
	n := w * h
	return &frameBuffer{
		w:      w,
		h:      h,
		vp:     vp,
		vals:   make([]int16, n),
		states: make([]pixelState, n),
	}
}

// reprojectFrom populates dst from src by mapping each destination subpixel's complex
// coordinate back into src.
//   - If a destination subpixel maps to an exact same-scale pixel in src (e.g. pure pan
//     by integer subpixels), its exact state is preserved and it will not be recalculated.
//   - If it maps inside src at a different scale or fractional offset (e.g. zoom or resize),
//     the nearest pixel value is copied as pixelApprox so it can be displayed immediately
//     until higher-resolution calculation replaces it.
//   - Pixels outside src remain pixelEmpty.
//
// Returns the number of pixels populated (exact or approximate).
func (dst *frameBuffer) reprojectFrom(src *frameBuffer) int {
	if dst == nil || src == nil || dst.w <= 0 || dst.h <= 0 || src.w <= 0 || src.h <= 0 {
		return 0
	}
	srcW := src.vp.width()
	srcH := src.vp.height()
	dstW := dst.vp.width()
	dstH := dst.vp.height()
	if srcW == 0 || srcH == 0 || dstW == 0 || dstH == 0 {
		return 0
	}

	// Check whether subpixel step sizes match (same zoom & density -> potential exact pan reuse).
	srcDx := srcW / float64(src.w)
	srcDy := srcH / float64(src.h)
	dstDx := dstW / float64(dst.w)
	dstDy := dstH / float64(dst.h)
	sameScale := math.Abs(dstDx/srcDx-1.0) < 1e-6 && math.Abs(dstDy/srcDy-1.0) < 1e-6

	// Precompute horizontal mapping in double-double precision so deep zooms reproject accurately.
	srcXIdx := make([]int, dst.w)
	srcXExact := make([]bool, dst.w)
	for x := 0; x < dst.w; x++ {
		reDD := dst.vp.subpixelXToRealDD(x, dst.w)
		fx := ddSub(reDD, src.vp.cx).float64()/srcW*float64(src.w) + float64(src.w)/2.0 - 0.5
		ix := int(math.Round(fx))
		if ix >= 0 && ix < src.w {
			srcXIdx[x] = ix
			srcXExact[x] = sameScale && math.Abs(fx-float64(ix)) < 1e-4
		} else {
			srcXIdx[x] = -1
		}
	}

	populated := 0
	for y := 0; y < dst.h; y++ {
		imDD := dst.vp.subpixelYToImagDD(y, dst.h)
		fy := ddSub(imDD, src.vp.cy).float64()/srcH*float64(src.h) + float64(src.h)/2.0 - 0.5
		iy := int(math.Round(fy))
		if iy < 0 || iy >= src.h {
			continue
		}
		yExact := sameScale && math.Abs(fy-float64(iy)) < 1e-4
		dstRow := y * dst.w
		srcRow := iy * src.w

		for x := 0; x < dst.w; x++ {
			ix := srcXIdx[x]
			if ix < 0 {
				continue
			}
			srcState := src.states[srcRow+ix]
			if srcState == pixelEmpty {
				continue
			}
			dstIdx := dstRow + x
			dst.vals[dstIdx] = src.vals[srcRow+ix]
			if srcState == pixelExact && yExact && srcXExact[x] {
				dst.states[dstIdx] = pixelExact
			} else {
				dst.states[dstIdx] = pixelApprox
			}
			populated++
		}
	}
	return populated
}

func pixelColor(val int16, state pixelState) tcell.Color {
	if state == pixelEmpty || int(val) >= maxIter {
		return tcell.ColorBlack
	}
	return asColor(int(val))
}

type selectionBox struct {
	active         bool
	x0, y0, x1, y1 int
}

func presentBuffer(s tcell.Screen, buf *frameBuffer, showHelp bool, status string, sel selectionBox) {
	if buf == nil || buf.w <= 0 || buf.h <= 0 {
		return
	}
	sw, sh := s.Size()
	cols := buf.w
	if sw < cols {
		cols = sw
	}
	rows := buf.h / 2
	if sh < rows {
		rows = sh
	}

	const gl = '▄' // U+2584 Lower half block
	st := tcell.StyleDefault

	for row := 0; row < rows; row++ {
		topRow := (row * 2) * buf.w
		botRow := (row*2 + 1) * buf.w
		for x := 0; x < cols; x++ {
			bg := pixelColor(buf.vals[topRow+x], buf.states[topRow+x])
			fg := pixelColor(buf.vals[botRow+x], buf.states[botRow+x])
			s.SetContent(x, row, gl, nil, st.Background(bg).Foreground(fg))
		}
	}
	if sel.active {
		drawSelectionBox(s, sel)
	}
	if status != "" {
		drawStatusPill(s, status)
	}
	if showHelp {
		drawHelpOverlay(s)
	}
	s.Show()
}

func drawSelectionBox(s tcell.Screen, sel selectionBox) {
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	x0, x1 := sel.x0, sel.x1
	y0, y1 := sel.y0, sel.y1
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= sw {
		x1 = sw - 1
	}
	if y1 >= sh {
		y1 = sh - 1
	}
	if x0 > x1 || y0 > y1 {
		return
	}

	st := tcell.StyleDefault.Background(tcell.ColorBlack).Foreground(tcell.ColorYellow).Bold(true)
	if x0 == x1 && y0 == y1 {
		s.SetContent(x0, y0, '┼', nil, st)
		return
	}
	for x := x0 + 1; x < x1; x++ {
		s.SetContent(x, y0, '─', nil, st)
		s.SetContent(x, y1, '─', nil, st)
	}
	for y := y0 + 1; y < y1; y++ {
		s.SetContent(x0, y, '│', nil, st)
		s.SetContent(x1, y, '│', nil, st)
	}
	s.SetContent(x0, y0, '┌', nil, st)
	s.SetContent(x1, y0, '┐', nil, st)
	s.SetContent(x0, y1, '└', nil, st)
	s.SetContent(x1, y1, '┘', nil, st)
}

func drawStatusPill(s tcell.Screen, msg string) {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return
	}
	st := tcell.StyleDefault.Background(tcell.ColorBlack).Foreground(tcell.ColorYellow).Bold(true)
	y := sh - 1
	text := " " + msg + " "
	col := 0
	for _, r := range text {
		if col >= sw {
			break
		}
		s.SetContent(col, y, r, nil, st)
		col++
	}
}

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "Pan", desc: "Arrows / WASD"},
	{key: "Fast pan", desc: "Shift + Arrows / WASD"},
	{key: "Zoom in/out", desc: "z, +, PgUp  /  x, -, PgDn"},
	{key: "Fast zoom", desc: "Z (in)  /  X (out)"},
	{key: "Char aspect", desc: "[ / ] (tweak cell W:H ratio)"},
	{key: "Reset view", desc: "r / 0 / Home"},
	{key: "---", desc: ""},
	{key: "Left click", desc: "Center & zoom in (2x)"},
	{key: "Right click", desc: "Zoom out at cursor (2x)"},
	{key: "Left drag", desc: "Pan smoothly"},
	{key: "Box zoom", desc: "Alt/Ctrl+Left drag or Right drag"},
	{key: "Wheel", desc: "Zoom at cursor (Alt/Ctrl: fast)"},
	{key: "Shift+Wheel", desc: "Pan left / right (or horiz wheel)"},
	{key: "---", desc: ""},
	{key: "Help", desc: "? / F1 (toggle)"},
	{key: "Quit", desc: "q / Ctrl+C / Esc"},
}

func drawHelpOverlay(s tcell.Screen) {
	sw, sh := s.Size()
	if sw < 20 || sh < 8 {
		return
	}

	const (
		title  = " fractty Help "
		footer = "Press ?, Esc, or Backspace to close"
		boxW   = 54
	)
	boxH := len(helpEntries) + 4 // top border + entries + blank/footer + bottom border

	w := boxW
	if sw < w {
		w = sw
	}
	h := boxH
	if sh < h {
		h = sh
	}

	x0 := (sw - w) / 2
	y0 := (sh - h) / 2

	bgColor := tcell.ColorBlack
	borderStyle := tcell.StyleDefault.Background(bgColor).Foreground(tcell.ColorAqua)
	titleStyle := tcell.StyleDefault.Background(bgColor).Foreground(tcell.ColorYellow).Bold(true)
	keyStyle := tcell.StyleDefault.Background(bgColor).Foreground(tcell.ColorYellow).Bold(true)
	descStyle := tcell.StyleDefault.Background(bgColor).Foreground(tcell.ColorWhite)
	sepStyle := tcell.StyleDefault.Background(bgColor).Foreground(tcell.ColorTeal)
	footerStyle := tcell.StyleDefault.Background(bgColor).Foreground(tcell.ColorSilver)

	putText := func(x, y int, text string, st tcell.Style) {
		if y < y0 || y >= y0+h {
			return
		}
		col := x
		for _, r := range text {
			if col >= x0+w-1 {
				break
			}
			if col > x0 {
				s.SetContent(col, y, r, nil, st)
			}
			col++
		}
	}

	// Fill background and borders.
	for row := 0; row < h; row++ {
		y := y0 + row
		for col := 0; col < w; col++ {
			x := x0 + col
			var ch rune = ' '
			st := descStyle
			switch {
			case row == 0 && col == 0:
				ch, st = '┌', borderStyle
			case row == 0 && col == w-1:
				ch, st = '┐', borderStyle
			case row == h-1 && col == 0:
				ch, st = '└', borderStyle
			case row == h-1 && col == w-1:
				ch, st = '┘', borderStyle
			case row == 0 || row == h-1:
				ch, st = '─', borderStyle
			case col == 0 || col == w-1:
				ch, st = '│', borderStyle
			}
			s.SetContent(x, y, ch, nil, st)
		}
	}

	// Centered title on top border.
	titleRunes := []rune(title)
	if len(titleRunes) < w-2 {
		tx := x0 + (w-len(titleRunes))/2
		for i, r := range titleRunes {
			s.SetContent(tx+i, y0, r, nil, titleStyle)
		}
	}

	// Entries.
	innerW := w - 4
	for i, entry := range helpEntries {
		y := y0 + 1 + i
		if y >= y0+h-2 {
			break
		}
		if entry.key == "---" {
			for col := 0; col < innerW; col++ {
				s.SetContent(x0+2+col, y, '─', nil, sepStyle)
			}
			continue
		}
		putText(x0+2, y, entry.key, keyStyle)
		putText(x0+16, y, entry.desc, descStyle)
	}

	// Centered footer above bottom border.
	footerY := y0 + h - 2
	if footerY > y0 {
		footerRunes := []rune(footer)
		fx := x0 + (w-len(footerRunes))/2
		if fx < x0+1 {
			fx = x0 + 1
		}
		putText(fx, footerY, footer, footerStyle)
	}
}

// refineBuffer computes all non-exact pixels in buf using Mariani-Silver
// rectangle subdivision: if every pixel on a rectangle's perimeter is in the
// Mandelbrot set (convergent/black), the simply-connected interior is filled
// immediately without iterating interior pixels. Already-exact pixels (e.g.
// from a pan) are skipped in O(1).
// It periodically flushes progress via flush and aborts early if isCancelled returns true.
// Returns (completed, computedPixels).
func refineBuffer(buf *frameBuffer, flush func(), isCancelled func() bool) (bool, int) {
	if buf == nil || buf.w <= 0 || buf.h <= 0 {
		return true, 0
	}

	computed := 0
	dirty := false
	lastFlush := time.Now()

	maybeFlush := func(force bool) {
		if !dirty || flush == nil {
			return
		}
		if force || time.Since(lastFlush) >= progressiveFlushInterval {
			flush()
			dirty = false
			lastFlush = time.Now()
		}
	}

	completed := refineRect(buf, 0, 0, buf.w, buf.h, &computed, &dirty, maybeFlush, isCancelled)
	maybeFlush(true)
	return completed, computed
}

func refineRect(buf *frameBuffer, x0, y0, x1, y1 int, computed *int, dirty *bool, maybeFlush func(bool), isCancelled func() bool) bool {
	if isCancelled != nil && isCancelled() {
		return false
	}
	w := x1 - x0
	h := y1 - y0
	if w <= 0 || h <= 0 {
		return true
	}

	deep := buf.vp.needsDeepPrecision()
	evalAt := func(x, y int) int16 {
		if deep {
			return evalMandelbrotDD(buf.vp.subpixelXToRealDD(x, buf.w), buf.vp.subpixelYToImagDD(y, buf.h))
		}
		return evalMandelbrot(buf.vp.subpixelXToReal(x, buf.w), buf.vp.subpixelYToImag(y, buf.h))
	}

	// Small rectangles: compute remaining non-exact pixels directly.
	if w <= 4 || h <= 4 {
		for y := y0; y < y1; y++ {
			row := y * buf.w
			for x := x0; x < x1; x++ {
				idx := row + x
				if buf.states[idx] == pixelExact {
					continue
				}
				buf.vals[idx] = evalAt(x, y)
				buf.states[idx] = pixelExact
				*computed++
				*dirty = true
			}
		}
		maybeFlush(false)
		return true
	}

	// Evaluate the rectangle perimeter and check if every border pixel is in the set (black).
	// Because the Mandelbrot set is simply connected (no holes), an all-convergent boundary
	// guarantees the entire interior converges too.
	allConvergent := true
	evalBorder := func(x, y int) {
		idx := y*buf.w + x
		if buf.states[idx] != pixelExact {
			buf.vals[idx] = evalAt(x, y)
			buf.states[idx] = pixelExact
			*computed++
			*dirty = true
		}
		if buf.vals[idx] != maxIter {
			allConvergent = false
		}
	}

	for x := x0; x < x1; x++ {
		evalBorder(x, y0)
		evalBorder(x, y1-1)
	}
	for y := y0 + 1; y < y1-1; y++ {
		evalBorder(x0, y)
		evalBorder(x1-1, y)
	}
	maybeFlush(false)

	if allConvergent {
		for y := y0 + 1; y < y1-1; y++ {
			row := y * buf.w
			for x := x0 + 1; x < x1-1; x++ {
				idx := row + x
				if buf.states[idx] != pixelExact {
					buf.vals[idx] = maxIter
					buf.states[idx] = pixelExact
					*dirty = true
				}
			}
		}
		return true
	}

	// Not uniformly convergent: split the strict interior along the longer axis and recurse.
	ix0, iy0, ix1, iy1 := x0+1, y0+1, x1-1, y1-1
	if ix1-ix0 >= iy1-iy0 {
		mid := ix0 + (ix1-ix0)/2
		if !refineRect(buf, ix0, iy0, mid, iy1, computed, dirty, maybeFlush, isCancelled) {
			return false
		}
		return refineRect(buf, mid, iy0, ix1, iy1, computed, dirty, maybeFlush, isCancelled)
	}
	mid := iy0 + (iy1-iy0)/2
	if !refineRect(buf, ix0, iy0, ix1, mid, computed, dirty, maybeFlush, isCancelled) {
		return false
	}
	return refineRect(buf, ix0, mid, ix1, iy1, computed, dirty, maybeFlush, isCancelled)
}

func renderLoop(s tcell.Screen, app *appState, redraw <-chan struct{}, quit <-chan struct{}) {
	var curBuf *frameBuffer
	lastShowHelp := false
	lastStatus := ""
	var lastSel selectionBox

	for {
		select {
		case <-quit:
			return
		case <-redraw:
		}

		for {
			select {
			case <-quit:
				return
			default:
			}

			w, h := s.Size()
			if w <= 0 || h <= 0 {
				break
			}
			targetVP, targetGen, showHelp, status, sel := app.snapshotState()
			subH := h * 2

			presented := false
			// Reuse or reproject from the previous buffer.
			if curBuf == nil || curBuf.w != w || curBuf.h != subH || curBuf.vp != targetVP {
				nextBuf := newFrameBuffer(w, subH, targetVP)
				if curBuf != nil && nextBuf.reprojectFrom(curBuf) > 0 {
					// Immediately show shifted/upscaled preview before refining.
					presentBuffer(s, nextBuf, showHelp, status, sel)
					lastShowHelp = showHelp
					lastStatus = status
					lastSel = sel
					presented = true
				}
				curBuf = nextBuf
			}

			if !presented && (showHelp != lastShowHelp || status != lastStatus || sel != lastSel) {
				// Toggling help, updating status, or dragging a box re-presents the cached buffer with zero pixel recalculation.
				presentBuffer(s, curBuf, showHelp, status, sel)
				lastShowHelp = showHelp
				lastStatus = status
				lastSel = sel
			}

			isCancelled := func() bool {
				return app.generation() != targetGen
			}
			completed, _ := refineBuffer(curBuf, func() {
				curHelp, curStatus, curSel := app.overlayState()
				presentBuffer(s, curBuf, curHelp, curStatus, curSel)
				lastShowHelp = curHelp
				lastStatus = curStatus
				lastSel = curSel
			}, isCancelled)

			curHelp, curStatus, curSel := app.overlayState()
			if completed && app.generation() == targetGen && curHelp == lastShowHelp && curStatus == lastStatus && curSel == lastSel {
				break
			}
		}
	}
}

type appState struct {
	mu          sync.Mutex
	vp          viewport
	charAspect  float64
	showHelp    bool
	statusMsg   string
	statusUntil time.Time
	box         selectionBox
	gen         atomic.Uint64

	primaryDown   bool
	dragging      bool
	boxSelecting  bool
	dragStartX    int
	dragStartY    int
	dragAnchorVP  viewport
	secondaryDown bool
	secDragging   bool
	secStartX     int
	secStartY     int
}

func newAppState() *appState {
	return &appState{
		vp:         defaultViewport(),
		charAspect: defaultCharAspect,
	}
}

func (a *appState) resetForSize(w, h int) {
	a.mu.Lock()
	a.vp = defaultViewportForSize(w, h, a.charAspect)
	a.gen.Add(1)
	a.mu.Unlock()
}

func (a *appState) adjustForResize(w, h int) {
	a.mu.Lock()
	a.vp = a.vp.withAspect(w, h, a.charAspect)
	a.gen.Add(1)
	a.mu.Unlock()
}

func (a *appState) charAspectRatio() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.charAspect
}

func (a *appState) viewportSnapshot() viewport {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.vp
}

func (a *appState) helpVisible() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.showHelp
}

func (a *appState) setStatusLocked(msg string) {
	a.statusMsg = msg
	a.statusUntil = time.Now().Add(statusDisplayDuration)
}

func (a *appState) applyZoomInLocked(newVP viewport) (vpChanged, uiChanged bool) {
	if newVP.width() >= a.vp.width() {
		a.setStatusLocked("Max zoom reached (double-double limit)")
		return false, true
	}
	a.vp = newVP
	return true, false
}

func (a *appState) activeStatusLocked(now time.Time) string {
	if a.statusMsg != "" && now.Before(a.statusUntil) {
		return a.statusMsg
	}
	return ""
}

func (a *appState) overlayState() (bool, string, selectionBox) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.showHelp, a.activeStatusLocked(time.Now()), a.box
}

func (a *appState) snapshotState() (viewport, uint64, bool, string, selectionBox) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.vp, a.gen.Load(), a.showHelp, a.activeStatusLocked(time.Now()), a.box
}

func (a *appState) generation() uint64 {
	return a.gen.Load()
}

func (a *appState) bumpGeneration() {
	a.gen.Add(1)
}

func drawScreen(s tcell.Screen, curVP viewport) {
	w, h := s.Size()
	if w <= 0 || h <= 0 {
		return
	}
	buf := newFrameBuffer(w, h*2, curVP)
	refineBuffer(buf, nil, nil)
	presentBuffer(s, buf, false, "", selectionBox{})
}

func evalMandelbrot(ca, cb float64) int16 {
	converges, iter := isConvergent(ca, cb)
	if converges {
		return maxIter
	}
	return int16(iter)
}

// inMainCardioidOrBulb performs an exact O(1) check for the main cardioid
// and period-2 bulb, avoiding the iteration loop for most interior points.
func inMainCardioidOrBulb(ca, cb float64) bool {
	cb2 := cb * cb
	// Main cardioid: q*(q + (ca - 1/4)) <= (1/4)*cb^2, where q = (ca - 1/4)^2 + cb^2.
	x := ca - 0.25
	q := x*x + cb2
	if q*(q+x) <= 0.25*cb2 {
		return true
	}
	// Period-2 bulb: (ca + 1)^2 + cb^2 <= 1/16.
	x1 := ca + 1.0
	return x1*x1+cb2 <= 0.0625
}

// Whether or not the given point is in the Mandelbrot set
func isConvergent(ca, cb float64) (bool, int) {
	if inMainCardioidOrBulb(ca, cb) {
		return true, maxIter
	}
	var a, b float64
	// Brent's cycle detection: save an orbit checkpoint at power-of-2 intervals.
	// If the orbit returns to the checkpoint, it is trapped in a periodic cycle.
	var oldA, oldB float64
	period := 0
	checkEvery := 20
	for i := 0; i < maxIter; i++ {
		as, bs := a*a, b*b
		if as+bs > 16 {
			return false, i
		}
		a, b = as-bs+ca, 2*a*b+cb
		if math.Abs(a-oldA) < 1e-12 && math.Abs(b-oldB) < 1e-12 {
			return true, maxIter
		}
		period++
		if period >= checkEvery {
			period = 0
			oldA, oldB = a, b
			checkEvery *= 2
		}
	}
	return true, maxIter
}

func asColor(n int) tcell.Color {
	color := tcell.PaletteColor((16 + n) % 229)
	return color
}

func panStepCells(dim int) int {
	if dim <= 0 {
		return 0
	}
	step := int(math.Round(float64(dim) * panStepFraction))
	if step < 1 {
		return 1
	}
	return step
}

// panViewport shifts vp by a directional step (e.g. -1, 0, +1, or scaled by multiplier).
// When screen dimensions (w, h) are positive, it snaps to an integer cell step
// so the framebuffer can reuse all overlapping pixels without recalculation.
func panViewport(vp viewport, dirX, dirY, w, h int) viewport {
	if w > 0 && h > 0 {
		// pannedByCells uses grab-and-drag sign (positive dx moves viewport left),
		// so invert dirX/dirY to move the viewport in the requested direction.
		return vp.pannedByCells(-dirX*panStepCells(w), -dirY*panStepCells(h), w, h)
	}
	return vp.pannedByFraction(float64(dirX)*panStepFraction, float64(dirY)*panStepFraction)
}

// handleKeyEvent processes a keyboard event and returns (needsRedraw, shouldQuit).
func (a *appState) handleKeyEvent(ev *tcell.EventKey, w, h int) (bool, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	vpChanged := false
	uiChanged := false

	stepMult := 1
	if ev.Modifiers()&tcell.ModShift != 0 {
		stepMult = fastPanMultiplier
	}

	switch ev.Key() {
	case tcell.KeyCtrlC:
		return false, true
	case tcell.KeyEscape:
		if a.showHelp {
			a.showHelp = false
			return true, false
		}
		return false, true
	case tcell.KeyF1:
		a.showHelp = !a.showHelp
		return true, false
	case tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyEnter:
		if a.showHelp {
			a.showHelp = false
			return true, false
		}
	case tcell.KeyRune:
		switch ev.Rune() {
		case '?':
			a.showHelp = !a.showHelp
			uiChanged = true
		case ' ':
			if a.showHelp {
				a.showHelp = false
				uiChanged = true
			}
		case 'q':
			return false, true
		case 'z', '+', '=':
			vpChanged, uiChanged = a.applyZoomInLocked(a.vp.zoomAtCenter(1.0 / keyZoomFactor))
		case 'Z':
			vpChanged, uiChanged = a.applyZoomInLocked(a.vp.zoomAtCenter(1.0 / fastKeyZoomFactor))
		case 'x', '-', '_':
			a.vp = a.vp.zoomAtCenter(keyZoomFactor)
			vpChanged = true
		case 'X':
			a.vp = a.vp.zoomAtCenter(fastKeyZoomFactor)
			vpChanged = true
		case '[':
			a.charAspect = clampFloat(a.charAspect-charAspectStep, minCharAspect, maxCharAspect)
			a.vp = a.vp.withAspect(w, h, a.charAspect)
			a.setStatusLocked(fmt.Sprintf("Char aspect: %.2f (W:H)", a.charAspect))
			vpChanged = true
		case ']':
			a.charAspect = clampFloat(a.charAspect+charAspectStep, minCharAspect, maxCharAspect)
			a.vp = a.vp.withAspect(w, h, a.charAspect)
			a.setStatusLocked(fmt.Sprintf("Char aspect: %.2f (W:H)", a.charAspect))
			vpChanged = true
		case 'r', '0':
			a.vp = defaultViewportForSize(w, h, a.charAspect)
			vpChanged = true
		case 'w':
			a.vp = panViewport(a.vp, 0, -1, w, h)
			vpChanged = true
		case 'W':
			a.vp = panViewport(a.vp, 0, -fastPanMultiplier, w, h)
			vpChanged = true
		case 'a':
			a.vp = panViewport(a.vp, -1, 0, w, h)
			vpChanged = true
		case 'A':
			a.vp = panViewport(a.vp, -fastPanMultiplier, 0, w, h)
			vpChanged = true
		case 's':
			a.vp = panViewport(a.vp, 0, 1, w, h)
			vpChanged = true
		case 'S':
			a.vp = panViewport(a.vp, 0, fastPanMultiplier, w, h)
			vpChanged = true
		case 'd':
			a.vp = panViewport(a.vp, 1, 0, w, h)
			vpChanged = true
		case 'D':
			a.vp = panViewport(a.vp, fastPanMultiplier, 0, w, h)
			vpChanged = true
		}
	case tcell.KeyUp:
		a.vp = panViewport(a.vp, 0, -stepMult, w, h)
		vpChanged = true
	case tcell.KeyDown:
		a.vp = panViewport(a.vp, 0, stepMult, w, h)
		vpChanged = true
	case tcell.KeyLeft:
		a.vp = panViewport(a.vp, -stepMult, 0, w, h)
		vpChanged = true
	case tcell.KeyRight:
		a.vp = panViewport(a.vp, stepMult, 0, w, h)
		vpChanged = true
	case tcell.KeyHome:
		a.vp = defaultViewportForSize(w, h, a.charAspect)
		vpChanged = true
	case tcell.KeyPgUp:
		vpChanged, uiChanged = a.applyZoomInLocked(a.vp.zoomAtCenter(1.0 / keyZoomFactor))
	case tcell.KeyPgDn:
		a.vp = a.vp.zoomAtCenter(keyZoomFactor)
		vpChanged = true
	}

	if vpChanged {
		a.gen.Add(1)
	}
	return vpChanged || uiChanged, false
}

// handleMouseEvent processes a mouse event and returns whether the viewport changed.
func (a *appState) handleMouseEvent(ev *tcell.EventMouse, w, h int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	x, y := ev.Position()
	buttons := ev.Buttons()
	mods := ev.Modifiers()

	// If the help overlay is open, clicking dismisses it instead of zooming behind the dialog.
	if a.showHelp {
		if buttons&(tcell.ButtonPrimary|tcell.ButtonSecondary) != 0 {
			a.showHelp = false
			a.primaryDown = false
			a.secondaryDown = false
			a.dragging = false
			return true
		}
		return false
	}

	// Handle scroll wheel impulses first (wheel events do not have release events).
	const wheelMask = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight
	if buttons&wheelMask != 0 {
		// Horizontal scroll wheel pans left/right at the current zoom level.
		if buttons&tcell.WheelLeft != 0 {
			a.vp = panViewport(a.vp, -1, 0, w, h)
			a.gen.Add(1)
			return true
		}
		if buttons&tcell.WheelRight != 0 {
			a.vp = panViewport(a.vp, 1, 0, w, h)
			a.gen.Add(1)
			return true
		}

		// Shift + vertical wheel pans left/right at the current zoom level (common desktop convention).
		if mods&tcell.ModShift != 0 {
			if buttons&tcell.WheelUp != 0 {
				a.vp = panViewport(a.vp, -1, 0, w, h)
				a.gen.Add(1)
				return true
			}
			if buttons&tcell.WheelDown != 0 {
				a.vp = panViewport(a.vp, 1, 0, w, h)
				a.gen.Add(1)
				return true
			}
		}

		// Vertical wheel zooms in (WheelUp) or out (WheelDown) anchored at pointer position.
		// Holding Alt or Ctrl zooms faster.
		factor := wheelZoomFactor
		if mods&(tcell.ModAlt|tcell.ModCtrl) != 0 {
			factor = fastWheelZoomFactor
		}
		if buttons&tcell.WheelUp != 0 {
			vpChanged, uiChanged := a.applyZoomInLocked(a.vp.zoomAtCell(x, y, w, h, 1.0/factor))
			if vpChanged {
				a.gen.Add(1)
			}
			return vpChanged || uiChanged
		}
		if buttons&tcell.WheelDown != 0 {
			a.vp = a.vp.zoomAtCell(x, y, w, h, factor)
			a.gen.Add(1)
			return true
		}
		return false
	}

	vpChanged := false
	uiChanged := false

	// Primary button:
	// - Plain click: center on tile and zoom in one level.
	// - Plain click+drag: pan the viewport.
	// - Alt/Ctrl + click+drag: draw a bounding box and zoom into that region.
	if buttons&tcell.ButtonPrimary != 0 {
		if !a.primaryDown {
			a.primaryDown = true
			a.dragging = false
			a.boxSelecting = mods&(tcell.ModAlt|tcell.ModCtrl) != 0
			a.dragStartX = x
			a.dragStartY = y
			a.dragAnchorVP = a.vp
			if a.boxSelecting {
				a.box = selectionBox{active: true, x0: x, y0: y, x1: x, y1: y}
				uiChanged = true
			}
		} else if a.boxSelecting {
			if a.box.x1 != x || a.box.y1 != y {
				a.dragging = true
				a.box.x1 = x
				a.box.y1 = y
				uiChanged = true
			}
		} else if a.dragging || x != a.dragStartX || y != a.dragStartY {
			a.dragging = true
			newVP := a.dragAnchorVP.pannedByCells(x-a.dragStartX, y-a.dragStartY, w, h)
			if newVP != a.vp {
				a.vp = newVP
				vpChanged = true
			}
		}
	} else if a.primaryDown {
		a.primaryDown = false
		if a.boxSelecting {
			a.boxSelecting = false
			a.box.active = false
			uiChanged = true
			if a.dragging || x != a.dragStartX || y != a.dragStartY {
				vc, uc := a.applyZoomInLocked(a.vp.zoomToBox(a.dragStartX, a.dragStartY, x, y, w, h, a.charAspect))
				vpChanged = vpChanged || vc
				uiChanged = uiChanged || uc
			} else {
				vc, uc := a.applyZoomInLocked(a.vp.centerAndZoom(x, y, w, h, 1.0/clickZoomFactor))
				vpChanged = vpChanged || vc
				uiChanged = uiChanged || uc
			}
		} else if a.dragging || x != a.dragStartX || y != a.dragStartY {
			// Finalize drag (also supports terminals that only send press and release events).
			newVP := a.dragAnchorVP.pannedByCells(x-a.dragStartX, y-a.dragStartY, w, h)
			if newVP != a.vp {
				a.vp = newVP
				vpChanged = true
			}
		} else {
			// Clean click: center on clicked cell and zoom in one level.
			vc, uc := a.applyZoomInLocked(a.vp.centerAndZoom(x, y, w, h, 1.0/clickZoomFactor))
			vpChanged = vpChanged || vc
			uiChanged = uiChanged || uc
		}
		a.dragging = false
	}

	// Secondary button:
	// - Plain click: zoom out one level anchored at the clicked tile.
	// - Click+drag: draw a bounding box and zoom into that region.
	if buttons&tcell.ButtonSecondary != 0 {
		if !a.secondaryDown {
			a.secondaryDown = true
			a.secDragging = false
			a.secStartX = x
			a.secStartY = y
			a.box = selectionBox{active: true, x0: x, y0: y, x1: x, y1: y}
			uiChanged = true
		} else if a.secDragging || x != a.secStartX || y != a.secStartY {
			if a.box.x1 != x || a.box.y1 != y {
				a.secDragging = true
				a.box.x1 = x
				a.box.y1 = y
				uiChanged = true
			}
		}
	} else if a.secondaryDown {
		a.secondaryDown = false
		a.box.active = false
		uiChanged = true
		if a.secDragging || x != a.secStartX || y != a.secStartY {
			vc, uc := a.applyZoomInLocked(a.vp.zoomToBox(a.secStartX, a.secStartY, x, y, w, h, a.charAspect))
			vpChanged = vpChanged || vc
			uiChanged = uiChanged || uc
		} else {
			a.vp = a.vp.zoomAtCell(x, y, w, h, clickZoomFactor)
			vpChanged = true
		}
		a.secDragging = false
	}

	if vpChanged {
		a.gen.Add(1)
	}
	return vpChanged || uiChanged
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func pollEvents(s tcell.Screen, app *appState, triggerRedraw func()) {
	for {
		ev := s.PollEvent()
		if ev == nil {
			return
		}
		switch ev := ev.(type) {
		case *tcell.EventKey:
			w, h := s.Size()
			changed, shouldQuit := app.handleKeyEvent(ev, w, h)
			if shouldQuit {
				close(quit)
				return
			}
			if changed {
				triggerRedraw()
				if _, status, _ := app.overlayState(); status != "" {
					time.AfterFunc(statusDisplayDuration+50*time.Millisecond, triggerRedraw)
				}
			}
		case *tcell.EventMouse:
			w, h := s.Size()
			if app.handleMouseEvent(ev, w, h) {
				triggerRedraw()
				if _, status, _ := app.overlayState(); status != "" {
					time.AfterFunc(statusDisplayDuration+50*time.Millisecond, triggerRedraw)
				}
			}
		case *tcell.EventResize:
			s.Sync()
			w, h := s.Size()
			app.adjustForResize(w, h)
			triggerRedraw()
		}
	}
}
