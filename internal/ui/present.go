// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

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
func usesQuincunxSS(mode palette.ColorMode, palIdx int, gm palette.GlyphMode) bool {
	return mode == palette.ModeTrueColor && !palette.At(palIdx).IsDiscrete() &&
		(gm == palette.GlyphHalf || gm == palette.GlyphQuad || gm == palette.GlyphMosaic)
}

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
	if w <= 0 || h <= 0 || vp.Angle != 0 {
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

func applyCellAttr(st tcell.Style, attr palette.CellAttr) tcell.Style {
	if attr&palette.AttrDim != 0 {
		st = st.Dim(true)
	}
	if attr&palette.AttrBold != 0 {
		st = st.Bold(true)
	}
	return st
}

// monoSubpixelT returns the normalized [0, 1] escape brightness for subpixel i
// in monochrome mode, using precomputed (lo, invSpan) to avoid per-subpixel
// floating-point divisions.
func monoSubpixelT(buf *fractal.FrameBuffer, i int, lo, invSpan float64, invert bool) float64 {
	var t float64
	if buf.States[i] != fractal.PixelEmpty && buf.Vals[i] >= 0 {
		lv := math.Log2(float64(buf.Vals[i]) + 1.0)
		t = (lv - lo) * invSpan
		t = min(max(t, 0.0), 1.0)
	}
	if invert {
		t = 1.0 - t
	}
	return t
}

func monoRangeScale(buf *fractal.FrameBuffer, lo, hi float64) (float64, float64) {
	if hi > lo {
		return lo, 1.0 / (hi - lo)
	}
	return 0.0, 1.0 / math.Log2(float64(max(buf.MaxIter, 2))+1.0)
}

// monoPixelOn decides whether a monochrome subpixel at (x, y) is lit.
// With DitherBayer, escaped pixels are normalized against the frame's
// [lo, hi] log2(smooth+1) range and compared against the world-anchored 8x8
// Bayer matrix so deep zooms with no visible interior still render full detail.
// With DitherNone, it falls back to a crisp binary escaped-vs-interior mask.
func monoPixelOn(buf *fractal.FrameBuffer, i, x, y, offX, offY int, lo, hi float64, shading ShadingState) bool {
	if shading.DitherMode == palette.DitherBayer {
		mLo, mInv := monoRangeScale(buf, lo, hi)
		return monoSubpixelT(buf, i, mLo, mInv, shading.Invert) > palette.BayerThreshold(x+offX, y+offY)
	}
	on := buf.States[i] != fractal.PixelEmpty && buf.Vals[i] >= 0
	if shading.Invert {
		on = !on
	}
	return on
}

// pixelColor returns the display color for subpixel (x, y) at linear index i.
// Truecolor always routes through bufferPixelColor so Quincunx edge
// anti-aliasing is preserved regardless of DitherMode; indexed and monochrome
// modes apply 8x8 world-anchored Bayer dithering when DitherBayer is active.
func pixelColor(buf *fractal.FrameBuffer, i, x, y, offX, offY int, monoLo, monoHi float64, pal palette.Palette, shading ShadingState, scale float64) color.Color {
	if shading.ColorMode == palette.ModeMono {
		if monoPixelOn(buf, i, x, y, offX, offY, monoLo, monoHi, shading) {
			return color.White
		}
		return color.Black
	}
	invertBlock := shading.Invert && !shading.GlyphMode.IsRamp()
	invBG := palette.RGB{
		R: 255 - shading.Background.R,
		G: 255 - shading.Background.G,
		B: 255 - shading.Background.B,
	}
	effShading := shading
	if invertBlock && shading.GlyphMode != palette.GlyphBraille {
		effShading.Background = invBG
	}
	noEdgeDropout := shading.GlyphMode.IsRamp() || shading.GlyphMode == palette.GlyphBraille
	var c color.Color
	switch {
	case pal.IsMonotonic():
		v := buf.Vals[i]
		if buf.States[i] == fractal.PixelEmpty {
			v = -1
		}
		shade := palette.EdgeShade(buf.Dists[i])
		if noEdgeDropout {
			shade = 1.0
		}
		scheme := shading.ColorScheme
		if invertBlock {
			scheme = flippedScheme(scheme)
		}
		return pal.ColorForSmoothMonotonic(v, shade, x+offX, y+offY, monoLo, monoHi, shading.DitherMode == palette.DitherBayer, shading.ColorMode, scheme)
	case shading.ColorMode == palette.ModeTrueColor && pal.IsDiscrete():
		if buf.States[i] == fractal.PixelEmpty {
			c = pal.InteriorColor(shading.ColorMode, shading.ColorScheme)
		} else if shading.DitherMode == palette.DitherBayer {
			shade := palette.EdgeShade(buf.Dists[i])
			if noEdgeDropout {
				shade = 1.0
			}
			c = pal.ColorForSmoothBayerScheme(buf.Vals[i], shade, x+offX, y+offY, shading.ColorMode, scale, effShading.Background, shading.ColorScheme)
		} else {
			c = pal.ColorForSmoothDiscreteScheme(buf.Vals[i], scale, shading.ColorScheme)
		}
	case shading.ColorMode == palette.ModeTrueColor:
		c = bufferPixelColor(buf, i, x, y, pal, effShading, scale)
	case buf.States[i] == fractal.PixelEmpty:
		c = pal.InteriorColor(shading.ColorMode, shading.ColorScheme)
	case shading.DitherMode == palette.DitherBayer:
		shade := palette.EdgeShade(buf.Dists[i])
		if noEdgeDropout {
			shade = 1.0
		}
		c = pal.ColorForSmoothBayerScheme(buf.Vals[i], shade, x+offX, y+offY, shading.ColorMode, scale, effShading.Background, shading.ColorScheme)
	default:
		c = shadedPixelColor(buf.Vals[i], buf.Dists[i], buf.States[i], pal, shading.ColorMode, scale, effShading.Background)
	}
	if invertBlock && c == color.Default {
		return invertedInteriorColor(shading.ColorMode, shading.ColorScheme, invBG)
	}
	return c
}

func flippedScheme(s palette.ColorScheme) palette.ColorScheme {
	if s == palette.SchemeLight {
		return palette.SchemeDark
	}
	return palette.SchemeLight
}

// invertedInteriorColor returns the contrasting interior/edge fill color used
// when Invert is active in non-ramp color modes, keeping escaped palette hues
// intact while flipping figure-ground polarity.
func invertedInteriorColor(mode palette.ColorMode, scheme palette.ColorScheme, invBG palette.RGB) color.Color {
	switch mode {
	case palette.ModeTrueColor:
		return color.NewRGBColor(invBG.R, invBG.G, invBG.B)
	case palette.Mode256:
		if scheme == palette.SchemeLight {
			return color.PaletteColor(16)
		}
		return color.PaletteColor(231)
	default:
		if scheme == palette.SchemeLight {
			return color.Black
		}
		return color.White
	}
}

func (s ShadingState) wideRamp() int {
	if s.GlyphMode == palette.GlyphCustom && s.CustomGlyphs != "" {
		_, wideRamp := palette.SplitRamp(s.CustomGlyphs)
		return wideRamp
	}
	return 1
}

// supportsGlow reports whether the active color and glyph mode support subtle
// tinted cell backgrounds (256-color and truecolor ramps and Braille, excluding
// indexed/discrete shade blocks which already fill bg with palette stops).
func (s ShadingState) supportsGlow() bool {
	if s.ColorMode != palette.Mode256 && s.ColorMode != palette.ModeTrueColor {
		return false
	}
	if s.GlyphMode == palette.GlyphShade && (s.ColorMode == palette.Mode256 || palette.At(s.PaletteIdx).IsDiscrete()) {
		return false
	}
	return s.GlyphMode == palette.GlyphBraille || s.GlyphMode.IsRamp()
}

// effectiveGlow resolves GlowAuto/GlowOn/GlowOff for the active mode.
func (s ShadingState) effectiveGlow(cellWidth int) bool {
	if !s.supportsGlow() {
		return false
	}
	switch s.GlowMode {
	case palette.GlowOn:
		return true
	case palette.GlowOff:
		return false
	default:
		return s.ColorMode == palette.ModeTrueColor &&
			(s.GlyphMode == palette.GlyphASCIIFine ||
				s.GlyphMode == palette.GlyphBraille ||
				(s.GlyphMode == palette.GlyphCustom && cellWidth > 1))
	}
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
	w, h        int
	wideRamp    int
	colorMode   palette.ColorMode
	colorScheme palette.ColorScheme
	termBG      palette.RGB
	monoLo      float64
	monoHi      float64
	monoOffX    int
	monoOffY    int
	cells       []cachedCell
	valid       bool
	lastSel     SelectionBox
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
	s.LockRegion(leftStart, y0, rightEnd-leftStart+1, 1, false)
	s.LockRegion(leftStart, y1, rightEnd-leftStart+1, 1, false)

	for x := leftStart; x <= rightEnd; x++ {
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
	if layer == nil || !layer.valid || chrome.Overlay != OverlayNone {
		return false
	}
	sw, sh := s.Size()
	if sw != layer.w || sh != layer.h || len(layer.cells) != sw*sh {
		return false
	}
	layer.restoreSelectionBorder(s, layer.lastSel)
	if chrome.Selection.Active {
		drawSelectionBox(s, chrome.Selection, layer.wideRamp, layer.colorMode, layer.termBG)
	}
	if chrome.Status != "" {
		drawStatusPill(s, chrome.Status, layer.wideRamp, overlayThemeForMode(layer.colorMode, layer.colorScheme))
	} else if chrome.HUD != "" {
		drawStatusPill(s, chrome.HUD, layer.wideRamp, overlayThemeForMode(layer.colorMode, layer.colorScheme))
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

// PresentBuffer renders buf and any active UI overlays onto s using tcell/v3 Put APIs.
func PresentBuffer(s tcell.Screen, buf *fractal.FrameBuffer, overlay OverlayState) {
	wideRamp, _ := renderFractalCells(s, buf, overlay.ShadingState)
	if wideRamp == 0 {
		return
	}
	drawOverlays(s, overlay, wideRamp, true)
	s.Show()
}

type monoFrameCache struct {
	lo, hi     float64
	offX, offY int
}

func putMonoBrailleCell(s cellSink, buf *fractal.FrameBuffer, x, row, x0, x1, y0, y1, y2, y3, offX, offY int, mLo, mInv float64, invert bool) {
	coords := [8][2]int{
		{x0, y0}, {x1, y0},
		{x0, y1}, {x1, y1},
		{x0, y2}, {x1, y2},
		{x0, y3}, {x1, y3},
	}
	var ts [8]float64
	var sum float64
	for k, pt := range coords {
		t := monoSubpixelT(buf, pt[1]*buf.W+pt[0], mLo, mInv, invert)
		ts[k] = t
		sum += t
	}
	attr, scale := palette.MonoCellTier(sum * 0.125)
	var mask rune
	for k, pt := range coords {
		if ts[k]*scale > palette.BayerThreshold(pt[0]+offX, pt[1]+offY) {
			mask |= palette.BrailleDotBits[k]
		}
	}
	ch := palette.BrailleGlyph(int(mask))
	if ch == " " {
		attr = palette.AttrNone
	}
	s.Put(x, row, ch, applyCellAttr(tcell.StyleDefault, attr))
}

func putMonoQuadCell(s cellSink, buf *fractal.FrameBuffer, x, row, leftX, rightX, topY, botY, offX, offY int, mLo, mInv float64, invert bool) {
	coords := [4][2]int{
		{leftX, topY}, {rightX, topY},
		{leftX, botY}, {rightX, botY},
	}
	var ts [4]float64
	var sum float64
	for k, pt := range coords {
		t := monoSubpixelT(buf, pt[1]*buf.W+pt[0], mLo, mInv, invert)
		ts[k] = t
		sum += t
	}
	attr, scale := palette.MonoCellTier(sum * 0.25)
	mask := 0
	for k, pt := range coords {
		if ts[k]*scale > palette.BayerThreshold(pt[0]+offX, pt[1]+offY) {
			mask |= 1 << k
		}
	}
	ch := palette.QuadrantGlyph(mask)
	if ch == " " {
		attr = palette.AttrNone
	}
	s.Put(x, row, ch, applyCellAttr(tcell.StyleDefault, attr))
}

func putMonoHalfCell(s cellSink, buf *fractal.FrameBuffer, x, row, bx, topY, botY, offX, offY int, mLo, mInv float64, invert bool) {
	tTop := monoSubpixelT(buf, topY*buf.W+bx, mLo, mInv, invert)
	tBot := monoSubpixelT(buf, botY*buf.W+bx, mLo, mInv, invert)
	attr, scale := palette.MonoCellTier(0.5 * (tTop + tBot))
	topOn := tTop*scale > palette.BayerThreshold(bx+offX, topY+offY)
	botOn := tBot*scale > palette.BayerThreshold(bx+offX, botY+offY)
	ch := " "
	switch {
	case topOn && botOn:
		ch = "█"
	case topOn:
		ch = "▀"
	case botOn:
		ch = "▄"
	}
	if ch == " " {
		attr = palette.AttrNone
	}
	s.Put(x, row, ch, applyCellAttr(tcell.StyleDefault, attr))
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
	wideRamp, mc := renderFractalCells(captureSink{s: s, layer: layer}, buf, shading)
	if wideRamp == 0 {
		return 0
	}
	layer.wideRamp = wideRamp
	layer.colorMode = shading.ColorMode
	layer.colorScheme = shading.ColorScheme
	layer.termBG = shading.Background
	layer.monoLo, layer.monoHi = mc.lo, mc.hi
	layer.monoOffX, layer.monoOffY = mc.offX, mc.offY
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
	isTrueColor := shading.ColorMode == palette.ModeTrueColor && !palette.At(shading.PaletteIdx).IsDiscrete()
	isMono := shading.ColorMode == palette.ModeMono
	if !layer.valid || layer.w != sw || layer.h != sh ||
		buf.W != sw*sx || buf.H != sh*sy ||
		(!isTrueColor && !isMono) || shading.GlyphMode.IsRamp() ||
		len(dirtyBlocks) != dirtyW*dirtyH {
		return renderFractalLayerCells(s, layer, buf, shading)
	}
	needMonoRange := (isMono && shading.DitherMode == palette.DitherBayer) ||
		(shading.GlyphMode == palette.GlyphBraille && (isTrueColor || shading.DitherMode == palette.DitherBayer))
	if needMonoRange {
		lo, hi, _ := buf.LogEscapeRange()
		offX, offY := worldBayerOffset(buf.VP, buf.W, buf.H)
		if lo != layer.monoLo || hi != layer.monoHi || offX != layer.monoOffX || offY != layer.monoOffY {
			return renderFractalLayerCells(s, layer, buf, shading)
		}
	}
	return renderFractalCellsDirty(captureSink{s: s, layer: layer}, buf, shading, layer, dirtyBlocks, dirtyW, dirtyH)
}

func fineDimBGForMode(mode palette.ColorMode, scheme palette.ColorScheme) float64 {
	if mode == palette.Mode256 {
		// The xterm-256 6x6x6 color cube's first non-zero stop is 95 (~37%),
		// so a slightly stronger blend reaches colored dark/light cube entries
		// instead of collapsing to neutral grayscale.
		if scheme == palette.SchemeLight {
			return 0.20
		}
		return 0.35
	}
	if scheme == palette.SchemeLight {
		// A 20% sRGB step down from a light background is much larger
		// perceptually (gamma ~2.2) than 20% up from black; use a softer
		// tint on light themes so cells keep crisp glyph contrast.
		return 0.07
	}
	return 0.20
}

func putBrailleCell(
	s cellSink, buf *fractal.FrameBuffer,
	x, row, x0, x1, y0, y1, y2, y3, offX, offY int,
	mLo, mInv float64,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi, fineDimBG float64,
) {
	coords := [8][2]int{
		{x0, y0}, {x1, y0},
		{x0, y1}, {x1, y1},
		{x0, y2}, {x1, y2},
		{x0, y3}, {x1, y3},
	}
	useBayer := shading.ColorMode != palette.ModeMono || shading.DitherMode == palette.DitherBayer
	var mask rune
	var litColors [8]color.Color
	litCount := 0
	escapedCount := 0
	var esr, esg, esb int32
	for k, pt := range coords {
		idx := pt[1]*buf.W + pt[0]
		var on bool
		if useBayer {
			on = monoSubpixelT(buf, idx, mLo, mInv, shading.Invert) > palette.BayerThreshold(pt[0]+offX, pt[1]+offY)
		} else {
			on = buf.States[idx] != fractal.PixelEmpty && buf.Vals[idx] >= 0
			if shading.Invert {
				on = !on
			}
		}
		if !on {
			continue
		}
		mask |= palette.BrailleDotBits[k]
		if shading.ColorMode == palette.ModeMono {
			litCount++
			continue
		}
		c := pixelColor(buf, idx, pt[0], pt[1], offX, offY, monoLo, monoHi, pal, shading, scale)
		litColors[litCount] = c
		litCount++
		if buf.States[idx] != fractal.PixelEmpty && buf.Vals[idx] >= 0 {
			escapedCount++
			if shading.ColorMode == palette.ModeTrueColor {
				r, g, b := c.RGB()
				esr += r
				esg += g
				esb += b
			}
		}
	}
	if litCount == 0 {
		s.Put(x, row, " ", tcell.StyleDefault)
		return
	}
	ch := palette.BrailleGlyph(int(mask))
	if shading.ColorMode == palette.ModeMono {
		s.Put(x, row, ch, tcell.StyleDefault)
		return
	}
	var fg color.Color
	bg := color.Default
	useGlow := shading.effectiveGlow(1)
	if shading.ColorMode == palette.ModeTrueColor {
		var sr, sg, sb int32
		for i := range litCount {
			r, g, b := litColors[i].RGB()
			sr += r
			sg += g
			sb += b
		}
		n := int32(litCount)
		fr, fgC, fb := (sr+n/2)/n, (sg+n/2)/n, (sb+n/2)/n
		fg = color.NewRGBColor(fr, fgC, fb)
		if useGlow && escapedCount > 0 {
			en := int32(escapedCount)
			er, eg, eb := (esr+en/2)/en, (esg+en/2)/en, (esb+en/2)/en
			// Scale the subtle background glow by escaped dot coverage so
			// sparse 1-2 dot cells and inverted boundary cells stay sharp
			// without a 1x1 box while dense escaped regions glow softly.
			alpha := fineDimBG * (float64(escapedCount) / 8.0)
			bg = palette.DimmedBGColor(color.NewRGBColor(er, eg, eb), shading.Background, alpha, palette.ModeTrueColor)
		}
	} else {
		fg = litColors[0]
		bestCount := 0
		for i := range litCount {
			c := litColors[i]
			if c == color.Default {
				continue
			}
			count := 0
			for j := range litCount {
				if litColors[j] == c {
					count++
				}
			}
			if count > bestCount {
				bestCount = count
				fg = c
			}
		}
		if useGlow && escapedCount > 0 {
			alpha := fineDimBG * (float64(escapedCount) / 8.0)
			bg = palette.DimmedBGColor(fg, shading.Background, alpha, shading.ColorMode)
		}
	}
	s.Put(x, row, ch, tcell.StyleDefault.Background(bg).Foreground(fg))
}

func putBagCell(
	s cellSink, buf *fractal.FrameBuffer,
	x, row, x0, x1, y0, y1, y2, y3 int,
	mLo, mInv float64,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64, bag *palette.GlyphBag,
) {
	coords := [8][2]int{
		{x0, y0}, {x1, y0},
		{x0, y1}, {x1, y1},
		{x0, y2}, {x1, y2},
		{x0, y3}, {x1, y3},
	}
	if shading.ColorMode == palette.ModeMono {
		var ts [8]float64
		for k, pt := range coords {
			idx := pt[1]*buf.W + pt[0]
			if shading.DitherMode == palette.DitherBayer {
				ts[k] = monoSubpixelT(buf, idx, mLo, mInv, shading.Invert)
			} else {
				on := buf.States[idx] != fractal.PixelEmpty && buf.Vals[idx] >= 0
				if shading.Invert {
					on = !on
				}
				if on {
					ts[k] = 1.0
				}
			}
		}
		s.Put(x, row, bag.FitMono(ts), tcell.StyleDefault)
		return
	}

	invBG := palette.RGB{
		R: 255 - shading.Background.R,
		G: 255 - shading.Background.G,
		B: 255 - shading.Background.B,
	}
	effBG := shading.Background
	if shading.Invert {
		effBG = invBG
	}
	isSmoothTC := shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete()

	var targetLin [8][3]float64
	var qs [8]color.Color
	var mixPair palette.ColorPair
	hasMixPair := false

	for k, pt := range coords {
		idx := pt[1]*buf.W + pt[0]
		v := buf.Vals[idx]
		if buf.States[idx] == fractal.PixelEmpty {
			v = -1
		}
		if isSmoothTC {
			c := shadedPixelColor(v, buf.Dists[idx], buf.States[idx], pal, palette.ModeTrueColor, scale, effBG)
			if shading.Invert && c == color.Default {
				c = invertedInteriorColor(palette.ModeTrueColor, shading.ColorScheme, invBG)
			}
			qs[k] = c
			targetLin[k] = palette.ColorLinearRGB(c, shading.Background)
			continue
		}

		if v < 0 {
			var inC color.Color
			if pal.IsMonotonic() {
				scheme := shading.ColorScheme
				if shading.Invert {
					scheme = flippedScheme(scheme)
				}
				inC = pal.InteriorColor(shading.ColorMode, scheme)
			} else {
				inC = pal.InteriorColor(shading.ColorMode, shading.ColorScheme)
				if inC == color.Default && shading.Invert {
					inC = invertedInteriorColor(shading.ColorMode, shading.ColorScheme, invBG)
				}
			}
			qs[k] = inC
			targetLin[k] = palette.ColorLinearRGB(inC, shading.Background)
			continue
		}

		var c0, c1 color.Color
		var frac float64
		if pal.IsMonotonic() {
			scheme := shading.ColorScheme
			if shading.Invert {
				scheme = flippedScheme(scheme)
			}
			c0, c1, frac = pal.PairForSmoothMonotonic(v, monoLo, monoHi, shading.ColorMode, scheme)
		} else {
			c0, c1, frac = pal.PairForSmooth(v, shading.ColorMode, scale, shading.ColorScheme)
		}
		if !hasMixPair {
			mixPair = palette.ColorPair{BG: c0, FG: c1}
			hasMixPair = true
		}
		l0 := palette.ColorLinearRGB(c0, shading.Background)
		l1 := palette.ColorLinearRGB(c1, shading.Background)
		tLin := [3]float64{
			l0[0] + (l1[0]-l0[0])*frac,
			l0[1] + (l1[1]-l0[1])*frac,
			l0[2] + (l1[2]-l0[2])*frac,
		}
		if shade := palette.EdgeShade(buf.Dists[idx]); shade < 1.0 {
			var edgeC color.Color
			if pal.IsMonotonic() {
				scheme := shading.ColorScheme
				if shading.Invert {
					scheme = flippedScheme(scheme)
				}
				edgeC = pal.InteriorColor(shading.ColorMode, scheme)
			} else if shading.Invert {
				edgeC = invertedInteriorColor(shading.ColorMode, shading.ColorScheme, invBG)
			} else {
				edgeC = color.Default
			}
			eLin := palette.ColorLinearRGB(edgeC, shading.Background)
			tLin[0] = eLin[0] + (tLin[0]-eLin[0])*shade
			tLin[1] = eLin[1] + (tLin[1]-eLin[1])*shade
			tLin[2] = eLin[2] + (tLin[2]-eLin[2])*shade
		}
		targetLin[k] = tLin
		if frac >= 0.5 {
			qs[k] = c1
		} else {
			qs[k] = c0
		}
	}

	allSame := true
	for k := 1; k < 8; k++ {
		if qs[k] != qs[0] {
			allSame = false
			break
		}
	}
	if allSame && (!hasMixPair || mixPair.BG == mixPair.FG) {
		s.Put(x, row, " ", tcell.StyleDefault.Background(qs[0]).Foreground(qs[0]))
		return
	}

	if isSmoothTC {
		hasDefault := false
		for k := range 8 {
			if qs[k] == color.Default {
				hasDefault = true
				break
			}
		}
		ch, bg, fg := bag.FitTrueColor(targetLin, shading.Background, hasDefault)
		s.Put(x, row, ch, tcell.StyleDefault.Background(bg).Foreground(fg))
		return
	}

	var pairsBuf [4]palette.ColorPair
	pairs := cellTopColorPairs(qs, 3, pairsBuf[:0])
	if hasMixPair && mixPair.BG != mixPair.FG {
		dup := false
		for _, p := range pairs {
			if (p.BG == mixPair.BG && p.FG == mixPair.FG) || (p.BG == mixPair.FG && p.FG == mixPair.BG) {
				dup = true
				break
			}
		}
		if !dup {
			pairs = append(pairs, mixPair)
		}
	}

	ch, bg, fg := bag.FitColor(targetLin, pairs, shading.Background)
	s.Put(x, row, ch, tcell.StyleDefault.Background(bg).Foreground(fg))
}

// cellTopColorPairs collects up to maxStops most frequent distinct colors from
// stops and appends all unique unordered pairs to dst. When all 8 entries are
// identical, it appends a single (c, c) pair.
func cellTopColorPairs(stops [8]color.Color, maxStops int, dst []palette.ColorPair) []palette.ColorPair {
	var uniq [8]color.Color
	var counts [8]int
	n := 0
	for _, c := range stops {
		found := false
		for i := range n {
			if uniq[i] == c {
				counts[i]++
				found = true
				break
			}
		}
		if !found {
			uniq[n] = c
			counts[n] = 1
			n++
		}
	}
	if n == 1 {
		return append(dst, palette.ColorPair{BG: uniq[0], FG: uniq[0]})
	}
	for i := 1; i < n; i++ {
		c := uniq[i]
		cnt := counts[i]
		j := i
		for j > 0 && cnt > counts[j-1] {
			uniq[j] = uniq[j-1]
			counts[j] = counts[j-1]
			j--
		}
		uniq[j] = c
		counts[j] = cnt
	}
	limit := min(n, maxStops)
	for i := range limit {
		for j := i + 1; j < limit; j++ {
			dst = append(dst, palette.ColorPair{BG: uniq[i], FG: uniq[j]})
		}
	}
	return dst
}

type mosaicTap struct {
	i0, i1 int
	w0, w1 float64
}

var mosaicXTaps = [8]mosaicTap{
	{0, 1, 0.375, 0.625},
	{0, 1, 0.125, 0.875},
	{1, 2, 0.875, 0.125},
	{1, 2, 0.625, 0.375},
	{1, 2, 0.375, 0.625},
	{1, 2, 0.125, 0.875},
	{2, 3, 0.875, 0.125},
	{2, 3, 0.625, 0.375},
}

var mosaicYTaps = [8]mosaicTap{
	{0, 1, 0.25, 0.75},
	{1, 2, 0.75, 0.25},
	{1, 2, 0.25, 0.75},
	{2, 3, 0.75, 0.25},
	{2, 3, 0.25, 0.75},
	{3, 4, 0.75, 0.25},
	{3, 4, 0.25, 0.75},
	{4, 5, 0.75, 0.25},
}

func precomputeMosaicFrame(
	buf *fractal.FrameBuffer, offX, offY int,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
) ([]color.Color, [][3]float64) {
	n := buf.W * buf.H
	preQ := make([]color.Color, n)
	preLin := make([][3]float64, n)
	invBG := palette.RGB{
		R: 255 - shading.Background.R,
		G: 255 - shading.Background.G,
		B: 255 - shading.Background.B,
	}
	effShading := shading
	if shading.Invert {
		effShading.Background = invBG
	}
	isSmoothTC := shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete()
	noDitherShading := shading
	noDitherShading.DitherMode = palette.DitherNone
	for sy := range buf.H {
		rowOff := sy * buf.W
		for sx := range buf.W {
			idx := rowOff + sx
			var qc color.Color
			if isSmoothTC {
				qc = bufferPixelColor(buf, idx, sx, sy, pal, effShading, scale)
				if shading.Invert && qc == color.Default {
					qc = invertedInteriorColor(palette.ModeTrueColor, shading.ColorScheme, invBG)
				}
			} else {
				qc = pixelColor(buf, idx, sx, sy, offX, offY, monoLo, monoHi, pal, noDitherShading, scale)
			}
			preQ[idx] = qc
			preLin[idx] = palette.ColorLinearRGB(qc, shading.Background)
		}
	}
	return preQ, preLin
}

func putMosaicCell(
	s cellSink, buf *fractal.FrameBuffer,
	x, row, x0, x1, y0, y1, y2, y3, offX, offY int,
	mLo, mInv float64,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
	set *palette.MosaicSet, allowShadeFill bool,
	preQ []color.Color, preLin [][3]float64,
) {
	gxCoords := [4]int{
		max(x0-1, 0),
		x0,
		x1,
		min(x1+1, buf.W-1),
	}
	gyCoords := [6]int{
		max(y0-1, 0),
		y0,
		y1,
		y2,
		y3,
		min(y3+1, buf.H-1),
	}

	if shading.ColorMode == palette.ModeMono {
		if shading.DitherMode == palette.DitherBayer {
			// Sample the 2x4 subpixels directly without cross-cell bilinear blur
			// so Bayer dither dots stay crisp and support dim/normal/bold tiers.
			coords := [8][2]int{
				{x0, y0}, {x1, y0},
				{x0, y1}, {x1, y1},
				{x0, y2}, {x1, y2},
				{x0, y3}, {x1, y3},
			}
			var ts [8]float64
			sum := 0.0
			for k, pt := range coords {
				t := monoSubpixelT(buf, pt[1]*buf.W+pt[0], mLo, mInv, shading.Invert)
				ts[k] = t
				sum += t
			}
			attr := palette.AttrNone
			tierScale := 1.0
			if shading.UseAttrs {
				attr, tierScale = palette.MonoCellTier(sum * 0.125)
			}
			var cellBits uint64
			for k, pt := range coords {
				if ts[k]*tierScale > palette.BayerThreshold(pt[0]+offX, pt[1]+offY) {
					r := k >> 1
					col := k & 1
					rowMask := uint8(0xf0)
					if col == 1 {
						rowMask = 0x0f
					}
					cellBits |= uint64(rowMask) << uint(56-(r*2)*8)
					cellBits |= uint64(rowMask) << uint(56-(r*2+1)*8)
				}
			}
			ch := set.FitMosaicMono(cellBits)
			if ch == " " {
				attr = palette.AttrNone
			}
			s.Put(x, row, ch, applyCellAttr(tcell.StyleDefault, attr))
			return
		}
		// Crisp binary silhouette (DitherNone): bilinearly upsample escaped mask
		// to 8x8 so smooth diagonal wedges trace the set boundary cleanly.
		var grid [6][4]float64
		for gy, sy := range gyCoords {
			rowOff := sy * buf.W
			for gx, sx := range gxCoords {
				idx := rowOff + sx
				on := buf.States[idx] != fractal.PixelEmpty && buf.Vals[idx] >= 0
				if shading.Invert {
					on = !on
				}
				if on {
					grid[gy][gx] = 1.0
				}
			}
		}
		var cellBits uint64
		for py := range 8 {
			yt := mosaicYTaps[py]
			r0 := grid[yt.i0]
			r1 := grid[yt.i1]
			for px := range 8 {
				xt := mosaicXTaps[px]
				v0 := r0[xt.i0]*xt.w0 + r0[xt.i1]*xt.w1
				v1 := r1[xt.i0]*xt.w0 + r1[xt.i1]*xt.w1
				cellBits <<= 1
				if v0*yt.w0+v1*yt.w1 > 0.5 {
					cellBits |= 1
				}
			}
		}
		s.Put(x, row, set.FitMosaicMono(cellBits), tcell.StyleDefault)
		return
	}

	invBG := palette.RGB{
		R: 255 - shading.Background.R,
		G: 255 - shading.Background.G,
		B: 255 - shading.Background.B,
	}
	effBG := shading.Background
	if shading.Invert {
		effBG = invBG
	}
	effShading := shading
	effShading.Background = effBG
	isSmoothTC := shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete()
	hasSSBuf := isSmoothTC && len(buf.HasSS) > 0
	noDitherShading := shading
	noDitherShading.DitherMode = palette.DitherNone

	var grid [6][4][3]float64
	var innerQ [8]color.Color
	hasDefault := false
	anyInnerSS := false
	firstCol := color.Default
	allSame := true
	firstSet := false

	for gy, sy := range gyCoords {
		rowOff := sy * buf.W
		for gx, sx := range gxCoords {
			idx := rowOff + sx
			isInner := gy >= 1 && gy <= 4 && gx >= 1 && gx <= 2
			innerIdx := (gy-1)*2 + (gx - 1)

			var qc color.Color
			var qLin [3]float64
			if len(preQ) > 0 {
				qc = preQ[idx]
				qLin = preLin[idx]
				if isSmoothTC && isInner && hasSSBuf && buf.HasSS[idx] {
					anyInnerSS = true
				}
			} else {
				if isSmoothTC {
					qc = bufferPixelColor(buf, idx, sx, sy, pal, effShading, scale)
					if shading.Invert && qc == color.Default {
						qc = invertedInteriorColor(palette.ModeTrueColor, shading.ColorScheme, invBG)
					}
					if isInner && hasSSBuf && buf.HasSS[idx] {
						anyInnerSS = true
					}
				} else {
					// Pass 1 (shape): always match clean, un-dithered discrete stops
					// so Bayer noise never chews up diagonal wedges or bulb silhouettes.
					qc = pixelColor(buf, idx, sx, sy, offX, offY, monoLo, monoHi, pal, noDitherShading, scale)
				}
				qLin = palette.ColorLinearRGB(qc, shading.Background)
			}

			grid[gy][gx] = qLin
			if !firstSet {
				firstCol = qc
				firstSet = true
			} else if qc != firstCol {
				allSame = false
			}
			if isInner {
				innerQ[innerIdx] = qc
				if qc == color.Default {
					hasDefault = true
				}
			}
		}
	}

	// Pass 2 helper (fill fallback): on featureless indexed/discrete cells with
	// DitherBayer enabled, blend adjacent palette stops with ordered-dithered
	// shade blocks ( ░▒▓) instead of leaving flat posterized bands.
	putMosaicFill := func(flatColor color.Color) {
		if !allowShadeFill || isSmoothTC || shading.DitherMode != palette.DitherBayer {
			s.Put(x, row, " ", tcell.StyleDefault.Background(flatColor).Foreground(flatColor))
			return
		}
		ys := [4]int{y0, y1, y2, y3}
		xs := [2]int{x0, x1}
		var sumV float64
		escaped := 0
		for _, sy := range ys {
			rowOff := sy * buf.W
			for _, sx := range xs {
				idx := rowOff + sx
				if buf.States[idx] != fractal.PixelEmpty && buf.Vals[idx] >= 0 {
					sumV += float64(buf.Vals[idx])
					escaped++
				}
			}
		}
		if escaped == 0 {
			s.Put(x, row, " ", tcell.StyleDefault.Background(flatColor).Foreground(flatColor))
			return
		}
		vMean := float32(sumV / float64(escaped))
		var bg, fg color.Color
		var frac float64
		if pal.IsMonotonic() {
			scheme := shading.ColorScheme
			if shading.Invert {
				scheme = flippedScheme(scheme)
			}
			bg, fg, frac = pal.PairForSmoothMonotonic(vMean, monoLo, monoHi, shading.ColorMode, scheme)
		} else {
			bg, fg, frac = pal.PairForSmooth(vMean, shading.ColorMode, scale, shading.ColorScheme)
		}
		if bg == fg {
			s.Put(x, row, " ", tcell.StyleDefault.Background(bg).Foreground(bg))
			return
		}
		// Cell-level world-anchored Bayer threshold keeps fill dithering pan-stable.
		cellThresh := palette.BayerThreshold(x+offX/2, row+offY/4)
		shadeCh, useUpper := palette.ShadeMixCell(frac, cellThresh, true)
		if useUpper {
			s.Put(x, row, " ", tcell.StyleDefault.Background(fg).Foreground(fg))
			return
		}
		if shadeCh == " " {
			s.Put(x, row, " ", tcell.StyleDefault.Background(bg).Foreground(bg))
			return
		}
		s.Put(x, row, shadeCh, tcell.StyleDefault.Background(bg).Foreground(fg))
	}

	if allSame && !anyInnerSS {
		putMosaicFill(firstCol)
		return
	}

	var pixels [64][3]float64
	for py := range 8 {
		yt := mosaicYTaps[py]
		r0 := grid[yt.i0]
		r1 := grid[yt.i1]
		rowIdx := py * 8
		for px := range 8 {
			xt := mosaicXTaps[px]
			a0, a1 := r0[xt.i0], r0[xt.i1]
			b0, b1 := r1[xt.i0], r1[xt.i1]
			pixels[rowIdx+px] = [3]float64{
				(a0[0]*xt.w0+a1[0]*xt.w1)*yt.w0 + (b0[0]*xt.w0+b1[0]*xt.w1)*yt.w1,
				(a0[1]*xt.w0+a1[1]*xt.w1)*yt.w0 + (b0[1]*xt.w0+b1[1]*xt.w1)*yt.w1,
				(a0[2]*xt.w0+a1[2]*xt.w1)*yt.w0 + (b0[2]*xt.w0+b1[2]*xt.w1)*yt.w1,
			}
		}
	}

	if isSmoothTC {
		if anyInnerSS {
			// Replace each Quincunx-supersampled subpixel's 4x2 tile with its
			// real center+corner anti-aliased Mandelbrot samples (true 4x8
			// sub-cell geometry with zero cross-cell blur on chaotic edges).
			sampleLin := func(val, dist float32, state fractal.PixelState) [3]float64 {
				c := shadedPixelColor(val, dist, state, pal, palette.ModeTrueColor, scale, effBG)
				if shading.Invert && c == color.Default {
					c = invertedInteriorColor(palette.ModeTrueColor, shading.ColorScheme, invBG)
				}
				if c == color.Default {
					hasDefault = true
				}
				return palette.ColorLinearRGB(c, shading.Background)
			}
			ys := [4]int{y0, y1, y2, y3}
			xs := [2]int{x0, x1}
			for r, sy := range ys {
				rowOff := sy * buf.W
				py0 := r * 2
				py1 := py0 + 1
				for col, sx := range xs {
					idx := rowOff + sx
					if !buf.HasSS[idx] {
						continue
					}
					cLin := sampleLin(buf.Vals[idx], buf.Dists[idx], buf.States[idx])
					cVals, cDists := buf.PixelCorners(sx, sy)
					ul := sampleLin(cVals[0], cDists[0], fractal.PixelExact)
					ur := sampleLin(cVals[1], cDists[1], fractal.PixelExact)
					ll := sampleLin(cVals[2], cDists[2], fractal.PixelExact)
					lr := sampleLin(cVals[3], cDists[3], fractal.PixelExact)
					qUL := [3]float64{0.5 * (cLin[0] + ul[0]), 0.5 * (cLin[1] + ul[1]), 0.5 * (cLin[2] + ul[2])}
					qUR := [3]float64{0.5 * (cLin[0] + ur[0]), 0.5 * (cLin[1] + ur[1]), 0.5 * (cLin[2] + ur[2])}
					qLL := [3]float64{0.5 * (cLin[0] + ll[0]), 0.5 * (cLin[1] + ll[1]), 0.5 * (cLin[2] + ll[2])}
					qLR := [3]float64{0.5 * (cLin[0] + lr[0]), 0.5 * (cLin[1] + lr[1]), 0.5 * (cLin[2] + lr[2])}
					px0 := col * 4
					r0Off := py0*8 + px0
					r1Off := py1*8 + px0
					pixels[r0Off+0], pixels[r0Off+1] = qUL, qUL
					pixels[r0Off+2], pixels[r0Off+3] = qUR, qUR
					pixels[r1Off+0], pixels[r1Off+1] = qLL, qLL
					pixels[r1Off+2], pixels[r1Off+3] = qLR, qLR
				}
			}
		}
		ch, bg, fg := set.FitMosaicTrueColor(pixels, shading.Background, hasDefault)
		s.Put(x, row, ch, tcell.StyleDefault.Background(bg).Foreground(fg))
		return
	}

	innerSame := true
	for k := 1; k < 8; k++ {
		if innerQ[k] != innerQ[0] {
			innerSame = false
			break
		}
	}
	if innerSame {
		putMosaicFill(innerQ[0])
		return
	}
	var pairsBuf [6]palette.ColorPair
	pairs := cellTopColorPairs(innerQ, 4, pairsBuf[:0])

	ch, bg, fg := set.FitMosaicColor(pixels, pairs, shading.Background)
	if ch == " " || bg == fg {
		putMosaicFill(bg)
		return
	}
	s.Put(x, row, ch, tcell.StyleDefault.Background(bg).Foreground(fg))
}

func (s ShadingState) activeGlyphBag() *palette.GlyphBag {
	if s.GlyphMode == palette.GlyphCustomBag {
		return palette.CachedGlyphBag(s.CustomGlyphs)
	}
	return palette.DefaultASCIIFitBag
}

func putQuadCell(s cellSink, x, row int, ul, ur, ll, lr color.Color, mode palette.ColorMode, termBG palette.RGB) {
	st := tcell.StyleDefault
	if mode == palette.ModeMono {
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
		return
	}
	ch, bg, fg := palette.QuadrantBlockCellBG(ul, ur, ll, lr, termBG)
	s.Put(x, row, ch, st.Background(bg).Foreground(fg))
}

func putHalfCell(s cellSink, x, row int, bg, fg color.Color, mode palette.ColorMode) {
	const (
		lowerHalfBlock = "▄"
		upperHalfBlock = "▀"
	)
	st := tcell.StyleDefault
	if mode == palette.ModeMono {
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
		return
	}
	if bg == color.Default && fg == color.Default {
		s.Put(x, row, " ", st.Background(color.Default).Foreground(color.Default))
	} else if fg == color.Default {
		// Keep color.Default in the bg slot (SGR 49) by flipping to an upper half-block.
		s.Put(x, row, upperHalfBlock, st.Background(color.Default).Foreground(bg))
	} else {
		s.Put(x, row, lowerHalfBlock, st.Background(bg).Foreground(fg))
	}
}

func renderFractalCellsDirty(s cellSink, buf *fractal.FrameBuffer, shading ShadingState, layer *fractalLayer, dirtyBlocks []bool, dirtyW, dirtyH int) int {
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return 0
	}
	sx, sy := shading.GlyphMode.SubpixelScale()

	pal := palette.At(shading.PaletteIdx).WithReversed(shading.ReversePalette)
	userScale := shading.ColorScale
	if shading.AutoColorScale > 0 {
		userScale *= shading.AutoColorScale
	}
	effScale := palette.EffectiveColorScale(buf.VP.SpanX, buf.VP.SpanY, userScale)

	var mLo, mInv float64
	if (shading.ColorMode == palette.ModeMono && shading.DitherMode == palette.DitherBayer) ||
		(shading.GlyphMode == palette.GlyphBraille && (shading.ColorMode != palette.ModeMono || shading.DitherMode == palette.DitherBayer)) {
		mLo, mInv = monoRangeScale(buf, layer.monoLo, layer.monoHi)
	}
	fineDimBG := fineDimBGForMode(shading.ColorMode, shading.ColorScheme)
	monoAttrBayer := shading.ColorMode == palette.ModeMono && shading.DitherMode == palette.DitherBayer && shading.UseAttrs
	sampleAt := func(bx, by int) color.Color {
		return pixelColor(buf, by*buf.W+bx, bx, by, layer.monoOffX, layer.monoOffY, layer.monoLo, layer.monoHi, pal, shading, effScale)
	}

	var bag *palette.GlyphBag
	if shading.GlyphMode.IsBag() {
		bag = shading.activeGlyphBag()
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
			case palette.GlyphMosaic:
				for row := cy0; row <= cy1; row++ {
					y0, y1, y2, y3 := row*4, row*4+1, row*4+2, row*4+3
					for x := cx0; x <= cx1; x++ {
						x0, x1 := x*2, x*2+1
						putMosaicCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, layer.monoOffX, layer.monoOffY, mLo, mInv, pal, shading, effScale, layer.monoLo, layer.monoHi, palette.DefaultMosaicSet, true, nil, nil)
					}
				}
			case palette.GlyphASCIIHD:
				for row := cy0; row <= cy1; row++ {
					y0, y1, y2, y3 := row*4, row*4+1, row*4+2, row*4+3
					for x := cx0; x <= cx1; x++ {
						x0, x1 := x*2, x*2+1
						putMosaicCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, layer.monoOffX, layer.monoOffY, mLo, mInv, pal, shading, effScale, layer.monoLo, layer.monoHi, palette.DefaultASCII8x8Set, false, nil, nil)
					}
				}
			case palette.GlyphCustomBag:
				for row := cy0; row <= cy1; row++ {
					y0, y1, y2, y3 := row*4, row*4+1, row*4+2, row*4+3
					for x := cx0; x <= cx1; x++ {
						x0, x1 := x*2, x*2+1
						putBagCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, mLo, mInv, pal, shading, effScale, layer.monoLo, layer.monoHi, bag)
					}
				}
			case palette.GlyphBraille:
				for row := cy0; row <= cy1; row++ {
					y0, y1, y2, y3 := row*4, row*4+1, row*4+2, row*4+3
					for x := cx0; x <= cx1; x++ {
						x0, x1 := x*2, x*2+1
						if monoAttrBayer {
							putMonoBrailleCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, layer.monoOffX, layer.monoOffY, mLo, mInv, shading.Invert)
							continue
						}
						putBrailleCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, layer.monoOffX, layer.monoOffY, mLo, mInv, pal, shading, effScale, layer.monoLo, layer.monoHi, fineDimBG)
					}
				}
			case palette.GlyphQuad:
				for row := cy0; row <= cy1; row++ {
					topY, botY := row*2, row*2+1
					for x := cx0; x <= cx1; x++ {
						leftX, rightX := x*2, x*2+1
						if monoAttrBayer {
							putMonoQuadCell(s, buf, x, row, leftX, rightX, topY, botY, layer.monoOffX, layer.monoOffY, mLo, mInv, shading.Invert)
							continue
						}
						putQuadCell(s, x, row, sampleAt(leftX, topY), sampleAt(rightX, topY), sampleAt(leftX, botY), sampleAt(rightX, botY), shading.ColorMode, shading.Background)
					}
				}
			default:
				for row := cy0; row <= cy1; row++ {
					topY, botY := row*2, row*2+1
					for x := cx0; x <= cx1; x++ {
						if monoAttrBayer {
							putMonoHalfCell(s, buf, x, row, x, topY, botY, layer.monoOffX, layer.monoOffY, mLo, mInv, shading.Invert)
							continue
						}
						putHalfCell(s, x, row, sampleAt(x, topY), sampleAt(x, botY), shading.ColorMode)
					}
				}
			}
		}
	}
	return 1
}

