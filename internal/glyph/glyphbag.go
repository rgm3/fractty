// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package glyph

import (
	"fmt"
	"math"
	"sync"
	"unicode"

	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3/color"
	"github.com/rgm3/fractty/internal/palette"
)

// BagGlyph holds a single candidate character in a GlyphBag along with its
// precomputed 2x4 subpixel ink-coverage mask in [0, 1] (row-major: UL, UR,
// ML, MR, LL, LR, BL, BR) and normal-equation terms for per-glyph color fitting.
type BagGlyph struct {
	Ch     string
	Mask   [8]float64
	SumM2  float64 // sum of Mask[k]^2 across the 8 subpixels
	Sum1M2 float64 // sum of (1 - Mask[k])^2 across the 8 subpixels
	SumM1M float64 // sum of Mask[k] * (1 - Mask[k]) across the 8 subpixels
	InvDet float64 // 1 / (Sum1M2*SumM2 - SumM1M^2), or 0 for uniform-mask glyphs
}

// GlyphBag is a compiled unordered set of candidate glyphs for 2x4
// shape-and-color cell fitting.
type GlyphBag struct {
	Glyphs    []BagGlyph
	MonoMasks [][8]float64 // coverage masks normalized by MaxCov for mono fitting
	MonoSumM2 []float64
	MaxCov    float64
}

// DefaultASCIIFitChars is the curated printable ASCII glyph bag used by
// GlyphASCIIFit (58 punctuation, stroke, bracket, and symmetric letter glyphs,
// dropping noisy asymmetric characters like '$', 'Q', 'g', and 'j').
const DefaultASCIIFitChars = " !\"#%&'()*+,-./:;<=>?@ACHILMNOUVWXY[\\]^_`acehilmnouvwx{|}~"

