// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func pixelColor(val float32, state fractal.PixelState, pal palette.Palette, mode palette.ColorMode, colorScale float64) color.Color {
	return shadedPixelColor(val, 0, false, state, pal, mode, colorScale)
}

// edgeShade returns the distance-estimator brightness for a pixel, or 1 when
// edge shading is disabled.
func edgeShade(distPx float32, enabled bool) float64 {
	if !enabled {
		return 1
	}
	return palette.EdgeShade(distPx)
}

func shadedPixelColor(val, distPx float32, shading bool, state fractal.PixelState, pal palette.Palette, mode palette.ColorMode, colorScale float64) color.Color {
	if state == fractal.PixelEmpty || val < 0 {
		return color.Black
	}
	return pal.ColorForSmoothShaded(val, edgeShade(distPx, shading), mode, colorScale)
}

// bufferPixelColor colors subpixel i of buf, preferring supersampled values on
// truecolor terminals.
func bufferPixelColor(buf *fractal.FrameBuffer, i int, pal palette.Palette, overlay OverlayState, scale float64) color.Color {
	shading := overlay.EdgeShading
	if overlay.ColorMode == palette.ModeTrueColor && buf.HasSS[i] {
		var shades [4]float64
		for k, d := range buf.SSDists[i] {
			shades[k] = edgeShade(d, shading)
		}
		return pal.ColorForSmoothSSShaded(buf.SSVals[i], shades, scale)
	}
	return shadedPixelColor(buf.Vals[i], buf.Dists[i], shading, buf.States[i], pal, overlay.ColorMode, scale)
}

// PresentBuffer renders buf and any active UI overlays onto s using tcell/v3 Put APIs.
func PresentBuffer(s tcell.Screen, buf *fractal.FrameBuffer, overlay OverlayState) {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return
	}
	sw, sh := s.Size()
	cols := min(sw, buf.W)
	rows := min(sh, buf.H/2)

	const lowerHalfBlock = "▄" // U+2584 Lower half block
	st := tcell.StyleDefault
	pal := palette.At(overlay.PaletteIdx)
	effScale := palette.EffectiveColorScale(buf.VP.SpanX, buf.VP.SpanY, overlay.ColorScale)

	for row := range rows {
		topRow := (row * 2) * buf.W
		botRow := (row*2 + 1) * buf.W
		for x := range cols {
			bg := bufferPixelColor(buf, topRow+x, pal, overlay, effScale)
			fg := bufferPixelColor(buf, botRow+x, pal, overlay, effScale)
			s.Put(x, row, lowerHalfBlock, st.Background(bg).Foreground(fg))
		}
	}

	if overlay.Selection.Active {
		drawSelectionBox(s, overlay.Selection)
	}
	if overlay.Status != "" {
		drawStatusPill(s, overlay.Status)
	} else if overlay.HUD != "" {
		drawStatusPill(s, overlay.HUD)
	}
	if overlay.ShowHelp {
		drawHelpOverlay(s)
	}
	s.Show()
}

func drawSelectionBox(s tcell.Screen, sel SelectionBox) {
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	x0, x1 := sel.X0, sel.X1
	y0, y1 := sel.Y0, sel.Y1
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	x0 = max(x0, 0)
	y0 = max(y0, 0)
	x1 = min(x1, sw-1)
	y1 = min(y1, sh-1)
	if x0 > x1 || y0 > y1 {
		return
	}

	st := tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true)
	if x0 == x1 && y0 == y1 {
		s.Put(x0, y0, "┼", st)
		return
	}
	for x := x0 + 1; x < x1; x++ {
		s.Put(x, y0, "─", st)
		s.Put(x, y1, "─", st)
	}
	for y := y0 + 1; y < y1; y++ {
		s.Put(x0, y, "│", st)
		s.Put(x1, y, "│", st)
	}
	s.Put(x0, y0, "┌", st)
	s.Put(x1, y0, "┐", st)
	s.Put(x0, y1, "└", st)
	s.Put(x1, y1, "┘", st)
}