// renderFractalCells writes the fractal pass of buf onto s and returns the
// active cell width (0 if nothing was drawn) along with cached mono range state.
func renderFractalCells(s cellSink, buf *fractal.FrameBuffer, shading ShadingState) (int, monoFrameCache) {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return 0, monoFrameCache{}
	}
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return 0, monoFrameCache{}
	}
	// Clear any cell locks left over from a previous wide-glyph frame.
	s.LockRegion(0, 0, sw, sh, false)

	st := tcell.StyleDefault
	pal := palette.At(shading.PaletteIdx).WithReversed(shading.ReversePalette)
	userScale := shading.ColorScale
	if shading.AutoColorScale > 0 {
		userScale *= shading.AutoColorScale
	}
	effScale := palette.EffectiveColorScale(buf.VP.SpanX, buf.VP.SpanY, userScale)

	var offX, offY int
	if ((shading.ColorMode != palette.ModeTrueColor || pal.IsDiscrete()) && shading.DitherMode == palette.DitherBayer) ||
		(shading.GlyphMode == palette.GlyphBraille && (shading.ColorMode != palette.ModeMono || shading.DitherMode == palette.DitherBayer)) {
		offX, offY = worldBayerOffset(buf.VP, buf.W, buf.H)
	}
	var monoLo, monoHi, mLo, mInv float64
	if (shading.ColorMode == palette.ModeMono && !shading.GlyphMode.IsRamp() && shading.DitherMode == palette.DitherBayer) ||
		pal.IsMonotonic() ||
		(shading.GlyphMode == palette.GlyphBraille && (shading.ColorMode != palette.ModeMono || shading.DitherMode == palette.DitherBayer)) {
		monoLo, monoHi, _ = buf.LogEscapeRange()
		mLo, mInv = monoRangeScale(buf, monoLo, monoHi)
	}
	fineDimBG := fineDimBGForMode(shading.ColorMode, shading.ColorScheme)

	sampleAt := func(bx, by int) color.Color {
		return pixelColor(buf, by*buf.W+bx, bx, by, offX, offY, monoLo, monoHi, pal, shading, effScale)
	}

	wideRamp := 1
	switch {
	case shading.GlyphMode.IsRamp():
		ramp := palette.DefaultASCIIRamp
		cellWidth := 1
		switch shading.GlyphMode {
		case palette.GlyphShade:
			ramp = palette.DefaultShadeRamp
		case palette.GlyphASCIIFine:
			ramp = palette.DefaultASCIIFineRamp
		case palette.GlyphCustom:
			if shading.CustomGlyphs != "" {
				ramp, cellWidth = palette.SplitRamp(shading.CustomGlyphs)
			}
		}
		wideRamp = cellWidth
		rampLo, rampHi, _ := buf.LogEscapeRange()
		rampUseAttrs := shading.UseAttrs && cellWidth == 1
		isTrueColor := shading.ColorMode == palette.ModeTrueColor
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
				ch, attr := palette.RampCellRange(v, buf.MaxIter, rampLo, rampHi, ramp, shading.Invert, rampUseAttrs, isTrueColor)
				if shading.ColorMode == palette.ModeMono {
					putRampCell(x, row, ch, applyCellAttr(st, attr))
					continue
				}
				isIndexed := shading.ColorMode == palette.Mode256 || shading.ColorMode == palette.Mode16 || (shading.ColorMode == palette.ModeTrueColor && pal.IsDiscrete())
				if isIndexed && shading.GlyphMode == palette.GlyphShade {
					if v < 0 {
						var inBG color.Color
						if pal.IsMonotonic() {
							scheme := shading.ColorScheme
							if shading.Invert {
								scheme = flippedScheme(scheme)
							}
							inBG = pal.InteriorColor(shading.ColorMode, scheme)
						} else {
							inBG = pal.InteriorColor(shading.ColorMode, shading.ColorScheme)
							if inBG == color.Default && shading.Invert {
								invBG := palette.RGB{
									R: 255 - shading.Background.R,
									G: 255 - shading.Background.G,
									B: 255 - shading.Background.B,
								}
								inBG = invertedInteriorColor(shading.ColorMode, shading.ColorScheme, invBG)
							}
						}
						putRampCell(x, row, " ", st.Background(inBG))
						continue
					}
					var bg, fg color.Color
					var frac float64
					if pal.IsMonotonic() {
						scheme := shading.ColorScheme
						if shading.Invert {
							scheme = flippedScheme(scheme)
						}
						bg, fg, frac = pal.PairForSmoothMonotonic(v, monoLo, monoHi, shading.ColorMode, scheme)
					} else {
						bg, fg, frac = pal.PairForSmooth(v, shading.ColorMode, effScale, shading.ColorScheme)
					}
					shadeCh, useUpper := palette.ShadeMixCell(frac, palette.BayerThreshold(sx+offX, sy+offY), shading.DitherMode == palette.DitherBayer)
					if useUpper {
						putRampCell(x, row, shadeCh, st.Background(fg))
					} else {
						putRampCell(x, row, shadeCh, st.Background(bg).Foreground(fg))
					}
					continue
				}
				isDimBG := shading.effectiveGlow(cellWidth)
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
					bg = palette.DimmedBGColor(fg, shading.Background, fineDimBG, shading.ColorMode)
				}
				if ch == " " {
					putRampCell(x, row, ch, st.Background(bg))
					continue
				}
				putRampCell(x, row, ch, applyCellAttr(st.Background(bg).Foreground(fg), attr))
			}
		}
	case shading.GlyphMode == palette.GlyphMosaic:
		var preQ []color.Color
		var preLin [][3]float64
		if shading.ColorMode != palette.ModeMono {
			preQ, preLin = precomputeMosaicFrame(buf, offX, offY, pal, shading, effScale, monoLo, monoHi)
		}
		subW, subH := sw*2, sh*4
		for row := range sh {
			y0 := ((row*4 + 0) * buf.H) / subH
			y1 := ((row*4 + 1) * buf.H) / subH
			y2 := ((row*4 + 2) * buf.H) / subH
			y3 := ((row*4 + 3) * buf.H) / subH
			for x := range sw {
				x0 := ((x*2 + 0) * buf.W) / subW
				x1 := ((x*2 + 1) * buf.W) / subW
				putMosaicCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, offX, offY, mLo, mInv, pal, shading, effScale, monoLo, monoHi, palette.DefaultMosaicSet, true, preQ, preLin)
			}
		}
	case shading.GlyphMode == palette.GlyphASCIIHD:
		var preQ []color.Color
		var preLin [][3]float64
		if shading.ColorMode != palette.ModeMono {
			preQ, preLin = precomputeMosaicFrame(buf, offX, offY, pal, shading, effScale, monoLo, monoHi)
		}
		subW, subH := sw*2, sh*4
		for row := range sh {
			y0 := ((row*4 + 0) * buf.H) / subH
			y1 := ((row*4 + 1) * buf.H) / subH
			y2 := ((row*4 + 2) * buf.H) / subH
			y3 := ((row*4 + 3) * buf.H) / subH
			for x := range sw {
				x0 := ((x*2 + 0) * buf.W) / subW
				x1 := ((x*2 + 1) * buf.W) / subW
				putMosaicCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, offX, offY, mLo, mInv, pal, shading, effScale, monoLo, monoHi, palette.DefaultASCII8x8Set, false, preQ, preLin)
			}
		}
	case shading.GlyphMode.IsBag():
		bag := shading.activeGlyphBag()
		subW, subH := sw*2, sh*4
		for row := range sh {
			y0 := ((row*4 + 0) * buf.H) / subH
			y1 := ((row*4 + 1) * buf.H) / subH
			y2 := ((row*4 + 2) * buf.H) / subH
			y3 := ((row*4 + 3) * buf.H) / subH
			for x := range sw {
				x0 := ((x*2 + 0) * buf.W) / subW
				x1 := ((x*2 + 1) * buf.W) / subW
				putBagCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, mLo, mInv, pal, shading, effScale, monoLo, monoHi, bag)
			}
		}
	case shading.GlyphMode == palette.GlyphBraille:
		subW, subH := sw*2, sh*4
		monoAttrBayer := shading.ColorMode == palette.ModeMono && shading.DitherMode == palette.DitherBayer && shading.UseAttrs
		for row := range sh {
			y0 := ((row*4 + 0) * buf.H) / subH
			y1 := ((row*4 + 1) * buf.H) / subH
			y2 := ((row*4 + 2) * buf.H) / subH
			y3 := ((row*4 + 3) * buf.H) / subH
			for x := range sw {
				x0 := ((x*2 + 0) * buf.W) / subW
				x1 := ((x*2 + 1) * buf.W) / subW
				if monoAttrBayer {
					putMonoBrailleCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, offX, offY, mLo, mInv, shading.Invert)
					continue
				}
				putBrailleCell(s, buf, x, row, x0, x1, y0, y1, y2, y3, offX, offY, mLo, mInv, pal, shading, effScale, monoLo, monoHi, fineDimBG)
			}
		}
	case shading.GlyphMode.IsQuadrant():
		subW, subH := sw*2, sh*2
		monoAttrBayer := shading.ColorMode == palette.ModeMono && shading.DitherMode == palette.DitherBayer && shading.UseAttrs
		for row := range sh {
			topY := ((row*2 + 0) * buf.H) / subH
			botY := ((row*2 + 1) * buf.H) / subH
			for x := range sw {
				leftX := ((x*2 + 0) * buf.W) / subW
				rightX := ((x*2 + 1) * buf.W) / subW
				if monoAttrBayer {
					putMonoQuadCell(s, buf, x, row, leftX, rightX, topY, botY, offX, offY, mLo, mInv, shading.Invert)
					continue
				}
				putQuadCell(s, x, row, sampleAt(leftX, topY), sampleAt(rightX, topY), sampleAt(leftX, botY), sampleAt(rightX, botY), shading.ColorMode, shading.Background)
			}
		}
	default:
		// Standard 1x2 lower half-blocks.
		subH := sh * 2
		monoAttrBayer := shading.ColorMode == palette.ModeMono && shading.DitherMode == palette.DitherBayer && shading.UseAttrs
		for row := range sh {
			topY := ((row*2 + 0) * buf.H) / subH
			botY := ((row*2 + 1) * buf.H) / subH
			for x := range sw {
				bx := (x * buf.W) / sw
				if monoAttrBayer {
					putMonoHalfCell(s, buf, x, row, bx, topY, botY, offX, offY, mLo, mInv, shading.Invert)
					continue
				}
				putHalfCell(s, x, row, sampleAt(bx, topY), sampleAt(bx, botY), shading.ColorMode)
			}
		}
	}

	return wideRamp, monoFrameCache{lo: monoLo, hi: monoHi, offX: offX, offY: offY}
}