// asciiMasks2x4 holds measured 2x4 subpixel ink-coverage masks (0..255) for
// printable ASCII 0x20..0x7E, averaged 50/50 between Cascadia Mono and
// Source Code Pro so stroke weights sit cleanly between heavier and lighter
// monospace terminal fonts.
var asciiMasks2x4 = [95][8]uint8{
	{0, 0, 0, 0, 0, 0, 0, 0},           // 0x20 ' '
	{4, 3, 36, 34, 26, 25, 11, 11},     // 0x21 !
	{10, 10, 77, 77, 0, 0, 0, 0},       // 0x22 "
	{6, 6, 87, 89, 91, 89, 11, 11},     // 0x23 #
	{21, 24, 103, 54, 50, 114, 34, 31}, // 0x24 $
	{17, 0, 120, 57, 64, 112, 0, 35},   // 0x25 %
	{11, 11, 93, 44, 116, 127, 35, 31}, // 0x26 &
	{5, 5, 38, 39, 0, 0, 0, 0},         // 0x27 '
	{10, 35, 61, 18, 75, 2, 13, 49},    // 0x28 (
	{36, 8, 18, 62, 2, 75, 50, 12},     // 0x29 )
	{0, 0, 53, 52, 57, 57, 0, 0},       // 0x2a *
	{0, 0, 41, 39, 61, 60, 0, 0},       // 0x2b +
	{0, 0, 0, 0, 14, 17, 43, 29},       // 0x2c ,
	{0, 0, 17, 16, 36, 36, 0, 0},       // 0x2d -
	{0, 0, 0, 0, 15, 15, 12, 11},       // 0x2e .
	{0, 27, 4, 72, 61, 14, 43, 0},      // 0x2f /
	{11, 10, 91, 92, 97, 98, 22, 22},   // 0x30 0
	{7, 4, 53, 52, 36, 67, 32, 35},     // 0x31 1
	{14, 10, 41, 85, 62, 60, 34, 35},   // 0x32 2
	{13, 12, 45, 88, 31, 95, 35, 22},   // 0x33 3
	{1, 7, 62, 82, 87, 112, 0, 14},     // 0x34 4
	{13, 14, 103, 62, 44, 93, 28, 25},  // 0x35 5
	{2, 14, 93, 60, 99, 92, 23, 26},    // 0x36 6
	{17, 18, 61, 100, 25, 56, 11, 5},   // 0x37 7
	{12, 12, 88, 86, 89, 94, 27, 28},   // 0x38 8
	{12, 12, 90, 90, 58, 106, 31, 9},   // 0x39 9
	{0, 0, 26, 25, 15, 15, 12, 11},     // 0x3a :
	{0, 0, 26, 25, 15, 17, 43, 29},     // 0x3b ;
	{0, 0, 42, 53, 49, 54, 0, 0},       // 0x3c <
	{0, 0, 52, 51, 54, 53, 0, 0},       // 0x3d =
	{0, 0, 53, 43, 55, 50, 0, 0},       // 0x3e >
	{13, 11, 39, 92, 37, 22, 14, 8},    // 0x3f ?
	{10, 12, 89, 93, 110, 101, 50, 34}, // 0x40 @
	{6, 5, 67, 68, 102, 102, 14, 15},   // 0x41 A
	{16, 7, 109, 94, 100, 104, 33, 23}, // 0x42 B
	{8, 18, 90, 41, 93, 19, 17, 39},    // 0x43 C
	{16, 5, 98, 92, 89, 95, 34, 13},    // 0x44 D
	{16, 17, 106, 53, 103, 41, 32, 37}, // 0x45 E
	{15, 18, 97, 45, 100, 36, 15, 0},   // 0x46 F
	{9, 17, 92, 40, 93, 112, 19, 38},   // 0x47 G
	{7, 7, 92, 91, 99, 98, 15, 15},     // 0x48 H
	{15, 15, 65, 66, 52, 53, 32, 32},   // 0x49 I
	{4, 16, 19, 95, 43, 85, 28, 22},    // 0x4a J
	{7, 7, 83, 80, 109, 87, 14, 17},    // 0x4b K
	{7, 0, 76, 0, 86, 19, 30, 37},      // 0x4c L
	{11, 11, 126, 124, 94, 93, 14, 14}, // 0x4d M
	{10, 7, 130, 80, 85, 134, 14, 20},  // 0x4e N
	{12, 11, 92, 93, 89, 89, 24, 24},   // 0x4f O
	{16, 8, 94, 97, 105, 47, 14, 0},    // 0x50 P
	{12, 11, 92, 93, 88, 87, 36, 86},   // 0x51 Q
	{16, 9, 99, 98, 104, 97, 15, 16},   // 0x52 R
	{12, 12, 103, 45, 33, 106, 33, 26}, // 0x53 S
	{18, 18, 73, 73, 39, 40, 7, 7},     // 0x54 T
	{7, 7, 79, 77, 88, 86, 25, 25},     // 0x55 U
	{7, 7, 77, 76, 74, 72, 11, 11},     // 0x56 V
	{7, 7, 101, 101, 128, 128, 21, 21}, // 0x57 W
	{8, 8, 76, 74, 74, 75, 15, 16},     // 0x58 X
	{8, 7, 77, 76, 48, 48, 7, 7},       // 0x59 Y
	{16, 15, 38, 101, 87, 26, 35, 36},  // 0x5a Z
	{29, 36, 72, 4, 72, 0, 46, 39},     // 0x5b [
	{27, 0, 73, 3, 14, 61, 0, 43},      // 0x5c \
	{37, 29, 4, 73, 0, 73, 40, 46},     // 0x5d ]
	{6, 5, 63, 63, 7, 7, 0, 0},         // 0x5e ^
	{0, 0, 0, 0, 0, 0, 56, 56},         // 0x5f _
	{22, 1, 18, 24, 0, 0, 0, 0},        // 0x60 `
	{0, 0, 41, 50, 81, 110, 33, 30},    // 0x61 a
	{20, 0, 105, 61, 87, 88, 34, 20},   // 0x62 b
	{0, 0, 52, 54, 91, 13, 19, 36},     // 0x63 c
	{0, 20, 61, 102, 89, 92, 28, 26},   // 0x64 d
	{0, 0, 53, 55, 115, 71, 20, 34},    // 0x65 e
	{5, 54, 88, 59, 74, 23, 13, 2},     // 0x66 f
	{0, 0, 57, 70, 88, 75, 86, 102},    // 0x67 g
	{20, 0, 103, 60, 80, 79, 15, 14},   // 0x68 h
	{5, 18, 49, 54, 19, 77, 20, 27},    // 0x69 i
	{0, 23, 42, 65, 0, 79, 51, 60},     // 0x6a j
	{20, 0, 80, 45, 110, 91, 15, 17},   // 0x6b k
	{50, 3, 68, 16, 60, 29, 5, 40},     // 0x6c l
	{0, 0, 79, 73, 111, 115, 21, 21},   // 0x6d m
	{0, 0, 63, 60, 80, 79, 15, 14},     // 0x6e n
	{0, 0, 56, 55, 89, 89, 24, 23},     // 0x6f o
	{0, 0, 64, 61, 91, 88, 84, 28},     // 0x70 p
	{0, 0, 60, 62, 89, 89, 29, 82},     // 0x71 q
	{0, 0, 59, 67, 89, 7, 28, 8},       // 0x72 r
	{0, 0, 55, 43, 62, 86, 34, 28},     // 0x73 s
	{5, 0, 109, 49, 79, 12, 9, 42},     // 0x74 t
	{0, 0, 41, 41, 86, 93, 30, 29},     // 0x75 u
	{0, 0, 42, 41, 75, 74, 11, 11},     // 0x76 v
	{0, 0, 60, 58, 121, 121, 20, 20},   // 0x77 w
	{0, 0, 45, 44, 75, 74, 16, 16},     // 0x78 x
	{0, 0, 42, 40, 74, 74, 75, 26},     // 0x79 y
	{0, 0, 47, 71, 73, 45, 34, 34},     // 0x7a z
	{10, 35, 40, 44, 54, 34, 19, 48},   // 0x7b {
	{20, 19, 38, 36, 38, 36, 31, 30},   // 0x7c |
	{37, 8, 43, 40, 34, 53, 48, 19},    // 0x7d }
	{0, 0, 32, 23, 34, 44, 0, 0},       // 0x7e ~
}

