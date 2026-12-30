// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"fmt"
	"math"
	"math/bits"
	"strings"
	"unicode"

	"github.com/clipperhouse/displaywidth"
	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/gdamore/tcell/v3/color"
)

// GlyphMode selects the Unicode block geometry packed into each terminal cell.
// It is orthogonal to DitherMode so spatial resolution can be chosen
// independently of color quantization.
type GlyphMode uint8

const (
	GlyphHalf      GlyphMode = iota // lower half-blocks (▄): 1x2 subpixels per cell
	GlyphQuad                       // 2x2 quadrant blocks: 2x2 subpixels per cell
	GlyphBraille                    // 2x4 Braille dots (U+2800..U+28FF): 2x4 subpixels per cell
	GlyphASCII                      // 16-char airy 7-bit density ramp: 1x1 per cell
	GlyphASCIIFine                  // 55-char isotropic 7-bit density ramp: 1x1 per cell
	GlyphCustom                     // user-supplied bracketed ramp ("[...]") : 1x1 per cell
	glyphModeCount
)

// DefaultASCIIRamp is a 16-character airy 7-bit sparse-to-dense ASCII ramp
// used by GlyphASCII for clean, distinct tonal steps in monospace fonts.
var DefaultASCIIRamp = mustSplitRamp(" .,:-~=+*rneoO%@")

// DefaultASCIIFineRamp is a 55-character isotropic 7-bit sparse-to-dense ASCII
// ramp tuned for modern sans-serif monospace fonts (no slashes, brackets, or
// top-of-cell quotes that introduce directional or baseline-jump artifacts).
var DefaultASCIIFineRamp = mustSplitRamp(" .,:;i!+*?rctxvunsoezajkdbpqhgmw0OQCLJUY2345698&%$MW#B@")

func mustSplitRamp(s string) []string {
	glyphs, _ := SplitRamp(s)
	return glyphs
}

// GlyphWidth returns the terminal column width of a single grapheme cluster,
// clamped to at least 1 column. Emoji skin-tone modifier sequences
// (U+1F3FB..U+1F3FF) always use emoji presentation (width 2) per UTS #51,
// working around displaywidth reporting width 1 for text-default bases like ✌🏼.
func GlyphWidth(g string) int {
	for _, r := range g {
		if r >= 0x1f3fb && r <= 0x1f3ff {
			return 2
		}
	}
	if w := displaywidth.String(g); w > 0 {
		return w
	}
	return 1
}

// SplitRamp splits s into UAX #29 grapheme clusters and returns the uniform
// terminal cell width needed to render them without jagged rows (the maximum
// display width across all clusters, at least 1).
func SplitRamp(s string) (glyphs []string, cellWidth int) {
	cellWidth = 1
	it := graphemes.FromString(s)
	for it.Next() {
		g := it.Value()
		glyphs = append(glyphs, g)
		if w := GlyphWidth(g); w > cellWidth {
			cellWidth = w
		}
	}
	return glyphs, cellWidth
}

// GlyphCount returns the number of preset GlyphMode values cyclable with g/G
// (GlyphCustom is only included when a custom ramp is configured).
func GlyphCount() int {
	return int(glyphModeCount)
}

// IsRamp reports whether g renders a single character per cell from a density ramp.
func (g GlyphMode) IsRamp() bool {
	return g == GlyphASCII || g == GlyphASCIIFine || g == GlyphCustom
}

// SubpixelScale returns the (x, y) subpixel multiplier per terminal cell.
func (g GlyphMode) SubpixelScale() (int, int) {
	switch g {
	case GlyphQuad:
		return 2, 2
	case GlyphBraille:
		return 2, 4
	case GlyphASCII, GlyphASCIIFine, GlyphCustom:
		return 1, 1
	default:
		return 1, 2
	}
}

// IsQuadrant reports whether g uses a 2x2 subpixel grid per terminal cell.
func (g GlyphMode) IsQuadrant() bool {
	return g == GlyphQuad
}

// String returns the canonical CLI/display name for the glyph mode.
func (g GlyphMode) String() string {
	switch g {
	case GlyphQuad:
		return "quad"
	case GlyphBraille:
		return "braille"
	case GlyphASCII:
		return "ascii"
	case GlyphASCIIFine:
		return "ascii-fine"
	case GlyphCustom:
		return "custom"
	default:
		return "half"
	}
}

// Description returns a concise label for status pills.
func (g GlyphMode) Description() string {
	switch g {
	case GlyphQuad:
		return "quad (2x2 blocks)"
	case GlyphBraille:
		return "braille (2x4 dots)"
	case GlyphASCII:
		return "ascii (16-char ramp)"
	case GlyphASCIIFine:
		return "ascii-fine (55-char ramp)"
	case GlyphCustom:
		return "custom (density ramp)"
	default:
		return "half (▄ 1x2)"
	}
}

