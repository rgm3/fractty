// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/palette"
)

type overlayTheme struct {
	selection tcell.Style
	pill      tcell.Style
	border    tcell.Style
	title     tcell.Style
	key       tcell.Style
	desc      tcell.Style
	sep       tcell.Style
	footer    tcell.Style
	itemKey   tcell.Style
	itemLabel tcell.Style
	itemDesc  tcell.Style
	selKey    tcell.Style
	selLabel  tcell.Style
	selDesc   tcell.Style
	scroll    tcell.Style
}

var defaultOverlayTheme = overlayTheme{
	selection: tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true),
	pill:      tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true),
	border:    tcell.StyleDefault.Background(color.Black).Foreground(color.Aqua),
	title:     tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true),
	key:       tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true),
	desc:      tcell.StyleDefault.Background(color.Black).Foreground(color.White),
	sep:       tcell.StyleDefault.Background(color.Black).Foreground(color.Teal),
	footer:    tcell.StyleDefault.Background(color.Black).Foreground(color.Silver),
	itemKey:   tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow),
	itemLabel: tcell.StyleDefault.Background(color.Black).Foreground(color.White).Bold(true),
	itemDesc:  tcell.StyleDefault.Background(color.Black).Foreground(color.Silver),
	selKey:    tcell.StyleDefault.Background(color.Yellow).Foreground(color.Black).Bold(true),
	selLabel:  tcell.StyleDefault.Background(color.Yellow).Foreground(color.Black).Bold(true),
	selDesc:   tcell.StyleDefault.Background(color.Yellow).Foreground(color.Black),
	scroll:    tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true),
}

func drawOverlays(s tcell.Screen, chrome ChromeState, wideRamp int, includeSelection bool) {
	if includeSelection && chrome.Selection.Active {
		drawSelectionBox(s, chrome.Selection, wideRamp)
	}
	if chrome.Status != "" {
		drawStatusPill(s, chrome.Status, wideRamp)
	} else if chrome.HUD != "" {
		drawStatusPill(s, chrome.HUD, wideRamp)
	}
	switch chrome.Overlay {
	case OverlayBookmarks:
		drawBookmarksOverlay(s, chrome.BookmarkIdx, wideRamp)
	case OverlayHelp:
		drawHelpOverlay(s, wideRamp)
	}
}

// PresentOverlays draws fixed-position UI overlays (status/HUD, bookmarks, help)
// directly onto the existing screen buffer and flushes them immediately without
// re-evaluating the underlying fractal framebuffer.
func PresentOverlays(s tcell.Screen, overlay OverlayState) {
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	drawOverlays(s, overlay.ChromeState, overlay.ShadingState.wideRamp(), false)
	s.Show()
}

// clearWideEdges unlocks and blanks every column of any wide (cellWidth > 1)
// glyph cell touched by the left edge x0 or right edge x1 across rows y0..y1
// so terminals never paint a wide emoji over a border or leave stray half-cells.
func clearWideEdges(s tcell.Screen, x0, x1, y0, y1, sw, cellWidth int) {
	if cellWidth <= 1 || sw <= 0 {
		return
	}
	blank := tcell.StyleDefault
	for _, edge := range []int{x0, x1} {
		start := max((edge/cellWidth)*cellWidth, 0)
		end := min(start+cellWidth-1, sw-1)
		s.LockRegion(start, y0, end-start+1, y1-y0+1, false)
		for x := start; x <= end; x++ {
			for y := y0; y <= y1; y++ {
				s.Put(x, y, " ", blank)
			}
		}
	}
}

// textCellWidth returns the terminal column width of text, summing the display
// width of each UAX #29 grapheme cluster.
func textCellWidth(text string) int {
	if text == "" {
		return 0
	}
	glyphs, _ := palette.SplitRamp(text)
	total := 0
	for _, g := range glyphs {
		total += palette.GlyphWidth(g)
	}
	return total
}

