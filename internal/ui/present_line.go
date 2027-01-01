// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/glyph"
	"github.com/rgm3/fractty/internal/palette"
)

var lineXTaps = [9]mosaicTap{
	{0, 1, 0.375, 0.625},
	{0, 1, 0.125, 0.875},
	{1, 2, 0.875, 0.125},
	{1, 2, 0.625, 0.375},
	{1, 2, 0.375, 0.625},
	{1, 2, 0.125, 0.875},
	{2, 3, 0.875, 0.125},
	{2, 3, 0.625, 0.375},
	{2, 3, 0.375, 0.625},
}

var lineYTaps = [9]mosaicTap{
	{0, 1, 0.25, 0.75},
	{1, 2, 0.75, 0.25},
	{1, 2, 0.25, 0.75},
	{2, 3, 0.75, 0.25},
	{2, 3, 0.25, 0.75},
	{3, 4, 0.75, 0.25},
	{3, 4, 0.25, 0.75},
	{4, 5, 0.75, 0.25},
	{4, 5, 0.25, 0.75},
}

func contourLevelPriority(k int) int {
	if k%4 == 0 {
		return 3
	}
	if k%2 == 0 {
		return 2
	}
	return 1
}

// ensureLineContrast gently nudges foreground line colors that blend into
// the terminal background (e.g. white CGA stops on light themes or deep Viridis
// purples on dark themes) so wireframe contours stay legible without altering
// already-contrasting colors.
func ensureLineContrast(fg color.Color, bg palette.RGB, mode palette.ColorMode) color.Color {
	if mode != palette.ModeTrueColor && mode != palette.Mode256 {
		return fg
	}
	if fg == color.Default {
		return fg
	}
	fr, fgC, fb := fg.RGB()
	if fr < 0 || fgC < 0 || fb < 0 {
		return fg
	}
	fgLum := 0.2126*float64(fr) + 0.7152*float64(fgC) + 0.0722*float64(fb)
	bgLum := 0.2126*float64(bg.R) + 0.7152*float64(bg.G) + 0.0722*float64(bg.B)
	lumDiff := math.Abs(fgLum - bgLum)
	dr := absInt(int(fr) - int(bg.R))
	dg := absInt(int(fgC) - int(bg.G))
	db := absInt(int(fb) - int(bg.B))
	maxChanDiff := max(dr, max(dg, db))
	const minLumDiff = 72.0
	const minChanDiff = 96
	if lumDiff >= minLumDiff || maxChanDiff >= minChanDiff {
		return fg
	}

	var nr, ng, nb uint8
	if bgLum >= 128.0 {
		// Light background: darken fg while preserving hue.
		targetLum := max(bgLum-minLumDiff, 20.0)
		if fgLum <= 1.0 {
			nr, ng, nb = 0, 0, 0
		} else {
			f := targetLum / fgLum
			nr = uint8(min(max(float64(fr)*f, 0), 255))
			ng = uint8(min(max(float64(fgC)*f, 0), 255))
			nb = uint8(min(max(float64(fb)*f, 0), 255))
		}
	} else {
		// Dark background: mix fg toward white just enough to clear minLumDiff.
		targetLum := min(bgLum+minLumDiff, 235.0)
		denom := 255.0 - fgLum
		if denom <= 1.0 {
			nr, ng, nb = 255, 255, 255
		} else {
			t := min(max((targetLum-fgLum)/denom, 0.0), 1.0)
			nr = uint8(float64(fr) + (255.0-float64(fr))*t)
			ng = uint8(float64(fgC) + (255.0-float64(fgC))*t)
			nb = uint8(float64(fb) + (255.0-float64(fb))*t)
		}
	}
	if mode == palette.Mode256 {
		return palette.NearestXTerm256(nr, ng, nb)
	}
	return color.NewRGBColor(int32(nr), int32(ng), int32(nb))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// putLineCell extracts crisp Mandelbrot set boundaries and topographic
// iso-escape contours from the cell's 6x4 subpixel neighborhood and renders
// them as wireframe box-drawing characters over the terminal background.
// Outer contour cells quantize their color to the exact crossed isoline level
// so adjacent cells along the same ring share a cohesive color.
func putLineCell(
	s cellSink, buf *fractal.FrameBuffer,
	x, row, x0, x1, y0, y1, y2, y3, offX, offY int,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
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

	// Contour frequency scales directly with user colorScale so adjusting color
	// density interactively tightens or loosens the topographic rings.
	// On cyclic discrete palettes (e.g. CGA, C64, PICO8), lock contour rings
	// directly to stop boundaries so lines sit cleanly on glow band seams.
	contourFreq := 1.9 * palette.LogColorFreq * max(scale, 0.1)
	if pal.IsDiscrete() && !pal.IsMonotonic() {
		if n := pal.StopCount(shading.ColorMode, shading.ColorScheme); n > 0 {
			contourFreq = float64(n) * palette.LogColorFreq * max(scale, 0.1)
		}
	}

	var inGrid [6][4]float64
	var isoGrid [6][4]float64
	var hasEscaped bool
	var maxEscVal float32 = -1
	var maxEscIdx, maxEscX, maxEscY int

	for gy, sy := range gyCoords {
		rowOff := sy * buf.W
		for gx, sx := range gxCoords {
			idx := rowOff + sx
			if buf.States[idx] == fractal.PixelEmpty || buf.Vals[idx] < 0 {
				inGrid[gy][gx] = 1.0
			} else {
				v := buf.Vals[idx]
				isoGrid[gy][gx] = math.Log2(float64(v)+1.0) * contourFreq
				if gy >= 1 && gy <= 4 && gx >= 1 && gx <= 2 {
					if !hasEscaped || v > maxEscVal {
						hasEscaped = true
						maxEscVal = v
						maxEscIdx = idx
						maxEscX, maxEscY = sx, sy
					}
				}
			}
		}
	}

	// Sample 9x9 bilinear field so every pixel in 0..7 x 0..7 can test exact
	// zero-crossings against its right and bottom neighbor with zero gaps.
	var inF [9][9]bool
	var isoF [9][9]float64
	var minIso, maxIso float64
	hasIso := false
	for py := range 9 {
		yt := lineYTaps[py]
		ir0, ir1 := inGrid[yt.i0], inGrid[yt.i1]
		for px := range 9 {
			xt := lineXTaps[px]
			inVal := (ir0[xt.i0]*xt.w0+ir0[xt.i1]*xt.w1)*yt.w0 + (ir1[xt.i0]*xt.w0+ir1[xt.i1]*xt.w1)*yt.w1
			inF[py][px] = inVal >= 0.5
			if !inF[py][px] {
				// Normalize only across escaped neighbors so the set boundary
				// doesn't pull nearby isolines inward into false rings.
				var sum, wSum float64
				ws := [4]struct {
					gy, gx int
					w      float64
				}{
					{yt.i0, xt.i0, yt.w0 * xt.w0},
					{yt.i0, xt.i1, yt.w0 * xt.w1},
					{yt.i1, xt.i0, yt.w1 * xt.w0},
					{yt.i1, xt.i1, yt.w1 * xt.w1},
				}
				for _, c := range ws {
					if inGrid[c.gy][c.gx] < 0.5 {
						sum += isoGrid[c.gy][c.gx] * c.w
						wSum += c.w
					}
				}
				if wSum > 0 {
					v := sum / wSum
					isoF[py][px] = v
					if !hasIso {
						minIso, maxIso = v, v
						hasIso = true
					} else {
						if v < minIso {
							minIso = v
						}
						if v > maxIso {
							maxIso = v
						}
					}
				}
			}
		}
	}

	// Adaptive steep-cliff octave thinning: when many contour rings pack into
	// a single cell (dense spirals), step to powers of two so redundant rings
	// drop out and the underlying spiral flow stays legible instead of static.
	isoSpan := 0.0
	step := 1
	if hasIso {
		isoSpan = maxIso - minIso
		switch {
		case isoSpan >= 10.0:
			step = 8
		case isoSpan >= 5.0:
			step = 4
		case isoSpan >= 2.2:
			step = 2
		}
	}
	stepF := float64(step)

	var edgeBits uint64
	var hasBoundary bool
	var hasContour bool
	var hasRidge bool
	bestLevel := 0
	bestPri := -1
	checkContourCross := func(a, b float64) bool {
		lo, hi := int(math.Floor(a/stepF)), int(math.Floor(b/stepF))
		if lo == hi {
			return false
		}
		if lo > hi {
			lo, hi = hi, lo
		}
		for k := (lo + 1) * step; k <= hi*step; k += step {
			pri := contourLevelPriority(k)
			if pri > bestPri || (pri == bestPri && k > bestLevel) {
				bestPri = pri
				bestLevel = k
			}
		}
		return true
	}
	for py := range 8 {
		for px := range 8 {
			cIn := inF[py][px]
			rIn := inF[py][px+1]
			bIn := inF[py+1][px]
			on := false
			if cIn != rIn || cIn != bIn {
				on = true
				hasBoundary = true
			} else if !cIn {
				cIso := isoF[py][px]
				if !rIn && checkContourCross(cIso, isoF[py][px+1]) {
					on = true
					hasContour = true
				}
				if !bIn && checkContourCross(cIso, isoF[py+1][px]) {
					on = true
					hasContour = true
				}
			}
			if on {
				edgeBits |= uint64(1) << uint(63-(py*8+px))
			}
		}
	}

	// Sub-contour filament & ridge recovery: only runs on cells that would
	// otherwise be blank, so existing crisp boundaries/rings are untouched.
	var ridgeVal float32 = -1
	if edgeBits == 0 {
		// 1. Recover 1-subpixel in-set antennas smoothed below the 0.5 bilinear threshold.
		var inSub, escSub int
		var subBits uint64
		for gy := 1; gy <= 4; gy++ {
			for gx := 1; gx <= 2; gx++ {
				if inGrid[gy][gx] >= 0.5 {
					inSub++
					bx, by := (gx-1)*4, (gy-1)*2
					for py := by; py < by+2; py++ {
						for px := bx; px < bx+4; px++ {
							subBits |= uint64(1) << uint(63-(py*8+px))
						}
					}
				} else {
					escSub++
				}
			}
		}
		if inSub > 0 && escSub > 0 {
			edgeBits = subBits
			hasBoundary = true
		} else if escSub == 8 && isoSpan < 1.5 {
			// 2. Discrete Laplacian ridge detector on raw 6x4 log2(v+1) values.
			// Zero on flat linear gradients, spikes sharply on 1px filaments
			// and dim tendrils that never cross an integer contour ring.
			invFreq := 1.0 / contourFreq
			const ridgeThresh = 0.035
			var bestLap float64
			for gy := 1; gy <= 4; gy++ {
				for gx := 1; gx <= 2; gx++ {
					if inGrid[gy-1][gx] >= 0.5 || inGrid[gy+1][gx] >= 0.5 ||
						inGrid[gy][gx-1] >= 0.5 || inGrid[gy][gx+1] >= 0.5 {
						continue
					}
					c := isoGrid[gy][gx]
					avg := 0.25 * (isoGrid[gy-1][gx] + isoGrid[gy+1][gx] + isoGrid[gy][gx-1] + isoGrid[gy][gx+1])
					lap := math.Abs(c-avg) * invFreq
					if lap >= ridgeThresh {
						hasRidge = true
						bx, by := (gx-1)*4, (gy-1)*2
						for py := by; py < by+2; py++ {
							for px := bx; px < bx+4; px++ {
								edgeBits |= uint64(1) << uint(63-(py*8+px))
							}
						}
						if lap > bestLap {
							bestLap = lap
							ridgeVal = buf.Vals[gyCoords[gy]*buf.W+gxCoords[gx]]
						}
					}
				}
			}
		}
	}

	if edgeBits == 0 {
		if hasEscaped && shading.effectiveGlow(1) {
			var gCol color.Color
			if shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() {
				gCol = pal.ColorForSmoothShaded(maxEscVal, 1.0, palette.ModeTrueColor, scale, shading.Background)
			} else {
				noDither := shading
				noDither.DitherMode = palette.DitherNone
				gCol = pixelColor(buf, maxEscIdx, maxEscX, maxEscY, offX, offY, monoLo, monoHi, pal, noDither, scale)
			}
			if gCol != color.Default {
				bg := glowBGColor(gCol, shading, 0.65, 0.22, false)
				s.Put(x, row, " ", tcell.StyleDefault.Background(bg))
				return
			}
		}
		s.Put(x, row, " ", tcell.StyleDefault)
		return
	}

	ch := glyph.DefaultLineSet.FitLine(edgeBits)
	isMajorContour := hasContour && !hasRidge && bestLevel%3 == 0
	if shading.ColorMode == palette.ModeMono {
		st := tcell.StyleDefault
		if shading.UseAttrs {
			if hasBoundary {
				st = st.Bold(true)
			} else if !isMajorContour {
				st = st.Dim(true)
			}
		}
		s.Put(x, row, ch, st)
		return
	}

	var fg color.Color
	if !hasBoundary && (hasContour || hasRidge) {
		var isoVal float32
		if hasRidge && ridgeVal >= 0 {
			isoVal = ridgeVal
		} else {
			// Exact isoline-level coloring: every cell along ring bestLevel gets
			// the exact same solid color, eliminating 16-color flicker.
			// The tiny +1e-6 keeps discrete stop boundaries from rounding down.
			isoVal = float32(math.Exp2((float64(bestLevel)+1e-6)/contourFreq) - 1.0)
			if isoVal < 0 {
				isoVal = 0
			}
		}
		if shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() {
			fg = pal.ColorForSmoothShaded(isoVal, 1.0, palette.ModeTrueColor, scale, shading.Background)
		} else if pal.IsMonotonic() {
			fg = pal.ColorForSmoothMonotonic(isoVal, 1.0, x0+offX, y0+offY, monoLo, monoHi, false, shading.ColorMode, shading.ColorScheme)
		} else if shading.ColorMode == palette.ModeTrueColor && pal.IsDiscrete() {
			fg = pal.ColorForSmoothDiscreteScheme(isoVal, scale, shading.ColorScheme)
		} else {
			fg = pal.ColorForSmoothShaded(isoVal, 1.0, shading.ColorMode, scale, shading.Background)
		}
	} else {
		if !hasEscaped {
			// Boundary cell whose inner 2x4 is all in-set: borrow an escaped halo pixel.
			for gy, sy := range gyCoords {
				for gx, sx := range gxCoords {
					if inGrid[gy][gx] < 0.5 {
						idx := sy*buf.W + sx
						if !hasEscaped || buf.Vals[idx] > maxEscVal {
							hasEscaped = true
							maxEscVal = buf.Vals[idx]
							maxEscIdx = idx
							maxEscX, maxEscY = sx, sy
						}
					}
				}
			}
		}
		if hasEscaped {
			if shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() {
				fg = pal.ColorForSmoothShaded(maxEscVal, 1.0, palette.ModeTrueColor, scale, shading.Background)
			} else {
				noDither := shading
				noDither.DitherMode = palette.DitherNone
				fg = pixelColor(buf, maxEscIdx, maxEscX, maxEscY, offX, offY, monoLo, monoHi, pal, noDither, scale)
			}
		}
	}
	if fg == color.Default {
		fg = invertedInteriorColor(shading.ColorMode, shading.ColorScheme, palette.RGB{
			R: 255 - shading.Background.R,
			G: 255 - shading.Background.G,
			B: 255 - shading.Background.B,
		})
	}
	fg = ensureLineContrast(fg, shading.Background, shading.ColorMode)
	isDim := shading.UseAttrs && !hasBoundary && !isMajorContour
	bg := color.Default
	if shading.effectiveGlow(1) {
		bg = glowBGColor(fg, shading, 0.65, 0.22, isDim)
	}
	st := tcell.StyleDefault.Background(bg).Foreground(fg)
	if shading.UseAttrs {
		if hasBoundary {
			st = st.Bold(true)
		} else if isDim {
			st = st.Dim(true)
		}
	}
	s.Put(x, row, ch, st)
}

type pcbCell struct {
	active      bool
	inFrac      float64
	hasIsoLevel bool
	isoLevel    int
	hasBoundary bool
	hasContour  bool
	hasRidge    bool
	level       int
	isoVal      float32
	hasEscaped  bool
	maxEscVal   float32
	maxEscIdx   int
	maxEscX     int
	maxEscY     int
	fg          color.Color
}

// pcbGlyph picks a connected light PCB signal trace, double power bus,
// or tiny circular via/pad for a cell given its 4-neighbor connectivity
// bitmask (up=1, right=2, down=4, left=8).
func pcbGlyph(mask uint8, isBoundary, isMajor bool) string {
	switch mask {
	case 0, 1, 2, 4, 8: // isolated via or dead-end solder pad
		if isBoundary {
			return "●"
		}
		if isMajor {
			return "○"
		}
		return "◦"
	case 1 | 4: // vertical trace / bus
		if isMajor {
			return "║"
		}
		return "│"
	case 2 | 8: // horizontal trace / bus
		if isMajor {
			return "═"
		}
		return "─"
	case 2 | 4: // down + right
		if isMajor {
			return "╔"
		}
		return "┌"
	case 4 | 8: // down + left
		if isMajor {
			return "╗"
		}
		return "┐"
	case 1 | 2: // up + right
		if isMajor {
			return "╚"
		}
		return "└"
	case 1 | 8: // up + left
		if isMajor {
			return "╝"
		}
		return "┘"
	case 1 | 2 | 4: // tee right
		if isMajor {
			return "╠"
		}
		return "├"
	case 1 | 4 | 8: // tee left
		if isMajor {
			return "╣"
		}
		return "┤"
	case 2 | 4 | 8: // tee down
		if isMajor {
			return "╦"
		}
		return "┬"
	case 1 | 2 | 8: // tee up
		if isMajor {
			return "╩"
		}
		return "┴"
	default: // 4-way junction
		if isMajor {
			return "╬"
		}
		return "┼"
	}
}

func isPCBVia(ch string) bool {
	return ch == "●" || ch == "○" || ch == "◦"
}

func highlightPCBVia(fg color.Color, mode palette.ColorMode, scheme palette.ColorScheme) color.Color {
	if mode != palette.ModeTrueColor && mode != palette.Mode256 {
		return fg
	}
	if fg == color.Default {
		return fg
	}
	r, g, b := fg.RGB()
	var nr, ng, nb uint8
	if scheme == palette.SchemeLight {
		// Deepen slightly toward charcoal ink on light themes.
		nr = uint8((int(r)*55 + 18*45) / 100)
		ng = uint8((int(g)*55 + 32*45) / 100)
		nb = uint8((int(b)*55 + 24*45) / 100)
	} else {
		// Brighten pads/vias toward warm silver-gold so they pop off the dark board.
		nr = uint8((int(r)*45 + 248*55) / 100)
		ng = uint8((int(g)*45 + 242*55) / 100)
		nb = uint8((int(b)*45 + 216*55) / 100)
	}
	if mode == palette.Mode256 {
		return palette.NearestXTerm256(nr, ng, nb)
	}
	return color.NewRGBColor(int32(nr), int32(ng), int32(nb))
}

// metroGlyph picks a rounded transit-map rail, heavy trunk line, or circular
// station/interchange marker for a 4-neighbor connectivity bitmask
// (up=1, right=2, down=4, left=8).
func metroGlyph(mask uint8, isBoundary, isMajor bool) string {
	heavy := isBoundary || isMajor
	switch mask {
	case 0, 1, 2, 4, 8: // isolated station or terminus
		if isBoundary {
			return "●"
		}
		if isMajor {
			return "◎"
		}
		return "○"
	case 1 | 4: // vertical
		if heavy {
			return "┃"
		}
		return "│"
	case 2 | 8: // horizontal
		if heavy {
			return "━"
		}
		return "─"
	case 2 | 4: // down + right (rounded bend)
		return "╭"
	case 4 | 8: // down + left (rounded bend)
		return "╮"
	case 1 | 2: // up + right (rounded bend)
		return "╰"
	case 1 | 8: // up + left (rounded bend)
		return "╯"
	case 1 | 2 | 4: // tee right
		if heavy {
			return "┣"
		}
		return "├"
	case 1 | 4 | 8: // tee left
		if heavy {
			return "┫"
		}
		return "┤"
	case 2 | 4 | 8: // tee down
		if heavy {
			return "┳"
		}
		return "┬"
	case 1 | 2 | 8: // tee up
		if heavy {
			return "┻"
		}
		return "┴"
	default: // 4-way interchange junction
		if heavy {
			return "╋"
		}
		return "┼"
	}
}

// presentMetroGrid renders GlyphMetro across the full terminal (sw x sh).
func presentMetroGrid(
	s cellSink, buf *fractal.FrameBuffer,
	sw, sh, offX, offY int,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
) {
	presentContourGridRect(s, buf, sw, sh, 0, sw-1, 0, sh-1, offX, offY, pal, shading, scale, monoLo, monoHi, true)
}

// presentMetroGridRect renders GlyphMetro for cells in [cx0..cx1, cy0..cy1].
func presentMetroGridRect(
	s cellSink, buf *fractal.FrameBuffer,
	sw, sh, cx0, cx1, cy0, cy1, offX, offY int,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
) {
	presentContourGridRect(s, buf, sw, sh, cx0, cx1, cy0, cy1, offX, offY, pal, shading, scale, monoLo, monoHi, true)
}

// presentPCBGrid renders GlyphPCB across the full terminal (sw x sh).
func presentPCBGrid(
	s cellSink, buf *fractal.FrameBuffer,
	sw, sh, offX, offY int,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
) {
	presentContourGridRect(s, buf, sw, sh, 0, sw-1, 0, sh-1, offX, offY, pal, shading, scale, monoLo, monoHi, false)
}

// presentPCBGridRect renders GlyphPCB for cells in [cx0..cx1, cy0..cy1].
func presentPCBGridRect(
	s cellSink, buf *fractal.FrameBuffer,
	sw, sh, cx0, cx1, cy0, cy1, offX, offY int,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
) {
	presentContourGridRect(s, buf, sw, sh, cx0, cx1, cy0, cy1, offX, offY, pal, shading, scale, monoLo, monoHi, false)
}

// presentContourGridRect renders GlyphPCB or GlyphMetro for cells in
// [cx0..cx1, cy0..cy1], sampling a 1-cell halo so neighbor connections match
// the full-screen pass while keeping incremental dirty-block pans O(dirty area).
func presentContourGridRect(
	s cellSink, buf *fractal.FrameBuffer,
	sw, sh, cx0, cx1, cy0, cy1, offX, offY int,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
	metro bool,
) {
	if sw <= 0 || sh <= 0 || cx0 > cx1 || cy0 > cy1 {
		return
	}
	cx0 = max(cx0, 0)
	cy0 = max(cy0, 0)
	cx1 = min(cx1, sw-1)
	cy1 = min(cy1, sh-1)
	halo := 1
	if metro {
		halo = 3
	}
	gx0 := max(cx0-halo, 0)
	gy0 := max(cy0-halo, 0)
	gx1 := min(cx1+halo, sw-1)
	gy1 := min(cy1+halo, sh-1)
	gw := gx1 - gx0 + 1
	gh := gy1 - gy0 + 1

	subW, subH := sw*2, sh*4
	contourFreq := 1.9 * palette.LogColorFreq * max(scale, 0.1)
	if pal.IsDiscrete() && !pal.IsMonotonic() {
		if n := pal.StopCount(shading.ColorMode, shading.ColorScheme); n > 0 {
			contourFreq = float64(n) * palette.LogColorFreq * max(scale, 0.1)
		}
	}
	if metro {
		contourFreq *= 0.65 // extra breathing room between transit loops
	}

	grid := make([]pcbCell, gw*gh)
	for row := gy0; row <= gy1; row++ {
		y0 := ((row*4 + 0) * buf.H) / subH
		y1 := ((row*4 + 1) * buf.H) / subH
		y2 := ((row*4 + 2) * buf.H) / subH
		y3 := ((row*4 + 3) * buf.H) / subH
		gyCoords := [6]int{max(y0-1, 0), y0, y1, y2, y3, min(y3+1, buf.H-1)}

		for x := gx0; x <= gx1; x++ {
			x0 := ((x*2 + 0) * buf.W) / subW
			x1 := ((x*2 + 1) * buf.W) / subW
			gxCoords := [4]int{max(x0-1, 0), x0, x1, min(x1+1, buf.W-1)}

			var inGrid [6][4]float64
			var isoGrid [6][4]float64
			var mc pcbCell

			for gy, sy := range gyCoords {
				rowOff := sy * buf.W
				for gx, sx := range gxCoords {
					idx := rowOff + sx
					if buf.States[idx] == fractal.PixelEmpty || buf.Vals[idx] < 0 {
						inGrid[gy][gx] = 1.0
					} else {
						v := buf.Vals[idx]
						isoGrid[gy][gx] = math.Log2(float64(v)+1.0) * contourFreq
						if gy >= 1 && gy <= 4 && gx >= 1 && gx <= 2 {
							if !mc.hasEscaped || v > mc.maxEscVal {
								mc.hasEscaped = true
								mc.maxEscVal = v
								mc.maxEscIdx = idx
								mc.maxEscX, mc.maxEscY = sx, sy
							}
						}
					}
				}
			}

			// Evaluate 2x4 inner subpixels for boundary crossing or iso-contour span.
			var inSub, escSub int
			var minIso, maxIso float64
			hasIso := false
			for gy := 1; gy <= 4; gy++ {
				for gx := 1; gx <= 2; gx++ {
					if inGrid[gy][gx] >= 0.5 {
						inSub++
					} else {
						escSub++
						iv := isoGrid[gy][gx]
						if !hasIso {
							minIso, maxIso = iv, iv
							hasIso = true
						} else {
							if iv < minIso {
								minIso = iv
							}
							if iv > maxIso {
								maxIso = iv
							}
						}
					}
				}
			}

			mc.inFrac = float64(inSub) / 8.0
			if inSub > 0 && escSub > 0 {
				if !metro {
					mc.active = true
					mc.hasBoundary = true
				}
			} else if escSub == 8 && hasIso {
				isoSpan := maxIso - minIso
				if metro {
					// Record the cell's average contour band; edges between
					// differing bands are traced after the full grid is built
					// so steep spiral arms never fill with solid ╋ waffles.
					var sumIso float64
					for gy := 1; gy <= 4; gy++ {
						for gx := 1; gx <= 2; gx++ {
							sumIso += isoGrid[gy][gx]
						}
					}
					mc.hasIsoLevel = true
					mc.isoLevel = int(math.Floor(sumIso / 8.0))
				} else {
					// Adaptive thinning so dense spirals remain legible transit loops.
					step := 1
					switch {
					case isoSpan >= 10.0:
						step = 8
					case isoSpan >= 5.0:
						step = 4
					case isoSpan >= 2.2:
						step = 2
					}
					// Check both inner span and immediate 4-neighbors for an integer crossing.
					nMin, nMax := minIso, maxIso
					for _, pt := range [4][2]int{{0, 1}, {5, 1}, {2, 0}, {2, 3}} {
						if inGrid[pt[0]][pt[1]] < 0.5 {
							iv := isoGrid[pt[0]][pt[1]]
							if iv < nMin {
								nMin = iv
							}
							if iv > nMax {
								nMax = iv
							}
						}
					}
					stepF := float64(step)
					lo := int(math.Floor(nMin / stepF))
					hi := int(math.Floor(nMax / stepF))
					if hi > lo {
						bestPri := -1
						bestLvl := 0
						for k := (lo + 1) * step; k <= hi*step; k += step {
							pri := contourLevelPriority(k)
							if pri > bestPri || (pri == bestPri && k > bestLvl) {
								bestPri = pri
								bestLvl = k
							}
						}
						mc.active = true
						mc.hasContour = true
						mc.level = bestLvl
						mc.isoVal = float32(math.Exp2((float64(bestLvl)+1e-6)/contourFreq) - 1.0)
						if mc.isoVal < 0 {
							mc.isoVal = 0
						}
					} else if !metro && isoSpan < 1.5 {
						// Recover thin ridges/filaments as isolated station spurs.
						invFreq := 1.0 / contourFreq
						const ridgeThresh = 0.045
						var bestLap float64
						for gy := 1; gy <= 4; gy++ {
							for gx := 1; gx <= 2; gx++ {
								if inGrid[gy-1][gx] >= 0.5 || inGrid[gy+1][gx] >= 0.5 ||
									inGrid[gy][gx-1] >= 0.5 || inGrid[gy][gx+1] >= 0.5 {
									continue
								}
								c := isoGrid[gy][gx]
								avg := 0.25 * (isoGrid[gy-1][gx] + isoGrid[gy+1][gx] + isoGrid[gy][gx-1] + isoGrid[gy][gx+1])
								lap := math.Abs(c-avg) * invFreq
								if lap >= ridgeThresh && lap > bestLap {
									bestLap = lap
									mc.active = true
									mc.hasRidge = true
									mc.isoVal = buf.Vals[gyCoords[gy]*buf.W+gxCoords[gx]]
								}
							}
						}
					}
				}
			}

			grid[(row-gy0)*gw+(x-gx0)] = mc
		}
	}

	// For metro, apply a 3x3 Gaussian-like low-pass filter to inFrac before
	// tracing silhouette edges so sub-cell filament noise melts into clean,
	// sweeping transit loops instead of waffle grids.
	if metro {
		smoothIn := make([]bool, gw*gh)
		for row := gy0; row <= gy1; row++ {
			for x := gx0; x <= gx1; x++ {
				var sum, wSum float64
				for dy := -1; dy <= 1; dy++ {
					nr := row + dy
					if nr < gy0 || nr > gy1 {
						continue
					}
					for dx := -1; dx <= 1; dx++ {
						nx := x + dx
						if nx < gx0 || nx > gx1 {
							continue
						}
						w := 1.0
						if dx == 0 && dy == 0 {
							w = 4.0
						} else if dx == 0 || dy == 0 {
							w = 2.0
						}
						sum += grid[(nr-gy0)*gw+(nx-gx0)].inFrac * w
						wSum += w
					}
				}
				smoothIn[(row-gy0)*gw+(x-gx0)] = wSum > 0 && (sum/wSum) >= 0.5
			}
		}
		for row := gy0; row < gy1; row++ {
			for x := gx0; x < gx1; x++ {
				idx := (row-gy0)*gw + (x - gx0)
				cur := smoothIn[idx]
				if cur != smoothIn[idx+1] || cur != smoothIn[idx+gw] {
					grid[idx].active = true
					grid[idx].hasBoundary = true
					grid[idx].hasContour = false
					grid[idx].hasRidge = false
					continue
				}
				c := grid[idx]
				if !c.hasIsoLevel {
					continue
				}
				r := grid[idx+1]
				d := grid[idx+gw]
				if (r.hasIsoLevel && r.isoLevel != c.isoLevel) || (d.hasIsoLevel && d.isoLevel != c.isoLevel) {
					grid[idx].active = true
					grid[idx].hasContour = true
					grid[idx].level = c.isoLevel
					grid[idx].isoVal = float32(math.Exp2((float64(c.isoLevel)+1e-6)/contourFreq) - 1.0)
					if grid[idx].isoVal < 0 {
						grid[idx].isoVal = 0
					}
				}
			}
		}
	}

	pcbGlowBG := func(c color.Color, isTrace, isDim bool) color.Color {
		if metro {
			if isTrace {
				return glowBGColor(c, shading, 0.40, 0.14, isDim)
			}
			return color.Default
		}
		if isTrace {
			return glowBGColor(c, shading, 0.55, 0.16, isDim)
		}
		return glowBGColor(c, shading, 0.12, 0.04, false)
	}

	connects := func(a, b pcbCell) bool {
		if !b.active {
			return false
		}
		if a.hasBoundary && b.hasBoundary {
			return true
		}
		if a.hasContour && b.hasContour && a.level == b.level {
			return true
		}
		if a.hasRidge && b.hasRidge {
			return true
		}
		return false
	}

	at := func(x, row int) pcbCell {
		return grid[(row-gy0)*gw+(x-gx0)]
	}
	for row := cy0; row <= cy1; row++ {
		y0 := ((row*4 + 0) * buf.H) / subH
		for x := cx0; x <= cx1; x++ {
			x0 := ((x*2 + 0) * buf.W) / subW
			mc := at(x, row)
			if !mc.active {
				if !metro && mc.hasEscaped && shading.effectiveGlow(1) {
					var gCol color.Color
					if shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() {
						gCol = pal.ColorForSmoothShaded(mc.maxEscVal, 1.0, palette.ModeTrueColor, scale, shading.Background)
					} else {
						noDither := shading
						noDither.DitherMode = palette.DitherNone
						gCol = pixelColor(buf, mc.maxEscIdx, mc.maxEscX, mc.maxEscY, offX, offY, monoLo, monoHi, pal, noDither, scale)
					}
					if gCol != color.Default {
						s.Put(x, row, " ", tcell.StyleDefault.Background(pcbGlowBG(gCol, false, false)))
						continue
					}
				}
				s.Put(x, row, " ", tcell.StyleDefault)
				continue
			}

			var mask uint8
			if row > gy0 && connects(mc, at(x, row-1)) {
				mask |= 1
			}
			if x < gx1 && connects(mc, at(x+1, row)) {
				mask |= 2
			}
			if row < gy1 && connects(mc, at(x, row+1)) {
				mask |= 4
			}
			if x > gx0 && connects(mc, at(x-1, row)) {
				mask |= 8
			}
			// If a cell has no exact cardinal neighbors, check diagonal
			// corner-to-corner links (NW/SE, SW/NE) so sloped transit legs
			// connect cleanly with ╱, ╲, or ╳ instead of breaking into dots.
			isMajor := mc.hasContour && !mc.hasRidge && mc.level%3 == 0
			nw := row > gy0 && x > gx0 && connects(mc, at(x-1, row-1))
			ne := row > gy0 && x < gx1 && connects(mc, at(x+1, row-1))
			swN := row < gy1 && x > gx0 && connects(mc, at(x-1, row+1))
			se := row < gy1 && x < gx1 && connects(mc, at(x+1, row+1))
			ch := ""
			if !metro && mask == 0 {
				back := nw || se
				slash := ne || swN
				switch {
				case back && slash:
					ch = "╳"
				case slash:
					ch = "╱"
				case back:
					ch = "╲"
				}
			} else if !metro && !isMajor {
				// Promote 2-neighbor staircase corners into 45° diagonal traces
				// when the path continues diagonally across the opposite corner.
				switch mask {
				case 1 | 2: // up + right
					if swN {
						ch = "╱"
					}
				case 4 | 8: // down + left
					if ne {
						ch = "╱"
					}
				case 1 | 8: // up + left
					if se {
						ch = "╲"
					}
				case 2 | 4: // down + right
					if nw {
						ch = "╲"
					}
				}
			}
			// If neither exact cardinal nor diagonal neighbors matched, connect
			// to any active cardinal neighbor so rings don't shatter into dots.
			if ch == "" && mask == 0 {
				if row > gy0 && at(x, row-1).active {
					mask |= 1
				}
				if x < gx1 && at(x+1, row).active {
					mask |= 2
				}
				if row < gy1 && at(x, row+1).active {
					mask |= 4
				}
				if x > gx0 && at(x-1, row).active {
					mask |= 8
				}
			}
			if ch == "" {
				if metro {
					ch = metroGlyph(mask, mc.hasBoundary, isMajor)
				} else {
					ch = pcbGlyph(mask, mc.hasBoundary, isMajor)
				}
			}

			if shading.ColorMode == palette.ModeMono {
				st := tcell.StyleDefault
				if shading.UseAttrs {
					if mc.hasBoundary {
						st = st.Bold(true)
					} else if !isMajor {
						st = st.Dim(true)
					}
				}
				s.Put(x, row, ch, st)
				continue
			}

			var fg color.Color
			if metro {
				// World-space golden-ratio hue per contour level so every
				// connected loop reads as one solid transit line ("Red Line",
				// "Blue Line"...) without flickering during pans.
				t := math.Mod(math.Abs(float64(mc.level))*0.61803398875, 1.0)
				if mc.hasBoundary {
					t = 0.08
				}
				fg = pal.SwatchColor(t, shading.ColorMode, shading.ColorScheme)
			} else if !mc.hasBoundary && (mc.hasContour || mc.hasRidge) {
				if shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() {
					fg = pal.ColorForSmoothShaded(mc.isoVal, 1.0, palette.ModeTrueColor, scale, shading.Background)
				} else if pal.IsMonotonic() {
					fg = pal.ColorForSmoothMonotonic(mc.isoVal, 1.0, x0+offX, y0+offY, monoLo, monoHi, false, shading.ColorMode, shading.ColorScheme)
				} else if shading.ColorMode == palette.ModeTrueColor && pal.IsDiscrete() {
					fg = pal.ColorForSmoothDiscreteScheme(mc.isoVal, scale, shading.ColorScheme)
				} else {
					fg = pal.ColorForSmoothShaded(mc.isoVal, 1.0, shading.ColorMode, scale, shading.Background)
				}
			} else if mc.hasEscaped {
				if shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() {
					fg = pal.ColorForSmoothShaded(mc.maxEscVal, 1.0, palette.ModeTrueColor, scale, shading.Background)
				} else {
					noDither := shading
					noDither.DitherMode = palette.DitherNone
					fg = pixelColor(buf, mc.maxEscIdx, mc.maxEscX, mc.maxEscY, offX, offY, monoLo, monoHi, pal, noDither, scale)
				}
			}
			if fg == color.Default {
				fg = invertedInteriorColor(shading.ColorMode, shading.ColorScheme, palette.RGB{
					R: 255 - shading.Background.R,
					G: 255 - shading.Background.G,
					B: 255 - shading.Background.B,
				})
			}
			if !metro && isPCBVia(ch) {
				fg = highlightPCBVia(fg, shading.ColorMode, shading.ColorScheme)
			}
			fg = ensureLineContrast(fg, shading.Background, shading.ColorMode)
			isDim := shading.UseAttrs && !mc.hasBoundary && !isMajor
			bg := color.Default
			if shading.effectiveGlow(1) {
				bg = pcbGlowBG(fg, true, isDim)
			}
			st := tcell.StyleDefault.Background(bg).Foreground(fg)
			if shading.UseAttrs {
				if mc.hasBoundary {
					st = st.Bold(true)
				} else if isDim {
					st = st.Dim(true)
				}
			}
			s.Put(x, row, ch, st)
		}
	}
}
