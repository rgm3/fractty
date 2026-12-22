// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"math"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func shadedPixelColor(val, distPx float32, state fractal.PixelState, pal palette.Palette, mode palette.ColorMode, colorScale float64, bg palette.RGB) color.Color {
	if state == fractal.PixelEmpty || val < 0 {
		return color.Default
	}
	return pal.ColorForSmoothShaded(val, palette.EdgeShade(distPx), mode, colorScale, bg)
}

// bufferPixelColor colors subpixel (x, y) at linear index i of buf, preferring
// Quincunx supersampled values on truecolor terminals.
func bufferPixelColor(buf *fractal.FrameBuffer, i, x, y int, pal palette.Palette, shading ShadingState, scale float64) color.Color {
	if shading.ColorMode == palette.ModeTrueColor && len(buf.HasSS) > 0 && buf.HasSS[i] {
		cVals, cDists := buf.PixelCorners(x, y)
		var cShades [4]float64
		for k, d := range cDists {
			cShades[k] = palette.EdgeShade(d)
		}
		return pal.ColorForSmoothQuincunx(
			buf.Vals[i], palette.EdgeShade(buf.Dists[i]),
			cVals, cShades, scale, shading.Background,
		)
	}
	return shadedPixelColor(buf.Vals[i], buf.Dists[i], buf.States[i], pal, shading.ColorMode, scale, shading.Background)
}

// bayerAxisOffset computes floor(coord/step + 0.5) mod 8 in double-double
// precision by reducing Hi and Lo modulo the exact power-of-two period 8*step
// before dividing, preserving pan-stable Bayer offsets across the full 1e28
// deep-zoom range without float64 precision loss or int64 overflow.
func bayerAxisOffset(coord fractal.DD, step float64) int {
	period := 8.0 * step
	if !(period > 0) || math.IsInf(period, 0) {
		return 0
	}
	rem := math.Remainder(coord.Hi, period) + math.Remainder(coord.Lo, period)
	if rem < 0 {
		rem += period
	}
	q := rem / step
	if math.IsNaN(q) || math.IsInf(q, 0) {
		return 0
	}
	return int(int64(math.Floor(q+0.5)) & 7)
}

// worldBayerOffset anchors the 8x8 Bayer matrix to the complex plane so
// ordered dither dots stay fixed to the fractal while panning instead of
// swimming across the screen.
//
// Technique adapted from Lucas Pope's Return of the Obra Dinn devlog
// ("Fullscreen, Round 3", TIGSource Reply #786, Nov 23, 2017):
// https://forums.tigsource.com/index.php?topic=40832.msg1363742#msg1363742
// Keeping the pattern 1:1 with output subpixels while shifting its index by
// camera motion avoids resampling aliasing; on a flat 2D fractal plane with no
// depth parallax, this offset is exact.
func worldBayerOffset(vp fractal.Viewport, w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	dx := vp.Width() / float64(w)
	dy := vp.Height() / float64(h)
	if dx <= 0 || dy <= 0 {
		return 0, 0
	}
	return bayerAxisOffset(vp.SubpixelFracXToRealDD(0, w), dx),
		bayerAxisOffset(vp.SubpixelFracYToImagDD(0, h), dy)
}

// monoPixelOn decides whether a monochrome subpixel at (x, y) is lit.
// With DitherBayer, escaped pixels are normalized against the frame's
// [lo, hi] log2(smooth+1) range and compared against the world-anchored 8x8
// Bayer matrix so deep zooms with no visible interior still render full detail.
// With DitherNone, it falls back to a crisp binary escaped-vs-interior mask.
func monoPixelOn(buf *fractal.FrameBuffer, i, x, y, offX, offY int, lo, hi float64, shading ShadingState) bool {
	var on bool
	if buf.States[i] != fractal.PixelEmpty && buf.Vals[i] >= 0 {
		if shading.DitherMode == palette.DitherBayer {
			lv := math.Log2(float64(buf.Vals[i]) + 1.0)
			var t float64
			if hi > lo {
				t = (lv - lo) / (hi - lo)
			} else {
				denom := math.Log2(float64(max(buf.MaxIter, 2)) + 1.0)
				t = lv / denom
			}
			t = min(max(t, 0.0), 1.0)
			on = t > palette.BayerThreshold(x+offX, y+offY)
		} else {
			on = true
		}
	}
	if shading.Invert {
		on = !on
	}
	return on
}

