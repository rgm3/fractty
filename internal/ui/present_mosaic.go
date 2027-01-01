// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/glyph"
	"github.com/rgm3/fractty/internal/palette"
)

func putBagCell(
	s cellSink, buf *fractal.FrameBuffer,
	x, row, x0, x1, y0, y1, y2, y3 int,
	mLo, mInv float64,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64, bag *glyph.GlyphBag,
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
	isSmoothTC := shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() && shading.DitherMode != palette.DitherBayer

	var targetLin [8][3]float64
	var qs [8]color.Color
	var mixPair glyph.ColorPair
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
			mixPair = glyph.ColorPair{BG: c0, FG: c1}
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

	var pairsBuf [4]glyph.ColorPair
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
func cellTopColorPairs(stops [8]color.Color, maxStops int, dst []glyph.ColorPair) []glyph.ColorPair {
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
		return append(dst, glyph.ColorPair{BG: uniq[0], FG: uniq[0]})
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
			dst = append(dst, glyph.ColorPair{BG: uniq[i], FG: uniq[j]})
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
	isSmoothTC := shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() && shading.DitherMode != palette.DitherBayer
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

type mosaicFillMode uint8

const (
	mosaicFillNone  mosaicFillMode = iota // emit solid background space
	mosaicFillShade                       // Unicode ░▒▓ ordered-dithered blend (mosaic)
	mosaicFillASCII                       // pure ASCII ordered-dithered blend (ascii-hd)
)

func putMosaicCell(
	s cellSink, buf *fractal.FrameBuffer,
	x, row, x0, x1, y0, y1, y2, y3, offX, offY int,
	mLo, mInv float64,
	pal palette.Palette, shading ShadingState, scale float64,
	monoLo, monoHi float64,
	set *glyph.MosaicSet, fillMode mosaicFillMode,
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
			if fillMode == mosaicFillASCII {
				// Use normalized 2x4 coverage fitting on edges/features instead
				// of coarse 2x4 Bayer blocks against unnormalized 8x8 Hamming
				// distance (which collapses midtones to ',', 'N', '%', '@').
				// On smooth uniform cells, fall back to Bayer-dithered
				// DefaultASCIIFillRamp so flat bands don't collapse to '|', 'I'.
				minT, maxT := ts[0], ts[0]
				for k := 1; k < 8; k++ {
					if ts[k] < minT {
						minT = ts[k]
					}
					if ts[k] > maxT {
						maxT = ts[k]
					}
				}
				var ch string
				if maxT-minT < 0.15 {
					var useUpper bool
					ch, useUpper = palette.ASCIIFillCell(sum*0.125, palette.BayerThreshold(x+offX/2, row+offY/4), true)
					if useUpper {
						ch = "@"
					}
				} else {
					ch = glyph.DefaultASCIIFitBag.FitMono(ts)
				}
				if ch == " " {
					attr = palette.AttrNone
				}
				s.Put(x, row, ch, applyCellAttr(tcell.StyleDefault, attr))
				return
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
	isSmoothTC := shading.ColorMode == palette.ModeTrueColor && !pal.IsDiscrete() && shading.DitherMode != palette.DitherBayer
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
	// shade blocks (mosaic) or printable ASCII glyphs (ascii-hd) instead of
	// leaving flat posterized bands.
	putMosaicFill := func(flatColor color.Color) {
		if fillMode == mosaicFillNone || isSmoothTC || shading.DitherMode != palette.DitherBayer {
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
		var fillCh string
		var useUpper bool
		if fillMode == mosaicFillASCII {
			fillCh, useUpper = palette.ASCIIFillCell(frac, cellThresh, true)
		} else {
			fillCh, useUpper = palette.ShadeMixCell(frac, cellThresh, true)
		}
		if useUpper {
			if fillMode == mosaicFillASCII {
				s.Put(x, row, "@", tcell.StyleDefault.Background(bg).Foreground(fg))
				return
			}
			s.Put(x, row, " ", tcell.StyleDefault.Background(fg).Foreground(fg))
			return
		}
		if fillCh == " " {
			s.Put(x, row, " ", tcell.StyleDefault.Background(bg).Foreground(bg))
			return
		}
		s.Put(x, row, fillCh, tcell.StyleDefault.Background(bg).Foreground(fg))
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
		if fillMode == mosaicFillASCII && ch != " " {
			fg = boostASCIITrueColorContrast(bg, fg, shading.Background)
		}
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
	var pairsBuf [6]glyph.ColorPair
	pairs := cellTopColorPairs(innerQ, 4, pairsBuf[:0])

	bgPolarity := 0
	if fillMode == mosaicFillASCII {
		bgPolarity = -1
		if shading.ColorScheme == palette.SchemeLight {
			bgPolarity = 1
		}
		if shading.Invert {
			bgPolarity = -bgPolarity
		}
	}
	ch, bg, fg := set.FitMosaicColorPolarity(pixels, pairs, shading.Background, bgPolarity)
	if ch == " " || bg == fg {
		putMosaicFill(bg)
		return
	}
	s.Put(x, row, ch, tcell.StyleDefault.Background(bg).Foreground(fg))
}

func (s ShadingState) activeGlyphBag() *glyph.GlyphBag {
	if s.GlyphMode == palette.GlyphCustomBag {
		return glyph.CachedGlyphBag(s.CustomGlyphs)
	}
	return glyph.DefaultASCIIFitBag
}

// boostASCIITrueColorContrast nudges fg away from bg in perceived luminance
// when the pair's contrast is too subtle to read ASCII glyphs over smooth
// truecolor gradients, while preserving hue and leaving high-contrast edges
// untouched.
func boostASCIITrueColorContrast(bg, fg color.Color, termBG palette.RGB) color.Color {
	const minContrast = 0.20
	var br, bgC, bb int32
	if bg == color.Default {
		br, bgC, bb = termBG.R, termBG.G, termBG.B
	} else {
		br, bgC, bb = bg.RGB()
	}
	fr, fgC, fb := fg.RGB()
	lum := func(r, g, b int32) float64 {
		return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
	}
	lBG := lum(br, bgC, bb)
	lFG := lum(fr, fgC, fb)
	if lFG-lBG >= minContrast || lBG-lFG >= minContrast {
		return fg
	}
	// Choose the direction with more headroom, matching the existing polarity
	// when both sides have room.
	lighten := lFG >= lBG
	if lighten && lBG > 1.0-minContrast {
		lighten = false
	} else if !lighten && lBG < minContrast {
		lighten = true
	}
	if lighten {
		target := lBG + minContrast
		denom := 1.0 - lFG
		if denom <= 1e-6 {
			return fg
		}
		t := min(max((target-lFG)/denom, 0.0), 1.0)
		return color.NewRGBColor(
			int32(float64(fr)+(255.0-float64(fr))*t+0.5),
			int32(float64(fgC)+(255.0-float64(fgC))*t+0.5),
			int32(float64(fb)+(255.0-float64(fb))*t+0.5),
		)
	}
	target := lBG - minContrast
	if lFG <= 1e-6 {
		return fg
	}
	t := min(max((lFG-target)/lFG, 0.0), 1.0)
	return color.NewRGBColor(
		int32(float64(fr)*(1.0-t)+0.5),
		int32(float64(fgC)*(1.0-t)+0.5),
		int32(float64(fb)*(1.0-t)+0.5),
	)
}
