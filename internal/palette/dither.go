// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"fmt"
	"math"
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
	GlyphMosaic                     // blocks, sextants, and smooth wedges: 2x4 subpixels upsampled to 8x8
	GlyphBraille                    // 2x4 Braille dots (U+2800..U+28FF): 2x4 subpixels per cell
	GlyphShade                      // CP437/ANSI shade blocks ( ░▒▓█): 1x1 per cell
	GlyphASCII                      // 16-char airy 7-bit density ramp: 1x1 per cell
	GlyphASCIIFine                  // 55-char isotropic 7-bit density ramp: 1x1 per cell
	GlyphASCIIHD                    // shape-matched ASCII bag: 2x4 subpixels upsampled to 8x8
	GlyphMetro                      // rounded transit-map rails & stations: 2x4 subpixels upsampled to 8x8
	GlyphPCB                        // sharp PCB traces, vias & solder pads: 2x4 subpixels upsampled to 8x8
	GlyphHalftone                   // concentric halftone circle/bubble ramp: 1x1 per cell
	GlyphHatch                      // diagonal crosshatch engraving ramp: 1x1 per cell
	GlyphBars                       // lower-block elevation/bar-meter ramp: 1x1 per cell
	GlyphCustom                     // user-supplied ordered set ("[...]") : 1x1 per cell
	GlyphCustomBag                  // user-supplied unordered set ("{...}"): 2x4 subpixels per cell
	glyphModeCount
)

// DefaultShadeRamp is the 5-stop Unicode shade block ramp used by GlyphShade
// in monochrome and smooth truecolor modes.
var DefaultShadeRamp = mustSplitRamp(" ░▒▓█")

// DefaultASCIIRamp is a 16-character airy 7-bit sparse-to-dense ASCII ramp
// used by GlyphASCII for clean, distinct tonal steps in monospace fonts.
var DefaultASCIIRamp = mustSplitRamp(" .,:-~=+*rneoO%@")

// DefaultASCIIFineRamp is a 55-character isotropic 7-bit sparse-to-dense ASCII
// ramp tuned for modern sans-serif monospace fonts (no slashes, brackets, or
// top-of-cell quotes that introduce directional or baseline-jump artifacts).
var DefaultASCIIFineRamp = mustSplitRamp(" .,:;i!+*?rctxvunsoezajkdbpqhgmw0OQCLJUY2345698&%$MW#B@")

// DefaultHalftoneRamp is a 7-stop concentric halftone circle/bubble density ramp.
var DefaultHalftoneRamp = mustSplitRamp(" ·•◦○◎●")

// DefaultHatchRamp is an 8-stop box-drawing crosshatch/engraving density ramp.
var DefaultHatchRamp = mustSplitRamp(" ·╱╲┼╳╋╬")

// DefaultBarsRamp is an 8-stop lower-block elevation/scanline bar ramp
// (omitting the full block '█' so dense bands keep crisp scanline gaps).
var DefaultBarsRamp = mustSplitRamp(" ▁▂▃▄▅▆▇")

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

// IsRamp reports whether g renders a single character per cell from an ordered density ramp.
func (g GlyphMode) IsRamp() bool {
	return g == GlyphShade || g == GlyphASCII || g == GlyphASCIIFine ||
		g == GlyphHalftone || g == GlyphHatch || g == GlyphBars || g == GlyphCustom
}

// IsBag reports whether g fits each 2x4 subpixel cell against an unordered bag
// of candidate glyphs and (bg, fg) color pairs.
func (g GlyphMode) IsBag() bool {
	return g == GlyphASCIIHD || g == GlyphCustomBag
}