func putClipped(s tcell.Screen, x, y, maxX int, text string, st tcell.Style) {
	if text == "" || x >= maxX {
		return
	}
	glyphs, _ := palette.SplitRamp(text)
	col := x
	for _, g := range glyphs {
		gw := palette.GlyphWidth(g)
		if col+gw > maxX {
			break
		}
		_, putW := s.Put(col, y, g, st)
		if putW <= 0 {
			break
		}
		if putW < gw {
			for dx := putW; dx < gw && col+dx < maxX; dx++ {
				s.Put(col+dx, y, " ", st)
				s.LockRegion(col+dx, y, 1, 1, true)
			}
		}
		col += max(putW, gw)
	}
}

func drawBox(s tcell.Screen, x0, y0, w, h int, borderStyle, fillStyle tcell.Style) {
	s.LockRegion(x0, y0, w, h, false)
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

func drawSelectionBox(s tcell.Screen, sel SelectionBox, cellWidth int) {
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

	clearWideEdges(s, x0, x1, y0, y1, sw, cellWidth)
	s.LockRegion(x0, y0, x1-x0+1, 1, false)
	s.LockRegion(x0, y1, x1-x0+1, 1, false)
	st := defaultOverlayTheme.selection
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

func drawStatusPill(s tcell.Screen, msg string, cellWidth int) {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return
	}
	pill := " " + msg + " "
	pillW := textCellWidth(pill)
	endX := min(max(pillW-1, 0), sw-1)
	s.LockRegion(0, sh-1, endX+1, 1, false)
	clearWideEdges(s, 0, endX, sh-1, sh-1, sw, cellWidth)
	putClipped(s, 0, sh-1, sw, pill, defaultOverlayTheme.pill)
}

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "Pan", desc: "Arrows (Shift: faster)"},
	{key: "Zoom in/out", desc: "+ / -"},
	{key: "Palette", desc: "c / C (cycle)  , / . (density)"},
	{key: "Dither", desc: "d / D (none / bayer / mix on ramps)"},
	{key: "Glyphs", desc: "g / G (half / quad / braille / ascii*)"},
	{key: "Color mode", desc: "m / M (mono / 16 / 256 / truecolor)"},
	{key: "Invert", desc: "i / I (flip interior or cell polarity)"},
	{key: "Iterations", desc: "n / N (2x / half; auto on reset)"},
	{key: "Char aspect", desc: "[ / ] (tweak cell W:H ratio)"},
	{key: "Bookmarks", desc: "b (menu)  0-9 (jump; 0=overview)"},
	{key: "Coords HUD", desc: "Space (toggle coords & zoom bar)"},
	{key: "---", desc: ""},
	{key: "Left click", desc: "Center & zoom in (2x)"},
	{key: "Right click", desc: "Zoom out at cursor (2x)"},
	{key: "Left drag", desc: "Pan smoothly"},
	{key: "Box zoom", desc: "Right drag or Alt/Ctrl+Left drag"},
	{key: "Wheel", desc: "Zoom (Alt: density, Alt+mid: auto)"},
	{key: "---", desc: ""},
	{key: "Help", desc: "? / h (toggle)"},
	{key: "Quit", desc: "q / Ctrl+C / Esc"},
}

func drawHelpOverlay(s tcell.Screen, cellWidth int) {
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

	theme := defaultOverlayTheme
	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, theme.border, theme.desc)

	// Centered title on top border.
	if tw := textCellWidth(title); tw < w-2 {
		tx := x0 + (w-tw)/2
		putClipped(s, tx, y0, x0+w-1, title, theme.title)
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
				s.Put(x0+2+col, y, string(tcell.RuneHLine), theme.sep)
			}
			continue
		}
		putClipped(s, x0+2, y, x0+w-1, entry.key, theme.key)
		putClipped(s, x0+16, y, x0+w-1, entry.desc, theme.desc)
	}

	// Centered footer above bottom border.
	footerY := y0 + h - 2
	if footerY > y0 {
		fx := max(x0+(w-textCellWidth(footer))/2, x0+1)
		putClipped(s, fx, footerY, x0+w-1, footer, theme.footer)
	}
}

type listModalItem struct {
	Key   string
	Label string
	Desc  string
}

type listModalSpec struct {
	Title       string
	Footer      string
	Items       []listModalItem
	SelectedIdx int
	BoxW        int
	LabelWidth  int
}

