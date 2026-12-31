// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package glyph

import "math/bits"

func boxLine8x8(up, right, down, left bool, thick bool) uint64 {
	var b uint64
	set := func(px, py int) {
		if px >= 0 && px < 8 && py >= 0 && py < 8 {
			b |= mosaicBit(px, py)
		}
	}
	rLo, rHi := 3, 3
	cLo, cHi := 3, 3
	if thick {
		rLo, rHi = 3, 4
		cLo, cHi = 3, 4
	}
	if up {
		for py := 0; py <= rHi; py++ {
			for px := cLo; px <= cHi; px++ {
				set(px, py)
			}
		}
	}
	if down {
		for py := rLo; py < 8; py++ {
			for px := cLo; px <= cHi; px++ {
				set(px, py)
			}
		}
	}
	if left {
		for py := rLo; py <= rHi; py++ {
			for px := 0; px <= cHi; px++ {
				set(px, py)
			}
		}
	}
	if right {
		for py := rLo; py <= rHi; py++ {
			for px := cLo; px < 8; px++ {
				set(px, py)
			}
		}
	}
	return b
}

func doubleBox8x8(up, right, down, left bool) uint64 {
	var b uint64
	set := func(px, py int) {
		if px >= 0 && px < 8 && py >= 0 && py < 8 {
			b |= mosaicBit(px, py)
		}
	}
	// Outer rails at rows/cols 2 and 5.
	if up {
		for py := 0; py <= 5; py++ {
			set(2, py)
			set(5, py)
		}
	}
	if down {
		for py := 2; py < 8; py++ {
			set(2, py)
			set(5, py)
		}
	}
	if left {
		for px := 0; px <= 5; px++ {
			set(px, 2)
			set(px, 5)
		}
	}
	if right {
		for px := 2; px < 8; px++ {
			set(px, 2)
			set(px, 5)
		}
	}
	// Clear interior junctions so corners/tees/crosses stay hollow like real double lines.
	clr := func(px, py int) {
		b &^= mosaicBit(px, py)
	}
	if up && down && left && right {
		for py := 3; py <= 4; py++ {
			for px := 3; px <= 4; px++ {
				clr(px, py)
			}
		}
		clr(3, 2)
		clr(4, 2)
		clr(3, 5)
		clr(4, 5)
		clr(2, 3)
		clr(2, 4)
		clr(5, 3)
		clr(5, 4)
	} else {
		if up && right && !down && !left { // ╚
			for py := 0; py <= 4; py++ {
				clr(3, py)
				clr(4, py)
			}
			for px := 3; px < 8; px++ {
				clr(px, 3)
				clr(px, 4)
			}
		}
		if up && left && !down && !right { // ╝
			for py := 0; py <= 4; py++ {
				clr(3, py)
				clr(4, py)
			}
			for px := 0; px <= 4; px++ {
				clr(px, 3)
				clr(px, 4)
			}
		}
		if down && right && !up && !left { // ╔
			for py := 3; py < 8; py++ {
				clr(3, py)
				clr(4, py)
			}
			for px := 3; px < 8; px++ {
				clr(px, 3)
				clr(px, 4)
			}
		}
		if down && left && !up && !right { // ╗
			for py := 3; py < 8; py++ {
				clr(3, py)
				clr(4, py)
			}
			for px := 0; px <= 4; px++ {
				clr(px, 3)
				clr(px, 4)
			}
		}
		if up && down && right && !left { // ╠
			for py := 3; py <= 4; py++ {
				clr(5, py)
			}
			for px := 3; px < 8; px++ {
				clr(px, 3)
				clr(px, 4)
			}
		}
		if up && down && left && !right { // ╣
			for py := 3; py <= 4; py++ {
				clr(2, py)
			}
			for px := 0; px <= 4; px++ {
				clr(px, 3)
				clr(px, 4)
			}
		}
		if left && right && down && !up { // ╦
			for px := 3; px <= 4; px++ {
				clr(px, 5)
			}
			for py := 3; py < 8; py++ {
				clr(3, py)
				clr(4, py)
			}
		}
		if left && right && up && !down { // ╩
			for px := 3; px <= 4; px++ {
				clr(px, 2)
			}
			for py := 0; py <= 4; py++ {
				clr(3, py)
				clr(4, py)
			}
		}
	}
	return b
}

