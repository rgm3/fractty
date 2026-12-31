// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package glyph

import (
	"math"
	"math/bits"

	"github.com/gdamore/tcell/v3/color"
	"github.com/rgm3/fractty/internal/palette"
)

// MosaicSymbol holds a single geometric terminal glyph and its 8x8 binary
// coverage bitmap packed into a uint64 (MSB = top-left (0,0), LSB = bottom-right
// (7,7), row-major).
type MosaicSymbol struct {
	Ch      string
	Bits    uint64
	FGCount int
	BGCount int
}

// MosaicSet is a compiled collection of 8x8 binary geometric symbols used for
// fast popcount-shortlisted shape and color cell fitting.
type MosaicSet struct {
	Symbols     []MosaicSymbol
	NoFullBlock bool // skip '█' fallback in FitMosaicMono (for pure-ASCII sets)
}

func mosaicBit(px, py int) uint64 {
	return uint64(1) << (63 - (py*8 + px))
}

func vertMirror8x8(b uint64) uint64 {
	return bits.ReverseBytes64(b)
}

func horizMirror8x8(b uint64) uint64 {
	var out uint64
	for row := range 8 {
		shift := uint(56 - row*8)
		out |= uint64(bits.Reverse8(uint8(b>>shift))) << shift
	}
	return out
}

// halfPlane8x8 rasterizes an 8x8 bitmap filled on the side of line (x0,y0)->(x1,y1)
// containing the test point (tx, ty), where coordinates are in [0, 1]^2 with y
// increasing downward.
func halfPlane8x8(x0, y0, x1, y1, tx, ty float64) uint64 {
	dx, dy := x1-x0, y1-y0
	sign := dx*(ty-y0) - dy*(tx-x0)
	var b uint64
	for py := range 8 {
		y := (float64(py) + 0.5) / 8.0
		for px := range 8 {
			x := (float64(px) + 0.5) / 8.0
			v := dx*(y-y0) - dy*(x-x0)
			if (sign >= 0 && v >= 0) || (sign < 0 && v <= 0) {
				b |= mosaicBit(px, py)
			}
		}
	}
	return b
}

