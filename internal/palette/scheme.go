// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package palette

// ColorScheme describes whether a terminal uses a dark or light color scheme.
// The values mirror tcell's ColorScheme enum (ColorSchemeUnknown,
// ColorSchemeDark, ColorSchemeLight) so fractty can wire directly into
// tcell.ColorSchemer and tcell.EventColorScheme once available.
type ColorScheme uint8

const (
	SchemeUnknown ColorScheme = iota
	SchemeDark
	SchemeLight
)

// String returns a human-readable name for the color scheme.
func (cs ColorScheme) String() string {
	switch cs {
	case SchemeDark:
		return "dark"
	case SchemeLight:
		return "light"
	default:
		return "unknown"
	}
}

// Luminance returns the ITU-R BT.709 relative luminance of c in [0, 1].
func (c RGB) Luminance() float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255.0
}

// SchemeFromRGB classifies a terminal background color as dark or light.
func SchemeFromRGB(bg RGB) ColorScheme {
	if bg.Luminance() >= 0.5 {
		return SchemeLight
	}
	return SchemeDark
}