// DefaultGlyphForMode returns the recommended glyph geometry for mode.
// Monochrome defaults to classic ASCII for clean copy-pasteable banners;
// truecolor and 256-color use 2x2 quadrants; 16-color uses half-blocks.
func DefaultGlyphForMode(mode ColorMode) GlyphMode {
	switch mode {
	case ModeMono:
		return GlyphASCII
	case Mode16:
		return GlyphHalf
	default:
		return GlyphQuad
	}
}

// ParseGlyphMode parses a --glyphs flag value. A value wrapped in brackets
// (e.g. "[ .:*]", "[.oO*\]0+]", or "[🌑🌒🌓🌔🌕]") defines a custom density ramp
// ordered from sparse/exterior to dense/interior, segmented into UAX #29
// grapheme clusters and supporting \] and \\ escapes inside.
// When the value is empty or "auto", isAuto is true so the caller applies
// DefaultGlyphForMode.
func ParseGlyphMode(val string) (mode GlyphMode, custom []string, isAuto bool, err error) {
	trimmed := strings.TrimSpace(val)
	if len(trimmed) >= 2 && trimmed[0] == '[' && trimmed[len(trimmed)-1] == ']' {
		inner := trimmed[1 : len(trimmed)-1]
		var unescaped strings.Builder
		rs := []rune(inner)
		for i := 0; i < len(rs); i++ {
			if rs[i] == '\\' {
				if i+1 >= len(rs) {
					return GlyphHalf, nil, false, fmt.Errorf("dangling escape in custom --glyphs %q", val)
				}
				i++
			}
			if unicode.IsControl(rs[i]) {
				return GlyphHalf, nil, false, fmt.Errorf("custom --glyphs %q must not contain control characters", val)
			}
			unescaped.WriteRune(rs[i])
		}
		ramp, _ := SplitRamp(unescaped.String())
		if len(ramp) < 2 {
			return GlyphHalf, nil, false, fmt.Errorf("custom --glyphs %q needs at least 2 characters", val)
		}
		return GlyphCustom, ramp, false, nil
	}
	switch strings.ToLower(trimmed) {
	case "", "auto":
		return GlyphHalf, nil, true, nil
	case "half", "half-block", "halfblock":
		return GlyphHalf, nil, false, nil
	case "quad", "quadrant", "quadrants":
		return GlyphQuad, nil, false, nil
	case "braille", "dots":
		return GlyphBraille, nil, false, nil
	case "ascii", "tty":
		return GlyphASCII, nil, false, nil
	case "ascii-fine", "fine":
		return GlyphASCIIFine, nil, false, nil
	default:
		return GlyphHalf, nil, false, fmt.Errorf("unknown --glyphs %q (available: auto, half, quad, braille, ascii, ascii-fine, or \"[...]\")", val)
	}
}

// RampGlyphRange maps a smooth escape value to a grapheme cluster in ramp
// ordered from sparse (dark) to dense (bright). When hi > lo, exterior values
// are normalized against the frame's [lo, hi] log2(smooth+1) range (clamped to
// [0, 1]) so ramps span all stops regardless of auto-tuned maxIter or zoom
// depth. When hi <= lo, it falls back to [0, log2(maxIter+1)]. For a 2-glyph
// ramp, it acts as a binary set mask where ramp[0] is exterior and ramp[1] is
// interior (flipped when invert is true). For longer ramps, invert flips both
// interior and exterior polarity (t = 1 - t).
func RampGlyphRange(smooth float32, maxIter int, lo, hi float64, ramp []string, invert bool) string {
	ch, _ := RampCellRange(smooth, maxIter, lo, hi, ramp, invert, false, false)
	return ch
}

// AttrMode controls whether universal SGR text attributes (dim, bold)
// expand tonal resolution beyond raw glyphs and color stops.
type AttrMode uint8

const (
	AttrAuto AttrMode = iota // on in interactive mode and color --print; off in mono --print
	AttrOn                   // always emit SGR attributes where supported
	AttrOff                  // disable SGR attributes
)

// String returns the canonical CLI/display name for the attribute mode.
func (a AttrMode) String() string {
	switch a {
	case AttrOn:
		return "on"
	case AttrOff:
		return "off"
	default:
		return "auto"
	}
}

// ParseAttrMode parses an --attrs flag value ("auto", "on", "off").
func ParseAttrMode(val string) (AttrMode, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", "auto":
		return AttrAuto, nil
	case "on", "true", "1", "yes":
		return AttrOn, nil
	case "off", "none", "false", "0", "no":
		return AttrOff, nil
	default:
		return AttrAuto, fmt.Errorf("unknown --attrs %q (available: auto, on, off)", val)
	}
}

// CellAttr is a bitmask of universal SGR text attributes applied to a cell.
type CellAttr uint8

const (
	AttrNone CellAttr = 0
	AttrDim  CellAttr = 1 << iota // SGR 2 (faint/dim)
	AttrBold                      // SGR 1 (bold/bright)
)

// Perceived-luminance thresholds for SGR weight transitions:
//   - rampDimGain: approximate brightness multiplier of SGR 2 (dim).
const (
	rampDimGain   = 0.55
	rampDimCeil   = 0.25 // handoff from Dim to Normal on ramps
	rampBoldFloor = 0.78 // handoff from Normal to Bold on ramps
)