func buildDefaultMosaicSet() *MosaicSet {
	seen := make(map[uint64]bool, 180)
	var syms []MosaicSymbol
	add := func(r rune, b uint64) {
		if seen[b] {
			return
		}
		seen[b] = true
		fg := bits.OnesCount64(b)
		syms = append(syms, MosaicSymbol{
			Ch:      string(r),
			Bits:    b,
			FGCount: fg,
			BGCount: 64 - fg,
		})
	}

	// 1. Space (0 bits).
	add(' ', 0)

	// 2. Block Elements (U+2580..U+259F, excluding shade stipples ░▒▓ and █).
	const (
		topHalf   uint64 = 0xffffffff00000000
		botHalf   uint64 = 0x00000000ffffffff
		leftHalf  uint64 = 0xf0f0f0f0f0f0f0f0
		rightHalf uint64 = 0x0f0f0f0f0f0f0f0f
		quadUL           = topHalf & leftHalf
		quadUR           = topHalf & rightHalf
		quadLL           = botHalf & leftHalf
		quadLR           = botHalf & rightHalf
	)
	add('▀', topHalf)
	add('▄', botHalf)
	add('▌', leftHalf)
	add('▐', rightHalf)
	// Lower 1/8..7/8 blocks (▁..▇).
	for n := 1; n <= 7; n++ {
		if n == 4 {
			continue
		}
		var b uint64
		for py := 8 - n; py < 8; py++ {
			b |= uint64(0xff) << uint(56-py*8)
		}
		add(rune(0x2580+n), b)
	}
	// Left 7/8..1/8 blocks (▉..▏).
	for n := 1; n <= 7; n++ {
		if n == 4 {
			continue
		}
		rowMask := uint8(0xff << uint(8-n))
		var b uint64
		for py := range 8 {
			b |= uint64(rowMask) << uint(56-py*8)
		}
		add(rune(0x2590-n), b)
	}
	add('▔', 0xff00000000000000)
	add('▕', 0x0101010101010101)
	// Quadrants.
	add('▖', quadLL)
	add('▗', quadLR)
	add('▘', quadUL)
	add('▙', quadUL|quadLL|quadLR)
	add('▚', quadUL|quadLR)
	add('▛', quadUL|quadUR|quadLL)
	add('▜', quadUL|quadUR|quadLR)
	add('▝', quadUR)
	add('▞', quadUR|quadLL)
	add('▟', quadUR|quadLL|quadLR)

	// 3. Upper/Right Eighth Blocks (Unicode 13 Legacy Computing, U+1FB82..U+1FB8B)
	// and interior 1/8 vertical/horizontal bars (U+1FB70..U+1FB7B) for thin filaments.
	for i := range 6 {
		// Vertical 1/8 bar at column i+1 (U+1FB70..U+1FB75).
		colMask := uint8(0x80 >> uint(i+1))
		var b uint64
		for py := range 8 {
			b |= uint64(colMask) << uint(56-py*8)
		}
		add(rune(0x1fb70+i), b)
	}
	for i := range 6 {
		// Horizontal 1/8 bar at row i+1 (U+1FB76..U+1FB7B).
		add(rune(0x1fb76+i), uint64(0xff)<<uint(56-(i+1)*8))
	}
	upperCounts := [5]int{2, 3, 5, 6, 7}
	for i, n := range upperCounts {
		var b uint64
		for py := range n {
			b |= uint64(0xff) << uint(56-py*8)
		}
		add(rune(0x1fb82+i), b)
	}
	rightCounts := [5]int{2, 3, 5, 6, 7}
	for i, n := range rightCounts {
		rowMask := uint8((1 << uint(n)) - 1)
		var b uint64
		for py := range 8 {
			b |= uint64(rowMask) << uint(56-py*8)
		}
		add(rune(0x1fb87+i), b)
	}

	// 4. Sextants (2x3 solid mosaic blocks, U+1FB00..U+1FB3B).
	// Map 3 vertical thirds onto 8 rows symmetrically (3, 2, 3).
	sextantRow := [8]int{0, 0, 0, 1, 1, 2, 2, 2}
	for code := range 60 {
		mask := code + 1
		if mask >= 21 {
			mask++
		}
		if mask >= 42 {
			mask++
		}
		var b uint64
		for py := range 8 {
			sr := sextantRow[py]
			if (mask>>(sr*2))&1 != 0 {
				b |= uint64(0xf0) << uint(56-py*8)
			}
			if (mask>>(sr*2+1))&1 != 0 {
				b |= uint64(0x0f) << uint(56-py*8)
			}
		}
		add(rune(0x1fb00+code), b)
	}

	// 5. Smooth Mosaic Wedges (Unicode 13 Legacy Computing, U+1FB3C..U+1FB6F).
	const third = 1.0 / 3.0
	const twoThird = 2.0 / 3.0
	// Base family (0x1FB3C..0x1FB46): 5 lower-left triangles, 5 upper-left cutouts,
	// and 1 lower-right trapezoid.
	var base [11]uint64
	base[0] = halfPlane8x8(0, twoThird, 0.5, 1, 0, 1) // 0x1FB3C
	base[1] = halfPlane8x8(0, twoThird, 1.0, 1, 0, 1) // 0x1FB3D
	base[2] = halfPlane8x8(0, third, 0.5, 1, 0, 1)    // 0x1FB3E
	base[3] = halfPlane8x8(0, third, 1.0, 1, 0, 1)    // 0x1FB3F
	base[4] = halfPlane8x8(0, 0, 0.5, 1, 0, 1)        // 0x1FB40
	for i := range 5 {
		base[5+i] = ^vertMirror8x8(base[i]) // 0x1FB41..0x1FB45
	}
	base[10] = halfPlane8x8(0, twoThird, 1, third, 1, 1) // 0x1FB46

	for i := range 11 {
		add(rune(0x1fb3c+i), base[i])
		add(rune(0x1fb47+i), horizMirror8x8(base[i]))
	}
	// Upper families (0x1FB52..0x1FB5C and horizontal mirror 0x1FB5D..0x1FB67):
	// First 5 are vertical mirrors of base[5..9], next 5 are vertical mirrors of base[0..4],
	// and last is vertical mirror of base[10].
	var upper [11]uint64
	for i := range 5 {
		upper[i] = vertMirror8x8(base[5+i])
		upper[5+i] = vertMirror8x8(base[i])
	}
	upper[10] = vertMirror8x8(base[10])
	for i := range 11 {
		add(rune(0x1fb52+i), upper[i])
		add(rune(0x1fb5d+i), horizMirror8x8(upper[i]))
	}

	// Centered triangles (U+1FB6C..U+1FB6F) and their complements (U+1FB68..U+1FB6B).
	var triLeft, triTop, triRight, triBot uint64
	for py := range 8 {
		y := (float64(py) + 0.5) / 8.0
		for px := range 8 {
			x := (float64(px) + 0.5) / 8.0
			bit := mosaicBit(px, py)
			if x <= y && x <= 1-y {
				triLeft |= bit
			}
			if y <= x && y <= 1-x {
				triTop |= bit
			}
			if x >= y && x >= 1-y {
				triRight |= bit
			}
			if y >= x && y >= 1-x {
				triBot |= bit
			}
		}
	}
	add(0x1fb68, ^triLeft)
	add(0x1fb69, ^triTop)
	add(0x1fb6a, ^triRight)
	add(0x1fb6b, ^triBot)
	add(0x1fb6c, triLeft)
	add(0x1fb6d, triTop)
	add(0x1fb6e, triRight)
	add(0x1fb6f, triBot)

	// Diagonal hourglasses (U+1FB9A..U+1FB9B).
	add(0x1fb9a, triTop|triBot)
	add(0x1fb9b, triLeft|triRight)

	return &MosaicSet{Symbols: syms}
}