// blockMask2x4 returns the analytic 2x4 ink-coverage mask (0..255) for
// Unicode block elements (U+2580..U+259F), sextants (U+1FB00..U+1FB3B),
// Braille (U+2800..U+28FF), box-drawing lines, and common geometric symbols.
func blockMask2x4(r rune) ([8]uint8, bool) {
	// Lower 1/8..8/8 blocks (▁..█, U+2581..U+2588): fill bottom-up across 4 rows.
	if r >= 0x2581 && r <= 0x2588 {
		eighths := int(r - 0x2580) // 1..8
		var m [8]uint8
		for row := 3; row >= 0; row-- {
			if eighths >= 2 {
				m[row*2], m[row*2+1] = 255, 255
				eighths -= 2
			} else if eighths == 1 {
				m[row*2], m[row*2+1] = 128, 128
				eighths = 0
			}
		}
		return m, true
	}
	// Left 7/8..1/8 blocks (▉..▏, U+2589..U+258F): fill left-to-right across 2 cols.
	if r >= 0x2589 && r <= 0x258f {
		eighths := int(0x2590 - r) // 7..1
		var left, right uint8
		if eighths >= 4 {
			left = 255
			right = uint8((eighths - 4) * 255 / 4)
		} else {
			left = uint8(eighths * 255 / 4)
		}
		return [8]uint8{left, right, left, right, left, right, left, right}, true
	}
	switch r {
	case '▀': // U+2580 upper half
		return [8]uint8{255, 255, 255, 255, 0, 0, 0, 0}, true
	case '▐': // U+2590 right half
		return [8]uint8{0, 255, 0, 255, 0, 255, 0, 255}, true
	case '░':
		return [8]uint8{64, 64, 64, 64, 64, 64, 64, 64}, true
	case '▒':
		return [8]uint8{128, 128, 128, 128, 128, 128, 128, 128}, true
	case '▓':
		return [8]uint8{191, 191, 191, 191, 191, 191, 191, 191}, true
	case '▔': // U+2594 upper 1/8
		return [8]uint8{128, 128, 0, 0, 0, 0, 0, 0}, true
	case '▕': // U+2595 right 1/8
		return [8]uint8{0, 64, 0, 64, 0, 64, 0, 64}, true
	case '▖':
		return [8]uint8{0, 0, 0, 0, 255, 0, 255, 0}, true
	case '▗':
		return [8]uint8{0, 0, 0, 0, 0, 255, 0, 255}, true
	case '▘':
		return [8]uint8{255, 0, 255, 0, 0, 0, 0, 0}, true
	case '▙':
		return [8]uint8{255, 0, 255, 0, 255, 255, 255, 255}, true
	case '▚':
		return [8]uint8{255, 0, 255, 0, 0, 255, 0, 255}, true
	case '▛':
		return [8]uint8{255, 255, 255, 255, 255, 0, 255, 0}, true
	case '▜':
		return [8]uint8{255, 255, 255, 255, 0, 255, 0, 255}, true
	case '▝':
		return [8]uint8{0, 255, 0, 255, 0, 0, 0, 0}, true
	case '▞':
		return [8]uint8{0, 255, 0, 255, 255, 0, 255, 0}, true
	case '▟':
		return [8]uint8{0, 255, 0, 255, 255, 255, 255, 255}, true
	// Common box-drawing & geometric shapes.
	case '─', '━', '═':
		v := uint8(64)
		if r != '─' {
			v = 110
		}
		return [8]uint8{0, 0, v, v, v, v, 0, 0}, true
	case '│', '┃', '║':
		v := uint8(64)
		if r != '│' {
			v = 110
		}
		return [8]uint8{v, v, v, v, v, v, v, v}, true
	case '┌', '┏', '╔', '╭':
		return [8]uint8{0, 0, 45, 70, 65, 20, 65, 20}, true
	case '┐', '┓', '╗', '╮':
		return [8]uint8{0, 0, 70, 45, 20, 65, 20, 65}, true
	case '└', '┗', '╚', '╰':
		return [8]uint8{65, 20, 65, 20, 45, 70, 0, 0}, true
	case '┘', '┛', '╝', '╯':
		return [8]uint8{20, 65, 20, 65, 70, 45, 0, 0}, true
	case '├', '┣', '╠':
		return [8]uint8{60, 20, 65, 70, 65, 70, 60, 20}, true
	case '┤', '┫', '╣':
		return [8]uint8{20, 60, 70, 65, 70, 65, 20, 60}, true
	case '┬', '┳', '╦':
		return [8]uint8{0, 0, 75, 75, 60, 60, 50, 50}, true
	case '┴', '┻', '╩':
		return [8]uint8{50, 50, 60, 60, 75, 75, 0, 0}, true
	case '┼', '╋', '╬':
		return [8]uint8{45, 45, 85, 85, 85, 85, 45, 45}, true
	case '╱':
		return [8]uint8{0, 95, 20, 110, 110, 20, 95, 0}, true
	case '╲':
		return [8]uint8{95, 0, 110, 20, 20, 110, 0, 95}, true
	case '╳':
		return [8]uint8{95, 95, 115, 115, 115, 115, 95, 95}, true
	case '·', '∙', '⋅':
		return [8]uint8{0, 0, 24, 24, 24, 24, 0, 0}, true
	case '°', '∘':
		return [8]uint8{32, 32, 55, 55, 0, 0, 0, 0}, true
	case '•', '▪':
		return [8]uint8{0, 0, 72, 72, 72, 72, 0, 0}, true
	case '▫', '◦':
		return [8]uint8{0, 0, 48, 48, 48, 48, 0, 0}, true
	case '○', '◇', '□':
		return [8]uint8{12, 12, 85, 85, 85, 85, 12, 12}, true
	case '●', '◆', '■':
		return [8]uint8{20, 20, 165, 165, 165, 165, 20, 20}, true
	case '▲':
		return [8]uint8{15, 15, 95, 95, 175, 175, 30, 30}, true
	case '△':
		return [8]uint8{10, 10, 60, 60, 110, 110, 20, 20}, true
	case '▼':
		return [8]uint8{30, 30, 175, 175, 95, 95, 15, 15}, true
	case '▽':
		return [8]uint8{20, 20, 110, 110, 60, 60, 10, 10}, true
	case '◀':
		return [8]uint8{0, 25, 110, 170, 110, 170, 0, 25}, true
	case '▶':
		return [8]uint8{25, 0, 170, 110, 170, 110, 25, 0}, true
	case '★':
		return [8]uint8{25, 25, 130, 130, 125, 125, 30, 30}, true
	case '☆':
		return [8]uint8{15, 15, 80, 80, 80, 80, 20, 20}, true
	case '×', '÷', '±':
		return [8]uint8{0, 0, 65, 65, 65, 65, 0, 0}, true
	}
	// Braille Patterns (U+2800..U+28FF).
	if r >= 0x2800 && r <= 0x28ff {
		bits := r - 0x2800
		var m [8]uint8
		for k, bit := range palette.BrailleDotBits {
			if bits&bit != 0 {
				m[k] = 84 // ~33% per-dot coverage matching typical monospace Braille
			}
		}
		return m, true
	}
	// Symbols for Legacy Computing 2x3 sextants (U+1FB00..U+1FB3B).
	if r >= 0x1fb00 && r <= 0x1fb3b {
		code := int(r - 0x1fb00)
		// Sextant codes skip bitmasks 0, 21 (▌), 42 (▐), and 63 (█).
		mask := code + 1
		if mask >= 21 {
			mask++
		}
		if mask >= 42 {
			mask++
		}
		var m [8]uint8
		for col := range 2 {
			top := (mask >> col) & 1
			mid := (mask >> (2 + col)) & 1
			bot := (mask >> (4 + col)) & 1
			// Map 3 vertical thirds onto 4 vertical quarters (0..1/4, 1/4..1/2, 1/2..3/4, 3/4..1):
			// q0 = 100% top; q1 = 33% top + 67% mid; q2 = 67% mid + 33% bot; q3 = 100% bot.
			m[0*2+col] = uint8(top * 255)
			m[1*2+col] = uint8((top*85 + mid*170))
			m[2*2+col] = uint8((mid*170 + bot*85))
			m[3*2+col] = uint8(bot * 255)
		}
		return m, true
	}
	return [8]uint8{}, false
}

