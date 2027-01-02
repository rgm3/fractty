// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import (
	"math"

	"github.com/gdamore/tcell/v3/color"
)

type rgbStop struct {
	r, g, b uint8
}

type hsvStop struct {
	h, s, v float64 // h in [0, 360), s and v in [0, 1]
}

// oklab represents a color in Björn Ottosson's perceptually uniform Oklab space.
// L is perceptual lightness in [0, 1]; a (green-red) and b (blue-yellow) are chroma axes.
type oklab struct {
	L, a, b float64
}

// srgbToLin converts 8-bit sRGB channel values [0..255] to linear light [0..1]
// via the standard IEC 61966-2-1 transfer curve so color distance comparisons
// and perceptual conversions weight dark and bright differences accurately.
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

// linToSRGB converts a linear-light channel to 8-bit sRGB [0..255], clamping
// out-of-gamut values to [0, 1] before encoding.
func linToSRGB(c float64) int32 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 255
	}
	var s float64
	if c <= 0.0031308 {
		s = 12.92 * c
	} else {
		s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
	}
	return int32(math.Round(s * 255.0))
}

func rgbToOklab(r, g, b uint8) oklab {
	lr, lg, lb := srgbToLin[r], srgbToLin[g], srgbToLin[b]

	l := 0.4122214708*lr + 0.5363325363*lg + 0.0514459929*lb
	m := 0.2119034982*lr + 0.6806995451*lg + 0.1073969566*lb
	s := 0.0883024619*lr + 0.2817188376*lg + 0.6299787005*lb

	l_ := math.Cbrt(l)
	m_ := math.Cbrt(m)
	s_ := math.Cbrt(s)

	return oklab{
		L: 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_,
		a: 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_,
		b: 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_,
	}
}

func oklabToLinearRGB(c oklab) (float64, float64, float64) {
	l_ := c.L + 0.3963377774*c.a + 0.2158037573*c.b
	m_ := c.L - 0.1055613458*c.a - 0.0638541728*c.b
	s_ := c.L - 0.0894841775*c.a - 1.2914855480*c.b

	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_

	lr := +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	lg := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	lb := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s
	return lr, lg, lb
}

func oklabToRGB(c oklab) (int32, int32, int32) {
	lr, lg, lb := oklabToLinearRGB(c)
	return linToSRGB(lr), linToSRGB(lg), linToSRGB(lb)
}

func inSRGBGamut(lr, lg, lb float64) bool {
	return lr >= 0 && lr <= 1 && lg >= 0 && lg <= 1 && lb >= 0 && lb <= 1
}

// oklabToRGBGamut converts Oklab to sRGB while preserving hue angle: if c falls
// outside the sRGB cube, chroma (a, b) is binary-searched down toward the gray
// axis (L, 0, 0) instead of hard-clipping individual RGB channels.
func oklabToRGBGamut(c oklab) (int32, int32, int32) {
	if c.L <= 0 {
		return 0, 0, 0
	}
	if c.L >= 1 {
		return 255, 255, 255
	}
	lr, lg, lb := oklabToLinearRGB(c)
	if inSRGBGamut(lr, lg, lb) {
		return linToSRGB(lr), linToSRGB(lg), linToSRGB(lb)
	}
	lo, hi := 0.0, 1.0
	for range 10 {
		mid := 0.5 * (lo + hi)
		r, g, b := oklabToLinearRGB(oklab{L: c.L, a: c.a * mid, b: c.b * mid})
		if inSRGBGamut(r, g, b) {
			lo = mid
		} else {
			hi = mid
		}
	}
	lr, lg, lb = oklabToLinearRGB(oklab{L: c.L, a: c.a * lo, b: c.b * lo})
	return linToSRGB(lr), linToSRGB(lg), linToSRGB(lb)
}

func lerpOklabToRGB(a, b rgbStop, u float64) (int32, int32, int32) {
	oa := rgbToOklab(a.r, a.g, a.b)
	ob := rgbToOklab(b.r, b.g, b.b)
	return oklabToRGB(oklab{
		L: oa.L + (ob.L-oa.L)*u,
		a: oa.a + (ob.a-oa.a)*u,
		b: oa.b + (ob.b-oa.b)*u,
	})
}

// sampleOklabValues interpolates RGB stops in Oklab space using smoothstep so
// perceived lightness and chroma vary evenly between stops.
func sampleOklabValues(stops []rgbStop, t float64) (int32, int32, int32) {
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
	return lerpOklabToRGB(stops[i], stops[i+1], smoothstep(pos-float64(i)))
}