// pixelColor returns the display color for subpixel (x, y) at linear index i.
// Truecolor always routes through bufferPixelColor so 2x2 edge supersampling is
// preserved regardless of DitherMode; indexed and monochrome modes apply 8x8
// world-anchored Bayer dithering when DitherBayer is active.
func pixelColor(buf *fractal.FrameBuffer, i, x, y, offX, offY int, monoLo, monoHi float64, pal palette.Palette, shading ShadingState, scale float64) color.Color {
	if shading.ColorMode == palette.ModeMono {
		if monoPixelOn(buf, i, x, y, offX, offY, monoLo, monoHi, shading) {
			return color.White
		}
		return color.Black
	}
	var c color.Color
	switch {
	case shading.ColorMode == palette.ModeTrueColor:
		c = bufferPixelColor(buf, i, x, y, pal, shading, scale)
	case buf.States[i] == fractal.PixelEmpty:
		c = color.Default
	case shading.DitherMode == palette.DitherBayer:
		shade := palette.EdgeShade(buf.Dists[i])
		if shading.GlyphMode.IsRamp() {
			shade = 1.0
		}
		c = pal.ColorForSmoothBayer(buf.Vals[i], shade, x+offX, y+offY, shading.ColorMode, scale, shading.Background)
	default:
		c = shadedPixelColor(buf.Vals[i], buf.Dists[i], buf.States[i], pal, shading.ColorMode, scale, shading.Background)
	}
	if shading.Invert && !shading.GlyphMode.IsRamp() {
		return invertColor(c, shading.ColorMode, shading.Background)
	}
	return c
}

// invertColor flips brightness/polarity for non-ramp modes so the default
// interior becomes contrasting bright/inverted. In truecolor it performs exact
// RGB inversion (resolving color.Default against bg).
func invertColor(c color.Color, mode palette.ColorMode, bg palette.RGB) color.Color {
	if c == color.Default {
		if mode == palette.ModeTrueColor {
			return color.NewRGBColor(255-bg.R, 255-bg.G, 255-bg.B)
		}
		return color.White
	}
	if c == color.Black {
		return color.White
	}
	if c == color.White {
		return color.Black
	}
	if mode == palette.ModeTrueColor {
		r, g, b := c.RGB()
		return color.NewRGBColor(255-r, 255-g, 255-b)
	}
	return c
}

func (s ShadingState) wideRamp() int {
	if s.GlyphMode == palette.GlyphCustom && s.CustomGlyphs != "" {
		_, wideRamp := palette.SplitRamp(s.CustomGlyphs)
		return wideRamp
	}
	return 1
}

type cachedCell struct {
	ch   string
	st   tcell.Style
	lock bool
}

// fractalLayer caches the rendered terminal cells of the fractal pass so
// overlay-only updates (help, bookmarks, HUD, status pills, box-zoom marquee)
// can blit and composite overlays with zero subpixel resampling.
type fractalLayer struct {
	w, h     int
	wideRamp int
	cells    []cachedCell
	valid    bool
	lastSel  SelectionBox
}

func (l *fractalLayer) resize(w, h int) {
	if l.w == w && l.h == h && len(l.cells) == w*h {
		return
	}
	l.w = w
	l.h = h
	l.cells = make([]cachedCell, w*h)
	l.valid = false
}

func (l *fractalLayer) set(x, y int, ch string, st tcell.Style, lock bool) {
	if x < 0 || x >= l.w || y < 0 || y >= l.h {
		return
	}
	l.cells[y*l.w+x] = cachedCell{ch: ch, st: st, lock: lock}
}

func (l *fractalLayer) setLock(x, y int, lock bool) {
	if x < 0 || x >= l.w || y < 0 || y >= l.h {
		return
	}
	l.cells[y*l.w+x].lock = lock
}

func (l *fractalLayer) restoreCell(s tcell.Screen, x, y int) {
	if x < 0 || x >= l.w || y < 0 || y >= l.h {
		return
	}
	c := l.cells[y*l.w+x]
	s.Put(x, y, c.ch, c.st)
	if c.lock {
		s.LockRegion(x, y, 1, 1, true)
	}
}

// restoreSelectionBorder restores only the cells touched by sel's border (plus
// wide-glyph edge margins) from the cached fractal layer, avoiding a full-screen
// blit when moving or clearing the box-zoom marquee on large terminals.
func (l *fractalLayer) restoreSelectionBorder(s tcell.Screen, sel SelectionBox) {
	if !sel.Active || !l.valid || l.w <= 0 || l.h <= 0 {
		return
	}
	x0, x1 := sel.X0, sel.X1
	y0, y1 := sel.Y0, sel.Y1
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	x0 = max(x0, 0)
	y0 = max(y0, 0)
	x1 = min(x1, l.w-1)
	y1 = min(y1, l.h-1)
	if x0 > x1 || y0 > y1 {
		return
	}
	// Include wide-glyph edge margins cleared by clearWideEdges.
	leftStart := x0
	leftEnd := x0
	rightStart := x1
	rightEnd := x1
	if l.wideRamp > 1 {
		leftStart = max((x0/l.wideRamp)*l.wideRamp, 0)
		leftEnd = min(leftStart+l.wideRamp-1, l.w-1)
		rightStart = max((x1/l.wideRamp)*l.wideRamp, 0)
		rightEnd = min(rightStart+l.wideRamp-1, l.w-1)
	}
	s.LockRegion(leftStart, y0, leftEnd-leftStart+1, y1-y0+1, false)
	s.LockRegion(rightStart, y0, rightEnd-rightStart+1, y1-y0+1, false)
	s.LockRegion(x0, y0, x1-x0+1, 1, false)
	s.LockRegion(x0, y1, x1-x0+1, 1, false)

	for x := x0; x <= x1; x++ {
		l.restoreCell(s, x, y0)
		if y1 != y0 {
			l.restoreCell(s, x, y1)
		}
	}
	for y := y0 + 1; y < y1; y++ {
		for x := leftStart; x <= leftEnd; x++ {
			l.restoreCell(s, x, y)
		}
		if rightStart > leftEnd {
			for x := rightStart; x <= rightEnd; x++ {
				l.restoreCell(s, x, y)
			}
		} else {
			for x := leftEnd + 1; x <= rightEnd; x++ {
				l.restoreCell(s, x, y)
			}
		}
	}
}