// GlyphMask2x4 returns the 2x4 subpixel ink-coverage mask (0..255) for r,
// using measured ASCII masks, exact analytic block/sextant/Braille/geometric
// masks, or a lightweight category estimate for any other single-width
// printable Unicode character. Returns false only for control, zero-width,
// or double-width characters (such as emoji or CJK).
func GlyphMask2x4(r rune) ([8]uint8, bool) {
	if r >= 0x20 && r <= 0x7e {
		return asciiMasks2x4[r-0x20], true
	}
	if m, ok := blockMask2x4(r); ok {
		return m, true
	}
	if unicode.IsControl(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
		return [8]uint8{}, false
	}
	s := string(r)
	if displaywidth.String(s) != 1 || palette.GlyphWidth(s) != 1 {
		return [8]uint8{}, false
	}
	switch {
	case unicode.IsSpace(r):
		return [8]uint8{}, true
	case r >= 0x2500 && r <= 0x257f: // remaining box-drawing chars
		return [8]uint8{45, 45, 75, 75, 75, 75, 45, 45}, true
	case unicode.IsUpper(r) || unicode.IsDigit(r):
		return [8]uint8{12, 12, 92, 92, 92, 92, 22, 22}, true
	case unicode.IsLetter(r):
		return [8]uint8{4, 4, 68, 68, 86, 86, 22, 22}, true
	case unicode.IsPunct(r):
		return [8]uint8{10, 10, 44, 44, 44, 44, 18, 18}, true
	case unicode.IsSymbol(r):
		return [8]uint8{12, 12, 74, 74, 74, 74, 16, 16}, true
	default:
		return [8]uint8{8, 8, 64, 64, 64, 64, 16, 16}, true
	}
}