// RampCellRange maps a smooth escape value to a (glyph, CellAttr) pair from
// ramp. When useAttrs is false or len(ramp) < 3, it returns plain glyphs with
// AttrNone. When useAttrs is true on ramps of 3+ glyphs, it adds SGR Dim/Bold:
//   - Non-truecolor (mono/16/256): Dim (dark end) -> Normal (midtones) -> Bold (dense top end).
//   - Truecolor: Normal -> Bold (dense top end), skipping Dim since 24-bit RGB
//   - fineDimBG already handle dark shading.
func RampCellRange(smooth float32, maxIter int, lo, hi float64, ramp []string, invert, useAttrs, trueColor bool) (string, CellAttr) {
	if len(ramp) == 0 {
		ramp = DefaultASCIIRamp
	}
	if len(ramp) == 2 {
		inSet := smooth < 0
		if invert {
			inSet = !inSet
		}
		if inSet {
			return ramp[1], AttrNone
		}
		return ramp[0], AttrNone
	}
	var t float64
	if smooth < 0 {
		if invert {
			t = 1.0
		} else {
			t = 0.0
		}
	} else {
		lv := math.Log2(float64(smooth) + 1.0)
		if hi > lo {
			t = (lv - lo) / (hi - lo)
		} else {
			denom := math.Log2(float64(max(maxIter, 2)) + 1.0)
			t = lv / denom
		}
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		if invert {
			t = 1.0 - t
		}
	}
	last := float64(len(ramp) - 1)
	if !useAttrs {
		idx := min(int(math.Round(t*last)), len(ramp)-1)
		return ramp[idx], AttrNone
	}

	// Preserve the full [0, 1] ramp mapping when SGR attrs are active so
	// dense/shade glyphs at the top of the ramp (e.g. ░▒▓█, @, $) are never
	// clipped by dividing by rampBoldGain, and toggling attrs keeps glyphs stable.
	var attr CellAttr
	switch {
	case !trueColor && t < rampDimCeil:
		attr = AttrDim
	case t >= rampBoldFloor:
		attr = AttrBold
	default:
		attr = AttrNone
	}
	idx := min(int(math.Round(t*last)), len(ramp)-1)
	ch := ramp[idx]
	// Avoid emitting SGR 2 (dim) on a plain blank space.
	if attr == AttrDim && idx == 0 && ch == " " {
		attr = AttrNone
	}
	return ch, attr
}

// MixRampCell selects a glyph from ramp for in-cell palette-stop mixing
// (DitherMix) at interpolation fraction frac in [0, 1]. When useAttrs is true
// and len(ramp) >= 3, frac in [0.5, 1] mirrors the ramp and sets swap=true so
// the cell transitions smoothly all the way to 100% of the upper stop instead
// of stopping at ~50% glyph coverage.
func MixRampCell(frac float64, ramp []string, useAttrs bool) (ch string, swap bool) {
	if len(ramp) == 0 {
		ramp = DefaultASCIIRamp
	}
	frac = min(max(frac, 0.0), 1.0)
	last := float64(len(ramp) - 1)
	if !useAttrs || len(ramp) < 3 {
		idx := min(int(math.Round(frac*last)), len(ramp)-1)
		return ramp[idx], false
	}
	if frac < 0.5 {
		idx := min(int(math.Round((frac*2.0)*last)), len(ramp)-1)
		return ramp[idx], false
	}
	idx := min(int(math.Round(((1.0-frac)*2.0)*last)), len(ramp)-1)
	return ramp[idx], true
}

// MonoCellTier selects the SGR weight tier (Dim / Normal / Bold) and subpixel
// fill scaling for a monochrome Bayer block/braille cell with mean normalized
// brightness tAvg in [0, 1].
func MonoCellTier(tAvg float64) (attr CellAttr, scale float64) {
	switch {
	case tAvg < 0.35:
		return AttrDim, 1.0 / rampDimGain
	case tAvg < 0.80:
		return AttrNone, 1.0
	default:
		return AttrBold, 1.0
	}
}

// DitherMode selects how indexed-color terminals (16-color and 256-color)
// quantize smooth gradients. All modes are pan-stable: each pixel depends
// only on its world-space subpixel coordinate, never on scanline error state.
// On truecolor terminals dithering is a no-op so Quincunx edge anti-aliasing is
// always preserved.
type DitherMode uint8

const (
	DitherNone  DitherMode = iota // floor-quantized ramp stop
	DitherBayer                   // 8x8 world-anchored Bayer ordered dither
	DitherMix                     // in-cell glyph-density blend between adjacent ramp stops
	ditherModeCount
)

// DitherCount returns the number of supported DitherMode values.
func DitherCount() int {
	return int(ditherModeCount)
}

// String returns the canonical CLI/display name for the dither mode.
func (d DitherMode) String() string {
	switch d {
	case DitherBayer:
		return "bayer"
	case DitherMix:
		return "mix"
	default:
		return "none"
	}
}

