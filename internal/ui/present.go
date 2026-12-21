// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func shadedPixelColor(val, distPx float32, state fractal.PixelState, pal palette.Palette, mode palette.ColorMode, colorScale float64, bg palette.RGB) color.Color {
	if state == fractal.PixelEmpty || val < 0 {
		return color.Black
	}
	return pal.ColorForSmoothShaded(val, palette.EdgeShade(distPx), mode, colorScale, bg)
}

// bufferPixelColor colors subpixel i of buf, preferring supersampled values on
// truecolor terminals.
func bufferPixelColor(buf *fractal.FrameBuffer, i int, pal palette.Palette, overlay OverlayState, scale float64) color.Color {
	if overlay.ColorMode == palette.ModeTrueColor && buf.HasSS[i] {
		var shades [4]float64
		for k, d := range buf.SSDists[i] {
			shades[k] = palette.EdgeShade(d)
		}
		return pal.ColorForSmoothSS(buf.SSVals[i], shades, scale, overlay.Background)
	}
	return shadedPixelColor(buf.Vals[i], buf.Dists[i], buf.States[i], pal, overlay.ColorMode, scale, overlay.Background)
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
	userScale := overlay.ColorScale
	if overlay.AutoColorScale > 0 {
		userScale *= overlay.AutoColorScale
	}
	effScale := palette.EffectiveColorScale(buf.VP.SpanX, buf.VP.SpanY, userScale)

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
	if overlay.ShowBookmarks {
		drawBookmarksOverlay(s, overlay.BookmarkIdx)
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
		s.Put(x0, y0, string(tcell.RunePlus), st)
		return
	}
	for x := x0 + 1; x < x1; x++ {
		s.Put(x, y0, string(tcell.RuneHLine), st)
		s.Put(x, y1, string(tcell.RuneHLine), st)
	}
	for y := y0 + 1; y < y1; y++ {
		s.Put(x0, y, string(tcell.RuneVLine), st)
		s.Put(x1, y, string(tcell.RuneVLine), st)
	}
	s.Put(x0, y0, string(tcell.RuneULCorner), st)
	s.Put(x1, y0, string(tcell.RuneURCorner), st)
	s.Put(x0, y1, string(tcell.RuneLLCorner), st)
	s.Put(x1, y1, string(tcell.RuneLRCorner), st)
}

func drawStatusPill(s tcell.Screen, msg string) {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return
	}
	st := tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true)
	putClipped(s, 0, sh-1, sw, " "+msg+" ", st)
}

func drawBox(s tcell.Screen, x0, y0, w, h int, borderStyle, fillStyle tcell.Style) {
	for row := range h {
		y := y0 + row
		for col := range w {
			x := x0 + col
			ch := " "
			st := fillStyle
			switch {
			case row == 0 && col == 0:
				ch, st = string(tcell.RuneULCorner), borderStyle
			case row == 0 && col == w-1:
				ch, st = string(tcell.RuneURCorner), borderStyle
			case row == h-1 && col == 0:
				ch, st = string(tcell.RuneLLCorner), borderStyle
			case row == h-1 && col == w-1:
				ch, st = string(tcell.RuneLRCorner), borderStyle
			case row == 0 || row == h-1:
				ch, st = string(tcell.RuneHLine), borderStyle
			case col == 0 || col == w-1:
				ch, st = string(tcell.RuneVLine), borderStyle
			}
			s.Put(x, y, ch, st)
		}
	}
}