// SubpixelScale returns the (x, y) subpixel multiplier per terminal cell.
func (g GlyphMode) SubpixelScale() (int, int) {
	switch g {
	case GlyphQuad:
		return 2, 2
	case GlyphMosaic, GlyphBraille, GlyphASCIIHD, GlyphMetro, GlyphPCB, GlyphCustomBag:
		return 2, 4
	case GlyphShade, GlyphASCII, GlyphASCIIFine, GlyphHalftone, GlyphHatch, GlyphBars, GlyphCustom:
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
	case GlyphMosaic:
		return "mosaic"
	case GlyphBraille:
		return "braille"
	case GlyphShade:
		return "shade"
	case GlyphASCII:
		return "ascii"
	case GlyphASCIIFine:
		return "ascii-fine"
	case GlyphASCIIHD:
		return "ascii-hd"
	case GlyphMetro:
		return "metro"
	case GlyphPCB:
		return "pcb"
	case GlyphHalftone:
		return "halftone"
	case GlyphHatch:
		return "hatch"
	case GlyphBars:
		return "bars"
	case GlyphCustom:
		return "custom"
	case GlyphCustomBag:
		return "custom-set"
	default:
		return "half"
	}
}

// Description returns a concise label for status pills.
func (g GlyphMode) Description() string {
	switch g {
	case GlyphQuad:
		return "quad (quadrant blocks)"
	case GlyphMosaic:
		return "mosaic (blocks & wedges)"
	case GlyphBraille:
		return "braille (dots)"
	case GlyphShade:
		return "shade (shade blocks)"
	case GlyphASCII:
		return "ascii (16-char ramp)"
	case GlyphASCIIFine:
		return "ascii-fine (55-char ramp)"
	case GlyphASCIIHD:
		return "ascii-hd (shape-matched)"
	case GlyphMetro:
		return "metro (transit map)"
	case GlyphPCB:
		return "pcb (circuit board)"
	case GlyphHalftone:
		return "halftone (bubbles)"
	case GlyphHatch:
		return "hatch (crosshatch)"
	case GlyphBars:
		return "bars (elevation meter)"
	case GlyphCustom:
		return "custom (ordered set)"
	case GlyphCustomBag:
		return "custom (unordered set)"
	default:
		return "half (half-blocks)"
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
// (e.g. "[ .:*]", "[.oO*\]0+]", or "[🌑🌒🌓🌔🌕]") defines an ordered density
// ramp (1x1 per cell). A value wrapped in braces (e.g. "{ .:-=+/\\|_#@}")
// defines an unordered glyph bag for 2x4 shape-and-color fitting. Both support
// escaping the closing delimiter and backslash inside.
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
	if len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' {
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
		bagStr := unescaped.String()
		seen := make(map[rune]bool)
		var chars []string
		for _, r := range bagStr {
			if seen[r] {
				continue
			}
			if unicode.IsControl(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
				return GlyphHalf, nil, false, fmt.Errorf("custom --glyphs %q: wide or non-printable character %q is not supported in {...} unordered sets (use [...] for wide/emoji characters)", val, r)
			}
			s := string(r)
			if r > 0x7e && (displaywidth.String(s) != 1 || GlyphWidth(s) != 1) {
				return GlyphHalf, nil, false, fmt.Errorf("custom --glyphs %q: wide or non-printable character %q is not supported in {...} unordered sets (use [...] for wide/emoji characters)", val, r)
			}
			seen[r] = true
			chars = append(chars, s)
		}
		if len(chars) < 2 {
			return GlyphHalf, nil, false, fmt.Errorf("custom --glyphs %q: glyph bag needs at least 2 distinct characters", val)
		}
		return GlyphCustomBag, chars, false, nil
	}
	switch strings.ToLower(trimmed) {
	case "", "auto":
		return GlyphHalf, nil, true, nil
	case "half", "half-block", "halfblock":
		return GlyphHalf, nil, false, nil
	case "quad", "quadrant", "quadrants":
		return GlyphQuad, nil, false, nil
	case "mosaic", "wedges", "wedge", "sextant", "sextants", "smooth":
		return GlyphMosaic, nil, false, nil
	case "braille", "dots":
		return GlyphBraille, nil, false, nil
	case "shade", "shades":
		return GlyphShade, nil, false, nil
	case "ascii", "tty":
		return GlyphASCII, nil, false, nil
	case "ascii-fine", "fine":
		return GlyphASCIIFine, nil, false, nil
	case "ascii-hd", "hd", "ascii-fit", "fit", "art", "ascii-art":
		return GlyphASCIIHD, nil, false, nil
	case "metro", "transit":
		return GlyphMetro, nil, false, nil
	case "pcb":
		return GlyphPCB, nil, false, nil
	case "halftone", "bubbles", "bubble", "circles":
		return GlyphHalftone, nil, false, nil
	case "hatch", "crosshatch", "engraving":
		return GlyphHatch, nil, false, nil
	case "bars", "bar", "meter":
		return GlyphBars, nil, false, nil
	default:
		return GlyphHalf, nil, false, fmt.Errorf("unknown --glyphs %q (available: auto, half, quad, mosaic, braille, shade, ascii, ascii-fine, ascii-hd, metro, pcb, halftone, hatch, bars, \"[...]\", or \"{...}\")", val)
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

// GlowMode controls subtle tinted cell backgrounds on ramps and Braille in
// 256-color and truecolor modes.
type GlowMode uint8

const (
	GlowAuto GlowMode = iota // on for truecolor ascii-fine, braille, and wide custom ramps; off elsewhere
	GlowOn                   // always tint escaped cell backgrounds where supported
	GlowOff                  // keep transparent terminal default background
)

// String returns the canonical CLI/display name for the glow mode.
func (g GlowMode) String() string {
	switch g {
	case GlowOn:
		return "on"
	case GlowOff:
		return "off"
	default:
		return "auto"
	}
}

// ParseGlowMode parses a --glow flag value ("auto", "on", "off").
func ParseGlowMode(val string) (GlowMode, error) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "", "auto":
		return GlowAuto, nil
	case "on", "true", "1", "yes":
		return GlowOn, nil
	case "off", "none", "false", "0", "no":
		return GlowOff, nil
	default:
		return GlowAuto, fmt.Errorf("unknown --glow %q (available: auto, on, off)", val)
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

var shadeMixGlyphs = [4]string{" ", "░", "▒", "▓"}

// ShadeMixCell selects a Unicode shade block (" ", "░", "▒", "▓") for blending
// between adjacent palette stops (bg -> fg) at interpolation fraction frac in
// [0, 1]. When dither is true, frac is ordered-dithered across the 4 coverage
// steps (0%, 25%, 50%, 75%) using threshold in (0, 1); rounding up to step 4
// sets useUpper=true so the caller emits a solid space on fg (100% upper stop).
func ShadeMixCell(frac, threshold float64, dither bool) (ch string, useUpper bool) {
	frac = min(max(frac, 0.0), 1.0)
	pos := frac * 4.0
	step := int(math.Floor(pos))
	if dither && step < 4 && (pos-float64(step)) >= threshold {
		step++
	}
	if step >= 4 {
		return " ", true
	}
	return shadeMixGlyphs[step], false
}

// DefaultASCIIFillRamp is the 18-character sparse-to-dense pure printable ASCII
// ramp used by ascii-hd to dither between adjacent discrete palette stops on
// flat cells. Every character is drawn from the 58-glyph ascii-hd bag.
var DefaultASCIIFillRamp = []string{" ", ".", ",", ":", "-", "~", "=", "+", "*", "a", "c", "e", "n", "o", "O", "#", "%", "@"}

// ASCIIFillCell selects a pure printable ASCII glyph from DefaultASCIIFillRamp
// for blending between adjacent palette stops (bg -> fg) at interpolation
// fraction frac in [0, 1]. When dither is true, frac is ordered-dithered across
// len(DefaultASCIIFillRamp)+1 levels using threshold in (0, 1); rounding up to
// the top level sets useUpper=true so the caller emits a solid space on fg.
func ASCIIFillCell(frac, threshold float64, dither bool) (ch string, useUpper bool) {
	frac = min(max(frac, 0.0), 1.0)
	n := len(DefaultASCIIFillRamp)
	pos := frac * float64(n)
	step := int(math.Floor(pos))
	if dither && step < n && (pos-float64(step)) >= threshold {
		step++
	}
	if step >= n {
		return " ", true
	}
	return DefaultASCIIFillRamp[step], false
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
	default:
		return "none"
	}
}

// Description returns a concise label for status pills.
func (d DitherMode) Description() string {
	switch d {
	case DitherBayer:
		return "bayer"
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
	default:
		return DitherNone, false, fmt.Errorf("unknown --dither %q (available: auto, none, bayer)", val)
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
	if mode == ModeTrueColor {
		stops := p.stopsRGB
		if !p.discrete && len(p.ditherStopsRGB) > 0 {
			stops = p.ditherStopsRGB
		} else if scheme == SchemeLight && len(p.lightStopsRGB) > 0 {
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
	if mode == ModeTrueColor {
		if !p.discrete && len(p.ditherStopsRGB) > 0 {
			return len(p.ditherStopsRGB)
		}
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

// StopCount returns the number of discrete color stops in p for mode and scheme.
func (p Palette) StopCount(mode ColorMode, scheme ColorScheme) int {
	return p.rampLen(mode, scheme)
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
	smoothEdge := mode == ModeTrueColor
	if !smoothEdge && dither && shade < BayerThreshold(x+4, y+4) {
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
	c := p.rampColorAt(i, mode, scheme)
	if smoothEdge && shade < 1 && edge != color.Default {
		er, eg, eb := edge.RGB()
		r, g, b := c.RGB()
		r, g, b = dimRGBToward(r, g, b, shade, RGB{R: er, G: eg, B: eb})
		return color.NewRGBColor(r, g, b)
	}
	return c
}

// ColorForSmoothMonotonicQuincunx preserves crisp monotonic stops across open
// escaped regions while applying 5-sample Quincunx coverage anti-aliasing at
// set boundaries (blending toward the palette's interior/edge endpoints on
// truecolor terminals).
func (p Palette) ColorForSmoothMonotonicQuincunx(center float32, centerShade float64, corners [4]float32, cornerShades [4]float64, x, y int, lo, hi float64, dither bool, bg RGB, scheme ColorScheme) color.Color {
	_, interior, _ := p.monotonicEndpoints(ModeTrueColor, scheme)
	inSet := 0
	if center < 0 {
		inSet++
	}
	for _, v := range corners {
		if v < 0 {
			inSet++
		}
	}
	if inSet == 5 {
		return interior
	}
	if inSet == 0 {
		return p.ColorForSmoothMonotonic(center, centerShade, x, y, lo, hi, dither, ModeTrueColor, scheme)
	}
	inRGB := bg
	if interior != color.Default {
		ir, ig, ib := interior.RGB()
		inRGB = RGB{R: ir, G: ig, B: ib}
	}
	var sr, sg, sb int32
	addSample := func(v float32, shade float64, weight int32) {
		if v < 0 {
			sr += inRGB.R * weight
			sg += inRGB.G * weight
			sb += inRGB.B * weight
			return
		}
		c := p.ColorForSmoothMonotonic(v, shade, x, y, lo, hi, dither, ModeTrueColor, scheme)
		r, g, b := c.RGB()
		sr += r * weight
		sg += g * weight
		sb += b * weight
	}
	addSample(center, centerShade, 4)
	for i, v := range corners {
		addSample(v, cornerShades[i], 1)
	}
	return color.NewRGBColor((sr+4)/8, (sg+4)/8, (sb+4)/8)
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

// ColorForSmoothDiscreteQuincunx keeps crisp discrete stop bands across open
// escaped regions while applying smooth EdgeShade dimming on thin filaments
// and 5-sample Quincunx coverage anti-aliasing at set boundaries.
func (p Palette) ColorForSmoothDiscreteQuincunx(center float32, centerShade float64, corners [4]float32, cornerShades [4]float64, colorScale float64, bg RGB, scheme ColorScheme) color.Color {
	inSet := 0
	if center < 0 {
		inSet++
	}
	for _, v := range corners {
		if v < 0 {
			inSet++
		}
	}
	if inSet == 5 {
		return p.InteriorColor(ModeTrueColor, scheme)
	}
	sample := func(v float32, shade float64) color.Color {
		c := p.ColorForSmoothDiscreteScheme(v, colorScale, scheme)
		if shade < 1 {
			r, g, b := c.RGB()
			r, g, b = dimRGBToward(r, g, b, shade, bg)
			return color.NewRGBColor(r, g, b)
		}
		return c
	}
	if inSet == 0 {
		return sample(center, centerShade)
	}
	var sr, sg, sb int32
	addSample := func(v float32, shade float64, weight int32) {
		if v < 0 {
			sr += bg.R * weight
			sg += bg.G * weight
			sb += bg.B * weight
			return
		}
		c := sample(v, shade)
		r, g, b := c.RGB()
		sr += r * weight
		sg += g * weight
		sb += b * weight
	}
	addSample(center, centerShade, 4)
	for i, v := range corners {
		addSample(v, cornerShades[i], 1)
	}
	return color.NewRGBColor((sr+4)/8, (sg+4)/8, (sb+4)/8)
}

// ColorForSmoothBayerScheme maps a smooth escape value to a discrete palette
// stop with 8x8 Bayer ordered dithering, using light-mode stop variants on
// truecolor light terminals when available.
func (p Palette) ColorForSmoothBayerScheme(smooth float32, shade float64, x, y int, mode ColorMode, colorScale float64, bg RGB, scheme ColorScheme) color.Color {
	if smooth < 0 {
		return p.InteriorColor(mode, scheme)
	}
	smoothEdge := mode == ModeTrueColor
	if !smoothEdge {
		edgeThreshold := BayerThreshold(x+4, y+4)
		if shade < edgeThreshold {
			return p.InteriorColor(mode, scheme)
		}
	}
	threshold := BayerThreshold(x, y)
	t := smoothToT(smooth, colorScale)
	n := p.rampLen(mode, scheme)
	if n == 0 {
		return color.Default
	}
	pos := t * float64(n)
	i := int(math.Floor(pos))
	frac := pos - float64(i)
	if (mode == ModeTrueColor || mode == Mode256) && p.smoothDiscrete {
		// Mirror samplePlateauRGBValues(..., wideStopWidth, ...): flat for the
		// first (width-1)/width of each stop, Bayer-dithered on the final 1/width.
		sub := frac * wideStopWidth
		if sub >= wideStopWidth-1.0 && (sub-(wideStopWidth-1.0)) >= threshold {
			i++
		}
	} else if frac >= threshold {
		i++
	}
	c := p.rampColorAt(p.orderedStopIdx(i, n), mode, scheme)
	if smoothEdge && shade < 1 {
		r, g, b := c.RGB()
		r, g, b = dimRGBToward(r, g, b, shade, bg)
		return color.NewRGBColor(r, g, b)
	}
	return c
}

// ColorForSmoothBayerQuincunx keeps crisp 8x8 Bayer stop dithering across open
// escaped regions while applying 5-sample Quincunx coverage anti-aliasing at
// set boundaries (where in-set and escaped samples mix).
func (p Palette) ColorForSmoothBayerQuincunx(center float32, centerShade float64, corners [4]float32, cornerShades [4]float64, x, y int, colorScale float64, bg RGB, scheme ColorScheme) color.Color {
	inSet := 0
	if center < 0 {
		inSet++
	}
	for _, v := range corners {
		if v < 0 {
			inSet++
		}
	}
	if inSet == 5 {
		return color.Default
	}
	if inSet == 0 {
		return p.ColorForSmoothBayerScheme(center, centerShade, x, y, ModeTrueColor, colorScale, bg, scheme)
	}
	var sr, sg, sb int32
	addSample := func(v float32, shade float64, weight int32) {
		if v < 0 {
			sr += bg.R * weight
			sg += bg.G * weight
			sb += bg.B * weight
			return
		}
		c := p.ColorForSmoothBayerScheme(v, shade, x, y, ModeTrueColor, colorScale, bg, scheme)
		r, g, b := c.RGB()
		sr += r * weight
		sg += g * weight
		sb += b * weight
	}
	addSample(center, centerShade, 4)
	for i, v := range corners {
		addSample(v, cornerShades[i], 1)
	}
	return color.NewRGBColor((sr+4)/8, (sg+4)/8, (sb+4)/8)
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

// ColorLinearRGB resolves c to linear RGB [0, 1], mapping color.Default to termBG.
func ColorLinearRGB(c color.Color, termBG RGB) [3]float64 {
	r, g, b := colorLinearRGB(c, termBG)
	return [3]float64{r, g, b}
}