// presentSelectionDelta updates only the box-zoom marquee borders against the
// cached fractal layer (O(perimeter) cell writes instead of O(W*H)). Returns
// false if the layer is unavailable and a full blit/draw is needed.
func presentSelectionDelta(s tcell.Screen, layer *fractalLayer, chrome ChromeState) bool {
	if layer == nil || !layer.valid || chrome.ShowHelp || chrome.ShowBookmarks {
		return false
	}
	sw, sh := s.Size()
	if sw != layer.w || sh != layer.h || len(layer.cells) != sw*sh {
		return false
	}
	layer.restoreSelectionBorder(s, layer.lastSel)
	if chrome.Selection.Active {
		drawSelectionBox(s, chrome.Selection, layer.wideRamp)
	}
	if chrome.Status != "" {
		drawStatusPill(s, chrome.Status, layer.wideRamp)
	} else if chrome.HUD != "" {
		drawStatusPill(s, chrome.HUD, layer.wideRamp)
	}
	layer.lastSel = chrome.Selection
	s.Show()
	return true
}

func (l *fractalLayer) blit(s tcell.Screen) bool {
	sw, sh := s.Size()
	if !l.valid || sw != l.w || sh != l.h || len(l.cells) != sw*sh {
		return false
	}
	s.LockRegion(0, 0, sw, sh, false)
	for y := range sh {
		row := y * sw
		for x := range sw {
			c := l.cells[row+x]
			s.Put(x, y, c.ch, c.st)
			if c.lock {
				s.LockRegion(x, y, 1, 1, true)
			}
		}
	}
	return true
}

type cellSink interface {
	Size() (int, int)
	Put(x, y int, ch string, st tcell.Style) (string, int)
	LockRegion(x, y, w, h int, lock bool)
}

type captureSink struct {
	s     tcell.Screen
	layer *fractalLayer
}

func (c captureSink) Size() (int, int) {
	return c.s.Size()
}

func (c captureSink) Put(x, y int, ch string, st tcell.Style) (string, int) {
	rem, pw := c.s.Put(x, y, ch, st)
	c.layer.set(x, y, ch, st, false)
	return rem, pw
}

func (c captureSink) LockRegion(x, y, w, h int, lock bool) {
	c.s.LockRegion(x, y, w, h, lock)
	if lock {
		for dy := range h {
			for dx := range w {
				c.layer.setLock(x+dx, y+dy, true)
			}
		}
	}
}

func drawOverlays(s tcell.Screen, chrome ChromeState, wideRamp int, includeSelection bool) {
	if includeSelection && chrome.Selection.Active {
		drawSelectionBox(s, chrome.Selection, wideRamp)
	}
	if chrome.Status != "" {
		drawStatusPill(s, chrome.Status, wideRamp)
	} else if chrome.HUD != "" {
		drawStatusPill(s, chrome.HUD, wideRamp)
	}
	if chrome.ShowBookmarks {
		drawBookmarksOverlay(s, chrome.BookmarkIdx, wideRamp)
	}
	if chrome.ShowHelp {
		drawHelpOverlay(s, wideRamp)
	}
}

// PresentOverlays draws fixed-position UI overlays (status/HUD, bookmarks, help)
// directly onto the existing screen buffer and flushes them immediately without
// re-evaluating the underlying fractal framebuffer.
func PresentOverlays(s tcell.Screen, overlay OverlayState) {
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	drawOverlays(s, overlay.ChromeState, overlay.ShadingState.wideRamp(), false)
	s.Show()
}

// PresentBuffer renders buf and any active UI overlays onto s using tcell/v3 Put APIs.
func PresentBuffer(s tcell.Screen, buf *fractal.FrameBuffer, overlay OverlayState) {
	wideRamp := renderFractalCells(s, buf, overlay.ShadingState)
	if wideRamp == 0 {
		return
	}
	drawOverlays(s, overlay.ChromeState, wideRamp, true)
	s.Show()
}

// renderFractalLayerCells writes buf's fractal pass onto both s and layer
// without compositing overlays or flushing s. Returns the active cell width
// (0 if nothing was drawn).
func renderFractalLayerCells(s tcell.Screen, layer *fractalLayer, buf *fractal.FrameBuffer, shading ShadingState) int {
	sw, sh := s.Size()
	if buf == nil || buf.W <= 0 || buf.H <= 0 || sw <= 0 || sh <= 0 {
		return 0
	}
	layer.resize(sw, sh)
	wideRamp := renderFractalCells(captureSink{s: s, layer: layer}, buf, shading)
	if wideRamp == 0 {
		return 0
	}
	layer.wideRamp = wideRamp
	layer.valid = true
	return wideRamp
}

