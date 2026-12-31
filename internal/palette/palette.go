// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

// Package palette implements smooth fractal color palettes across 16-color,
// 256-color, and 24-bit truecolor terminal modes using tcell/v3/color.
package palette

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3/color"
)

const (
	DefaultColorScale = 1.0
	ColorScaleStep    = 0.01
	MaxColorScaleStep = 0.20
	MinColorScale     = 0.05
	MaxColorScale     = 16.0

	// LogColorFreq controls how rapidly palette cycles advance per doubling of
	// escape count, and depthColorDamping gently reduces density at deep zooms
	// so dense spirals stay smooth.
	LogColorFreq      = 0.28
	depthColorDamping = 0.03

	// targetPaletteCycles is the minimum number of palette cycles the 5th-95th
	// percentile of a frame's log2(smooth+1) spread should span at 1x user scale.
	targetPaletteCycles = 1.4
	maxAutoColorScale   = 32.0
)

// ColorMode represents the color depth supported by the active terminal,
// ordered from lowest to highest capability.
type ColorMode uint8

const (
	ModeMono ColorMode = iota
	Mode16
	Mode256
	ModeTrueColor
)

// String returns a human-readable name for the color mode.
func (m ColorMode) String() string {
	switch m {
	case ModeTrueColor:
		return "truecolor"
	case Mode256:
		return "256-color"
	case ModeMono:
		return "mono"
	default:
		return "16-color"
	}
}

// TerminalCaps centralizes discovered terminal color capabilities.
type TerminalCaps struct {
	Colors    int
	ColorMode ColorMode
}

// DetectCaps classifies a terminal's reported color count into TerminalCaps.
func DetectCaps(colors int) TerminalCaps {
	if colors <= 0 {
		colors = 16
	}
	mode := Mode16
	if colors >= 1<<24 {
		mode = ModeTrueColor
	} else if colors >= 256 {
		mode = Mode256
	}
	return TerminalCaps{
		Colors:    colors,
		ColorMode: mode,
	}
}

// ParseColorMode applies a user --color override ("mono", "16", "256", "truecolor", "24bit")
// on top of detected terminal capabilities.
func ParseColorMode(val string, detected TerminalCaps) TerminalCaps {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "mono", "none", "off", "0", "1", "2":
		return TerminalCaps{Colors: 1, ColorMode: ModeMono}
	case "16":
		return TerminalCaps{Colors: 16, ColorMode: Mode16}
	case "256":
		return TerminalCaps{Colors: 256, ColorMode: Mode256}
	case "truecolor", "24bit":
		return TerminalCaps{Colors: 1 << 24, ColorMode: ModeTrueColor}
	default:
		return detected
	}
}

type rgbStop struct {
	r, g, b uint8
}

type hsvStop struct {
	h, s, v float64 // h in [0, 360), s and v in [0, 1]
}

// trueColorLUTSize is the power-of-two resolution of each palette's
// precomputed truecolor lookup table (4096 stops = 12 KB per palette, finer
// than 1 LSB per 8-bit RGB channel between stops).
const trueColorLUTSize = 4096

// Palette defines a smooth fractal color scheme across truecolor, 256-color,
// and 16-color terminals.
type Palette struct {
	Name           string
	discrete       bool // true for retro fixed-stop palettes (GameBoy, CGA, CRT, C64, PICO8)
	monotonic      bool // true to map log2(smooth+1) monotonically across [lo, hi] without cyclic wrap
	opaqueInterior bool // true to fill interior/edges from ramp endpoints instead of color.Default
	stopsRGB       []rgbStop
	lightStopsRGB  []rgbStop // optional light-mode stop variant for discrete palettes
	reversed       bool      // true when palette stop order is flipped at runtime (v/V)
	stopsHSV       []hsvStop
	ramp256        []int
	ramp16         []color.Color
	lut            *[trueColorLUTSize]rgbStop
}

// IsMonotonic reports whether p maps escape counts monotonically across the
// frame's log range instead of wrapping cyclically.
func (p Palette) IsMonotonic() bool {
	return p.monotonic
}

// WithReversed returns a copy of p with its stop order flipped when rev is true.
func (p Palette) WithReversed(rev bool) Palette {
	p.reversed = rev
	return p
}

// IsDiscrete reports whether p uses fixed discrete color stops (enabling
// Bayer/mix dithering even on truecolor terminals).
func (p Palette) IsDiscrete() bool {
	return p.discrete
}