// CompileGlyphBag builds a deduplicated GlyphBag from s. Every character in s
// must be a single-width printable character (double-width characters such as
// emoji/CJK are rejected; use [...] for wide/emoji ordered sets), and at least
// 2 distinct characters are required.
func CompileGlyphBag(s string) (*GlyphBag, error) {
	seen := make(map[rune]bool)
	var glyphs []BagGlyph
	maxCov := 0.0
	for _, r := range s {
		if seen[r] {
			continue
		}
		raw, ok := GlyphMask2x4(r)
		if !ok {
			return nil, fmt.Errorf("wide or non-printable character %q is not supported in {...} unordered sets (use [...] for wide/emoji characters)", r)
		}
		seen[r] = true
		var mask [8]float64
		sumM2 := 0.0
		sum1M2 := 0.0
		sumM1M := 0.0
		for k, v := range raw {
			f := float64(v) / 255.0
			om := 1.0 - f
			mask[k] = f
			sumM2 += f * f
			sum1M2 += om * om
			sumM1M += f * om
			if f > maxCov {
				maxCov = f
			}
		}
		det := sum1M2*sumM2 - sumM1M*sumM1M
		invDet := 0.0
		if det > 1e-9 {
			invDet = 1.0 / det
		}
		glyphs = append(glyphs, BagGlyph{
			Ch:     string(r),
			Mask:   mask,
			SumM2:  sumM2,
			Sum1M2: sum1M2,
			SumM1M: sumM1M,
			InvDet: invDet,
		})
	}
	if len(glyphs) < 2 {
		return nil, fmt.Errorf("glyph bag needs at least 2 distinct characters")
	}
	bag := &GlyphBag{
		Glyphs:    glyphs,
		MonoMasks: make([][8]float64, len(glyphs)),
		MonoSumM2: make([]float64, len(glyphs)),
		MaxCov:    maxCov,
	}
	invMax := 1.0
	if maxCov > 0 && maxCov < 0.99 {
		invMax = 1.0 / maxCov
	}
	for i, g := range glyphs {
		var nm [8]float64
		s2 := 0.0
		for k, v := range g.Mask {
			f := min(v*invMax, 1.0)
			nm[k] = f
			s2 += f * f
		}
		bag.MonoMasks[i] = nm
		bag.MonoSumM2[i] = s2
	}
	return bag, nil
}