// renderFractalLayerCellsDirty re-shades only the terminal cells overlapping
// set entries in dirtyBlocks (each representing a DirtyBlockSize x DirtyBlockSize
// subpixel tile). Falls back to a full render if the layer is invalid or the
// framebuffer dimensions do not match the active glyph subpixel grid.
func renderFractalLayerCellsDirty(s tcell.Screen, layer *fractalLayer, buf *fractal.FrameBuffer, shading ShadingState, dirtyBlocks []bool, dirtyW, dirtyH int) int {
	sw, sh := s.Size()
	if buf == nil || buf.W <= 0 || buf.H <= 0 || sw <= 0 || sh <= 0 {
		return 0
	}
	sx, sy := shading.GlyphMode.SubpixelScale()
	if !layer.valid || layer.w != sw || layer.h != sh ||
		buf.W != sw*sx || buf.H != sh*sy ||
		shading.ColorMode != palette.ModeTrueColor || shading.GlyphMode.IsRamp() ||
		len(dirtyBlocks) != dirtyW*dirtyH {
		return renderFractalLayerCells(s, layer, buf, shading)
	}
	return renderFractalCellsDirty(captureSink{s: s, layer: layer}, buf, shading, dirtyBlocks, dirtyW, dirtyH)
}

func renderFractalCellsDirty(s cellSink, buf *fractal.FrameBuffer, shading ShadingState, dirtyBlocks []bool, dirtyW, dirtyH int) int {
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return 0
	}
	sx, sy := shading.GlyphMode.SubpixelScale()

	const (
		lowerHalfBlock = "▄"
		upperHalfBlock = "▀"
	)
	st := tcell.StyleDefault
	pal := palette.At(shading.PaletteIdx)
	userScale := shading.ColorScale
	if shading.AutoColorScale > 0 {
		userScale *= shading.AutoColorScale
	}
	effScale := palette.EffectiveColorScale(buf.VP.SpanX, buf.VP.SpanY, userScale)

	sampleAt := func(bx, by int) color.Color {
		return pixelColor(buf, by*buf.W+bx, bx, by, 0, 0, 0, 0, pal, shading, effScale)
	}

	for by := range dirtyH {
		dRow := by * dirtyW
		py0 := by * fractal.DirtyBlockSize
		py1 := min(py0+fractal.DirtyBlockSize, buf.H)
		cy0 := py0 / sy
		cy1 := min((py1-1)/sy, sh-1)
		for bx := range dirtyW {
			if !dirtyBlocks[dRow+bx] {
				continue
			}
			px0 := bx * fractal.DirtyBlockSize
			px1 := min(px0+fractal.DirtyBlockSize, buf.W)
			cx0 := px0 / sx
			cx1 := min((px1-1)/sx, sw-1)

			switch shading.GlyphMode {
			case palette.GlyphBraille:
				for row := cy0; row <= cy1; row++ {
					y0, y1, y2, y3 := row*4, row*4+1, row*4+2, row*4+3
					for x := cx0; x <= cx1; x++ {
						x0, x1 := x*2, x*2+1
						cs := [8]color.Color{
							sampleAt(x0, y0), sampleAt(x1, y0),
							sampleAt(x0, y1), sampleAt(x1, y1),
							sampleAt(x0, y2), sampleAt(x1, y2),
							sampleAt(x0, y3), sampleAt(x1, y3),
						}
						ch, bg, fg := palette.BrailleBlockCellBG(cs, shading.Background)
						s.Put(x, row, ch, st.Background(bg).Foreground(fg))
					}
				}
			case palette.GlyphQuad:
				for row := cy0; row <= cy1; row++ {
					topY, botY := row*2, row*2+1
					for x := cx0; x <= cx1; x++ {
						leftX, rightX := x*2, x*2+1
						ul := sampleAt(leftX, topY)
						ur := sampleAt(rightX, topY)
						ll := sampleAt(leftX, botY)
						lr := sampleAt(rightX, botY)
						ch, bg, fg := palette.QuadrantBlockCellBG(ul, ur, ll, lr, shading.Background)
						s.Put(x, row, ch, st.Background(bg).Foreground(fg))
					}
				}
			default:
				for row := cy0; row <= cy1; row++ {
					topY, botY := row*2, row*2+1
					for x := cx0; x <= cx1; x++ {
						bg := sampleAt(x, topY)
						fg := sampleAt(x, botY)
						if bg == color.Default && fg == color.Default {
							s.Put(x, row, " ", st.Background(color.Default).Foreground(color.Default))
						} else if fg == color.Default {
							s.Put(x, row, upperHalfBlock, st.Background(color.Default).Foreground(bg))
						} else {
							s.Put(x, row, lowerHalfBlock, st.Background(bg).Foreground(fg))
						}
					}
				}
			}
		}
	}
	return 1
}

// renderFractalLayer renders buf's fractal pass onto both s and layer, then
// composites active overlays and flushes s.
func renderFractalLayer(s tcell.Screen, layer *fractalLayer, buf *fractal.FrameBuffer, overlay OverlayState) {
	wideRamp := renderFractalLayerCells(s, layer, buf, overlay.ShadingState)
	if wideRamp == 0 {
		return
	}
	layer.lastSel = overlay.Selection
	drawOverlays(s, overlay.ChromeState, wideRamp, true)
	s.Show()
}