var allPalettes = []Palette{
	{
		Name: "Ocean",
		stopsRGB: []rgbStop{
			{9, 12, 46},
			{14, 48, 120},
			{24, 118, 196},
			{72, 202, 228},
			{202, 240, 248},
			{255, 224, 140},
			{180, 96, 36},
			{9, 12, 46},
		},
		ramp16: []color.Color{color.Navy, color.Blue, color.Teal, color.Aqua, color.Silver, color.White, color.Yellow, color.Olive, color.Gray, color.Navy},
	},
	{
		Name: "Fire",
		stopsRGB: []rgbStop{
			{20, 4, 8},
			{110, 12, 18},
			{204, 44, 16},
			{248, 128, 18},
			{255, 214, 70},
			{255, 250, 220},
			{216, 120, 48},
			{84, 18, 22},
			{20, 4, 8},
		},
		ramp16: []color.Color{color.Maroon, color.Red, color.Olive, color.Yellow, color.White, color.Silver, color.Yellow, color.Olive, color.Red, color.Gray},
	},
	{
		Name: "Twilight",
		stopsRGB: []rgbStop{
			{18, 12, 44},
			{64, 24, 112},
			{140, 44, 152},
			{220, 88, 138},
			{252, 168, 130},
			{248, 228, 186},
			{156, 128, 188},
			{58, 48, 118},
			{18, 12, 44},
		},
		ramp16: []color.Color{color.Navy, color.Blue, color.Purple, color.Fuchsia, color.Red, color.Olive, color.Yellow, color.White, color.Silver, color.Gray, color.Purple},
	},
	{
		Name: "Emerald",
		stopsRGB: []rgbStop{
			{6, 24, 18},
			{12, 74, 56},
			{24, 138, 98},
			{74, 204, 148},
			{176, 242, 204},
			{242, 250, 228},
			{118, 182, 146},
			{24, 82, 72},
			{6, 24, 18},
		},
		ramp16: []color.Color{color.Navy, color.Green, color.Teal, color.Aqua, color.Lime, color.Yellow, color.White, color.Silver, color.Teal, color.Green},
	},
	{
		Name: "Spectrum",
		stopsRGB: []rgbStop{
			{48, 64, 210},
			{32, 180, 220},
			{64, 216, 112},
			{238, 220, 60},
			{242, 110, 48},
			{210, 44, 148},
			{120, 56, 216},
			{48, 64, 210},
		},
		ramp16: []color.Color{color.Navy, color.Blue, color.Teal, color.Aqua, color.Lime, color.Yellow, color.Olive, color.Red, color.Maroon, color.Fuchsia, color.Purple},
	},
	{
		Name: "Grayscale",
		stopsRGB: []rgbStop{
			{24, 24, 28},
			{90, 92, 98},
			{172, 174, 180},
			{244, 244, 248},
			{156, 158, 164},
			{68, 70, 76},
			{24, 24, 28},
		},
		ramp16: []color.Color{color.Gray, color.Silver, color.White, color.Silver},
	},
	{
		Name: "Aurora",
		stopsHSV: []hsvStop{
			{235, 0.88, 0.36}, // midnight indigo (kept above black so set interior stays distinct)
			{185, 0.90, 0.72}, // glacial cyan
			{148, 0.85, 0.92}, // aurora mint
			{280, 0.72, 0.82}, // solar violet
			{312, 0.82, 0.48}, // deep magenta
			{235, 0.88, 0.36}, // wrap to midnight indigo
		},
		ramp16: []color.Color{color.Navy, color.Teal, color.Green, color.Lime, color.Aqua, color.White, color.Silver, color.Fuchsia, color.Purple, color.Blue, color.Navy},
	},
	{
		Name: "Sunset",
		stopsHSV: []hsvStop{
			{275, 0.82, 0.28}, // twilight plum
			{340, 0.88, 0.75}, // rose crimson
			{18, 0.92, 0.95},  // tangerine
			{46, 0.72, 0.99},  // golden amber
			{215, 0.65, 0.70}, // dusk cobalt
			{275, 0.82, 0.28}, // wrap to twilight plum
		},
		ramp16: []color.Color{color.Maroon, color.Purple, color.Fuchsia, color.Red, color.Olive, color.Yellow, color.White, color.Silver, color.Aqua, color.Blue, color.Navy},
	},
	{
		Name: "ANSI16",
		stopsRGB: []rgbStop{
			{0, 0, 128},     // Navy
			{0, 0, 255},     // Blue
			{0, 128, 128},   // Teal
			{0, 255, 255},   // Aqua
			{0, 128, 0},     // Green
			{0, 255, 0},     // Lime
			{255, 255, 0},   // Yellow
			{255, 255, 255}, // White
			{192, 192, 192}, // Silver
			{128, 128, 128}, // Gray
			{128, 128, 0},   // Olive
			{255, 0, 0},     // Red
			{128, 0, 0},     // Maroon
			{255, 0, 255},   // Fuchsia
			{128, 0, 128},   // Purple
			{0, 0, 128},     // wrap to Navy
		},
		ramp256: []int{18, 21, 30, 51, 28, 46, 226, 231, 250, 244, 100, 196, 88, 201, 90},
		// All 15 non-black ANSI colors; Black is reserved for interior and edge shading
		// so all 16 ANSI colors appear together on screen.
		ramp16: []color.Color{
			color.Navy, color.Blue, color.Teal, color.Aqua,
			color.Green, color.Lime, color.Yellow, color.White,
			color.Silver, color.Gray, color.Olive, color.Red,
			color.Maroon, color.Fuchsia, color.Purple,
		},
	},
	// Classic discrete retro palettes (ditherable even in truecolor).
	{
		Name:           "GameBoy",
		discrete:       true,
		monotonic:      true,
		opaqueInterior: true,
		stopsRGB: []rgbStop{
			{155, 188, 15}, // #9bbc0f lightest (outer field / light interior)
			{139, 172, 15}, // #8bac0f light
			{48, 98, 48},   // #306230 dark
			{15, 56, 15},   // #0f380f darkest (halo / dark interior)
		},
		// Hand-tuned 4-stop DMG green ramp so auto-quantization doesn't collapse
		// the two light stops or fall into neutral charcoal grayscale.
		ramp256: []int{148, 106, 64, 22},
		ramp16:  []color.Color{color.Lime, color.Olive, color.Green, color.Black},
	},
	{
		Name:     "CGA",
		discrete: true,
		stopsRGB: []rgbStop{
			{0, 0, 0},       // #000000 black
			{85, 255, 255},  // #55ffff cyan
			{255, 85, 255},  // #ff55ff magenta
			{255, 255, 255}, // #ffffff white
		},
		lightStopsRGB: []rgbStop{
			{245, 245, 245}, // #f5f5f5 paper white
			{0, 152, 168},   // #0098a8 deep cyan
			{168, 0, 140},   // #a8008c deep magenta
			{20, 20, 28},    // #14141c ink black
		},
		ramp16: []color.Color{color.Black, color.Aqua, color.Fuchsia, color.White},
	},
	{
		Name:     "AmberCRT",
		discrete: true,
		stopsRGB: []rgbStop{
			{24, 11, 0},   // #180b00
			{110, 51, 0},  // #6e3300
			{200, 109, 0}, // #c86d00
			{255, 176, 0}, // #ffb000
		},
		lightStopsRGB: []rgbStop{
			{250, 240, 218}, // #faf0da warm parchment
			{218, 154, 48},  // #da9a30 amber
			{156, 82, 0},    // #9c5200 burnt sienna
			{58, 26, 0},     // #3a1a00 espresso ink
		},
		ramp16: []color.Color{color.Black, color.Maroon, color.Olive, color.Yellow},
	},
	{
		Name:     "GreenCRT",
		discrete: true,
		stopsRGB: []rgbStop{
			{0, 24, 0},    // #001800
			{0, 90, 0},    // #005a00
			{24, 184, 24}, // #18b818
			{51, 255, 51}, // #33ff33
		},
		lightStopsRGB: []rgbStop{
			{232, 245, 232}, // #e8f5e8 mint paper
			{104, 178, 104}, // #68b268 sage
			{26, 120, 42},   // #1a782a forest
			{8, 48, 14},     // #08300e deep pine ink
		},
		ramp16: []color.Color{color.Black, color.Green, color.Teal, color.Lime},
	},
	{
		Name:     "C64",
		discrete: true,
		stopsRGB: []rgbStop{
			{0, 0, 0},       // Black
			{74, 74, 74},    // Dark Grey
			{111, 61, 134},  // Violet
			{72, 58, 170},   // Blue
			{112, 164, 178}, // Cyan
			{88, 141, 67},   // Green
			{154, 210, 132}, // Light Green
			{184, 199, 111}, // Yellow
			{111, 79, 37},   // Orange
			{67, 57, 0},     // Brown
			{104, 55, 43},   // Red
			{154, 103, 89},  // Light Red
			{123, 123, 123}, // Grey
			{158, 158, 158}, // Light Grey
			{108, 94, 181},  // Light Blue
			{255, 255, 255}, // White
		},
		lightStopsRGB: []rgbStop{
			{242, 240, 232}, // Paper White
			{196, 196, 192}, // Light Grey
			{148, 194, 132}, // Soft Green
			{176, 186, 102}, // Muted Yellow
			{104, 154, 168}, // Cyan
			{120, 108, 182}, // Periwinkle
			{154, 103, 89},  // Dusty Red
			{132, 132, 132}, // Grey
			{111, 79, 37},   // Orange-Brown
			{82, 126, 62},   // Moss Green
			{104, 55, 43},   // Brick Red
			{96, 52, 118},   // Plum
			{62, 50, 148},   // Deep Blue
			{67, 57, 0},     // Dark Brown
			{58, 58, 58},    // Charcoal
			{20, 20, 22},    // Ink Black
		},
		ramp16: []color.Color{
			color.Black, color.Gray, color.Purple, color.Navy,
			color.Teal, color.Green, color.Lime, color.Yellow,
			color.Olive, color.Maroon, color.Red, color.Fuchsia,
			color.Silver, color.Blue, color.Aqua, color.White,
		},
	},
	{
		Name:     "PICO8",
		discrete: true,
		stopsRGB: []rgbStop{
			{0, 0, 0},       // Black
			{29, 43, 83},    // Dark Blue
			{126, 37, 83},   // Dark Purple
			{0, 135, 81},    // Dark Green
			{171, 82, 54},   // Brown
			{95, 87, 79},    // Dark Grey
			{194, 195, 199}, // Light Grey
			{255, 241, 232}, // White
			{255, 0, 77},    // Red
			{255, 163, 0},   // Orange
			{255, 236, 39},  // Yellow
			{0, 228, 54},    // Green
			{41, 173, 255},  // Blue
			{131, 118, 156}, // Lavender
			{255, 119, 168}, // Pink
			{255, 204, 170}, // Peach
		},
		lightStopsRGB: []rgbStop{
			{255, 241, 232}, // Warm White
			{244, 198, 168}, // Peach
			{216, 208, 196}, // Light Grey
			{224, 188, 32},  // Warm Yellow
			{228, 128, 158}, // Rose
			{218, 134, 22},  // Amber
			{131, 118, 156}, // Lavender
			{34, 146, 212},  // Sky Blue
			{24, 176, 72},   // Bright Green
			{214, 22, 74},   // Crimson
			{171, 82, 54},   // Brown
			{0, 118, 72},    // Deep Green
			{95, 87, 79},    // Dark Grey
			{114, 34, 76},   // Dark Purple
			{29, 43, 83},    // Dark Blue
			{18, 18, 24},    // Ink Black
		},
		ramp16: []color.Color{
			color.Black, color.Navy, color.Purple, color.Green,
			color.Maroon, color.Gray, color.Silver, color.White,
			color.Red, color.Olive, color.Yellow, color.Lime,
			color.Aqua, color.Blue, color.Fuchsia, color.White,
		},
	},
	// Perceptually uniform scientific palettes (smooth in truecolor).
	{
		Name: "Viridis",
		stopsRGB: []rgbStop{
			{68, 1, 84},
			{59, 82, 139},
			{33, 145, 140},
			{94, 201, 98},
			{253, 231, 37},
			{68, 1, 84},
		},
		ramp16: []color.Color{color.Navy, color.Purple, color.Blue, color.Teal, color.Green, color.Lime, color.Yellow, color.Purple},
	},
	{
		Name: "Inferno",
		stopsRGB: []rgbStop{
			{0, 0, 4},
			{87, 16, 110},
			{188, 55, 84},
			{249, 142, 9},
			{252, 255, 164},
			{0, 0, 4},
		},
		ramp16: []color.Color{color.Black, color.Purple, color.Maroon, color.Red, color.Olive, color.Yellow, color.White, color.Purple},
	},
	{
		Name: "Plasma",
		stopsRGB: []rgbStop{
			{13, 8, 135},
			{126, 3, 168},
			{204, 71, 120},
			{248, 149, 64},
			{240, 249, 33},
			{13, 8, 135},
		},
		ramp16: []color.Color{color.Navy, color.Purple, color.Fuchsia, color.Red, color.Olive, color.Yellow, color.Blue},
	},
}

