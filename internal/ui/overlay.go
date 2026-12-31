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

// overlayThemeForMode derives an overlayTheme for the active color mode and
// terminal color scheme.
func overlayThemeForMode(mode palette.ColorMode, scheme palette.ColorScheme) overlayTheme {
	if mode == palette.ModeMono {
		base := tcell.StyleDefault
		bold := tcell.StyleDefault.Bold(true)
		dim := tcell.StyleDefault.Dim(true)
		rev := tcell.StyleDefault.Reverse(true)
		revBold := tcell.StyleDefault.Reverse(true).Bold(true)
		return overlayTheme{
			pill:      revBold,
			border:    base,
			title:     bold,
			key:       bold,
			desc:      base,
			sep:       dim,
			footer:    dim,
			itemKey:   bold,
			itemLabel: bold,
			itemDesc:  base,
			selKey:    revBold,
			selLabel:  revBold,
			selDesc:   rev,
			scroll:    bold,
		}
	}
	if scheme == palette.SchemeLight {
		return lightOverlayThemeForMode(mode)
	}
	t := defaultOverlayTheme
	switch mode {
	case palette.ModeTrueColor:
		t.footer = tcell.StyleDefault.Background(color.Black).Foreground(color.NewRGBColor(128, 128, 128))
	case palette.Mode256:
		t.footer = tcell.StyleDefault.Background(color.Black).Foreground(color.PaletteColor(244))
	}
	return t
}

// lightOverlayThemeForMode builds a high-contrast overlay theme tuned for
// light terminal backgrounds (e.g. Solarized Light). It uses color.Default as
// the surface so overlays blend naturally with the user's light background and
// replaces low-contrast yellow text with deep amber, teal, and navy accents.
func lightOverlayThemeForMode(mode palette.ColorMode) overlayTheme {
	bg := color.Default
	var (
		fgText   color.Color
		fgMuted  color.Color
		fgAccent color.Color
		fgBorder color.Color
		fgTitle  color.Color
		selBG    color.Color
		selFG    color.Color
	)
	switch mode {
	case palette.ModeTrueColor:
		fgText = color.NewRGBColor(32, 42, 48)     // charcoal slate
		fgMuted = color.NewRGBColor(88, 110, 117)  // Solarized base01
		fgAccent = color.NewRGBColor(135, 95, 0)   // deep amber (high contrast vs yellow)
		fgBorder = color.NewRGBColor(42, 116, 130) // deep teal
		fgTitle = color.NewRGBColor(0, 72, 120)    // deep navy blue
		selBG = color.NewRGBColor(0, 72, 120)      // deep navy selection bar
		selFG = color.NewRGBColor(250, 248, 240)   // warm white on selection
	case palette.Mode256:
		fgText = color.PaletteColor(235)
		fgMuted = color.PaletteColor(242)
		fgAccent = color.PaletteColor(94)
		fgBorder = color.PaletteColor(30)
		fgTitle = color.PaletteColor(24)
		selBG = color.PaletteColor(24)
		selFG = color.PaletteColor(231)
	default:
		// In 16-color light themes (e.g. Solarized Light), ANSI black (slot 0)
		// can be remapped to a light background tone; color.Default (SGR 39)
		// always uses the terminal's actual foreground ink.
		fgText = color.Default
		fgMuted = color.Gray
		fgAccent = color.Olive
		fgBorder = color.Teal
		fgTitle = color.Navy
		selBG = color.Default
		selFG = color.Default
	}
	pill := tcell.StyleDefault.Background(selBG).Foreground(selFG).Bold(true)
	selKey := tcell.StyleDefault.Background(selBG).Foreground(selFG).Bold(true)
	selLabel := tcell.StyleDefault.Background(selBG).Foreground(selFG).Bold(true)
	selDesc := tcell.StyleDefault.Background(selBG).Foreground(selFG)
	if mode == palette.Mode16 {
		// In 16-color light themes (e.g. Solarized Light), ANSI color slots
		// can remap navy/white to low-contrast pairs; reverse video uses the
		// terminal's own fg/bg pair for guaranteed legibility.
		pill = tcell.StyleDefault.Reverse(true).Bold(true)
		selKey = tcell.StyleDefault.Reverse(true).Bold(true)
		selLabel = tcell.StyleDefault.Reverse(true).Bold(true)
		selDesc = tcell.StyleDefault.Reverse(true)
	}
	return overlayTheme{
		pill:      pill,
		border:    tcell.StyleDefault.Background(bg).Foreground(fgBorder),
		title:     tcell.StyleDefault.Background(bg).Foreground(fgTitle).Bold(true),
		key:       tcell.StyleDefault.Background(bg).Foreground(fgAccent).Bold(true),
		desc:      tcell.StyleDefault.Background(bg).Foreground(fgText),
		sep:       tcell.StyleDefault.Background(bg).Foreground(fgBorder),
		footer:    tcell.StyleDefault.Background(bg).Foreground(fgMuted),
		itemKey:   tcell.StyleDefault.Background(bg).Foreground(fgAccent).Bold(true),
		itemLabel: tcell.StyleDefault.Background(bg).Foreground(fgText).Bold(true),
		itemDesc:  tcell.StyleDefault.Background(bg).Foreground(fgMuted),
		selKey:    selKey,
		selLabel:  selLabel,
		selDesc:   selDesc,
		scroll:    tcell.StyleDefault.Background(bg).Foreground(fgTitle).Bold(true),
	}
}