// DefaultASCIIFitBag is the compiled built-in bag for GlyphASCIIFit.
var DefaultASCIIFitBag = func() *GlyphBag {
	b, err := CompileGlyphBag(DefaultASCIIFitChars)
	if err != nil {
		panic(err)
	}
	return b
}()

var (
	glyphBagCacheMu sync.RWMutex
	glyphBagCache   = map[string]*GlyphBag{}
)

// CachedGlyphBag returns a compiled GlyphBag for chars (falling back to
// DefaultASCIIFitBag if chars is empty or invalid).
func CachedGlyphBag(chars string) *GlyphBag {
	if chars == "" {
		return DefaultASCIIFitBag
	}
	glyphBagCacheMu.RLock()
	b, ok := glyphBagCache[chars]
	glyphBagCacheMu.RUnlock()
	if ok {
		return b
	}
	compiled, err := CompileGlyphBag(chars)
	if err != nil {
		return DefaultASCIIFitBag
	}
	glyphBagCacheMu.Lock()
	glyphBagCache[chars] = compiled
	glyphBagCacheMu.Unlock()
	return compiled
}

// FitMono picks the glyph in b whose normalized 2x4 ink-coverage mask best
// matches the 8 subpixel brightness targets ts in [0, 1].
func (b *GlyphBag) FitMono(ts [8]float64) string {
	bestCh := b.Glyphs[0].Ch
	bestErr := math.MaxFloat64
	for i, g := range b.Glyphs {
		nm := b.MonoMasks[i]
		dot := nm[0]*ts[0] + nm[1]*ts[1] + nm[2]*ts[2] + nm[3]*ts[3] +
			nm[4]*ts[4] + nm[5]*ts[5] + nm[6]*ts[6] + nm[7]*ts[7]
		err := b.MonoSumM2[i] - 2.0*dot
		if err < bestErr {
			bestErr = err
			bestCh = g.Ch
		}
	}
	return bestCh
}

// ColorPair is a candidate (bg, fg) terminal color pair for FitColor.
type ColorPair struct {
	BG, FG color.Color
}