// DefaultMosaicSet is the compiled built-in 8x8 geometric symbol set used by
// GlyphMosaic (blocks, eighth-blocks, quadrants, sextants, and smooth wedges).
var DefaultMosaicSet = buildDefaultMosaicSet()

const mosaicShortlistMax = 8

// shortlist picks up to mosaicShortlistMax symbol indices with the smallest
// Hamming distance to cellBits (considering both normal and inverted polarities).
func (m *MosaicSet) shortlist(cellBits uint64) ([mosaicShortlistMax]int, int) {
	var idxs [mosaicShortlistMax]int
	var dists [mosaicShortlistMax]int
	for i := range dists {
		dists[i] = 65
	}
	count := 0

	for i, sym := range m.Symbols {
		hd := bits.OnesCount64(cellBits ^ sym.Bits)
		if inv := 64 - hd; inv < hd {
			hd = inv
		}
		if hd >= dists[mosaicShortlistMax-1] {
			continue
		}
		pos := min(count, mosaicShortlistMax-1)
		for pos > 0 && hd < dists[pos-1] {
			dists[pos] = dists[pos-1]
			idxs[pos] = idxs[pos-1]
			pos--
		}
		dists[pos] = hd
		idxs[pos] = i
		if count < mosaicShortlistMax {
			count++
		}
	}
	return idxs, count
}