const (
	minCompactOverlayW = 10
	minCompactOverlayH = 3
	minFramedOverlayW  = 24
	minFramedOverlayH  = 7
	narrowStatusWidth  = 24
)

func isCompactOverlay(sw, sh int) bool {
	return sw < minFramedOverlayW || sh < minFramedOverlayH
}

var brailleSpinnerFrames = [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func formatActivityLabel(phase ActivityPhase, frame int) string {
	label := phase.Label()
	if label == "" {
		return ""
	}
	idx := frame % len(brailleSpinnerFrames)
	if idx < 0 {
		idx += len(brailleSpinnerFrames)
	}
	return label + " " + brailleSpinnerFrames[idx]
}

func drawOverlays(s tcell.Screen, overlay OverlayState, wideRamp int, includeSelection bool) {
	chrome := overlay.ChromeState
	theme := overlayThemeForMode(overlay.ColorMode, overlay.ColorScheme)
	if includeSelection && chrome.Selection.Active {
		drawSelectionBox(s, chrome.Selection, wideRamp, overlay.ColorMode, overlay.Background)
	}
	if includeSelection && chrome.Rotating {
		drawPivotCrosshair(s, wideRamp, overlay.ColorMode, overlay.Background)
	}
	leftEndX := -1
	if chrome.Status != "" {
		leftEndX = drawStatusPill(s, chrome.Status, wideRamp, theme)
	} else if chrome.HUD != "" {
		leftEndX = drawStatusPill(s, chrome.HUD, wideRamp, theme)
	}
	if chrome.Activity != ActivityIdle {
		drawActivityPill(s, formatActivityLabel(chrome.Activity, chrome.SpinnerFrame), leftEndX, wideRamp, theme)
	}
	switch chrome.Overlay {
	case OverlayBookmarks:
		drawBookmarksOverlay(s, chrome.BookmarkIdx, wideRamp, theme)
	case OverlayHelp:
		drawHelpOverlay(s, chrome.HelpScroll, wideRamp, theme)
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
	drawOverlays(s, overlay, overlay.ShadingState.wideRamp(), false)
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

// rgbLuminance returns the ITU-R BT.709 relative luminance of an 8-bit sRGB
// triple in [0, 1].
func rgbLuminance(r, g, b int32) float64 {
	return (palette.RGB{R: r, G: g, B: b}).Luminance()
}

// selectionCellStyle returns a box-zoom border style that preserves the
// underlying cell's background color for a transparent look while picking a
// contrasting foreground across all palettes and dark/light terminal themes.
func selectionCellStyle(ch string, base tcell.Style, mode palette.ColorMode, termBG palette.RGB) tcell.Style {
	if mode == palette.ModeMono {
		return tcell.StyleDefault.Bold(true).Reverse(ch == "█")
	}
	bg := base.GetBackground()
	var r, g, b int32
	if bg == color.Default || !bg.Valid() {
		bg = color.Default
		r, g, b = termBG.R, termBG.G, termBG.B
	} else {
		r, g, b = bg.RGB()
	}
	// Switch from yellow to dark ink on warm/bright backgrounds (luma >= 0.45)
	// so the marquee stays legible over orange/yellow/white bands and light themes.
	// Avoid ANSI color.Black on color modes because themes like Solarized Light
	// remap palette slot 0 to a cream background color.
	fg := color.Yellow
	if rgbLuminance(r, g, b) >= 0.45 {
		switch mode {
		case palette.ModeTrueColor:
			fg = color.NewRGBColor(0, 0, 0)
		case palette.Mode256:
			fg = color.PaletteColor(16)
		default:
			if palette.SchemeFromRGB(termBG) == palette.SchemeLight {
				fg = color.Default
			} else {
				fg = color.Black
			}
		}
	}
	return tcell.StyleDefault.Background(bg).Foreground(fg).Bold(true)
}

func drawSelectionBox(s tcell.Screen, sel SelectionBox, cellWidth int, mode palette.ColorMode, termBG palette.RGB) {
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
	putBorder := func(x, y int, ch string) {
		underCh, underSt, _ := s.Get(x, y)
		s.Put(x, y, ch, selectionCellStyle(underCh, underSt, mode, termBG))
	}
	if x0 == x1 && y0 == y1 {
		putBorder(x0, y0, string(tcell.RunePlus))
		return
	}
	for x := x0 + 1; x < x1; x++ {
		putBorder(x, y0, string(tcell.RuneHLine))
		putBorder(x, y1, string(tcell.RuneHLine))
	}
	for y := y0 + 1; y < y1; y++ {
		putBorder(x0, y, string(tcell.RuneVLine))
		putBorder(x1, y, string(tcell.RuneVLine))
	}
	putBorder(x0, y0, string(tcell.RuneULCorner))
	putBorder(x1, y0, string(tcell.RuneURCorner))
	putBorder(x0, y1, string(tcell.RuneLLCorner))
	putBorder(x1, y1, string(tcell.RuneLRCorner))
}

// drawPivotCrosshair renders a small contrast-aware crosshair at the viewport
// center while the user drags to rotate the plane so the pivot stays obvious.
func drawPivotCrosshair(s tcell.Screen, cellWidth int, mode palette.ColorMode, termBG palette.RGB) {
	sw, sh := s.Size()
	if sw < 3 || sh < 3 {
		return
	}
	cx, cy := sw/2, sh/2
	clearWideEdges(s, max(cx-1, 0), min(cx+1, sw-1), max(cy-1, 0), min(cy+1, sh-1), sw, cellWidth)
	s.LockRegion(cx, cy, 1, 1, false)
	underCh, underSt, _ := s.Get(cx, cy)
	s.Put(cx, cy, string(tcell.RunePlus), selectionCellStyle(underCh, underSt, mode, termBG))
}

func drawStatusPill(s tcell.Screen, msg string, cellWidth int, theme overlayTheme) int {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return -1
	}
	pill := " " + msg + " "
	pillW := textCellWidth(pill)
	endX := min(max(pillW-1, 0), sw-1)
	s.LockRegion(0, sh-1, endX+1, 1, false)
	clearWideEdges(s, 0, endX, sh-1, sh-1, sw, cellWidth)
	putClipped(s, 0, sh-1, sw, pill, theme.pill)
	return endX
}

// drawActivityPill draws the background compute spinner pill in the bottom-right
// corner, skipping it when it would collide with the bottom-left status pill.
func drawActivityPill(s tcell.Screen, msg string, leftEndX, cellWidth int, theme overlayTheme) {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return
	}
	pill := " " + msg + " "
	pillW := textCellWidth(pill)
	startX := sw - pillW
	if startX <= leftEndX+1 || startX < 0 {
		return
	}
	s.LockRegion(startX, sh-1, pillW, 1, false)
	clearWideEdges(s, startX, sw-1, sh-1, sh-1, sw, cellWidth)
	putClipped(s, startX, sh-1, sw, pill, theme.pill)
}

type helpEntry struct {
	key  string
	desc string
}

var helpEntries = []helpEntry{
	{key: "Pan", desc: "Arrows (Shift: faster)"},
	{key: "Zoom/Rotate", desc: "+ / - (zoom)  r / R (rotate 15°)"},
	{key: "Palette", desc: "c / C (cycle)  v (reverse)  , / . (density)"},
	{key: "Dither", desc: "d / D (none / bayer)"},
	{key: "Glyphs", desc: "g / G (half / quad / braille / shade / ascii*)"},
	{key: "Attrs/Glow", desc: "a / A (dim/bold)  f / F (bg glow)"},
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
	{key: "Middle drag", desc: "Rotate (click: 0°, horiz scroll)"},
	{key: "Box zoom", desc: "Right drag or Alt/Ctrl/Cmd+Left drag"},
	{key: "Wheel", desc: "Zoom (Alt/Cmd: density, Alt+mid: auto)"},
	{key: "---", desc: ""},
	{key: "Help / Quit", desc: "? / h (toggle)  q / Ctrl+C / Esc"},
}

func centeredScrollWindow(selected, total, visible int) (start, end int) {
	if total <= visible {
		return 0, total
	}
	sel := min(max(selected, 0), total-1)
	start = min(max(sel-visible/2, 0), total-visible)
	return start, start + visible
}

func drawScrollIndicators(s tcell.Screen, x, topY, botY, start, end, total int, theme overlayTheme) {
	if start > 0 {
		s.Put(x, topY, "▲", theme.scroll)
	}
	if end < total {
		s.Put(x, botY, "▼", theme.scroll)
	}
}

func prepareCompactOverlay(s tcell.Screen, sw, sh, cellWidth, start, end, total int) int {
	clearWideEdges(s, 0, sw-1, 0, sh-1, sw, cellWidth)
	s.LockRegion(0, 0, sw, sh, false)
	if start > 0 || end < total {
		return max(sw-1, 1)
	}
	return sw
}

func helpVisibleRows(sw, sh int) int {
	if isCompactOverlay(sw, sh) {
		return max(sh, 1)
	}
	boxH := min(sh, len(helpEntries)+2)
	return max(boxH-2, 1)
}

func clampHelpScroll(scroll, sw, sh int) int {
	visible := helpVisibleRows(sw, sh)
	maxScroll := max(len(helpEntries)-visible, 0)
	return min(max(scroll, 0), maxScroll)
}

// putHelpDesc draws a help entry description with parentheticals (...) and '/'
// separators muted so keybindings stand out cleanly.
func putHelpDesc(s tcell.Screen, x, y, maxX int, desc string, mainSt, mutedSt tcell.Style) {
	if desc == "" || x >= maxX {
		return
	}
	col := x
	depth := 0
	for _, r := range desc {
		if col >= maxX {
			break
		}
		if r == '(' {
			depth++
		}
		st := mainSt
		if depth > 0 || r == '/' {
			st = mutedSt
		}
		if r == ')' && depth > 0 {
			depth--
		}
		_, putW := s.Put(col, y, string(r), st)
		if putW <= 0 {
			break
		}
		col += putW
	}
}

func drawHelpOverlay(s tcell.Screen, scroll, cellWidth int, theme overlayTheme) {
	sw, sh := s.Size()
	if sw < minCompactOverlayW || sh < minCompactOverlayH {
		return
	}

	n := len(helpEntries)

	// Compact borderless fallback for tiny panes
	if isCompactOverlay(sw, sh) {
		visible := min(sh, n)
		start := clampHelpScroll(scroll, sw, sh)
		end := min(start+visible, n)
		maxX := prepareCompactOverlay(s, sw, sh, cellWidth, start, end, n)
		for rowIdx, i := 0, start; i < end; rowIdx, i = rowIdx+1, i+1 {
			entry := helpEntries[i]
			for x := range sw {
				s.Put(x, rowIdx, " ", theme.desc)
			}
			if entry.key == "---" {
				for x := range sw {
					s.Put(x, rowIdx, string(tcell.RuneHLine), theme.sep)
				}
				continue
			}
			putClipped(s, 0, rowIdx, maxX, entry.key, theme.key)
			if kx := textCellWidth(entry.key) + 1; kx < maxX {
				putHelpDesc(s, kx, rowIdx, maxX, entry.desc, theme.desc, theme.footer)
			}
		}
		drawScrollIndicators(s, sw-1, 0, visible-1, start, end, n, theme)
		return
	}

	const title = " fractty Help "
	maxKeyW, maxDescW := 0, 0
	for _, entry := range helpEntries {
		if entry.key == "---" {
			continue
		}
		if kw := textCellWidth(entry.key); kw > maxKeyW {
			maxKeyW = kw
		}
		if dw := textCellWidth(entry.desc); dw > maxDescW {
			maxDescW = dw
		}
	}
	descOff := 2 + maxKeyW + 2 // border+space (2) + key + gap (2)
	boxW := max(descOff+maxDescW+2, textCellWidth(title)+4)
	boxH := n + 2 // top border + entries + bottom border

	w := min(sw, boxW)
	h := min(sh, boxH)
	x0 := (sw - w) / 2
	y0 := (sh - h) / 2

	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, theme.border, theme.desc)

	if tw := textCellWidth(title); tw < w-2 {
		putClipped(s, x0+(w-tw)/2, y0, x0+w-1, title, theme.title)
	}

	visible := max(h-2, 0)
	start := clampHelpScroll(scroll, sw, sh)
	end := min(start+visible, n)
	innerW := w - 4
	for rowIdx, i := 0, start; i < end; rowIdx, i = rowIdx+1, i+1 {
		entry := helpEntries[i]
		y := y0 + 1 + rowIdx
		if entry.key == "---" {
			for col := range innerW {
				s.Put(x0+2+col, y, string(tcell.RuneHLine), theme.sep)
			}
			continue
		}
		putClipped(s, x0+2, y, x0+w-1, entry.key, theme.key)
		putHelpDesc(s, x0+descOff, y, x0+w-1, entry.desc, theme.desc, theme.footer)
	}
	drawScrollIndicators(s, x0+w-1, y0+1, y0+visible, start, end, n, theme)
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

const (
	defaultListModalBoxW = 46
	bookmarksBoxW        = 52
)

type listModalLayout struct {
	compact bool
	x0, y0  int
	w, h    int
	itemY0  int
	start   int
	end     int
}

func computeListModalLayout(sw, sh, boxW, count, selectedIdx int) (listModalLayout, bool) {
	if sw < minCompactOverlayW || sh < minCompactOverlayH || count <= 0 {
		return listModalLayout{}, false
	}
	sel := min(max(selectedIdx, 0), count-1)
	if isCompactOverlay(sw, sh) {
		visible := min(sh, count)
		start, end := centeredScrollWindow(sel, count, visible)
		return listModalLayout{
			compact: true,
			w:       sw,
			h:       sh,
			itemY0:  0,
			start:   start,
			end:     end,
		}, true
	}
	if boxW <= 0 {
		boxW = defaultListModalBoxW
	}
	boxH := count + 4 // top border + entries + footer + bottom border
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
		return listModalLayout{}, false
	}
	visible := h - 3 // rows between top border (y0) and footer (y0+h-2)
	start, end := 0, 0
	if visible > 0 {
		start, end = centeredScrollWindow(sel, count, visible)
	}
	return listModalLayout{
		compact: false,
		x0:      x0,
		y0:      y0,
		w:       w,
		h:       h,
		itemY0:  y0 + 1,
		start:   start,
		end:     end,
	}, true
}