// FitColor chooses the (glyph, bg, fg) combination from b and pairs (trying
// both orientations of each pair while keeping color.Default strictly out of
// fg) that minimizes exact squared linear-RGB error against the 8 subpixel
// targets targetLin.
func (b *GlyphBag) FitColor(targetLin [8][3]float64, pairs []ColorPair, termBG palette.RGB) (string, color.Color, color.Color) {
	bestCh := b.Glyphs[0].Ch
	bestBG := color.Default
	bestFG := color.Default
	bestErr := math.MaxFloat64

	evalOriented := func(bg, fg color.Color, bgL, fgL [3]float64) {
		if fg == color.Default {
			return
		}
		vx, vy, vz := fgL[0]-bgL[0], fgL[1]-bgL[1], fgL[2]-bgL[2]
		v2 := vx*vx + vy*vy + vz*vz
		var p [8]float64
		baseErr := 0.0
		for k := range 8 {
			dx := targetLin[k][0] - bgL[0]
			dy := targetLin[k][1] - bgL[1]
			dz := targetLin[k][2] - bgL[2]
			baseErr += dx*dx + dy*dy + dz*dz
			p[k] = dx*vx + dy*vy + dz*vz
		}
		for _, g := range b.Glyphs {
			m := g.Mask
			dot := m[0]*p[0] + m[1]*p[1] + m[2]*p[2] + m[3]*p[3] +
				m[4]*p[4] + m[5]*p[5] + m[6]*p[6] + m[7]*p[7]
			err := baseErr - 2.0*dot + v2*g.SumM2
			if err < bestErr {
				bestErr = err
				bestCh = g.Ch
				bestBG = bg
				bestFG = fg
			}
		}
	}

	for _, pair := range pairs {
		bgL := palette.ColorLinearRGB(pair.BG, termBG)
		fgL := palette.ColorLinearRGB(pair.FG, termBG)
		if pair.BG == pair.FG {
			// Uniform candidate: evaluate zero-ink (" ") or lowest-mask glyph on BG.
			baseErr := 0.0
			for k := range 8 {
				dx := targetLin[k][0] - bgL[0]
				dy := targetLin[k][1] - bgL[1]
				dz := targetLin[k][2] - bgL[2]
				baseErr += dx*dx + dy*dy + dz*dz
			}
			if baseErr < bestErr {
				bestErr = baseErr
				bestCh = " "
				bestBG = pair.BG
				bestFG = pair.BG
			}
			continue
		}
		evalOriented(pair.BG, pair.FG, bgL, fgL)
		evalOriented(pair.FG, pair.BG, fgL, bgL)
	}
	return bestCh, bestBG, bestFG
}

// linToSRGB converts a linear-light channel in [0, 1] to 8-bit sRGB [0..255]
// via the inverse IEC 61966-2-1 transfer curve.
func linToSRGB(v float64) int32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	var s float64
	if v <= 0.0031308 {
		s = v * 12.92
	} else {
		s = 1.055*math.Pow(v, 1.0/2.4) - 0.055
	}
	n := int32(math.Round(s * 255.0))
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return n
}