// cellBitmap64 thresholds 64 linear-RGB pixels against the two pixels spanning
// the widest color-channel range (following chafa's contrasting-pair heuristic)
// into a packed 8x8 uint64 bitmap.
func cellBitmap64(pixels [64][3]float64) uint64 {
	var minIdx, maxIdx [3]int
	minVal := pixels[0]
	maxVal := pixels[0]
	for i := 1; i < 64; i++ {
		p := pixels[i]
		for ch := range 3 {
			if p[ch] < minVal[ch] {
				minVal[ch] = p[ch]
				minIdx[ch] = i
			}
			if p[ch] > maxVal[ch] {
				maxVal[ch] = p[ch]
				maxIdx[ch] = i
			}
		}
	}
	bestCh := 0
	bestRange := maxVal[0] - minVal[0]
	for ch := 1; ch < 3; ch++ {
		if r := maxVal[ch] - minVal[ch]; r > bestRange {
			bestRange = r
			bestCh = ch
		}
	}
	if bestRange <= 1e-9 {
		return 0
	}
	c0 := pixels[minIdx[bestCh]]
	c1 := pixels[maxIdx[bestCh]]
	var cellBits uint64
	for i := range 64 {
		p := pixels[i]
		d0 := (p[0]-c0[0])*(p[0]-c0[0]) + (p[1]-c0[1])*(p[1]-c0[1]) + (p[2]-c0[2])*(p[2]-c0[2])
		d1 := (p[0]-c1[0])*(p[0]-c1[0]) + (p[1]-c1[1])*(p[1]-c1[1]) + (p[2]-c1[2])*(p[2]-c1[2])
		cellBits <<= 1
		if d1 < d0 {
			cellBits |= 1
		}
	}
	return cellBits
}

// FitMosaicMono picks the symbol in m whose 8x8 binary bitmap best matches the
// thresholded 8x8 monochrome cell bitmap cellBits (without inverting polarity,
// since monochrome cells have fixed terminal foreground/background).
func (m *MosaicSet) FitMosaicMono(cellBits uint64) string {
	bestCh := " "
	bestHD := 65
	for _, sym := range m.Symbols {
		hd := bits.OnesCount64(cellBits ^ sym.Bits)
		if hd < bestHD {
			bestHD = hd
			bestCh = sym.Ch
			if hd == 0 {
				return bestCh
			}
		}
	}
	// Check full block (all 64 bits set), which is omitted from MosaicSet in
	// favor of space+bg in color modes.
	if !m.NoFullBlock {
		if hd := bits.OnesCount64(^cellBits); hd < bestHD {
			return "█"
		}
	}
	return bestCh
}