// xtermCubeLevels holds the 6 intensity stops of the xterm-256 6x6x6 color cube (indices 16..231).
var xtermCubeLevels = [6]int32{0, 95, 135, 175, 215, 255}

// NearestXTerm256 maps an 8-bit RGB triple to the closest xterm-256 color.
func NearestXTerm256(r, g, b uint8) color.Color {
	return color.PaletteColor(nearestXTerm256Index(int32(r), int32(g), int32(b)))
}

// nearestXTerm256Index maps an 8-bit RGB triple to the closest xterm-256 palette
// index in the 6x6x6 color cube (16..231) or 24-step grayscale ramp (232..255),
// minimizing squared distance in linear RGB.
func nearestXTerm256Index(r, g, b int32) int {
	clamp := func(v int32) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	lr, lg, lb := srgbToLin[clamp(r)], srgbToLin[clamp(g)], srgbToLin[clamp(b)]

	bestIdx := 16
	bestDist := math.MaxFloat64

	check := func(idx int, cr, cg, cb int32) {
		dr := lr - srgbToLin[uint8(cr)]
		dg := lg - srgbToLin[uint8(cg)]
		db := lb - srgbToLin[uint8(cb)]
		if d := dr*dr + dg*dg + db*db; d < bestDist {
			bestDist = d
			bestIdx = idx
		}
	}

	for ri, rv := range xtermCubeLevels {
		for gi, gv := range xtermCubeLevels {
			for bi, bv := range xtermCubeLevels {
				check(16+ri*36+gi*6+bi, rv, gv, bv)
			}
		}
	}
	for i := range 24 {
		v := int32(8 + 10*i)
		check(232+i, v, v, v)
	}
	return bestIdx
}