func (l listModalLayout) itemAt(x, y int) (int, bool) {
	minX, maxX := l.x0+1, l.x0+l.w-1
	if l.compact {
		minX, maxX = 0, l.w
	}
	if x < minX || x >= maxX {
		return 0, false
	}
	row := y - l.itemY0
	if row < 0 || row >= l.end-l.start {
		return 0, false
	}
	return l.start + row, true
}

func bookmarkAt(sw, sh, selectedIdx, count, x, y int) (int, bool) {
	layout, ok := computeListModalLayout(sw, sh, bookmarksBoxW, count, selectedIdx)
	if !ok {
		return 0, false
	}
	return layout.itemAt(x, y)
}

func drawListModal(s tcell.Screen, spec listModalSpec, cellWidth int, theme overlayTheme) {
	sw, sh := s.Size()
	n := len(spec.Items)
	layout, ok := computeListModalLayout(sw, sh, spec.BoxW, n, spec.SelectedIdx)
	if !ok {
		return
	}

	sel := min(max(spec.SelectedIdx, 0), n-1)
	visible := layout.end - layout.start

	// Compact borderless fallback for tiny panes.
	if layout.compact {
		maxX := prepareCompactOverlay(s, sw, sh, cellWidth, layout.start, layout.end, n)
		for rowIdx, i := 0, layout.start; i < layout.end; rowIdx, i = rowIdx+1, i+1 {
			item := spec.Items[i]
			ks, ls := theme.itemKey, theme.itemLabel
			if i == sel {
				ks, ls = theme.selKey, theme.selLabel
			}
			for x := range sw {
				s.Put(x, rowIdx, " ", ls)
			}
			x := 0
			if item.Key != "" {
				putClipped(s, 0, rowIdx, maxX, item.Key, ks)
				x = textCellWidth(item.Key) + 1
			}
			if item.Label != "" && x < maxX {
				putClipped(s, x, rowIdx, maxX, item.Label, ls)
			}
		}
		drawScrollIndicators(s, sw-1, 0, visible-1, layout.start, layout.end, n, theme)
		return
	}

	x0, y0, w, h := layout.x0, layout.y0, layout.w, layout.h
	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, theme.border, theme.itemDesc)

	if spec.Title != "" && textCellWidth(spec.Title) < w-2 {
		putClipped(s, x0+2, y0, x0+w-1, spec.Title, theme.title)
	}

	if visible > 0 {
		start, end := layout.start, layout.end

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
			y := layout.itemY0 + rowIdx
			ks, ls, ds := theme.itemKey, theme.itemLabel, theme.itemDesc
			prefix := "  "
			if i == sel {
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
		drawScrollIndicators(s, x0+w-1, y0+1, y0+visible, start, end, n, theme)
	}

	footerY := y0 + h - 2
	if footerY > y0 && spec.Footer != "" {
		putClipped(s, x0+2, footerY, x0+w-1, spec.Footer, theme.footer)
	}
}

func drawBookmarksOverlay(s tcell.Screen, selectedIdx int, cellWidth int, theme overlayTheme) {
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
		BoxW:        bookmarksBoxW,
		LabelWidth:  13,
	}, cellWidth, theme)
}