// FitMosaicTrueColor chooses the (glyph, bg, fg) combination from m that
// minimizes squared linear-RGB error against the 64 subpixels using popcount
// shortlisting and exact per-region mean color extraction.
func (m *MosaicSet) FitMosaicTrueColor(pixels [64][3]float64, termBG palette.RGB, preserveDefaultBG bool) (string, color.Color, color.Color) {
	var sumAll [3]float64
	for i := range 64 {
		sumAll[0] += pixels[i][0]
		sumAll[1] += pixels[i][1]
		sumAll[2] += pixels[i][2]
	}
	meanAll := [3]float64{sumAll[0] / 64.0, sumAll[1] / 64.0, sumAll[2] / 64.0}
	cellBits := cellBitmap64(pixels)

	// Always include space (index 0) as the flat baseline, plus popcount shortlist.
	cands, nCands := m.shortlist(cellBits)

	var termBGLin [3]float64
	if preserveDefaultBG {
		termBGLin = palette.ColorLinearRGB(color.Default, termBG)
	}

	// Score = sum_k ||C_k - P_k||^2 - sum_k ||P_k||^2
	// For a binary mask with optimal region means B (on BGCount) and F (on FGCount),
	// that reduces exactly to -(BGCount*||B||^2 + FGCount*||F||^2).
	bestCh := " "
	bestB := meanAll
	bestF := meanAll
	bestScore := -64.0 * (meanAll[0]*meanAll[0] + meanAll[1]*meanAll[1] + meanAll[2]*meanAll[2])
	bestBGDist := math.MaxFloat64
	if preserveDefaultBG {
		dr, dg, db := meanAll[0]-termBGLin[0], meanAll[1]-termBGLin[1], meanAll[2]-termBGLin[2]
		bestBGDist = dr*dr + dg*dg + db*db
	}

	for ci := range nCands {
		sym := m.Symbols[cands[ci]]
		if sym.FGCount == 0 || sym.BGCount == 0 {
			continue
		}
		var sumFG [3]float64
		b := sym.Bits
		for b != 0 {
			idx := bits.LeadingZeros64(b)
			b &^= uint64(1) << uint(63-idx)
			p := pixels[idx]
			sumFG[0] += p[0]
			sumFG[1] += p[1]
			sumFG[2] += p[2]
		}
		invFG := 1.0 / float64(sym.FGCount)
		invBG := 1.0 / float64(sym.BGCount)
		fCol := [3]float64{sumFG[0] * invFG, sumFG[1] * invFG, sumFG[2] * invFG}
		bCol := [3]float64{(sumAll[0] - sumFG[0]) * invBG, (sumAll[1] - sumFG[1]) * invBG, (sumAll[2] - sumFG[2]) * invBG}
		score := -(float64(sym.BGCount)*(bCol[0]*bCol[0]+bCol[1]*bCol[1]+bCol[2]*bCol[2]) +
			float64(sym.FGCount)*(fCol[0]*fCol[0]+fCol[1]*fCol[1]+fCol[2]*fCol[2]))

		better := score < bestScore-1e-12
		bgDist := 0.0
		if preserveDefaultBG {
			dr, dg, db := bCol[0]-termBGLin[0], bCol[1]-termBGLin[1], bCol[2]-termBGLin[2]
			bgDist = dr*dr + dg*dg + db*db
			if !better && score <= bestScore+1e-12 && bgDist < bestBGDist-1e-12 {
				better = true
			}
		}
		if better {
			bestScore = score
			bestCh = sym.Ch
			bestB = bCol
			bestF = fCol
			bestBGDist = bgDist
		}
	}

	br, bg, bb := linToSRGB(bestB[0]), linToSRGB(bestB[1]), linToSRGB(bestB[2])
	fr, fg, fb := linToSRGB(bestF[0]), linToSRGB(bestF[1]), linToSRGB(bestF[2])
	if br == fr && bg == fg && bb == fb {
		bestCh = " "
	}
	bgColor := color.NewRGBColor(br, bg, bb)
	if preserveDefaultBG {
		dr, dg, db := br-termBG.R, bg-termBG.G, bb-termBG.B
		if dr >= -1 && dr <= 1 && dg >= -1 && dg <= 1 && db >= -1 && db <= 1 {
			bgColor = color.Default
		}
	}
	return bestCh, bgColor, color.NewRGBColor(fr, fg, fb)
}

// FitMosaicColor chooses the (glyph, bg, fg) combination from m and pairs
// (keeping color.Default strictly out of fg) that minimizes squared linear-RGB
// error against the 64 subpixels using popcount shortlisting.
func (m *MosaicSet) FitMosaicColor(pixels [64][3]float64, pairs []ColorPair, termBG palette.RGB) (string, color.Color, color.Color) {
	return m.FitMosaicColorPolarity(pixels, pairs, termBG, 0)
}