// DimmedBGColor blends fg toward termBG by alpha in [0, 1] and returns a
// terminal background color for mode (24-bit RGB for ModeTrueColor, nearest
// xterm-256 index for Mode256). Returns color.Default when mode does not
// support subtle dimming or when the quantized background would match fg.
func DimmedBGColor(fg color.Color, termBG RGB, alpha float64, mode ColorMode) color.Color {
	if fg == color.Default || fg == color.None || !fg.Valid() || alpha <= 0 {
		return color.Default
	}
	r, g, b := fg.RGB()
	br := int32(math.Round(float64(termBG.R) + float64(r-termBG.R)*alpha))
	bg := int32(math.Round(float64(termBG.G) + float64(g-termBG.G)*alpha))
	bb := int32(math.Round(float64(termBG.B) + float64(b-termBG.B)*alpha))
	switch mode {
	case ModeTrueColor:
		c := color.NewRGBColor(br, bg, bb)
		if c == fg {
			return color.Default
		}
		return c
	case Mode256:
		c := color.PaletteColor(nearestXTerm256Index(br, bg, bb))
		if c == fg {
			return color.Default
		}
		return c
	default:
		return color.Default
	}
}

// PastelBGColor tints a light terminal background toward fg's hue without
// muddying dark ink colors. When fg is darker than targetLum, it is lifted
// toward white first so dark stops (e.g. deep GameBoy greens) produce a clean
// pastel watercolor wash instead of gray-green smudges.
func PastelBGColor(fg color.Color, termBG RGB, alpha float64, mode ColorMode) color.Color {
	if fg == color.Default || fg == color.None || !fg.Valid() || alpha <= 0 {
		return color.Default
	}
	r, g, b := fg.RGB()
	fr, fgC, fb := float64(r), float64(g), float64(b)
	fgLum := (0.2126*fr + 0.7152*fgC + 0.0722*fb) / 255.0
	const targetLum = 0.65
	if fgLum < targetLum {
		denom := 1.0 - fgLum
		if denom > 1e-6 {
			lift := min(max((targetLum-fgLum)/denom, 0.0), 1.0)
			fr += (255.0 - fr) * lift
			fgC += (255.0 - fgC) * lift
			fb += (255.0 - fb) * lift
		}
	}
	br := int32(math.Round(float64(termBG.R) + (fr-float64(termBG.R))*alpha))
	bg := int32(math.Round(float64(termBG.G) + (fgC-float64(termBG.G))*alpha))
	bb := int32(math.Round(float64(termBG.B) + (fb-float64(termBG.B))*alpha))
	switch mode {
	case ModeTrueColor:
		c := color.NewRGBColor(br, bg, bb)
		if c == fg {
			return color.Default
		}
		return c
	case Mode256:
		c := color.PaletteColor(nearestXTerm256Index(br, bg, bb))
		if c == fg {
			return color.Default
		}
		return c
	default:
		return color.Default
	}
}