// renderFractalCells writes the fractal pass of buf onto s and returns the
// active cell width (0 if nothing was drawn).
func renderFractalCells(s cellSink, buf *fractal.FrameBuffer, shading ShadingState) int {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return 0
	}
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return 0
	}
	// Clear any cell locks left over from a previous wide-glyph frame.
	s.LockRegion(0, 0, sw, sh, false)

	const (
		lowerHalfBlock = "▄" // U+2584 Lower half block
		upperHalfBlock = "▀" // U+2580 Upper half block
	)
	st := tcell.StyleDefault
	pal := palette.At(shading.PaletteIdx)
	userScale := shading.ColorScale
	if shading.AutoColorScale > 0 {
		userScale *= shading.AutoColorScale
	}
	effScale := palette.EffectiveColorScale(buf.VP.SpanX, buf.VP.SpanY, userScale)

	var offX, offY int
	if shading.ColorMode != palette.ModeTrueColor && shading.DitherMode == palette.DitherBayer {
		offX, offY = worldBayerOffset(buf.VP, buf.W, buf.H)
	}
	var monoLo, monoHi float64
	if shading.ColorMode == palette.ModeMono && !shading.GlyphMode.IsRamp() && shading.DitherMode == palette.DitherBayer {
		monoLo, monoHi, _ = buf.LogEscapeRange()
	}

	putStyled := func(x, row int, ch string, bg, fg color.Color) {
		if shading.ColorMode == palette.ModeMono {
			s.Put(x, row, ch, st)
			return
		}
		s.Put(x, row, ch, st.Background(bg).Foreground(fg))
	}

	sampleAt := func(bx, by int) color.Color {
		return pixelColor(buf, by*buf.W+bx, bx, by, offX, offY, monoLo, monoHi, pal, shading, effScale)
	}

	wideRamp := 1
	switch {
	case shading.GlyphMode.IsRamp():
		ramp := palette.DefaultASCIIRamp
		cellWidth := 1
		switch shading.GlyphMode {
		case palette.GlyphASCIIFine:
			ramp = palette.DefaultASCIIFineRamp
		case palette.GlyphCustom:
			if shading.CustomGlyphs != "" {
				ramp, cellWidth = palette.SplitRamp(shading.CustomGlyphs)
			}
		}
		wideRamp = cellWidth
		rampLo, rampHi, _ := buf.LogEscapeRange()
		const fineDimBG = 0.20
		putRampCell := func(x, row int, ch string, cellSt tcell.Style) {
			_, putW := s.Put(x, row, ch, cellSt)
			gw := palette.GlyphWidth(ch)
			if putW > 0 && putW < gw {
				// Work around tcell/displaywidth reporting width 1 for wide
				// emoji (such as text-default bases with skin-tone modifiers
				// like ✌🏼): clear and lock the continuation cells so tcell
				// skips drawing them and emits an explicit cursor move for
				// the following cell instead of shifting the rest of the row.
				for dx := putW; dx < gw && x+dx < sw; dx++ {
					s.Put(x+dx, row, " ", cellSt)
					s.LockRegion(x+dx, row, 1, 1, true)
				}
			}
			if cellWidth > 1 {
				for dx := gw; dx < cellWidth && x+dx < sw; dx++ {
					s.Put(x+dx, row, " ", cellSt)
				}
			}
		}
		for row := range sh {
			sy := (row * buf.H) / sh
			rowOff := sy * buf.W
			for x := 0; x < sw; x += cellWidth {
				if cellWidth > 1 && x+cellWidth > sw {
					for tx := x; tx < sw; tx++ {
						s.Put(tx, row, " ", st)
					}
					break
				}
				sx := (x * buf.W) / sw
				i := rowOff + sx
				v := buf.Vals[i]
				if buf.States[i] == fractal.PixelEmpty {
					v = -1
				}
				ch := palette.RampGlyphRange(v, buf.MaxIter, rampLo, rampHi, ramp, shading.Invert)
				if shading.ColorMode == palette.ModeMono {
					putRampCell(x, row, ch, st)
					continue
				}
				isIndexed := shading.ColorMode == palette.Mode256 || shading.ColorMode == palette.Mode16
				if isIndexed && shading.DitherMode == palette.DitherMix {
					if v < 0 {
						inBG := color.Default
						if shading.Invert {
							inBG = color.White
						}
						putRampCell(x, row, " ", st.Background(inBG))
						continue
					}
					bg, fg, frac := pal.PairForSmooth(v, shading.ColorMode, effScale)
					if shading.Invert {
						bg, fg = fg, bg
						frac = 1.0 - frac
					}
					mixIdx := min(int(math.Round(frac*float64(len(ramp)-1))), len(ramp)-1)
					mixCh := ramp[mixIdx]
					putRampCell(x, row, mixCh, st.Background(bg).Foreground(fg))
					continue
				}
				isFineTrueColor := shading.GlyphMode == palette.GlyphASCIIFine && shading.ColorMode == palette.ModeTrueColor
				isDimBG := isFineTrueColor || (shading.GlyphMode == palette.GlyphCustom && cellWidth > 1 && shading.ColorMode == palette.ModeTrueColor)
				if ch == " " && !isDimBG {
					putRampCell(x, row, ch, st)
					continue
				}
				fg := pixelColor(buf, i, sx, sy, offX, offY, monoLo, monoHi, pal, shading, effScale)
				bg := color.Default
				if v < 0 {
					// Interior non-space glyphs use the terminal's default
					// foreground on its default background so they stay
					// readable on both dark and light themes.
					fg = color.Default
				} else if fg == color.Default {
					// Edge-shaded indexed pixels fade to the terminal background;
					// never draw a dense glyph in SGR 39 default foreground, which
					// leaves bright white fringes around the boundary.
					putRampCell(x, row, " ", st)
					continue
				} else if isDimBG {
					r, g, b := fg.RGB()
					bg = color.NewRGBColor(
						int32(math.Round(float64(shading.Background.R)+float64(r-shading.Background.R)*fineDimBG)),
						int32(math.Round(float64(shading.Background.G)+float64(g-shading.Background.G)*fineDimBG)),
						int32(math.Round(float64(shading.Background.B)+float64(b-shading.Background.B)*fineDimBG)),
					)
				}
				if ch == " " {
					putRampCell(x, row, ch, st.Background(bg))
					continue
				}
				putRampCell(x, row, ch, st.Background(bg).Foreground(fg))
			}
		}
	case shading.GlyphMode == palette.GlyphBraille:
		subW, subH := sw*2, sh*4
		dotBits := [8]rune{0x01, 0x08, 0x02, 0x10, 0x04, 0x20, 0x40, 0x80}
		for row := range sh {
			y0 := ((row*4 + 0) * buf.H) / subH
			y1 := ((row*4 + 1) * buf.H) / subH
			y2 := ((row*4 + 2) * buf.H) / subH
			y3 := ((row*4 + 3) * buf.H) / subH
			for x := range sw {
				x0 := ((x*2 + 0) * buf.W) / subW
				x1 := ((x*2 + 1) * buf.W) / subW
				cs := [8]color.Color{
					sampleAt(x0, y0), sampleAt(x1, y0),
					sampleAt(x0, y1), sampleAt(x1, y1),
					sampleAt(x0, y2), sampleAt(x1, y2),
					sampleAt(x0, y3), sampleAt(x1, y3),
				}
				if shading.ColorMode != palette.ModeTrueColor {
					var mask rune
					fg := color.Default
					bestCount := 0
					for k, c := range cs {
						if shading.ColorMode == palette.ModeMono {
							if c == color.White {
								mask |= dotBits[k]
							}
							continue
						}
						if c == color.Default {
							continue
						}
						mask |= dotBits[k]
						count := 0
						for _, other := range cs {
							if other == c {
								count++
							}
						}
						if count > bestCount {
							bestCount = count
							fg = c
						}
					}
					ch := " "
					if mask != 0 {
						ch = string(0x2800 | mask)
					}
					putStyled(x, row, ch, color.Default, fg)
					continue
				}
				ch, bg, fg := palette.BrailleBlockCellBG(cs, shading.Background)
				putStyled(x, row, ch, bg, fg)
			}
		}
	case shading.GlyphMode.IsQuadrant():
		subW, subH := sw*2, sh*2
		for row := range sh {
			topY := ((row*2 + 0) * buf.H) / subH
			botY := ((row*2 + 1) * buf.H) / subH
			for x := range sw {
				leftX := ((x*2 + 0) * buf.W) / subW
				rightX := ((x*2 + 1) * buf.W) / subW
				ul := sampleAt(leftX, topY)
				ur := sampleAt(rightX, topY)
				ll := sampleAt(leftX, botY)
				lr := sampleAt(rightX, botY)
				if shading.ColorMode == palette.ModeMono {
					mask := 0
					if ul == color.White {
						mask |= 1 << 0
					}
					if ur == color.White {
						mask |= 1 << 1
					}
					if ll == color.White {
						mask |= 1 << 2
					}
					if lr == color.White {
						mask |= 1 << 3
					}
					s.Put(x, row, palette.QuadrantGlyph(mask), st)
					continue
				}
				ch, bg, fg := palette.QuadrantBlockCellBG(ul, ur, ll, lr, shading.Background)
				putStyled(x, row, ch, bg, fg)
			}
		}
	default:
		// Standard 1x2 lower half-blocks.
		subH := sh * 2
		for row := range sh {
			topY := ((row*2 + 0) * buf.H) / subH
			botY := ((row*2 + 1) * buf.H) / subH
			for x := range sw {
				bx := (x * buf.W) / sw
				bg := sampleAt(bx, topY)
				fg := sampleAt(bx, botY)
				if shading.ColorMode == palette.ModeMono {
					topOn := bg == color.White
					botOn := fg == color.White
					ch := " "
					switch {
					case topOn && botOn:
						ch = "█"
					case topOn:
						ch = "▀"
					case botOn:
						ch = "▄"
					}
					s.Put(x, row, ch, st)
					continue
				}
				if bg == color.Default && fg == color.Default {
					putStyled(x, row, " ", color.Default, color.Default)
				} else if fg == color.Default {
					// Keep color.Default in the bg slot (SGR 49) by flipping to an upper half-block.
					putStyled(x, row, upperHalfBlock, color.Default, bg)
				} else {
					putStyled(x, row, lowerHalfBlock, bg, fg)
				}
			}
		}
	}

	return wideRamp
}

