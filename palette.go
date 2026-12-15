package main

import (
	"math"

	"github.com/gdamore/tcell/v2"
)

// colorMode represents the color depth supported by the active terminal.
type colorMode uint8

const (
	colorMode16 colorMode = iota
	colorMode256
	colorModeTrueColor
)

func (m colorMode) String() string {
	switch m {
	case colorModeTrueColor:
		return "truecolor"
	case colorMode256:
		return "256-color"
	default:
		return "16-color"
	}
}

// terminalCaps centralizes discovered terminal display capabilities.
type terminalCaps struct {
	colors    int
	colorMode colorMode
}

func detectTerminalCaps(s tcell.Screen) terminalCaps {
	colors := 16
	if s != nil {
		colors = s.Colors()
	}
	mode := colorMode16
	if colors >= 1<<24 {
		mode = colorModeTrueColor
	} else if colors >= 256 {
		mode = colorMode256
	}
	return terminalCaps{
		colors:    colors,
		colorMode: mode,
	}
}

type rgbStop struct {
	r, g, b uint8
}

type hsvStop struct {
	h, s, v float64 // h in [0, 360), s and v in [0, 1]
}

type colorPalette struct {
	name     string
	stopsRGB []rgbStop
	stopsHSV []hsvStop
	ramp256  []int
	ramp16   []tcell.Color
}

var palettes = []colorPalette{
	{
		name: "Ocean",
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
		ramp256: []int{17, 18, 19, 20, 26, 32, 38, 44, 51, 87, 123, 159, 195, 230, 222, 179, 136, 94, 52, 18},
		ramp16:  []tcell.Color{tcell.ColorNavy, tcell.ColorBlue, tcell.ColorTeal, tcell.ColorAqua, tcell.ColorWhite, tcell.ColorYellow, tcell.ColorOlive, tcell.ColorBlue},
	},
	{
		name: "Fire",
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
		ramp256: []int{52, 88, 124, 160, 196, 202, 208, 214, 220, 226, 229, 231, 222, 215, 203, 167, 131, 95, 52},
		ramp16:  []tcell.Color{tcell.ColorMaroon, tcell.ColorRed, tcell.ColorOlive, tcell.ColorYellow, tcell.ColorWhite, tcell.ColorYellow, tcell.ColorRed},
	},
	{
		name: "Twilight",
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
		ramp256: []int{17, 53, 54, 55, 91, 127, 163, 199, 205, 211, 217, 223, 229, 187, 145, 103, 61, 19},
		ramp16:  []tcell.Color{tcell.ColorNavy, tcell.ColorPurple, tcell.ColorFuchsia, tcell.ColorRed, tcell.ColorYellow, tcell.ColorWhite, tcell.ColorSilver, tcell.ColorPurple},
	},
	{
		name: "Emerald",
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
		ramp256: []int{22, 23, 29, 30, 36, 42, 48, 84, 120, 156, 193, 230, 151, 109, 66, 29, 23},
		ramp16:  []tcell.Color{tcell.ColorGreen, tcell.ColorTeal, tcell.ColorLime, tcell.ColorAqua, tcell.ColorWhite, tcell.ColorLime, tcell.ColorTeal},
	},
	{
		name: "Spectrum",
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
		ramp256: []int{21, 27, 33, 39, 45, 50, 49, 48, 83, 118, 154, 190, 226, 220, 214, 208, 202, 196, 198, 200, 165, 129, 93, 57},
		ramp16:  []tcell.Color{tcell.ColorBlue, tcell.ColorAqua, tcell.ColorLime, tcell.ColorYellow, tcell.ColorRed, tcell.ColorFuchsia, tcell.ColorPurple},
	},
	{
		name: "Grayscale",
		stopsRGB: []rgbStop{
			{24, 24, 28},
			{90, 92, 98},
			{172, 174, 180},
			{244, 244, 248},
			{156, 158, 164},
			{68, 70, 76},
			{24, 24, 28},
		},
		ramp256: []int{234, 236, 238, 240, 242, 244, 246, 248, 250, 252, 254, 255, 253, 251, 249, 247, 245, 243, 241, 239, 237, 235},
		ramp16:  []tcell.Color{tcell.ColorGray, tcell.ColorSilver, tcell.ColorWhite, tcell.ColorSilver},
	},
	{
		name: "Aurora",
		stopsHSV: []hsvStop{
			{235, 0.88, 0.36}, // midnight indigo (kept above black so set interior stays distinct)
			{185, 0.90, 0.72}, // glacial cyan
			{148, 0.85, 0.92}, // aurora mint
			{280, 0.72, 0.82}, // solar violet
			{312, 0.82, 0.48}, // deep magenta
			{235, 0.88, 0.36}, // wrap to midnight indigo
		},
		ramp256: []int{17, 18, 24, 30, 36, 43, 49, 85, 121, 141, 135, 98, 61, 25, 18},
		ramp16:  []tcell.Color{tcell.ColorNavy, tcell.ColorTeal, tcell.ColorAqua, tcell.ColorLime, tcell.ColorPurple, tcell.ColorFuchsia, tcell.ColorBlue},
	},
	{
		name: "Sunset",
		stopsHSV: []hsvStop{
			{275, 0.82, 0.28}, // twilight plum
			{340, 0.88, 0.75}, // rose crimson
			{18, 0.92, 0.95},  // tangerine
			{46, 0.72, 0.99},  // golden amber
			{215, 0.65, 0.70}, // dusk cobalt
			{275, 0.82, 0.28}, // wrap to twilight plum
		},
		ramp256: []int{53, 89, 125, 161, 197, 203, 209, 215, 221, 229, 188, 146, 104, 62, 54},
		ramp16:  []tcell.Color{tcell.ColorPurple, tcell.ColorRed, tcell.ColorOlive, tcell.ColorYellow, tcell.ColorAqua, tcell.ColorBlue},
	},
}