// buildRamp256 samples p's truecolor curve across [0, 1) and quantizes each
// stop to its nearest xterm-256 index, deduplicating consecutive repeats so
// every adjacent pair produces a distinct transition for Bayer and mix dithering.
func buildRamp256(p Palette) []int {
	if p.discrete {
		ramp := make([]int, 0, len(p.stopsRGB))
		for _, s := range p.stopsRGB {
			idx := nearestXTerm256Index(int32(s.r), int32(s.g), int32(s.b))
			if len(ramp) == 0 || ramp[len(ramp)-1] != idx {
				ramp = append(ramp, idx)
			}
		}
		if len(ramp) > 1 && ramp[len(ramp)-1] == ramp[0] {
			ramp = ramp[:len(ramp)-1]
		}
		return ramp
	}
	const samples = 512
	ramp := make([]int, 0, 64)
	for i := range samples {
		r, g, b := p.sampleTrueColor(float64(i) / float64(samples))
		idx := nearestXTerm256Index(r, g, b)
		if len(ramp) == 0 || ramp[len(ramp)-1] != idx {
			ramp = append(ramp, idx)
		}
	}
	if len(ramp) > 1 && ramp[len(ramp)-1] == ramp[0] {
		ramp = ramp[:len(ramp)-1]
	}
	return ramp
}