// clearWideEdges unlocks and blanks every column of any wide (cellWidth > 1)
// glyph cell touched by the left edge x0 or right edge x1 across rows y0..y1
// so terminals never paint a wide emoji over a border or leave stray half-cells.
func clearWideEdges(s tcell.Screen, x0, x1, y0, y1, sw, cellWidth int) {
	if cellWidth <= 1 || sw <= 0 {
		return
	}
	blank := tcell.StyleDefault
	for _, edge := range []int{x0, x1} {
		start := max((edge/cellWidth)*cellWidth, 0)
		end := min(start+cellWidth-1, sw-1)
		s.LockRegion(start, y0, end-start+1, y1-y0+1, false)
		for x := start; x <= end; x++ {
			for y := y0; y <= y1; y++ {
				s.Put(x, y, " ", blank)
			}
		}
	}
}

func drawSelectionBox(s tcell.Screen, sel SelectionBox, cellWidth int) {
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	x0, x1 := sel.X0, sel.X1
	y0, y1 := sel.Y0, sel.Y1
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	x0 = max(x0, 0)
	y0 = max(y0, 0)
	x1 = min(x1, sw-1)
	y1 = min(y1, sh-1)
	if x0 > x1 || y0 > y1 {
		return
	}

	clearWideEdges(s, x0, x1, y0, y1, sw, cellWidth)
	s.LockRegion(x0, y0, x1-x0+1, 1, false)
	s.LockRegion(x0, y1, x1-x0+1, 1, false)
	st := tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true)
	if x0 == x1 && y0 == y1 {
		s.Put(x0, y0, string(tcell.RunePlus), st)
		return
	}
	for x := x0 + 1; x < x1; x++ {
		s.Put(x, y0, string(tcell.RuneHLine), st)
		s.Put(x, y1, string(tcell.RuneHLine), st)
	}
	for y := y0 + 1; y < y1; y++ {
		s.Put(x0, y, string(tcell.RuneVLine), st)
		s.Put(x1, y, string(tcell.RuneVLine), st)
	}
	s.Put(x0, y0, string(tcell.RuneULCorner), st)
	s.Put(x1, y0, string(tcell.RuneURCorner), st)
	s.Put(x0, y1, string(tcell.RuneLLCorner), st)
	s.Put(x1, y1, string(tcell.RuneLRCorner), st)
}

