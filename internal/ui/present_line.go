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

	lineGlowBG := func(c color.Color) color.Color {
		if shading.ColorScheme == palette.SchemeLight {
			return palette.PastelBGColor(c, shading.Background, 0.22, shading.ColorMode)
		}
		alpha := fineDimBGForMode(shading.ColorMode, shading.ColorScheme) * 0.65
		return palette.DimmedBGColor(c, shading.Background, alpha, shading.ColorMode)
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
				bg := lineGlowBG(gCol)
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
	bg := color.Default
	if shading.effectiveGlow(1) {
		bg = lineGlowBG(fg)
	}
	st := tcell.StyleDefault.Background(bg).Foreground(fg)
	if shading.UseAttrs {
		if hasBoundary {
			st = st.Bold(true)
		} else if !isMajorContour {
			st = st.Dim(true)
		}
	}
	s.Put(x, row, ch, st)
}