// Description returns a concise label for status pills.
func (d DitherMode) Description() string {
	switch d {
	case DitherBayer:
		return "bayer (8x8)"
	case DitherMix:
		return "mix (in-cell ramp blend)"
	default:
		return "none"
	}
}

// DefaultDitherForMode returns the recommended dithering mode for mode.
// Indexed and monochrome terminals use 8x8 Bayer to expand tonal density;
// truecolor needs no dithering.
func DefaultDitherForMode(mode ColorMode) DitherMode {
	if mode == ModeTrueColor {
		return DitherNone
	}
	return DitherBayer
}

// ParseDitherMode parses a --dither flag value. When the value is empty or
// "auto", isAuto is true so the caller applies DefaultDitherForMode.
func ParseDitherMode(val string) (mode DitherMode, isAuto bool, err error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", "auto":
		return DitherNone, true, nil
	case "none", "off":
		return DitherNone, false, nil
	case "bayer", "ordered":
		return DitherBayer, false, nil
	case "mix":
		return DitherMix, false, nil
	default:
		return DitherNone, false, fmt.Errorf("unknown --dither %q (available: auto, none, bayer, mix)", val)
	}
}

// srgbToLin converts 8-bit sRGB channel values [0..255] to linear light [0..1]
// via the standard IEC 61966-2-1 transfer curve so color distance comparisons
// weight dark and bright differences perceptually.
var srgbToLin = func() [256]float64 {
	var lut [256]float64
	for i := range lut {
		c := float64(i) / 255.0
		if c <= 0.04045 {
			lut[i] = c / 12.92
		} else {
			lut[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return lut
}()

// bayer8x8 holds normalized 8x8 Bayer ordered-dithering thresholds defined as
// (rank + 0.5) / 64.0. Centering each rank strictly inside (0, 1) guarantees
// that frac == 0 never flips up and frac == 1 never stays down, keeping every
// 8x8 tile unbiased across all 64 tonal steps.
var bayer8x8 = [8][8]float64{
	{0.5 / 64, 32.5 / 64, 8.5 / 64, 40.5 / 64, 2.5 / 64, 34.5 / 64, 10.5 / 64, 42.5 / 64},
	{48.5 / 64, 16.5 / 64, 56.5 / 64, 24.5 / 64, 50.5 / 64, 18.5 / 64, 58.5 / 64, 26.5 / 64},
	{12.5 / 64, 44.5 / 64, 4.5 / 64, 36.5 / 64, 14.5 / 64, 46.5 / 64, 6.5 / 64, 38.5 / 64},
	{60.5 / 64, 28.5 / 64, 52.5 / 64, 20.5 / 64, 62.5 / 64, 30.5 / 64, 54.5 / 64, 22.5 / 64},
	{3.5 / 64, 35.5 / 64, 11.5 / 64, 43.5 / 64, 1.5 / 64, 33.5 / 64, 9.5 / 64, 41.5 / 64},
	{51.5 / 64, 19.5 / 64, 59.5 / 64, 27.5 / 64, 49.5 / 64, 17.5 / 64, 57.5 / 64, 25.5 / 64},
	{15.5 / 64, 47.5 / 64, 7.5 / 64, 39.5 / 64, 13.5 / 64, 45.5 / 64, 5.5 / 64, 37.5 / 64},
	{63.5 / 64, 31.5 / 64, 55.5 / 64, 23.5 / 64, 61.5 / 64, 29.5 / 64, 53.5 / 64, 21.5 / 64},
}

// BayerThreshold returns the 8x8 ordered-dithering threshold in (0, 1) for
// integer coordinates (x, y). Masking with &7 wraps negative coordinates cleanly.
func BayerThreshold(x, y int) float64 {
	return bayer8x8[y&7][x&7]
}

func (p Palette) rampColorAt(idx int, mode ColorMode, scheme ColorScheme) color.Color {
	if mode == ModeTrueColor && p.discrete {
		stops := p.stopsRGB
		if scheme == SchemeLight && len(p.lightStopsRGB) > 0 {
			stops = p.lightStopsRGB
		}
		n := len(stops)
		s := stops[((idx%n)+n)%n]
		return color.NewRGBColor(int32(s.r), int32(s.g), int32(s.b))
	}
	if mode == Mode256 {
		n := len(p.ramp256)
		return color.PaletteColor(p.ramp256[((idx%n)+n)%n])
	}
	n := len(p.ramp16)
	return p.ramp16[((idx%n)+n)%n]
}

func (p Palette) rampLen(mode ColorMode, scheme ColorScheme) int {
	if mode == ModeTrueColor && p.discrete {
		if scheme == SchemeLight && len(p.lightStopsRGB) > 0 {
			return len(p.lightStopsRGB)
		}
		return len(p.stopsRGB)
	}
	if mode == Mode256 {
		return len(p.ramp256)
	}
	return len(p.ramp16)
}

func (p Palette) orderedStopIdx(idx, n int) int {
	i := ((idx % n) + n) % n
	if p.reversed {
		i = n - 1 - i
	}
	return i
}

// monotonicEndpoints reports whether a monotonic/opaque-interior palette
// should invert its stop order for scheme, along with the resolved interior
// and edge-dither colors. Palettes with opaqueInterior derive interior from
// the outer-field endpoint and edge from the boundary-halo endpoint so dark
// and light terminals mirror each other without per-palette color pointers.
func (p Palette) monotonicEndpoints(mode ColorMode, scheme ColorScheme) (invert bool, interior, edge color.Color) {
	invert = scheme != SchemeLight
	if p.reversed {
		invert = !invert
	}
	if !p.opaqueInterior {
		return invert, color.Default, color.Default
	}
	n := p.rampLen(mode, scheme)
	if n == 0 {
		return invert, color.Default, color.Default
	}
	firstIdx, lastIdx := 0, n-1
	if invert {
		firstIdx, lastIdx = lastIdx, firstIdx
	}
	return invert, p.rampColorAt(firstIdx, mode, scheme), p.rampColorAt(lastIdx, mode, scheme)
}

// InteriorColor returns the color for in-set pixels of p in mode under scheme.
// Most palettes return color.Default so the terminal background shows through;
// palettes with opaqueInterior return their polarity-matched endpoint stop.
func (p Palette) InteriorColor(mode ColorMode, scheme ColorScheme) color.Color {
	if !p.opaqueInterior {
		return color.Default
	}
	_, interior, _ := p.monotonicEndpoints(mode, scheme)
	return interior
}

func (p Palette) paletteT(smooth float32, colorScale float64) float64 {
	t := smoothToT(smooth, colorScale)
	if p.reversed {
		t = 1.0 - t
		if t >= 1.0 {
			t = math.Nextafter(1.0, 0.0)
		}
	}
	return t
}

// ColorForSmoothMonotonic maps a smooth escape value monotonically across
// p's discrete stops using the frame's [lo, hi] log2(smooth+1) range with
// optional 8x8 Bayer ordered dithering (no cyclic wrap).
func (p Palette) ColorForSmoothMonotonic(smooth float32, shade float64, x, y int, lo, hi float64, dither bool, mode ColorMode, scheme ColorScheme) color.Color {
	invert, interior, edge := p.monotonicEndpoints(mode, scheme)
	if smooth < 0 {
		return interior
	}
	if dither && shade < BayerThreshold(x+4, y+4) {
		return edge
	}
	var t float64
	if hi > lo {
		t = (math.Log2(float64(smooth)+1.0) - lo) / (hi - lo)
		t = min(max(t, 0.0), 1.0)
	}
	n := p.rampLen(mode, scheme)
	if n <= 1 {
		return p.rampColorAt(0, mode, scheme)
	}
	var i int
	if dither {
		pos := t * float64(n-1)
		i = int(math.Floor(pos))
		if i < n-1 && (pos-float64(i)) >= BayerThreshold(x, y) {
			i++
		}
	} else {
		i = min(int(math.Floor(t*float64(n))), n-1)
	}
	if i >= n {
		i = n - 1
	}
	if invert {
		i = n - 1 - i
	}
	return p.rampColorAt(i, mode, scheme)
}

// ColorForSmoothDiscreteScheme maps a smooth escape value to a discrete RGB
// stop, using the palette's light-mode stop variant when scheme is SchemeLight.
func (p Palette) ColorForSmoothDiscreteScheme(smooth float32, colorScale float64, scheme ColorScheme) color.Color {
	if smooth < 0 {
		return p.InteriorColor(ModeTrueColor, scheme)
	}
	n := p.rampLen(ModeTrueColor, scheme)
	if n == 0 {
		return color.Default
	}
	t := smoothToT(smooth, colorScale)
	i := p.orderedStopIdx(int(math.Floor(t*float64(n))), n)
	return p.rampColorAt(i, ModeTrueColor, scheme)
}

// ColorForSmoothBayerScheme maps a smooth escape value to a discrete palette
// stop with 8x8 Bayer ordered dithering, using light-mode stop variants on
// truecolor light terminals when available.
func (p Palette) ColorForSmoothBayerScheme(smooth float32, shade float64, x, y int, mode ColorMode, colorScale float64, bg RGB, scheme ColorScheme) color.Color {
	if mode == ModeTrueColor && !p.discrete {
		return p.ColorForSmoothShaded(smooth, shade, mode, colorScale, bg)
	}
	if smooth < 0 {
		return p.InteriorColor(mode, scheme)
	}
	edgeThreshold := BayerThreshold(x+4, y+4)
	if shade < edgeThreshold {
		return p.InteriorColor(mode, scheme)
	}
	threshold := BayerThreshold(x, y)
	t := smoothToT(smooth, colorScale)
	n := p.rampLen(mode, scheme)
	if n == 0 {
		return color.Default
	}
	pos := t * float64(n)
	i := int(math.Floor(pos))
	if pos-float64(i) >= threshold {
		i++
	}
	return p.rampColorAt(p.orderedStopIdx(i, n), mode, scheme)
}

// PairForSmooth returns the adjacent ramp stop pair (bg, fg) bracketing the
// continuous palette position for smooth in an indexed or discrete mode,
// along with the interpolation fraction frac in [0, 1). In-set values (< 0)
// return color.Default.
func (p Palette) PairForSmooth(smooth float32, mode ColorMode, colorScale float64, scheme ColorScheme) (bg, fg color.Color, frac float64) {
	if smooth < 0 {
		return color.Default, color.Default, 0
	}
	t := smoothToT(smooth, colorScale)
	n := p.rampLen(mode, scheme)
	if n == 0 {
		return color.Default, color.Default, 0
	}
	pos := t * float64(n)
	i := int(math.Floor(pos))
	frac = pos - float64(i)
	return p.rampColorAt(p.orderedStopIdx(i, n), mode, scheme),
		p.rampColorAt(p.orderedStopIdx(i+1, n), mode, scheme),
		frac
}

// PairForSmoothMonotonic returns the adjacent monotonic stop pair (bg, fg) and
// interpolation fraction frac in [0, 1] for smooth across [lo, hi] without
// cyclic wrap.
func (p Palette) PairForSmoothMonotonic(smooth float32, lo, hi float64, mode ColorMode, scheme ColorScheme) (bg, fg color.Color, frac float64) {
	invert, interior, _ := p.monotonicEndpoints(mode, scheme)
	if smooth < 0 {
		return interior, interior, 0
	}
	n := p.rampLen(mode, scheme)
	if n == 0 {
		return color.Default, color.Default, 0
	}
	if n == 1 {
		c := p.rampColorAt(0, mode, scheme)
		return c, c, 0
	}
	var t float64
	if hi > lo {
		t = (math.Log2(float64(smooth)+1.0) - lo) / (hi - lo)
		t = min(max(t, 0.0), 1.0)
	}
	pos := t * float64(n-1)
	i := min(int(math.Floor(pos)), n-1)
	next := min(i+1, n-1)
	frac = pos - float64(i)
	if invert {
		i = n - 1 - i
		next = n - 1 - next
	}
	return p.rampColorAt(i, mode, scheme), p.rampColorAt(next, mode, scheme), frac
}

// QuadrantGlyph returns the Unicode 2x2 block element for a 4-bit corner mask
// (bit0=UL, bit1=UR, bit2=LL, bit3=LR).
func QuadrantGlyph(mask int) string {
	return quadrantGlyphs[mask&0x0f]
}

// quadrantGlyphs indexes Unicode 2x2 block elements by a 4-bit corner mask:
// bit0=UL, bit1=UR, bit2=LL, bit3=LR (set bits take fg; clear bits take bg).
var quadrantGlyphs = [16]string{
	0b0000: " ",
	0b0001: "▘",
	0b0010: "▝",
	0b0011: "▀",
	0b0100: "▖",
	0b0101: "▌",
	0b0110: "▞",
	0b0111: "▛",
	0b1000: "▗",
	0b1001: "▚",
	0b1010: "▐",
	0b1011: "▜",
	0b1100: "▄",
	0b1101: "▙",
	0b1110: "▟",
	0b1111: "█",
}

func colorLinearRGB(c color.Color, bg RGB) (float64, float64, float64) {
	if c == color.Default || c == color.None || !c.Valid() {
		return srgbToLin[uint8(bg.R)], srgbToLin[uint8(bg.G)], srgbToLin[uint8(bg.B)]
	}
	r, g, b := c.RGB()
	return srgbToLin[uint8(r)], srgbToLin[uint8(g)], srgbToLin[uint8(b)]
}

// QuadrantBlockCellBG packs 4 subpixel colors (UL, UR, LL, LR) into one Unicode
// 2x2 quadrant glyph with a single (bg, fg) color pair. Because a terminal cell
// can display only two colors, it chooses the farthest-apart pair in linear RGB
// (resolving color.Default to termBG) as (bg, fg) and assigns each remaining
// subpixel to whichever endpoint is closer. Whenever color.Default is selected,
// it is always placed in the bg slot (never fg, which would render SGR 39
// default foreground text instead of SGR 49 default background).
func QuadrantBlockCellBG(ul, ur, ll, lr color.Color, termBG RGB) (string, color.Color, color.Color) {
	if ul == ur && ur == ll && ll == lr {
		return " ", ul, ul
	}

	cs := [4]color.Color{ul, ur, ll, lr}
	var lin [4][3]float64
	for i, c := range cs {
		r, g, b := colorLinearRGB(c, termBG)
		lin[i] = [3]float64{r, g, b}
	}

	bgIdx, fgIdx := 0, 1
	bestDist := -1.0
	for i := range 4 {
		ai := lin[i]
		for j := i + 1; j < 4; j++ {
			bj := lin[j]
			dr := ai[0] - bj[0]
			dg := ai[1] - bj[1]
			db := ai[2] - bj[2]
			if d := dr*dr + dg*dg + db*db; d > bestDist {
				bestDist = d
				bgIdx, fgIdx = i, j
			}
		}
	}

	bg, fg := cs[bgIdx], cs[fgIdx]
	bl, fl := lin[bgIdx], lin[fgIdx]
	mask := 0
	for k, c := range cs {
		lk := lin[k]
		dfr, dfg, dfb := lk[0]-fl[0], lk[1]-fl[1], lk[2]-fl[2]
		dbr, dbg, dbb := lk[0]-bl[0], lk[1]-bl[1], lk[2]-bl[2]
		if c == fg || dfr*dfr+dfg*dfg+dfb*dfb < dbr*dbr+dbg*dbg+dbb*dbb {
			mask |= 1 << k
		}
	}
	if mask == 0 {
		return " ", bg, fg
	}
	if mask == 0b1111 {
		return " ", fg, bg
	}
	if fg == color.Default {
		mask = (^mask) & 0x0f
		bg, fg = fg, bg
	}
	return quadrantGlyphs[mask], bg, fg
}

// BrailleGlyph returns the Unicode Braille character for an 8-bit dot mask
// (0 returns a space). Precomputed to avoid per-cell string allocations.
func BrailleGlyph(mask int) string {
	return brailleGlyphs[mask&0xff]
}

var brailleGlyphs = func() [256]string {
	var t [256]string
	t[0] = " "
	for i := 1; i < 256; i++ {
		t[i] = string(rune(0x2800 | i))
	}
	return t
}()

// BrailleDotBits maps a row-major 2x4 subpixel grid (index = row*2 + col)
// to the Unicode Braille Patterns (U+2800..U+28FF) dot bitmask:
//
//	col0      col1
//	0x01 (⠁)  0x08 (⠈)  row 0 (dots 1, 4)
//	0x02 (⠂)  0x10 (⠐)  row 1 (dots 2, 5)
//	0x04 (⠄)  0x20 (⠠)  row 2 (dots 3, 6)
//	0x40 (⡀)  0x80 (⢀)  row 3 (dots 7, 8)
var BrailleDotBits = [8]rune{
	0x01, 0x08,
	0x02, 0x10,
	0x04, 0x20,
	0x40, 0x80,
}

// brailleDotArea approximates the fraction of a terminal cell filled by all 8
// lit braille dots in typical monospace fonts. Because empty background shows
// around the dots, the perceived cell color weights fg by (lit/8)*brailleDotArea
// and bg by the remainder.
const brailleDotArea = 0.30

// linToSRGBTable quantizes linear light [0..1] to 8-bit sRGB across 4096 steps
// (finer than 1/16 of an 8-bit sRGB step everywhere above ~0.003), eliminating
// per-cell math.Pow calls during truecolor braille cluster averaging.
const linToSRGBSteps = 4095

var linToSRGBTable = func() [linToSRGBSteps + 1]int32 {
	var t [linToSRGBSteps + 1]int32
	for i := range t {
		c := float64(i) / float64(linToSRGBSteps)
		var s float64
		if c <= 0.0031308 {
			s = c * 12.92
		} else {
			s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
		}
		t[i] = int32(math.Round(s * 255.0))
	}
	return t
}()

func linToSRGB(c float64) int32 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 255
	}
	return linToSRGBTable[int(c*float64(linToSRGBSteps)+0.5)]
}

// BrailleBlockCellBG packs 8 subpixel colors in row-major order (2 columns x 4 rows)
// into one Unicode Braille glyph (U+2800..U+28FF) with a single (bg, fg) pair.
// It seeds two clusters from the farthest-apart pair in linear RGB (resolving
// color.Default to termBG), replaces outlier endpoints with each cluster's
// linear-RGB mean, keeps color.Default strictly in the bg slot (SGR 49), and
// picks the fg/bg orientation that minimizes dot-coverage-weighted cell error.
func BrailleBlockCellBG(cs [8]color.Color, termBG RGB) (string, color.Color, color.Color) {
	return brailleBlockCell(cs, termBG, true)
}

// BrailleBlockCellIndexed packs 8 indexed-palette subpixel colors (16- or
// 256-color) into a Unicode Braille glyph using only colors already present in
// cs (never synthesizing 24-bit RGB averages), keeping color.Default anchored
// in the bg slot (SGR 49).
func BrailleBlockCellIndexed(cs [8]color.Color, termBG RGB) (string, color.Color, color.Color) {
	return brailleBlockCell(cs, termBG, false)
}

func brailleBlockCell(cs [8]color.Color, termBG RGB, blend bool) (string, color.Color, color.Color) {
	allSame := true
	for i := 1; i < 8; i++ {
		if cs[i] != cs[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return " ", cs[0], cs[0]
	}

	// Precompute linear RGB once for all 8 subpixels and accumulate the true mean.
	var lin [8][3]float64
	var tr, tg, tb float64
	for i, c := range cs {
		r, g, b := colorLinearRGB(c, termBG)
		lin[i] = [3]float64{r, g, b}
		tr += r
		tg += g
		tb += b
	}
	tr *= 0.125
	tg *= 0.125
	tb *= 0.125

	bgIdx, fgIdx := 0, 1
	bestDist := -1.0
	for i := range 8 {
		ai := lin[i]
		for j := i + 1; j < 8; j++ {
			bj := lin[j]
			dr := ai[0] - bj[0]
			dg := ai[1] - bj[1]
			db := ai[2] - bj[2]
			if d := dr*dr + dg*dg + db*db; d > bestDist {
				bestDist = d
				bgIdx, fgIdx = i, j
			}
		}
	}

	bg, fg := cs[bgIdx], cs[fgIdx]
	bl, fl := lin[bgIdx], lin[fgIdx]

	var mask rune
	var bgSum, fgSum [3]float64
	var bgCount, fgCount int
	var bgFirst, fgFirst color.Color
	bgAllSame, fgAllSame := true, true

	for k, c := range cs {
		lk := lin[k]
		dfr, dfg, dfb := lk[0]-fl[0], lk[1]-fl[1], lk[2]-fl[2]
		dbr, dbg, dbb := lk[0]-bl[0], lk[1]-bl[1], lk[2]-bl[2]
		if c == fg || dfr*dfr+dfg*dfg+dfb*dfb < dbr*dbr+dbg*dbg+dbb*dbb {
			mask |= BrailleDotBits[k]
			if fgCount == 0 {
				fgFirst = c
			} else if c != fgFirst {
				fgAllSame = false
			}
			fgSum[0] += lk[0]
			fgSum[1] += lk[1]
			fgSum[2] += lk[2]
			fgCount++
		} else {
			if bgCount == 0 {
				bgFirst = c
			} else if c != bgFirst {
				bgAllSame = false
			}
			bgSum[0] += lk[0]
			bgSum[1] += lk[1]
			bgSum[2] += lk[2]
			bgCount++
		}
	}

	clusterColor := func(sum [3]float64, count int, first, seed color.Color, seedLin [3]float64, same bool) (color.Color, [3]float64) {
		if count == 0 || same {
			if first == color.Default {
				return color.Default, [3]float64{srgbToLin[uint8(termBG.R)], srgbToLin[uint8(termBG.G)], srgbToLin[uint8(termBG.B)]}
			}
			r, g, b := colorLinearRGB(first, termBG)
			return first, [3]float64{r, g, b}
		}
		if !blend {
			return seed, seedLin
		}
		inv := 1.0 / float64(count)
		mr, mg, mb := sum[0]*inv, sum[1]*inv, sum[2]*inv
		col := color.NewRGBColor(linToSRGB(mr), linToSRGB(mg), linToSRGB(mb))
		return col, [3]float64{mr, mg, mb}
	}

	if mask == 0 {
		c, _ := clusterColor(bgSum, bgCount, bgFirst, bg, bl, bgAllSame)
		return " ", c, fg
	}
	if mask == 0xff {
		c, _ := clusterColor(fgSum, fgCount, fgFirst, fg, fl, fgAllSame)
		return " ", c, bg
	}

	// Keep color.Default anchored in the background slot (SGR 49, never SGR 39).
	if fg == color.Default {
		mask = (^mask) & 0xff
		bg, fg = fg, bg
		bl, fl = fl, bl
		bgSum, fgSum = fgSum, bgSum
		bgCount, fgCount = fgCount, bgCount
		bgFirst, fgFirst = fgFirst, bgFirst
		bgAllSame, fgAllSame = fgAllSame, bgAllSame
	}

	var bgMean color.Color
	var bgMeanLin [3]float64
	if bg == color.Default {
		bgMean = color.Default
	} else {
		bgMean, bgMeanLin = clusterColor(bgSum, bgCount, bgFirst, bg, bl, bgAllSame)
	}
	fgMean, fgMeanLin := clusterColor(fgSum, fgCount, fgFirst, fg, fl, fgAllSame)

	// When neither side is color.Default, choose the fg/bg polarity whose
	// dot-coverage-weighted perceived color matches the true 8-subpixel mean
	// most closely (which naturally prefers the minority cluster for 2-tone
	// cells while reducing polarity shimmer on smooth gradients).
	if bg != color.Default && fgMean != color.Default {
		lit := bits.OnesCount8(uint8(mask))
		alphaKeep := (float64(lit) / 8.0) * brailleDotArea
		alphaSwap := (float64(8-lit) / 8.0) * brailleDotArea

		pr := alphaKeep*fgMeanLin[0] + (1.0-alphaKeep)*bgMeanLin[0] - tr
		pg := alphaKeep*fgMeanLin[1] + (1.0-alphaKeep)*bgMeanLin[1] - tg
		pb := alphaKeep*fgMeanLin[2] + (1.0-alphaKeep)*bgMeanLin[2] - tb
		errKeep := pr*pr + pg*pg + pb*pb

		sr := alphaSwap*bgMeanLin[0] + (1.0-alphaSwap)*fgMeanLin[0] - tr
		sg := alphaSwap*bgMeanLin[1] + (1.0-alphaSwap)*fgMeanLin[1] - tg
		sb := alphaSwap*bgMeanLin[2] + (1.0-alphaSwap)*fgMeanLin[2] - tb
		errSwap := sr*sr + sg*sg + sb*sb

		if errSwap < errKeep {
			mask = (^mask) & 0xff
			bgMean, fgMean = fgMean, bgMean
		}
	}
	return brailleGlyphs[mask&0xff], bgMean, fgMean
}