// FitMosaicColorPolarity is like FitMosaicColor, with an optional bgPolarity
// constraint: -1 keeps the darker color of each pair in bg (for dark-scheme
// ascii-hd so bright halo bricks don't break up silhouettes), +1 keeps the
// lighter color in bg (for light-scheme ascii-hd), and 0 evaluates both
// orientations. color.Default is always kept strictly out of fg.
func (m *MosaicSet) FitMosaicColorPolarity(pixels [64][3]float64, pairs []ColorPair, termBG palette.RGB, bgPolarity int) (string, color.Color, color.Color) {
	var sumAll [3]float64
	for i := range 64 {
		sumAll[0] += pixels[i][0]
		sumAll[1] += pixels[i][1]
		sumAll[2] += pixels[i][2]
	}
	cellBits := cellBitmap64(pixels)
	cands, nCands := m.shortlist(cellBits)

	// Precompute sumFG for each shortlisted candidate once, then score all pairs
	// in O(1) per (candidate, pair) using the exact binary-mask error identity:
	// sum_k ||C_k - P_k||^2 - sum_k ||P_k||^2
	//   = BGCount*||B||^2 + FGCount*||F||^2 - 2*(B·sumBG + F·sumFG).
	var candSumFG [mosaicShortlistMax][3]float64
	for ci := range nCands {
		b := m.Symbols[cands[ci]].Bits
		var sf [3]float64
		for b != 0 {
			idx := bits.LeadingZeros64(b)
			b &^= uint64(1) << uint(63-idx)
			p := pixels[idx]
			sf[0] += p[0]
			sf[1] += p[1]
			sf[2] += p[2]
		}
		candSumFG[ci] = sf
	}

	bestCh := " "
	bestBG := color.Default
	bestFG := color.Default
	bestScore := math.MaxFloat64

	evalOriented := func(bg, fg color.Color, bgL, fgL [3]float64) {
		if fg == color.Default {
			return
		}
		bg2 := bgL[0]*bgL[0] + bgL[1]*bgL[1] + bgL[2]*bgL[2]
		fg2 := fgL[0]*fgL[0] + fgL[1]*fgL[1] + fgL[2]*fgL[2]
		// Always check flat space on bg.
		flatScore := 64.0*bg2 - 2.0*(bgL[0]*sumAll[0]+bgL[1]*sumAll[1]+bgL[2]*sumAll[2])
		if flatScore < bestScore-1e-12 {
			bestScore = flatScore
			bestCh = " "
			bestBG = bg
			bestFG = bg
		}
		for ci := range nCands {
			sym := m.Symbols[cands[ci]]
			if sym.FGCount == 0 {
				continue
			}
			sf := candSumFG[ci]
			sb0, sb1, sb2 := sumAll[0]-sf[0], sumAll[1]-sf[1], sumAll[2]-sf[2]
			score := float64(sym.BGCount)*bg2 + float64(sym.FGCount)*fg2 -
				2.0*(bgL[0]*sb0+bgL[1]*sb1+bgL[2]*sb2+fgL[0]*sf[0]+fgL[1]*sf[1]+fgL[2]*sf[2])
			if score < bestScore-1e-12 {
				bestScore = score
				bestCh = sym.Ch
				bestBG = bg
				bestFG = fg
			}
		}
	}

	linLum := func(c [3]float64) float64 {
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	}

	for _, pair := range pairs {
		bgL := palette.ColorLinearRGB(pair.BG, termBG)
		fgL := palette.ColorLinearRGB(pair.FG, termBG)
		if pair.BG == pair.FG {
			bg2 := bgL[0]*bgL[0] + bgL[1]*bgL[1] + bgL[2]*bgL[2]
			score := 64.0*bg2 - 2.0*(bgL[0]*sumAll[0]+bgL[1]*sumAll[1]+bgL[2]*sumAll[2])
			if score < bestScore-1e-12 {
				bestScore = score
				bestCh = " "
				bestBG = pair.BG
				bestFG = pair.BG
			}
			continue
		}
		if bgPolarity == 0 {
			evalOriented(pair.BG, pair.FG, bgL, fgL)
			evalOriented(pair.FG, pair.BG, fgL, bgL)
			continue
		}
		lBG := linLum(bgL)
		lFG := linLum(fgL)
		if bgPolarity < 0 {
			if (lBG <= lFG && pair.FG != color.Default) || pair.BG == color.Default {
				evalOriented(pair.BG, pair.FG, bgL, fgL)
			} else {
				evalOriented(pair.FG, pair.BG, fgL, bgL)
			}
		} else {
			if (lBG >= lFG && pair.FG != color.Default) || pair.BG == color.Default {
				evalOriented(pair.BG, pair.FG, bgL, fgL)
			} else {
				evalOriented(pair.FG, pair.BG, fgL, bgL)
			}
		}
	}
	return bestCh, bestBG, bestFG
}