func drawStatusPill(s tcell.Screen, msg string) {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return
	}
	st := tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true)
	y := sh - 1
	text := " " + msg + " "
	col := 0
	for _, r := range text {
		if col >= sw {
			break
		}
		s.Put(col, y, string(r), st)
		col++
	}
}

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "Pan", desc: "Arrows (Shift: faster)"},
	{key: "Zoom in/out", desc: "+ / -"},
	{key: "Palette", desc: "c / C (cycle)  , / . (density)"},
	{key: "Edge shading", desc: "e (toggle filament shading)"},
	{key: "Iterations", desc: "i / I (2x / half; auto on reset)"},
	{key: "Char aspect", desc: "[ / ] (tweak cell W:H ratio)"},
	{key: "Coords HUD", desc: "h (toggle coords & zoom bar)"},
	{key: "Reset view", desc: "r"},
	{key: "---", desc: ""},
	{key: "Left click", desc: "Center & zoom in (2x)"},
	{key: "Right click", desc: "Zoom out at cursor (2x)"},
	{key: "Left drag", desc: "Pan smoothly"},
	{key: "Box zoom", desc: "Right drag or Alt/Ctrl+Left drag"},
	{key: "Wheel", desc: "Zoom at cursor"},
	{key: "---", desc: ""},
	{key: "Help", desc: "? (toggle)"},
	{key: "Quit", desc: "q / Ctrl+C / Esc"},
}

func drawHelpOverlay(s tcell.Screen) {
	sw, sh := s.Size()
	if sw < 20 || sh < 8 {
		return
	}

	const (
		title  = " fractty Help "
		footer = "Press ?, Esc, or Backspace to close"
		boxW   = 54
	)
	boxH := len(helpEntries) + 4 // top border + entries + blank/footer + bottom border

	w := min(sw, boxW)
	h := min(sh, boxH)

	x0 := (sw - w) / 2
	y0 := (sh - h) / 2

	bgColor := color.Black
	borderStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Aqua)
	titleStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	keyStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	descStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.White)
	sepStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Teal)
	footerStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Silver)

	putText := func(x, y int, text string, st tcell.Style) {
		if y < y0 || y >= y0+h {
			return
		}
		col := x
		for _, r := range text {
			if col >= x0+w-1 {
				break
			}
			if col > x0 {
				s.Put(col, y, string(r), st)
			}
			col++
		}
	}

	// Fill background and borders.
	for row := range h {
		y := y0 + row
		for col := range w {
			x := x0 + col
			ch := " "
			st := descStyle
			switch {
			case row == 0 && col == 0:
				ch, st = "┌", borderStyle
			case row == 0 && col == w-1:
				ch, st = "┐", borderStyle
			case row == h-1 && col == 0:
				ch, st = "└", borderStyle
			case row == h-1 && col == w-1:
				ch, st = "┘", borderStyle
			case row == 0 || row == h-1:
				ch, st = "─", borderStyle
			case col == 0 || col == w-1:
				ch, st = "│", borderStyle
			}
			s.Put(x, y, ch, st)
		}
	}

	// Centered title on top border.
	titleRunes := []rune(title)
	if len(titleRunes) < w-2 {
		tx := x0 + (w-len(titleRunes))/2
		for i, r := range titleRunes {
			s.Put(tx+i, y0, string(r), titleStyle)
		}
	}

	// Entries.
	innerW := w - 4
	for i, entry := range helpEntries {
		y := y0 + 1 + i
		if y >= y0+h-2 {
			break
		}
		if entry.key == "---" {
			for col := range innerW {
				s.Put(x0+2+col, y, "─", sepStyle)
			}
			continue
		}
		putText(x0+2, y, entry.key, keyStyle)
		putText(x0+16, y, entry.desc, descStyle)
	}

	// Centered footer above bottom border.
	footerY := y0 + h - 2
	if footerY > y0 {
		footerRunes := []rune(footer)
		fx := max(x0+(w-len(footerRunes))/2, x0+1)
		putText(fx, footerY, footer, footerStyle)
	}
}