func buildTrueColorLUT(p Palette) *[trueColorLUTSize]rgbStop {
	lut := new([trueColorLUTSize]rgbStop)
	for i := range lut {
		r, g, b := p.evalTrueColor((float64(i) + 0.5) / float64(trueColorLUTSize))
		lut[i] = rgbStop{r: uint8(r), g: uint8(g), b: uint8(b)}
	}
	return lut
}

func init() {
	for i := range allPalettes {
		if len(allPalettes[i].ramp256) == 0 {
			allPalettes[i].ramp256 = buildRamp256(allPalettes[i])
		}
		allPalettes[i].lut = buildTrueColorLUT(allPalettes[i])
	}
}

// Count returns the number of built-in palettes.
func Count() int {
	return len(allPalettes)
}

// At returns the palette at index i (wrapping safely if out of bounds).
func At(i int) Palette {
	n := len(allPalettes)
	return allPalettes[((i%n)+n)%n]
}

// Names returns the display names of all built-in palettes in order.
func Names() []string {
	names := make([]string, len(allPalettes))
	for i, p := range allPalettes {
		names[i] = p.Name
	}
	return names
}

// IndexByName returns the index of the palette with exact name, or 0 if not found.
func IndexByName(name string) int {
	for i, p := range allPalettes {
		if p.Name == name {
			return i
		}
	}
	return 0
}

// FindIndex performs a case-insensitive lookup for a palette name.
func FindIndex(name string) (int, bool) {
	needle := strings.ToLower(strings.TrimSpace(name))
	for i, p := range allPalettes {
		if strings.ToLower(p.Name) == needle {
			return i, true
		}
	}
	return 0, false
}

// DefaultIndexForMode returns the recommended default palette index for mode.
func DefaultIndexForMode(mode ColorMode) int {
	if mode != Mode16 {
		return IndexByName("Aurora")
	}
	return IndexByName("ANSI16")
}