func buildDefaultLineSet() *MosaicSet {
	seen := make(map[uint64]bool, 64)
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

	// Space.
	add(' ', 0)

	// Light box-drawing straights, corners, tees, and cross (half-cell stubs
	// omitted so smooth contour rings don't fragment into floating dashes).
	add('─', boxLine8x8(false, true, false, true, false))
	add('│', boxLine8x8(true, false, true, false, false))
	add('┌', boxLine8x8(false, true, true, false, false))
	add('┐', boxLine8x8(false, false, true, true, false))
	add('└', boxLine8x8(true, true, false, false, false))
	add('┘', boxLine8x8(true, false, false, true, false))
	add('├', boxLine8x8(true, true, true, false, false))
	add('┤', boxLine8x8(true, false, true, true, false))
	add('┬', boxLine8x8(false, true, true, true, false))
	add('┴', boxLine8x8(true, true, false, true, false))
	add('┼', boxLine8x8(true, true, true, true, false))

	// Heavy box-drawing straights, corners, tees, and cross.
	add('━', boxLine8x8(false, true, false, true, true))
	add('┃', boxLine8x8(true, false, true, false, true))
	add('┏', boxLine8x8(false, true, true, false, true))
	add('┓', boxLine8x8(false, false, true, true, true))
	add('┗', boxLine8x8(true, true, false, false, true))
	add('┛', boxLine8x8(true, false, false, true, true))
	add('┣', boxLine8x8(true, true, true, false, true))
	add('┫', boxLine8x8(true, false, true, true, true))
	add('┳', boxLine8x8(false, true, true, true, true))
	add('┻', boxLine8x8(true, true, false, true, true))
	add('╋', boxLine8x8(true, true, true, true, true))

	// Rounded corners (beveled inward relative to sharp 90-degree corners).
	add('╭', (boxLine8x8(false, true, true, false, false)&^mosaicBit(3, 3))|mosaicBit(4, 4))
	add('╮', (boxLine8x8(false, false, true, true, false)&^mosaicBit(3, 3))|mosaicBit(2, 4))
	add('╰', (boxLine8x8(true, true, false, false, false)&^mosaicBit(3, 3))|mosaicBit(4, 2))
	add('╯', (boxLine8x8(true, false, false, true, false)&^mosaicBit(3, 3))|mosaicBit(2, 2))

	// Double box-drawing straights, corners, tees, and cross.
	add('═', doubleBox8x8(false, true, false, true))
	add('║', doubleBox8x8(true, false, true, false))
	add('╔', doubleBox8x8(false, true, true, false))
	add('╗', doubleBox8x8(false, false, true, true))
	add('╚', doubleBox8x8(true, true, false, false))
	add('╝', doubleBox8x8(true, false, false, true))
	add('╠', doubleBox8x8(true, true, true, false))
	add('╣', doubleBox8x8(true, false, true, true))
	add('╦', doubleBox8x8(false, true, true, true))
	add('╩', doubleBox8x8(true, true, false, true))
	add('╬', doubleBox8x8(true, true, true, true))

	// Diagonals (1px core + subtle neighbor weight for spiral arms).
	var diagSlash, diagBack uint64
	for i := range 8 {
		diagBack |= mosaicBit(i, i)
		diagSlash |= mosaicBit(7-i, i)
	}
	add('╱', diagSlash)
	add('╲', diagBack)
	add('╳', diagSlash|diagBack)

	// Dots for isolated filaments and fine speckling.
	var dotSmall, dotLarge uint64
	for py := 3; py <= 4; py++ {
		for px := 3; px <= 4; px++ {
			dotSmall |= mosaicBit(px, py)
		}
	}
	for py := 2; py <= 5; py++ {
		for px := 2; px <= 5; px++ {
			if (py == 2 || py == 5) && (px == 2 || px == 5) {
				continue
			}
			dotLarge |= mosaicBit(px, py)
		}
	}
	add('·', dotSmall)
	add('•', dotLarge)

	return &MosaicSet{
		Symbols:     syms,
		NoFullBlock: true,
	}
}

// DefaultLineSet is the compiled analytic 8x8 binary symbol set for GlyphLine
// (light, heavy, rounded, and double box-drawing characters, diagonals, and dots).
var DefaultLineSet = buildDefaultLineSet()

// dilate8x8 expands every set bit in an 8x8 bitmap by 1 pixel cardinally
// (left, right, up, down) without wrapping across row edges.
func dilate8x8(b uint64) uint64 {
	const (
		notLeft  uint64 = 0x7f7f7f7f7f7f7f7f
		notRight uint64 = 0xfefefefefefefefe
	)
	return b | ((b & notLeft) << 1) | ((b & notRight) >> 1) | (b << 8) | (b >> 8)
}

// FitLine picks the best non-space line-art symbol in m for a thin 8x8 contour
// bitmap edgeBits. Using a dilated overlap score makes matching tolerant of
// 1-pixel shifts between the contour and the glyph's centered stroke while
// still preferring exact orientation and avoiding empty spaces or over-heavy
// junctions.
func (m *MosaicSet) FitLine(edgeBits uint64) string {
	if edgeBits == 0 {
		return " "
	}
	dilated := dilate8x8(edgeBits)
	bestCh := "·"
	bestScore := -1_000_000
	for _, sym := range m.Symbols {
		if sym.FGCount == 0 {
			continue
		}
		exactHit := bits.OnesCount64(edgeBits & sym.Bits)
		nearHit := bits.OnesCount64(dilated & sym.Bits)
		// Reward exact hits strongly, forgive 1px offsets via nearHit, and
		// penalize unused ink so heavy crosses don't swallow simple curves.
		score := exactHit*6 + nearHit*2 - sym.FGCount*3
		if score > bestScore {
			bestScore = score
			bestCh = sym.Ch
		}
	}
	return bestCh
}