func drawStatusPill(s tcell.Screen, msg string, cellWidth int) {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return
	}
	pill := " " + msg + " "
	pillW := 0
	for _, g := range func() []string { gs, _ := palette.SplitRamp(pill); return gs }() {
		pillW += palette.GlyphWidth(g)
	}
	endX := min(max(pillW-1, 0), sw-1)
	s.LockRegion(0, sh-1, endX+1, 1, false)
	clearWideEdges(s, 0, endX, sh-1, sh-1, sw, cellWidth)
	st := tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true)
	putClipped(s, 0, sh-1, sw, pill, st)
}

func drawBox(s tcell.Screen, x0, y0, w, h int, borderStyle, fillStyle tcell.Style) {
	s.LockRegion(x0, y0, w, h, false)
	for row := range h {
		y := y0 + row
		for col := range w {
			x := x0 + col
			ch := " "
			st := fillStyle
			switch {
			case row == 0 && col == 0:
				ch, st = string(tcell.RuneULCorner), borderStyle
			case row == 0 && col == w-1:
				ch, st = string(tcell.RuneURCorner), borderStyle
			case row == h-1 && col == 0:
				ch, st = string(tcell.RuneLLCorner), borderStyle
			case row == h-1 && col == w-1:
				ch, st = string(tcell.RuneLRCorner), borderStyle
			case row == 0 || row == h-1:
				ch, st = string(tcell.RuneHLine), borderStyle
			case col == 0 || col == w-1:
				ch, st = string(tcell.RuneVLine), borderStyle
			}
			s.Put(x, y, ch, st)
		}
	}
}