// RandomIndexForMode returns a random non-grayscale palette index for
// 256-color and truecolor terminals, and ANSI16 for 16-color terminals.
func RandomIndexForMode(mode ColorMode) int {
	if mode == Mode16 {
		return IndexByName("ANSI16")
	}
	var candidates []int
	for i, p := range allPalettes {
		if p.Name != "Grayscale" {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return DefaultIndexForMode(mode)
	}
	return candidates[rand.IntN(len(candidates))]
}

// EffectiveColorScale gently damps color density as zoom depth increases so deep-zoom
// spirals stay smooth and never hit Nyquist checkerboard aliasing, while remaining 100%
// pan-invariant.
func EffectiveColorScale(spanX, spanY, userScale float64) float64 {
	if userScale <= 0 {
		userScale = 1.0
	}
	depth := 0.0
	span := math.Min(spanX, spanY)
	if span > 0 && span < 1.0 {
		depth = -math.Log10(span)
	}
	return userScale / (1.0 + depthColorDamping*depth)
}

// AutoColorScaleForSpread returns a context-aware multiplier (>= 1.0) so
// high-iteration basins with a narrow log2(smooth+1) spread still span at least
// targetPaletteCycles across the frame instead of looking monochromatic.
func AutoColorScaleForSpread(spanX, spanY, logSpread float64) float64 {
	if logSpread <= 0 {
		return 1.0
	}
	baseCycles := logSpread * LogColorFreq * EffectiveColorScale(spanX, spanY, 1.0)
	if baseCycles >= targetPaletteCycles || baseCycles <= 0 {
		return 1.0
	}
	return min(targetPaletteCycles/baseCycles, maxAutoColorScale)
}

func smoothstep(t float64) float64 {
	return t * t * (3.0 - 2.0*t)
}

// smoothToT maps a positive smooth escape count to a cyclic palette position in [0, 1).
// Near the fractal boundary, escape counts jump exponentially across adjacent pixels;
// log2 advances by a constant amount per doubling of iteration count, preventing
// Nyquist hue-wrapping confetti at deep zooms while keeping rich color variation.
func smoothToT(smooth float32, colorScale float64) float64 {
	if colorScale <= 0 {
		colorScale = 1.0
	}
	x := math.Log2(float64(smooth)+1.0) * LogColorFreq * colorScale
	t := x - math.Floor(x)
	if t >= 1.0 {
		t = 0
	}
	return t
}

// EdgeShadeWidthPx is the distance (in pixels) from the set boundary over which
// distance-estimator shading fades from EdgeShadeFloor to full brightness.
// Keeping the width tight (0.25 px) and the floor at 0.55 (~30% linear light in
// sRGB) draws thin filaments clearly without darkening whole deep-zoom spirals.
const (
	EdgeShadeWidthPx = 0.25
	EdgeShadeFloor   = 0.55
)

// EdgeShade maps a distance estimate to the set boundary, in pixels, to a
// brightness factor in [EdgeShadeFloor, 1]: dimmest on the boundary, rising
// smoothly to full brightness at EdgeShadeWidthPx and beyond.
//
// Filaments of the Mandelbrot set are much thinner than a pixel, so single-point
// sampling lands on or beside them at random and their escape-time colors turn
// into noise. Darkening pixels the filaments pass through draws them as
// coherent dark lines instead.
func EdgeShade(distPx float32) float64 {
	t := min(max(float64(distPx)/EdgeShadeWidthPx, 0), 1)
	return EdgeShadeFloor + (1-EdgeShadeFloor)*smoothstep(t)
}

// RGB is a 24-bit color used as the blend target for edge shading (the
// terminal background, set via --bg or OSC 11 detection). Zero is pure black.
type RGB struct {
	R, G, B int32
}

// ParseHexColor parses "RRGGBB", "#RRGGBB", "RGB" or "#RGB" into an RGB value.
func ParseHexColor(s string) (RGB, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return RGB{}, fmt.Errorf("color %q must be hex RRGGBB (e.g. 282828)", s)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return RGB{}, fmt.Errorf("color %q must be hex RRGGBB (e.g. 282828)", s)
	}
	return RGB{R: int32(v >> 16 & 0xff), G: int32(v >> 8 & 0xff), B: int32(v & 0xff)}, nil
}

// ColorForSmoothShaded maps a smooth escape value to a terminal color with a
// brightness factor shade in [0, 1] (see EdgeShade). Truecolor blends edges
// toward bg; palette-indexed modes without dithering cannot dim a color, so
// they keep the palette stop instead of erasing dense deep-zoom filaments to
// color.Default (see ColorForSmoothBayerScheme for edge-shade dithering). In-set
// pixels (< 0) always use color.Default so they follow the terminal theme on
// both dark and light backgrounds.
func (p Palette) ColorForSmoothShaded(smooth float32, shade float64, mode ColorMode, colorScale float64, bg RGB) color.Color {
	if smooth < 0 {
		return color.Default
	}

	switch mode {
	case ModeTrueColor:
		r, g, b := p.sampleTrueColor(p.paletteT(smooth, colorScale))
		r, g, b = dimRGBToward(r, g, b, shade, bg)
		return color.NewRGBColor(r, g, b)
	case Mode256, Mode16:
		n := p.rampLen(mode, SchemeUnknown)
		idx := p.orderedStopIdx(int(smoothToT(smooth, colorScale)*float64(n)), n)
		return p.rampColorAt(idx, mode, SchemeUnknown)
	default:
		n := p.rampLen(Mode16, SchemeUnknown)
		idx := p.orderedStopIdx(int(smoothToT(smooth, colorScale)*float64(n)), n)
		return p.rampColorAt(idx, Mode16, SchemeUnknown)
	}
}

func (p Palette) evalTrueColor(t float64) (int32, int32, int32) {
	if len(p.stopsHSV) > 0 {
		return sampleHSVValues(p.stopsHSV, t)
	}
	return sampleRGBValues(p.stopsRGB, t)
}

