// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

import "math"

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

func oklabToRGB(c oklab) (int32, int32, int32) {
	l_ := c.L + 0.3963377774*c.a + 0.2158037573*c.b
	m_ := c.L - 0.1055613458*c.a - 0.0638541728*c.b
	s_ := c.L - 0.0894841775*c.a - 1.2914855480*c.b

	l := l_ * l_ * l_
	m := m_ * m_ * m_
	s := s_ * s_ * s_

	lr := +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	lg := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	lb := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s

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