func drawListModal(s tcell.Screen, spec listModalSpec, cellWidth int) {
	sw, sh := s.Size()
	if sw < 24 || sh < 7 {
		return
	}

	boxW := spec.BoxW
	if boxW <= 0 {
		boxW = 46
	}
	boxH := len(spec.Items) + 4 // top border + entries + footer + bottom border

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

	theme := defaultOverlayTheme
	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, theme.border, theme.itemDesc)

	if spec.Title != "" && textCellWidth(spec.Title) < w-2 {
		putClipped(s, x0+2, y0, x0+w-1, spec.Title, theme.title)
	}

	n := len(spec.Items)
	visible := h - 3 // rows between top border (y0) and footer (y0+h-2)
	if n > 0 && visible > 0 {
		sel := min(max(spec.SelectedIdx, 0), n-1)
		start := 0
		if n > visible {
			start = sel - visible/2
			if start < 0 {
				start = 0
			}
			if start+visible > n {
				start = n - visible
			}
		}
		end := min(start+visible, n)

		maxKeyW := 0
		labelW := spec.LabelWidth
		for _, item := range spec.Items {
			if kw := textCellWidth(item.Key); kw > maxKeyW {
				maxKeyW = kw
			}
			if spec.LabelWidth <= 0 {
				if lw := textCellWidth(item.Label); lw > labelW {
					labelW = lw
				}
			}
		}
		labelX := x0 + 3 // "▸ " (2 cells) after left border
		if maxKeyW > 0 {
			labelX += maxKeyW + 1 // key + trailing space
		}
		descX := labelX + labelW + 1

		for rowIdx, i := 0, start; i < end; rowIdx, i = rowIdx+1, i+1 {
			item := spec.Items[i]
			y := y0 + 1 + rowIdx
			selected := i == sel
			ks, ls, ds := theme.itemKey, theme.itemLabel, theme.itemDesc
			prefix := "  "
			if selected {
				ks, ls, ds = theme.selKey, theme.selLabel, theme.selDesc
				prefix = "▸ "
				for col := x0 + 1; col < x0+w-1; col++ {
					s.Put(col, y, " ", ds)
				}
			}
			if maxKeyW > 0 {
				putClipped(s, x0+1, y, x0+w-1, fmt.Sprintf("%s%-*s ", prefix, maxKeyW, item.Key), ks)
			} else {
				putClipped(s, x0+1, y, x0+w-1, prefix, ks)
			}
			if item.Label != "" {
				labelMaxX := x0 + w - 1
				if item.Desc != "" && descX-1 < labelMaxX {
					labelMaxX = descX - 1
				}
				putClipped(s, labelX, y, labelMaxX, item.Label, ls)
			}
			if item.Desc != "" && descX < x0+w-1 {
				putClipped(s, descX, y, x0+w-1, item.Desc, ds)
			}
		}

		if start > 0 {
			s.Put(x0+w-1, y0+1, "▲", theme.scroll)
		}
		if end < n {
			s.Put(x0+w-1, y0+visible, "▼", theme.scroll)
		}
	}

	footerY := y0 + h - 2
	if footerY > y0 && spec.Footer != "" {
		putClipped(s, x0+2, footerY, x0+w-1, spec.Footer, theme.footer)
	}
}

func drawBookmarksOverlay(s tcell.Screen, selectedIdx int, cellWidth int) {
	bookmarks := config.BuiltinBookmarks
	items := make([]listModalItem, len(bookmarks))
	for i, bm := range bookmarks {
		items[i] = listModalItem{
			Key:   fmt.Sprintf("%d", i),
			Label: bm.Name,
			Desc:  bm.Desc,
		}
	}
	footer := fmt.Sprintf("↑/↓ Enter: go  0-%d: jump  b/Esc: close", max(min(len(bookmarks)-1, 9), 0))
	drawListModal(s, listModalSpec{
		Title:       " Bookmarks ",
		Footer:      footer,
		Items:       items,
		SelectedIdx: selectedIdx,
		BoxW:        52,
		LabelWidth:  13,
	}, cellWidth)
}