func (p Palette) sampleTrueColor(t float64) (int32, int32, int32) {
	if p.lut != nil {
		s := p.lut[int(t*trueColorLUTSize)&(trueColorLUTSize-1)]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	return p.evalTrueColor(t)
}

func (p Palette) rgbForSmooth(smooth float32, colorScale float64) (int32, int32, int32) {
	if smooth < 0 {
		return 0, 0, 0
	}
	return p.sampleTrueColor(p.paletteT(smooth, colorScale))
}

// dimRGBToward blends an RGB color toward bg: shade 1 keeps the color, shade 0
// yields bg. With a zero bg this is plain dimming toward black.
func dimRGBToward(r, g, b int32, shade float64, bg RGB) (int32, int32, int32) {
	if shade >= 1 {
		return r, g, b
	}
	shade = max(shade, 0)
	mix := func(c, t int32) int32 {
		return int32(math.Round(float64(t) + (float64(c)-float64(t))*shade))
	}
	return mix(r, bg.R), mix(g, bg.G), mix(b, bg.B)
}

// ColorForSmoothQuincunx blends a pixel's center sample (weight 4/8) with its
// 4 shared corner samples (weight 1/8 each) in RGB space for smooth anti-aliased
// edges on truecolor terminals, applying per-sample edge shading and blending
// in-set samples toward bg. A pixel whose 5 samples are all in-set uses
// color.Default to match the unsupersampled interior.
func (p Palette) ColorForSmoothQuincunx(center float32, centerShade float64, corners [4]float32, cornerShades [4]float64, colorScale float64, bg RGB) color.Color {
	var sr, sg, sb int32
	inSet := 0
	addSample := func(v float32, shade float64, weight int32) {
		if v < 0 {
			inSet++
			sr += bg.R * weight
			sg += bg.G * weight
			sb += bg.B * weight
			return
		}
		r, g, b := p.rgbForSmooth(v, colorScale)
		r, g, b = dimRGBToward(r, g, b, shade, bg)
		sr += r * weight
		sg += g * weight
		sb += b * weight
	}
	addSample(center, centerShade, 4)
	for i, v := range corners {
		addSample(v, cornerShades[i], 1)
	}
	if inSet == 5 {
		return color.Default
	}
	return color.NewRGBColor((sr+4)/8, (sg+4)/8, (sb+4)/8)
}

func sampleRGBValues(stops []rgbStop, t float64) (int32, int32, int32) {
	if len(stops) == 0 {
		return 255, 255, 255
	}
	if len(stops) == 1 {
		s := stops[0]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	pos := t * float64(len(stops)-1)
	i := int(pos)
	if i >= len(stops)-1 {
		s := stops[len(stops)-1]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	frac := smoothstep(pos - float64(i))
	a, b := stops[i], stops[i+1]
	r := int32(math.Round(float64(a.r) + (float64(b.r)-float64(a.r))*frac))
	g := int32(math.Round(float64(a.g) + (float64(b.g)-float64(a.g))*frac))
	bl := int32(math.Round(float64(a.b) + (float64(b.b)-float64(a.b))*frac))
	return r, g, bl
}

// sampleHSVValues interpolates along the shortest hue arc in HSV space, avoiding
// desaturated gray midpoints when transitioning between complementary hues.
func sampleHSVValues(stops []hsvStop, t float64) (int32, int32, int32) {
	if len(stops) == 0 {
		return 255, 255, 255
	}
	if len(stops) == 1 {
		return hsvToRGB(stops[0].h, stops[0].s, stops[0].v)
	}
	pos := t * float64(len(stops)-1)
	i := int(pos)
	if i >= len(stops)-1 {
		last := stops[len(stops)-1]
		return hsvToRGB(last.h, last.s, last.v)
	}
	frac := smoothstep(pos - float64(i))

	a, b := stops[i], stops[i+1]
	dh := b.h - a.h
	if dh > 180.0 {
		dh -= 360.0
	} else if dh < -180.0 {
		dh += 360.0
	}
	h := a.h + dh*frac
	if h >= 360.0 {
		h -= 360.0
	} else if h < 0 {
		h += 360.0
	}
	s := a.s + (b.s-a.s)*frac
	v := a.v + (b.v-a.v)*frac
	return hsvToRGB(h, s, v)
}

func hsvToRGB(h, s, v float64) (int32, int32, int32) {
	c := v * s
	m := v - c
	h6 := h / 60.0
	var r1, g1, b1 float64
	switch {
	case h6 < 1:
		r1, g1, b1 = c, c*h6, 0
	case h6 < 2:
		r1, g1, b1 = c*(2.0-h6), c, 0
	case h6 < 3:
		r1, g1, b1 = 0, c, c*(h6-2.0)
	case h6 < 4:
		r1, g1, b1 = 0, c*(4.0-h6), c
	case h6 < 5:
		r1, g1, b1 = c*(h6-4.0), 0, c
	default:
		r1, g1, b1 = c, 0, c*(6.0-h6)
	}
	return int32(math.Round((r1 + m) * 255.0)),
		int32(math.Round((g1 + m) * 255.0)),
		int32(math.Round((b1 + m) * 255.0))
}