func putClipped(s tcell.Screen, x, y, maxX int, text string, st tcell.Style) {
	col := x
	for text != "" && col < maxX {
		var width int
		text, width = s.Put(col, y, text, st)
		if width <= 0 {
			break
		}
		col += width
	}
}

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "Pan", desc: "Arrows (Shift: faster)"},
	{key: "Zoom in/out", desc: "+ / -"},
	{key: "Palette", desc: "c / C (cycle)  , / . (density)"},
	{key: "Dither", desc: "d / D (none / bayer / mix on ramps)"},
	{key: "Glyphs", desc: "g / G (half / quad / braille / ascii*)"},
	{key: "Color mode", desc: "m / M (mono / 16 / 256 / truecolor)"},
	{key: "Invert", desc: "i / I (flip interior or cell polarity)"},
	{key: "Iterations", desc: "n / N (2x / half; auto on reset)"},
	{key: "Char aspect", desc: "[ / ] (tweak cell W:H ratio)"},
	{key: "Bookmarks", desc: "b (menu)  0-9 (jump; 0=overview)"},
	{key: "Coords HUD", desc: "Space (toggle coords & zoom bar)"},
	{key: "---", desc: ""},
	{key: "Left click", desc: "Center & zoom in (2x)"},
	{key: "Right click", desc: "Zoom out at cursor (2x)"},
	{key: "Left drag", desc: "Pan smoothly"},
	{key: "Box zoom", desc: "Right drag or Alt/Ctrl+Left drag"},
	{key: "Wheel", desc: "Zoom (Alt: density, Alt+mid: auto)"},
	{key: "---", desc: ""},
	{key: "Help", desc: "? / h (toggle)"},
	{key: "Quit", desc: "q / Ctrl+C / Esc"},
}

func drawHelpOverlay(s tcell.Screen, cellWidth int) {
	sw, sh := s.Size()
	if sw < 20 || sh < 8 {
		return
	}

	const (
		title  = " fractty Help "
		footer = "Press ?, h, Esc, or Backspace to close"
		boxW   = 54
	)
	boxH := len(helpEntries) + 4 // top border + entries + blank/footer + bottom border

	w := min(sw, boxW)
	h := min(sh, boxH)
	x0 := (sw - w) / 2
	y0 := (sh - h) / 2

	bgColor := color.Black
	borderStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Aqua)
	titleStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	keyStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	descStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.White)
	sepStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Teal)
	footerStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Silver)

	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, borderStyle, descStyle)

	// Centered title on top border.
	titleRunes := []rune(title)
	if len(titleRunes) < w-2 {
		tx := x0 + (w-len(titleRunes))/2
		putClipped(s, tx, y0, x0+w-1, title, titleStyle)
	}

	// Entries.
	innerW := w - 4
	for i, entry := range helpEntries {
		y := y0 + 1 + i
		if y >= y0+h-2 {
			break
		}
		if entry.key == "---" {
			for col := range innerW {
				s.Put(x0+2+col, y, string(tcell.RuneHLine), sepStyle)
			}
			continue
		}
		putClipped(s, x0+2, y, x0+w-1, entry.key, keyStyle)
		putClipped(s, x0+16, y, x0+w-1, entry.desc, descStyle)
	}

	// Centered footer above bottom border.
	footerY := y0 + h - 2
	if footerY > y0 {
		footerRunes := []rune(footer)
		fx := max(x0+(w-len(footerRunes))/2, x0+1)
		putClipped(s, fx, footerY, x0+w-1, footer, footerStyle)
	}
}

func drawBookmarksOverlay(s tcell.Screen, selectedIdx int, cellWidth int) {
	sw, sh := s.Size()
	if sw < 24 || sh < 7 {
		return
	}

	const (
		title = " Bookmarks "
		boxW  = 46
	)
	bookmarks := config.BuiltinBookmarks
	footer := fmt.Sprintf("↑/↓ Enter: go  0-%d: jump  b/Esc: close", min(len(bookmarks)-1, 9))
	boxH := len(bookmarks) + 4 // top border + entries + footer + bottom border

	x0 := 1
	if sw < boxW+2 {
		x0 = 0
	}
	y0 := 1
	if sh < boxH+2 {
		y0 = 0
	}
	w := min(sw-x0, boxW)
	h := min(sh-y0, boxH)
	if w < 16 || h < 5 {
		return
	}

	bgColor := color.Black
	selBg := color.Yellow
	borderStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Aqua)
	titleStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	numStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow)
	nameStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.White).Bold(true)
	descStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Silver)
	selNumStyle := tcell.StyleDefault.Background(selBg).Foreground(color.Black).Bold(true)
	selNameStyle := tcell.StyleDefault.Background(selBg).Foreground(color.Black).Bold(true)
	selDescStyle := tcell.StyleDefault.Background(selBg).Foreground(color.Black)
	footerStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Silver)

	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, borderStyle, descStyle)

	if len([]rune(title)) < w-2 {
		putClipped(s, x0+2, y0, x0+w-1, title, titleStyle)
	}

	for i, bm := range bookmarks {
		y := y0 + 1 + i
		if y >= y0+h-2 {
			break
		}
		selected := i == selectedIdx
		ns, nms, ds := numStyle, nameStyle, descStyle
		prefix := "  "
		if selected {
			ns, nms, ds = selNumStyle, selNameStyle, selDescStyle
			prefix = "▸ "
			for col := x0 + 1; col < x0+w-1; col++ {
				s.Put(col, y, " ", ds)
			}
		}
		putClipped(s, x0+1, y, x0+w-1, fmt.Sprintf("%s%d ", prefix, i), ns)
		putClipped(s, x0+5, y, x0+w-1, fmt.Sprintf("%-13s", bm.Name), nms)
		putClipped(s, x0+19, y, x0+w-1, bm.Desc, ds)
	}

	footerY := y0 + h - 2
	if footerY > y0 {
		putClipped(s, x0+2, footerY, x0+w-1, footer, footerStyle)
	}
}