func putClipped(s tcell.Screen, x, y, maxX int, text string, st tcell.Style) {
	col := x
	for text != "" && col < maxX {
		var width int
		text, width = s.Put(col, y, text, st)
		if width <= 0 {
			break
		}
		col += width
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
	{key: "Iterations", desc: "i / I (2x / half; auto on reset)"},
	{key: "Char aspect", desc: "[ / ] (tweak cell W:H ratio)"},
	{key: "Bookmarks", desc: "b (menu)  0-9 (jump; 0=overview)"},
	{key: "Coords HUD", desc: "Space (toggle coords & zoom bar)"},
	{key: "---", desc: ""},
	{key: "Left click", desc: "Center & zoom in (2x)"},
	{key: "Right click", desc: "Zoom out at cursor (2x)"},
	{key: "Left drag", desc: "Pan smoothly"},
	{key: "Box zoom", desc: "Right drag or Alt/Ctrl+Left drag"},
	{key: "Wheel", desc: "Zoom at cursor"},
	{key: "---", desc: ""},
	{key: "Help", desc: "? / h (toggle)"},
	{key: "Quit", desc: "q / Ctrl+C / Esc"},
}

func drawHelpOverlay(s tcell.Screen) {
	sw, sh := s.Size()
	if sw < 20 || sh < 8 {
		return
	}

	const (
		title  = " fractty Help "
		footer = "Press ?, h, Esc, or Backspace to close"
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

	drawBox(s, x0, y0, w, h, borderStyle, descStyle)

	// Centered title on top border.
	titleRunes := []rune(title)
	if len(titleRunes) < w-2 {
		tx := x0 + (w-len(titleRunes))/2
		putClipped(s, tx, y0, x0+w-1, title, titleStyle)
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
				s.Put(x0+2+col, y, string(tcell.RuneHLine), sepStyle)
			}
			continue
		}
		putClipped(s, x0+2, y, x0+w-1, entry.key, keyStyle)
		putClipped(s, x0+16, y, x0+w-1, entry.desc, descStyle)
	}

	// Centered footer above bottom border.
	footerY := y0 + h - 2
	if footerY > y0 {
		footerRunes := []rune(footer)
		fx := max(x0+(w-len(footerRunes))/2, x0+1)
		putClipped(s, fx, footerY, x0+w-1, footer, footerStyle)
	}
}

func drawBookmarksOverlay(s tcell.Screen, selectedIdx int) {
	sw, sh := s.Size()
	if sw < 24 || sh < 7 {
		return
	}

	const (
		title = " Bookmarks "
		boxW  = 46
	)
	bookmarks := config.BuiltinBookmarks
	footer := fmt.Sprintf("↑/↓ Enter: go  0-%d: jump  b/Esc: close", min(len(bookmarks)-1, 9))
	boxH := len(bookmarks) + 4 // top border + entries + footer + bottom border

	x0 := 1
	if sw < boxW+2 {
		x0 = 0
	}
	y0 := 1
	if sh < boxH+2 {
		y0 = 0
	}
	w := min(sw-x0, boxW)
	h := min(sh-y0, boxH)
	if w < 16 || h < 5 {
		return
	}

	bgColor := color.Black
	selBg := color.Yellow
	borderStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Aqua)
	titleStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	numStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow)
	nameStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.White).Bold(true)
	descStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Silver)
	selNumStyle := tcell.StyleDefault.Background(selBg).Foreground(color.Black).Bold(true)
	selNameStyle := tcell.StyleDefault.Background(selBg).Foreground(color.Black).Bold(true)
	selDescStyle := tcell.StyleDefault.Background(selBg).Foreground(color.Black)
	footerStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Silver)

	drawBox(s, x0, y0, w, h, borderStyle, descStyle)

	if len([]rune(title)) < w-2 {
		putClipped(s, x0+2, y0, x0+w-1, title, titleStyle)
	}

	for i, bm := range bookmarks {
		y := y0 + 1 + i
		if y >= y0+h-2 {
			break
		}
		selected := i == selectedIdx
		ns, nms, ds := numStyle, nameStyle, descStyle
		prefix := "  "
		if selected {
			ns, nms, ds = selNumStyle, selNameStyle, selDescStyle
			prefix = "▸ "
			for col := x0 + 1; col < x0+w-1; col++ {
				s.Put(col, y, " ", ds)
			}
		}
		putClipped(s, x0+1, y, x0+w-1, fmt.Sprintf("%s%d ", prefix, i), ns)
		putClipped(s, x0+5, y, x0+w-1, fmt.Sprintf("%-13s", bm.Name), nms)
		putClipped(s, x0+19, y, x0+w-1, bm.Desc, ds)
	}

	footerY := y0 + h - 2
	if footerY > y0 {
		putClipped(s, x0+2, footerY, x0+w-1, footer, footerStyle)
	}
}