// samplePlateauOklabValues samples cyclic stops with fractional plateau width >= 1:
// the first (width-1)/width of each stop stays flat, and the final 1/width
// smoothsteps in Oklab space to the next stop (wrapping back to stops[0]).
func samplePlateauOklabValues(stops []rgbStop, width, t float64) (int32, int32, int32) {
	n := len(stops)
	if n == 0 {
		return 255, 255, 255
	}
	if n == 1 {
		s := stops[0]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	if width < 1 {
		width = 1
	}
	pos := (t - math.Floor(t)) * float64(n)
	i := int(math.Floor(pos)) % n
	frac := pos - math.Floor(pos)
	sub := frac * width
	if sub < width-1.0 {
		s := stops[i]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	return lerpOklabToRGB(stops[i], stops[(i+1)%n], smoothstep(sub-(width-1.0)))
}

// samplePlateauOklabMonotonic samples non-wrapping stops with fractional plateau
// width >= 1: each stop stays flat for (width-1)/width of its span and
// smoothsteps in Oklab space to the next stop. The final stop stays flat
// instead of wrapping back to stops[0].
func samplePlateauOklabMonotonic(stops []rgbStop, width, t float64) (int32, int32, int32) {
	n := len(stops)
	if n == 0 {
		return 255, 255, 255
	}
	if n == 1 {
		s := stops[0]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	if width < 1 {
		width = 1
	}
	t = min(max(t, 0.0), 1.0)
	pos := t * float64(n)
	i := min(int(math.Floor(pos)), n-1)
	if i == n-1 {
		s := stops[n-1]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	frac := pos - float64(i)
	sub := frac * width
	if sub < width-1.0 {
		s := stops[i]
		return int32(s.r), int32(s.g), int32(s.b)
	}
	return lerpOklabToRGB(stops[i], stops[i+1], smoothstep(sub-(width-1.0)))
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

func isSymmetricStopsRGB(stops []rgbStop) bool {
	n := len(stops)
	if n < 3 {
		return false
	}
	for i := range n / 2 {
		if stops[i] != stops[n-1-i] {
			return false
		}
	}
	return true
}

// Dual-frequency Oklab lightness floor: troughs keep 32% of the palette color's
// perceptual lightness and chroma so HF bands read clearly without crushing
// busy filaments to black, while staying strictly inside the palette's hue family.
const dualFreqMinGain = 0.32

func (p Palette) dualFreqBaseRGB(sampleT float64, x, y int, dither bool, scheme ColorScheme) (int32, int32, int32) {
	if p.IsDiscrete() || dither {
		n := p.rampLen(ModeTrueColor, scheme)
		if n > 0 {
			span := float64(n)
			if dither && n > 1 && (!p.symmetricStops || p.smoothDiscrete) {
				span = float64(n - 1)
			}
			pos := sampleT * span
			i := int(math.Floor(pos))
			frac := pos - float64(i)
			if dither && ditherStepUp(frac, BayerThreshold(x, y), p.smoothDiscrete) {
				i++
			}
			// Clamp without wrapping past the last stop since sampleT is monotonic.
			i = min(max(i, 0), n-1)
			c := p.rampColorAt(i, ModeTrueColor, scheme)
			return c.RGB()
		}
	}
	return p.sampleTrueColor(sampleT)
}

func (p Palette) dualFreqRGB(smooth float32, x, y int, lo, hi, colorScale float64, dither bool, scheme ColorScheme) (int32, int32, int32) {
	// Low frequency: monotonic position across [lo, hi] selects the palette color.
	tSlow := normLogEscape(smooth, lo, hi)
	invert := p.reversed
	if p.monotonic && scheme != SchemeLight {
		invert = !invert
	}
	if invert {
		tSlow = 1.0 - tSlow
	}
	if tSlow >= 1.0 {
		tSlow = math.Nextafter(1.0, 0.0)
	}
	// Sample the rising half [0, 0.5) only for strictly mirrored palettes
	// (Viridis, Inferno, Plasma, Grayscale) so they climb cleanly to their bright
	// peak at the boundary, while asymmetric palettes (Toxic, Rainbow, etc.) keep all hues.
	sampleT := tSlow
	if p.symmetricStops && !p.smoothDiscrete {
		sampleT = tSlow * 0.5
	} else if !dither && p.smoothDiscrete && !p.monotonic {
		sampleT = tSlow * p.wideMonotonicScale(scheme)
	}
	sr, sg, sb := p.dualFreqBaseRGB(sampleT, x, y, dither, scheme)
	slow := rgbToOklab(uint8(sr), uint8(sg), uint8(sb))

	// High frequency: bright-biased rectified cosine arch modulates lightness
	// (and proportional chroma) between crisp dark contour creases (tFast=0.5)
	// and broad, luminous bright peaks (tFast=0) so dense boundary halos and
	// Quincunx-averaged filaments keep bright highlights instead of collapsing
	// into medium gray. EdgeShade is intentionally omitted in dual-freq mode so
	// boundary halos (like CGA white or Viridis yellow) stay luminous.
	tFast := smoothToT(smooth, colorScale)
	wave := math.Sqrt(math.Abs(math.Cos(math.Pi * tFast)))
	gain := dualFreqMinGain + (1.0-dualFreqMinGain)*wave

	return oklabToRGBGamut(oklab{L: slow.L * gain, a: slow.a * gain, b: slow.b * gain})
}

func ansi16DimPartner(c color.Color) color.Color {
	switch c {
	case color.White, color.Silver:
		return color.Gray
	case color.Yellow:
		return color.Olive
	case color.Lime:
		return color.Green
	case color.Aqua:
		return color.Teal
	case color.Blue:
		return color.Navy
	case color.Fuchsia:
		return color.Purple
	case color.Red:
		return color.Maroon
	default:
		return color.Black
	}
}

func (p Palette) dualFreq16(smooth float32, x, y int, lo, hi, colorScale float64, dither bool, scheme ColorScheme) color.Color {
	n := len(p.ramp16)
	if n == 0 {
		return color.Default
	}
	tSlow := normLogEscape(smooth, lo, hi)
	invert := p.reversed
	if p.monotonic && scheme != SchemeLight {
		invert = !invert
	}
	if invert {
		tSlow = 1.0 - tSlow
	}
	if tSlow >= 1.0 {
		tSlow = math.Nextafter(1.0, 0.0)
	}
	sampleT := tSlow
	if p.symmetricStops {
		sampleT = tSlow * 0.5
	}
	span := float64(n)
	if dither && n > 1 && !p.symmetricStops {
		span = float64(n - 1)
	}
	pos := sampleT * span
	i := int(math.Floor(pos))
	if dither && (pos-float64(i)) >= BayerThreshold(x, y) {
		i++
	}
	base := p.ramp16[min(max(i, 0), n-1)]

	tFast := smoothToT(smooth, colorScale)
	wave := math.Sqrt(math.Abs(math.Cos(math.Pi * tFast)))
	if dither {
		if wave < BayerThreshold(x+4, y+4) {
			return ansi16DimPartner(base)
		}
		return base
	}
	if wave < 0.5 {
		return ansi16DimPartner(base)
	}
	return base
}

// ColorForSmoothDualFreq maps a smooth escape value using Rogowitz & Treinish
// frequency separation: the frame's slow monotonic [lo, hi] range drives
// hue/chroma from p (optionally quantized and Bayer-dithered when p is discrete
// or dither is true), while a fast cyclic arch (controlled by colorScale)
// drives lightness (in Oklab for 256/truecolor, or bright/dim ANSI pairs in 16-color).
func (p Palette) ColorForSmoothDualFreq(smooth float32, x, y int, lo, hi, colorScale float64, dither bool, mode ColorMode, scheme ColorScheme) color.Color {
	if smooth < 0 {
		return p.InteriorColor(mode, scheme)
	}
	if mode == Mode16 {
		return p.dualFreq16(smooth, x, y, lo, hi, colorScale, dither, scheme)
	}
	r, g, b := p.dualFreqRGB(smooth, x, y, lo, hi, colorScale, dither, scheme)
	if mode == Mode256 {
		return NearestXTerm256(uint8(r), uint8(g), uint8(b))
	}
	return color.NewRGBColor(r, g, b)
}

// ColorForSmoothDualFreqQuincunx blends a pixel's center sample (weight 4/8)
// with its 4 shared corner samples (weight 1/8 each) using dual-frequency
// Oklab shading on truecolor terminals.
func (p Palette) ColorForSmoothDualFreqQuincunx(center float32, corners [4]float32, x, y int, lo, hi, colorScale float64, dither bool, bg RGB, scheme ColorScheme) color.Color {
	return quincunxBlend(center, 1.0, corners, [4]float64{1, 1, 1, 1}, p.InteriorColor(ModeTrueColor, scheme), bg, false, func(v float32, _ float64) (int32, int32, int32) {
		return p.dualFreqRGB(v, x, y, lo, hi, colorScale, dither, scheme)
	})
}