func paletteIndexByName(name string) int {
	for i, p := range palettes {
		if p.name == name {
			return i
		}
	}
	return 0
}

func defaultPaletteForMode(mode colorMode) int {
	if mode != colorMode16 {
		return paletteIndexByName("Aurora")
	}
	return paletteIndexByName("Ocean")
}

// effectiveColorScale gently damps color density as zoom depth increases so deep-zoom
// spirals stay smooth and never hit Nyquist checkerboard aliasing, while remaining 100%
// pan-invariant.
func effectiveColorScale(vp viewport, userScale float64) float64 {
	if userScale <= 0 {
		userScale = 1.0
	}
	depth := 0.0
	span := math.Min(vp.spanX, vp.spanY)
	if span > 0 && span < 1.0 {
		depth = -math.Log10(span)
	}
	return userScale / (1.0 + 0.06*depth)
}

// colorForSmooth maps a continuous smooth escape value to a terminal color
// appropriate for the active palette, terminal colorMode, and colorScale.
func (p colorPalette) colorForSmooth(smooth float32, mode colorMode, colorScale float64) tcell.Color {
	if smooth < 0 {
		return tcell.ColorBlack
	}
	if colorScale <= 0 {
		colorScale = 1.0
	}
	// Pure logarithmic compression: near the fractal boundary, escape counts jump
	// exponentially across adjacent pixels. Log2 advances by a constant amount per
	// doubling of iteration count, preventing Nyquist hue-wrapping confetti at deep zooms
	// while keeping rich color variation at every zoom depth.
	s := float64(smooth)
	t := math.Mod(math.Log2(s+1.0)*0.28*colorScale, 1.0)
	if t < 0 {
		t += 1.0
	}

	switch mode {
	case colorModeTrueColor:
		r, g, b := p.sampleTrueColor(t)
		return tcell.NewRGBColor(r, g, b)
	case colorMode256:
		idx := int(t*float64(len(p.ramp256))) % len(p.ramp256)
		return tcell.PaletteColor(p.ramp256[idx])
	default:
		idx := int(t*float64(len(p.ramp16))) % len(p.ramp16)
		return p.ramp16[idx]
	}
}

func (p colorPalette) sampleTrueColor(t float64) (int32, int32, int32) {
	if len(p.stopsHSV) > 0 {
		return sampleHSVValues(p.stopsHSV, t)
	}
	return sampleRGBValues(p.stopsRGB, t)
}

func (p colorPalette) rgbForSmooth(smooth float32, colorScale float64) (int32, int32, int32) {
	if smooth < 0 {
		return 0, 0, 0
	}
	if colorScale <= 0 {
		colorScale = 1.0
	}
	s := float64(smooth)
	t := math.Mod(math.Log2(s+1.0)*0.28*colorScale, 1.0)
	if t < 0 {
		t += 1.0
	}
	return p.sampleTrueColor(t)
}

// colorForSmoothSS averages 4 sub-pixel samples in RGB space for smooth anti-aliased edges
// on truecolor terminals.
func (p colorPalette) colorForSmoothSS(samples [4]float32, colorScale float64) tcell.Color {
	var sr, sg, sb int32
	for _, v := range samples {
		r, g, b := p.rgbForSmooth(v, colorScale)
		sr += r
		sg += g
		sb += b
	}
	return tcell.NewRGBColor((sr+2)/4, (sg+2)/4, (sb+2)/4)
}

func sampleRGBStops(stops []rgbStop, t float64) tcell.Color {
	r, g, b := sampleRGBValues(stops, t)
	return tcell.NewRGBColor(r, g, b)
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
	frac := pos - float64(i)
	// Smoothstep easing for silky transitions between stops.
	frac = frac * frac * (3.0 - 2.0*frac)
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
	frac := pos - float64(i)
	frac = frac * frac * (3.0 - 2.0*frac)

	a, b := stops[i], stops[i+1]
	dh := b.h - a.h
	if dh > 180.0 {
		dh -= 360.0
	} else if dh < -180.0 {
		dh += 360.0
	}
	h := math.Mod(a.h+dh*frac, 360.0)
	if h < 0 {
		h += 360.0
	}
	s := a.s + (b.s-a.s)*frac
	v := a.v + (b.v-a.v)*frac
	return hsvToRGB(h, s, v)
}

func hsvToRGB(h, s, v float64) (int32, int32, int32) {
	c := v * s
	x := c * (1.0 - math.Abs(math.Mod(h/60.0, 2.0)-1.0))
	m := v - c
	var r1, g1, b1 float64
	switch {
	case h < 60:
		r1, g1, b1 = c, x, 0
	case h < 120:
		r1, g1, b1 = x, c, 0
	case h < 180:
		r1, g1, b1 = 0, c, x
	case h < 240:
		r1, g1, b1 = 0, x, c
	case h < 300:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	return int32(math.Round((r1 + m) * 255.0)),
		int32(math.Round((g1 + m) * 255.0)),
		int32(math.Round((b1 + m) * 255.0))
}