func clampRange(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// trueColorBest tracks the winning (ch, bg, fg) candidate during truecolor
// cell fitting, applying an epsilon tie-breaker toward termBG when
// preserveDefaultBG is enabled.
type trueColorBest struct {
	ch                string
	b, f              [3]float64
	score             float64
	bgDist            float64
	termBG            palette.RGB
	termBGLin         [3]float64
	preserveDefaultBG bool
}

func linDist2(a, b [3]float64) float64 {
	dr, dg, db := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dr*dr + dg*dg + db*db
}

func newTrueColorBest(ch string, b, f [3]float64, score float64, termBG palette.RGB, preserveDefaultBG bool) trueColorBest {
	tb := trueColorBest{
		ch:                ch,
		b:                 b,
		f:                 f,
		score:             score,
		bgDist:            math.MaxFloat64,
		termBG:            termBG,
		preserveDefaultBG: preserveDefaultBG,
	}
	if preserveDefaultBG {
		tb.termBGLin = palette.ColorLinearRGB(color.Default, termBG)
		tb.bgDist = linDist2(b, tb.termBGLin)
	}
	return tb
}

func (tb *trueColorBest) consider(ch string, b, f [3]float64, score float64) {
	better := score < tb.score-1e-12
	bgDist := 0.0
	if tb.preserveDefaultBG {
		bgDist = linDist2(b, tb.termBGLin)
		if !better && score <= tb.score+1e-12 && bgDist < tb.bgDist-1e-12 {
			better = true
		}
	}
	if better {
		tb.score = score
		tb.ch = ch
		tb.b = b
		tb.f = f
		tb.bgDist = bgDist
	}
}

func (tb *trueColorBest) finalize(collapseSpace bool) (string, color.Color, color.Color) {
	br, bg, bb := linToSRGB(tb.b[0]), linToSRGB(tb.b[1]), linToSRGB(tb.b[2])
	fr, fg, fb := linToSRGB(tb.f[0]), linToSRGB(tb.f[1]), linToSRGB(tb.f[2])
	ch := tb.ch
	if collapseSpace && br == fr && bg == fg && bb == fb {
		ch = " "
	}
	bgColor := color.NewRGBColor(br, bg, bb)
	if tb.preserveDefaultBG {
		dr := br - tb.termBG.R
		dg := bg - tb.termBG.G
		db := bb - tb.termBG.B
		if dr >= -1 && dr <= 1 && dg >= -1 && dg <= 1 && db >= -1 && db <= 1 {
			bgColor = color.Default
		}
	}
	return ch, bgColor, color.NewRGBColor(fr, fg, fb)
}

// FitTrueColor chooses the (glyph, bg, fg) combination from b that minimizes
// squared linear-RGB error against the 8 subpixel targets targetLin, solving
// per-glyph optimal (bg, fg) colors constrained to the cell's per-channel
// [min, max] color bounds. On binary masks this reduces identically to
// per-region mean colors; on fractional ASCII masks it prevents background
// muddying while avoiding contrast overshoot on gentle gradients.
//
// If preserveDefaultBG is true and the chosen bg matches termBG (within 1 sRGB
// step per channel), color.Default is emitted for bg so transparent terminals
// keep their native background on interior edges.
func (b *GlyphBag) FitTrueColor(targetLin [8][3]float64, termBG palette.RGB, preserveDefaultBG bool) (string, color.Color, color.Color) {
	var sumT [3]float64
	minT := targetLin[0]
	maxT := targetLin[0]
	for k := range 8 {
		t := targetLin[k]
		for ch := range 3 {
			v := t[ch]
			sumT[ch] += v
			if v < minT[ch] {
				minT[ch] = v
			}
			if v > maxT[ch] {
				maxT[ch] = v
			}
		}
	}
	meanT := [3]float64{sumT[0] * 0.125, sumT[1] * 0.125, sumT[2] * 0.125}
	// Constant term sum_k ||T_k||^2 cancels out across glyphs, so we compare
	// E(B, F) - sum_k ||T_k||^2 = sum_ch (a*B^2 + 2*b*B*F + c*F^2 - 2*B*S0 - 2*F*S1).
	// For a uniform-mask glyph with B = F = meanT, that simplifies to -8 * ||meanT||^2.
	flatScore := -8.0 * (meanT[0]*meanT[0] + meanT[1]*meanT[1] + meanT[2]*meanT[2])

	best := newTrueColorBest(b.Glyphs[0].Ch, meanT, meanT, math.MaxFloat64, termBG, preserveDefaultBG)

	for _, g := range b.Glyphs {
		if g.InvDet == 0 {
			best.consider(g.Ch, meanT, meanT, flatScore)
			continue
		}
		m := g.Mask
		var s1 [3]float64
		for k := range 8 {
			mk := m[k]
			t := targetLin[k]
			s1[0] += mk * t[0]
			s1[1] += mk * t[1]
			s1[2] += mk * t[2]
		}
		var bCol, fCol [3]float64
		score := 0.0
		a, bTerm, c, invDet := g.Sum1M2, g.SumM1M, g.SumM2, g.InvDet
		for ch := range 3 {
			s1c := s1[ch]
			s0c := sumT[ch] - s1c
			lo, hi := minT[ch], maxT[ch]
			bv := (c*s0c - bTerm*s1c) * invDet
			fv := (a*s1c - bTerm*s0c) * invDet
			if fv < lo || fv > hi {
				fv = clampRange(fv, lo, hi)
				bv = clampRange((s0c-bTerm*fv)/a, lo, hi)
			} else if bv < lo || bv > hi {
				bv = clampRange(bv, lo, hi)
				fv = clampRange((s1c-bTerm*bv)/c, lo, hi)
			}
			bCol[ch] = bv
			fCol[ch] = fv
			score += a*bv*bv + 2.0*bTerm*bv*fv + c*fv*fv - 2.0*(bv*s0c+fv*s1c)
		}
		best.consider(g.Ch, bCol, fCol, score)
	}

	return best.finalize(b.Glyphs[0].Ch == " ")
}
