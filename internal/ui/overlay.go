// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"math"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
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
	case OverlayPalettes:
		drawPalettesOverlay(s, overlay.ShadingState, chrome.DraggingDensity, wideRamp, theme)
	case OverlayGlyphs:
		drawGlyphsOverlay(s, overlay.ShadingState, chrome.CharAspect, chrome.DraggingAspect, wideRamp, theme)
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
	drawOverlays(s, overlay, overlay.wideRamp(), false)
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
	{key: "Palette", desc: "c (picker)  v (rev)  s (smooth)  f (dual)  ,/. (density)"},
	{key: "Dither", desc: "d / D (none / bayer)"},
	{key: "Glyphs", desc: "g (picker)  a (attrs)  l (glow)  i (invert)"},
	{key: "Attrs/Glow", desc: "a (bold/dim)  l (glow)  L (glow auto)"},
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
	{key: "Help / Quit", desc: "? / h (toggle)  q / Ctrl+C"},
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
	palettesBoxW         = 44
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

const (
	palettesTitle          = " Color Palettes "
	paletteReverseOffLabel = "[ ] Reverse"
	paletteReverseOnLabel  = "[x] Reverse"
	paletteSmoothOffLabel  = "[ ] Smooth"
	paletteSmoothOnLabel   = "[x] Smooth"
	paletteDitherOffLabel   = "[ ] Dither"
	paletteDitherOnLabel    = "[x] Dither"
	paletteDualFreqOffLabel = "[ ] Dual-freq"
	paletteDualFreqOnLabel  = "[x] Dual-freq"
	paletteFooterLabel      = " ↑/↓ select · Esc: close "

	glyphsBoxW          = 44
	glyphsTitle         = " Character Glyphs "
	glyphAttrsOffLabel  = "[ ] Attrs"
	glyphAttrsOnLabel   = "[x] Attrs"
	glyphGlowOffLabel   = "[ ] Glow"
	glyphGlowOnLabel    = "[x] Glow"
	glyphInvertOffLabel = "[ ] Invert"
	glyphInvertOnLabel  = "[x] Invert"
)

func checkboxLabel(on bool, onLabel, offLabel string) string {
	if on {
		return onLabel
	}
	return offLabel
}

const (
	glyphToggleRows   = 1
	paletteToggleRows = 2
)

func computePickerModalLayout(sw, sh, boxW, count, selectedIdx int) (layout listModalLayout, sliderY int, ok bool) {
	return computePickerModalLayoutRows(sw, sh, boxW, count, selectedIdx, glyphToggleRows)
}

func computePickerModalLayoutRows(sw, sh, boxW, count, selectedIdx, toggleRows int) (layout listModalLayout, sliderY int, ok bool) {
	if sw < minCompactOverlayW || sh < minCompactOverlayH || count <= 0 {
		return listModalLayout{}, -1, false
	}
	if toggleRows < 1 {
		toggleRows = 1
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
		}, -1, true
	}
	boxH := count + 5 + toggleRows // top border + entries + divider + slider row + toggle rows + bottom border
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
		return listModalLayout{}, -1, false
	}
	sliderY = -1
	extra := 2 + toggleRows // top border + toggle rows + bottom border
	if h >= 6+toggleRows {
		sliderY = y0 + h - 2 - toggleRows
		extra = 4 + toggleRows // top border + divider + slider row + toggle rows + bottom border
	} else if h >= 5+toggleRows {
		sliderY = y0 + h - 2 - toggleRows
		extra = 3 + toggleRows
	}
	visible := h - extra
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
	}, sliderY, true
}

func computePaletteModalLayout(sw, sh, count, selectedIdx int) (layout listModalLayout, sliderY int, ok bool) {
	return computePickerModalLayoutRows(sw, sh, palettesBoxW, count, selectedIdx, paletteToggleRows)
}

type modalToggle struct {
	label    string
	ulIdx    int
	active   bool
	disabled bool
}

type toggleRect struct {
	y, x0, x1 int
}

func computeModalToggleRects(layout listModalLayout, labels []string) ([]toggleRect, bool) {
	if layout.compact || len(labels) == 0 {
		return nil, false
	}
	rowY := layout.y0 + layout.h - 2
	if rowY <= layout.y0 {
		return nil, false
	}
	n := len(labels)
	widths := make([]int, n)
	totalW := 0
	for i, lbl := range labels {
		widths[i] = textCellWidth(lbl)
		totalW += widths[i]
	}
	rects := make([]toggleRect, n)
	if n == 1 {
		rx0 := layout.x0 + 2
		if rx0+widths[0] >= layout.x0+layout.w-1 {
			return nil, false
		}
		rects[0] = toggleRect{y: rowY, x0: rx0, x1: rx0 + widths[0]}
		return rects, true
	}
	inner := layout.w - 4
	gap := max((inner-totalW)/(n-1), 1)
	x := layout.x0 + 2
	for i := range n {
		if i == n-1 {
			dx0 := layout.x0 + layout.w - 2 - widths[i]
			if dx0 <= rects[i-1].x1 {
				return nil, false
			}
			rects[i] = toggleRect{y: rowY, x0: dx0, x1: dx0 + widths[i]}
		} else {
			if x+widths[i] >= layout.x0+layout.w-1 {
				return nil, false
			}
			rects[i] = toggleRect{y: rowY, x0: x, x1: x + widths[i]}
			x += widths[i] + gap
		}
	}
	return rects, true
}

func drawModalToggleRow(s tcell.Screen, layout listModalLayout, toggles []modalToggle, theme overlayTheme) {
	ctrlY := layout.y0 + layout.h - 2
	if ctrlY <= layout.y0 || layout.compact {
		return
	}
	labels := make([]string, len(toggles))
	for i, t := range toggles {
		labels[i] = t.label
	}
	rects, ok := computeModalToggleRects(layout, labels)
	if !ok {
		return
	}
	for i, t := range toggles {
		r := rects[i]
		st := theme.desc
		if t.disabled {
			st = theme.footer
		} else if t.active {
			st = theme.key
		}
		putLabelWithUnderline(s, r.x0, r.y, r.x1, t.label, t.ulIdx, st)
	}
}

func computeModalToggleGridRects(layout listModalLayout, labels []string) ([]toggleRect, bool) {
	if layout.compact || len(labels) != 4 {
		return nil, false
	}
	row0Y := layout.y0 + layout.h - 3
	row1Y := layout.y0 + layout.h - 2
	if row0Y <= layout.y0 {
		return nil, false
	}
	col0 := layout.x0 + 2
	col1 := layout.x0 + layout.w/2
	rects := make([]toggleRect, 4)
	rows := [4]int{row0Y, row0Y, row1Y, row1Y}
	cols := [4]int{col0, col1, col0, col1}
	for i, lbl := range labels {
		w := textCellWidth(lbl)
		x0 := cols[i]
		if x0+w >= layout.x0+layout.w-1 {
			return nil, false
		}
		rects[i] = toggleRect{y: rows[i], x0: x0, x1: x0 + w}
	}
	return rects, true
}

func drawModalToggleGrid(s tcell.Screen, layout listModalLayout, toggles []modalToggle, theme overlayTheme) {
	if layout.compact || len(toggles) != 4 {
		return
	}
	labels := make([]string, len(toggles))
	for i, t := range toggles {
		labels[i] = t.label
	}
	rects, ok := computeModalToggleGridRects(layout, labels)
	if !ok {
		return
	}
	for i, t := range toggles {
		r := rects[i]
		st := theme.desc
		if t.disabled {
			st = theme.footer
		} else if t.active {
			st = theme.key
		}
		putLabelWithUnderline(s, r.x0, r.y, r.x1, t.label, t.ulIdx, st)
	}
}

type modalToggleDef struct {
	label          func(ShadingState) string
	offLabel       string
	ulIdx          int
	active         func(ShadingState) bool
	disabledReason func(ShadingState) string
	apply          func(*State) DirtyFlags
}

const (
	paletteToggleReverse = iota
	paletteToggleSmooth
	paletteToggleDither
	paletteToggleDualFreq
)

var paletteModalToggles = [4]modalToggleDef{
	paletteToggleReverse: {
		label:    func(s ShadingState) string { return checkboxLabel(s.ReversePalette, paletteReverseOnLabel, paletteReverseOffLabel) },
		offLabel: paletteReverseOffLabel,
		ulIdx:    6,
		active:   func(s ShadingState) bool { return s.ReversePalette },
		disabledReason: func(s ShadingState) string {
			if s.ColorMode == palette.ModeMono {
				return "Palette: not used in mono"
			}
			return ""
		},
		apply: func(s *State) DirtyFlags { return s.toggleReversePaletteLocked() },
	},
	paletteToggleSmooth: {
		label:          func(s ShadingState) string { return checkboxLabel(s.SmoothDiscrete, paletteSmoothOnLabel, paletteSmoothOffLabel) },
		offLabel:       paletteSmoothOffLabel,
		ulIdx:          4,
		active:         func(s ShadingState) bool { return s.SmoothDiscrete },
		disabledReason: func(s ShadingState) string { return s.smoothDiscreteDisabledReason() },
		apply:          func(s *State) DirtyFlags { return s.toggleSmoothDiscreteLocked() },
	},
	paletteToggleDither: {
		label:    func(s ShadingState) string { return checkboxLabel(s.DitherMode == palette.DitherBayer, paletteDitherOnLabel, paletteDitherOffLabel) },
		offLabel: paletteDitherOffLabel,
		ulIdx:    4,
		active:   func(s ShadingState) bool { return s.DitherMode == palette.DitherBayer },
		apply:    func(s *State) DirtyFlags { return s.cycleDitherModeLocked(1) },
	},
	paletteToggleDualFreq: {
		label:          func(s ShadingState) string { return checkboxLabel(s.DualFreq, paletteDualFreqOnLabel, paletteDualFreqOffLabel) },
		offLabel:       paletteDualFreqOffLabel,
		ulIdx:          9,
		active:         func(s ShadingState) bool { return s.DualFreq },
		disabledReason: func(s ShadingState) string { return s.dualFreqDisabledReason() },
		apply:          func(s *State) DirtyFlags { return s.toggleDualFreqLocked() },
	},
}

func (s *State) applyModalToggleLocked(def modalToggleDef) DirtyFlags {
	if def.disabledReason != nil {
		if reason := def.disabledReason(s.shadingLocked()); reason != "" {
			s.setStatusLocked(reason)
			return DirtyChrome
		}
	}
	return def.apply(s)
}

func paletteToggleRects(sw, sh, selectedIdx, count int) ([]toggleRect, bool) {
	layout, _, ok := computePaletteModalLayout(sw, sh, count, selectedIdx)
	if !ok {
		return nil, false
	}
	labels := make([]string, len(paletteModalToggles))
	for i, def := range paletteModalToggles {
		labels[i] = def.offLabel
	}
	return computeModalToggleGridRects(layout, labels)
}

func paletteReverseRect(sw, sh, selectedIdx, count int) (y, x0, x1 int, ok bool) {
	rects, ok := paletteToggleRects(sw, sh, selectedIdx, count)
	if !ok {
		return 0, 0, 0, false
	}
	return rects[0].y, rects[0].x0, rects[0].x1, true
}

func paletteSmoothRect(sw, sh, selectedIdx, count int) (y, x0, x1 int, ok bool) {
	rects, ok := paletteToggleRects(sw, sh, selectedIdx, count)
	if !ok {
		return 0, 0, 0, false
	}
	return rects[1].y, rects[1].x0, rects[1].x1, true
}

func paletteDitherRect(sw, sh, selectedIdx, count int) (y, x0, x1 int, ok bool) {
	rects, ok := paletteToggleRects(sw, sh, selectedIdx, count)
	if !ok {
		return 0, 0, 0, false
	}
	return rects[2].y, rects[2].x0, rects[2].x1, true
}

func pickerSliderRect(layout listModalLayout, sliderY int, label string, rightMargin int) (y, trackX0, trackX1 int, ok bool) {
	if layout.compact || sliderY < 0 {
		return 0, 0, 0, false
	}
	trackX0 = layout.x0 + 2 + len(label) + 2
	trackX1 = layout.x0 + layout.w - rightMargin
	if trackX1-trackX0 < 6 {
		return 0, 0, 0, false
	}
	return sliderY, trackX0, trackX1, true
}

func paletteDensitySliderRect(sw, sh, selectedIdx, count int) (y, trackX0, trackX1 int, ok bool) {
	layout, sliderY, ok := computePaletteModalLayout(sw, sh, count, selectedIdx)
	if !ok {
		return 0, 0, 0, false
	}
	return pickerSliderRect(layout, sliderY, "Density", 14) // "  1.00× (,/.)" + border
}

func logSliderValueFromX(x, trackX0, trackX1 int, minVal, defVal, maxVal float64) float64 {
	trackW := trackX1 - trackX0
	if trackW <= 1 {
		return defVal
	}
	col := min(max(x-trackX0, 0), trackW-1)
	mid := (trackW - 1) / 2
	if col == mid {
		return defVal
	}
	logDef := math.Log(defVal)
	if col < mid {
		t := float64(col) / float64(mid)
		logLo := math.Log(minVal)
		return min(max(math.Exp(logLo+t*(logDef-logLo)), minVal), defVal)
	}
	t := float64(col-mid) / float64(trackW-1-mid)
	logHi := math.Log(maxVal)
	return min(max(math.Exp(logDef+t*(logHi-logDef)), defVal), maxVal)
}

func logSliderKnobOffset(val, minVal, defVal, maxVal float64, trackW int) int {
	if trackW <= 1 {
		return 0
	}
	val = min(max(val, minVal), maxVal)
	mid := (trackW - 1) / 2
	if val == defVal {
		return mid
	}
	logDef := math.Log(defVal)
	if val < defVal {
		logLo := math.Log(minVal)
		t := (math.Log(val) - logLo) / (logDef - logLo)
		return min(max(int(math.Round(t*float64(mid))), 0), mid)
	}
	logHi := math.Log(maxVal)
	t := (math.Log(val) - logDef) / (logHi - logDef)
	return min(max(mid+int(math.Round(t*float64(trackW-1-mid))), mid), trackW-1)
}

func paletteDensityFromX(x, trackX0, trackX1 int) float64 {
	return logSliderValueFromX(x, trackX0, trackX1, palette.MinColorScale, palette.DefaultColorScale, palette.MaxColorScale)
}

type pickerSliderSpec struct {
	label       string
	val         float64
	minVal      float64
	defVal      float64
	maxVal      float64
	valText     string
	hintText    string
	rightMargin int
	dragging    bool
	disabled    bool
}

func drawPickerDivider(s tcell.Screen, layout listModalLayout, sliderY, toggleRows int, theme overlayTheme) {
	if sliderY < 0 || layout.h < 6+toggleRows {
		return
	}
	divY := sliderY - 1
	if divY <= layout.y0 {
		return
	}
	s.Put(layout.x0, divY, "├", theme.border)
	for col := layout.x0 + 1; col < layout.x0+layout.w-1; col++ {
		s.Put(col, divY, "─", theme.border)
	}
	s.Put(layout.x0+layout.w-1, divY, "┤", theme.border)
}

func drawPickerSliderRow(s tcell.Screen, layout listModalLayout, sliderY int, spec pickerSliderSpec, theme overlayTheme) {
	sy, tx0, tx1, ok := pickerSliderRect(layout, sliderY, spec.label, spec.rightMargin)
	if !ok {
		return
	}
	labelStyle := theme.itemLabel
	trackStyle := theme.sep
	knobChar, knobStyle := "●", theme.key
	valStyle := theme.desc
	if spec.disabled {
		labelStyle = theme.footer
		trackStyle = theme.footer
		knobChar, knobStyle = "○", theme.footer
		valStyle = theme.footer
	}
	if spec.dragging {
		knobChar = "◆"
		if spec.disabled {
			knobStyle = theme.desc
		} else {
			knobStyle = theme.desc.Bold(true)
		}
	}
	putClipped(s, layout.x0+2, sy, layout.x0+layout.w-1, spec.label, labelStyle)
	trackW := tx1 - tx0
	knob := logSliderKnobOffset(spec.val, spec.minVal, spec.defVal, spec.maxVal, trackW)
	for i := range trackW {
		if i == knob {
			s.Put(tx0+i, sy, knobChar, knobStyle)
		} else {
			s.Put(tx0+i, sy, "─", trackStyle)
		}
	}
	putClipped(s, tx1+1, sy, layout.x0+layout.w-1, spec.valText, valStyle)
	hintX := tx1 + 1 + textCellWidth(spec.valText) + 1
	if hintX < layout.x0+layout.w-1 {
		putClipped(s, hintX, sy, layout.x0+layout.w-1, spec.hintText, theme.footer)
	}
}

func computeGlyphModalLayout(sw, sh, count, selectedIdx int) (layout listModalLayout, sliderY int, ok bool) {
	return computePickerModalLayout(sw, sh, glyphsBoxW, count, selectedIdx)
}

func glyphToggleRects(sw, sh, selectedIdx, count int) ([]toggleRect, bool) {
	layout, _, ok := computeGlyphModalLayout(sw, sh, count, selectedIdx)
	if !ok {
		return nil, false
	}
	return computeModalToggleRects(layout, []string{glyphAttrsOffLabel, glyphGlowOffLabel, glyphInvertOffLabel})
}

func glyphAspectSliderRect(sw, sh, selectedIdx, count int) (y, trackX0, trackX1 int, ok bool) {
	layout, sliderY, ok := computeGlyphModalLayout(sw, sh, count, selectedIdx)
	if !ok {
		return 0, 0, 0, false
	}
	return pickerSliderRect(layout, sliderY, "Aspect", 13) // " 0.50 (←/→)" + border
}

func glyphAspectFromX(x, trackX0, trackX1 int) float64 {
	raw := logSliderValueFromX(x, trackX0, trackX1, fractal.MinCharAspect, fractal.DefaultCharAspect, fractal.MaxCharAspect)
	return math.Round(raw*100) / 100
}

func glyphAt(sw, sh, selectedIdx, count, x, y int) (int, bool) {
	layout, _, ok := computeGlyphModalLayout(sw, sh, count, selectedIdx)
	if !ok {
		return 0, false
	}
	return layout.itemAt(x, y)
}

func glyphModePreview(gm palette.GlyphMode, customGlyphs string) string {
	switch gm {
	case palette.GlyphHalf:
		return "▄▀"
	case palette.GlyphQuad:
		return "▖▗▘▛█"
	case palette.GlyphMosaic:
		return "▂▅🬀🬋🬣🬹🬼🭀🭇🭒🭝"
	case palette.GlyphBraille:
		return "⠁⠃⠇⠏⠿⣿"
	case palette.GlyphShade:
		return " ░▒▓█"
	case palette.GlyphASCII:
		return ".:-=+*rO%@"
	case palette.GlyphASCIIFine:
		return ".:;!+*?rxvO0#@"
	case palette.GlyphASCIIHD:
		return ".,:;+=-*/\\|()[]^ACHMNO@#"
	case palette.GlyphMetro:
		return "─│╭╮╰╯━┃┣╋═║╔╬○◎●"
	case palette.GlyphPCB:
		return "─│┌┐└┘╱╲╳┼═║╔╗╚╝╬◦○●"
	case palette.GlyphHalftone:
		return " ·•◦○◎●"
	case palette.GlyphHatch:
		return " ·╱╲┼╳╋╬"
	case palette.GlyphBars:
		return " ▁▂▃▄▅▆▇"
	case palette.GlyphCustom, palette.GlyphCustomBag:
		return customGlyphs
	default:
		return ""
	}
}

func glyphPreviewDelims(gm palette.GlyphMode) (open, close string) {
	if gm.IsRamp() {
		return "[", "]"
	}
	return "{", "}"
}

func glyphPreviewStyle(mode palette.ColorMode, scheme palette.ColorScheme, theme overlayTheme) tcell.Style {
	switch mode {
	case palette.ModeMono:
		return theme.footer
	case palette.ModeTrueColor:
		if scheme == palette.SchemeLight {
			return tcell.StyleDefault.Background(color.NewRGBColor(232, 234, 238)).Foreground(color.NewRGBColor(60, 74, 82))
		}
		return tcell.StyleDefault.Background(color.NewRGBColor(26, 26, 30)).Foreground(color.NewRGBColor(185, 190, 198))
	case palette.Mode256:
		if scheme == palette.SchemeLight {
			return tcell.StyleDefault.Background(color.PaletteColor(254)).Foreground(color.PaletteColor(240))
		}
		return tcell.StyleDefault.Background(color.PaletteColor(235)).Foreground(color.PaletteColor(250))
	default:
		return theme.footer
	}
}

func glyphPreviewCellStyle(base tcell.Style, t float64, rowShading ShadingState) tcell.Style {
	st := base
	if rowShading.UseAttrs && rowShading.supportsAttrs() {
		switch {
		case rowShading.ColorMode != palette.ModeTrueColor && t < 0.25:
			st = st.Dim(true)
		case t >= 0.78:
			st = st.Bold(true)
		}
	}
	if rowShading.effectiveGlow(rowShading.wideRamp()) {
		pal := rowShading.palette()
		c := pal.SwatchColor(t, rowShading.ColorMode, rowShading.ColorScheme)
		switch rowShading.ColorMode {
		case palette.ModeTrueColor:
			r, g, b := c.RGB()
			if rowShading.ColorScheme == palette.SchemeLight {
				br := (232*82 + int(r)*18) / 100
				bg := (234*82 + int(g)*18) / 100
				bb := (238*82 + int(b)*18) / 100
				st = st.Background(color.NewRGBColor(int32(br), int32(bg), int32(bb)))
			} else {
				br := (26*78 + int(r)*22) / 100
				bg := (26*78 + int(g)*22) / 100
				bb := (30*78 + int(b)*22) / 100
				st = st.Background(color.NewRGBColor(int32(br), int32(bg), int32(bb)))
			}
		case palette.Mode256:
			st = st.Background(c).Foreground(color.Black)
			if rowShading.ColorScheme == palette.SchemeLight {
				st = st.Foreground(color.White)
			}
		}
	}
	return st
}

func putGlyphPreview(s tcell.Screen, x, y, maxX int, preview string, base tcell.Style, rowShading ShadingState) {
	if preview == "" || x >= maxX {
		return
	}
	glyphs, _ := palette.SplitRamp(preview)
	n := len(glyphs)
	col := x
	for i, g := range glyphs {
		gw := palette.GlyphWidth(g)
		if col+gw > maxX {
			break
		}
		t := 0.5
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		st := glyphPreviewCellStyle(base, t, rowShading)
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

func drawGlyphsOverlay(s tcell.Screen, shading ShadingState, charAspect float64, draggingAspect bool, cellWidth int, theme overlayTheme) {
	sw, sh := s.Size()
	modes := availableGlyphModes(shading.CustomGlyphs, shading.CustomGlyphMode)
	n := len(modes)
	if n <= 0 {
		return
	}
	selectedIdx := 0
	for i, gm := range modes {
		if gm == shading.GlyphMode {
			selectedIdx = i
			break
		}
	}
	layout, sliderY, ok := computeGlyphModalLayout(sw, sh, n, selectedIdx)
	if !ok {
		return
	}

	visible := layout.end - layout.start
	if layout.compact {
		maxX := prepareCompactOverlay(s, sw, sh, cellWidth, layout.start, layout.end, n)
		for rowIdx, i := 0, layout.start; i < layout.end; rowIdx, i = rowIdx+1, i+1 {
			ls := theme.itemLabel
			if i == selectedIdx {
				ls = theme.selLabel
			}
			for x := range sw {
				s.Put(x, rowIdx, " ", ls)
			}
			putClipped(s, 0, rowIdx, maxX, modes[i].String(), ls)
		}
		drawScrollIndicators(s, sw-1, 0, visible-1, layout.start, layout.end, n, theme)
		return
	}

	x0, y0, w, h := layout.x0, layout.y0, layout.w, layout.h
	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, theme.border, theme.itemDesc)

	if textCellWidth(glyphsTitle) < w-2 {
		putClipped(s, x0+2, y0, x0+w-1, glyphsTitle, theme.title)
	}

	if visible > 0 {
		labelX := x0 + 3 // "▸ " (2 cells) after left border
		labelW := 10     // fits "ascii-fine" and "custom-set"
		previewX := labelX + labelW + 2
		previewEnd := x0 + w - 3 // leave room for active "◂" marker before right border
		previewSt := glyphPreviewStyle(shading.ColorMode, shading.ColorScheme, theme)

		for rowIdx, i := 0, layout.start; i < layout.end; rowIdx, i = rowIdx+1, i+1 {
			y := layout.itemY0 + rowIdx
			gm := modes[i]
			ks, ls := theme.itemKey, theme.itemLabel
			prefix := "  "
			if i == selectedIdx {
				ks, ls = theme.selKey, theme.selLabel
				prefix = "▸ "
				hlEnd := x0 + w - 1
				if previewX < previewEnd {
					hlEnd = previewX
				}
				for col := x0 + 1; col < hlEnd; col++ {
					s.Put(col, y, " ", ls)
				}
			}
			putClipped(s, x0+1, y, x0+w-1, prefix, ks)
			labelMaxX := x0 + w - 1
			if previewX-1 < labelMaxX {
				labelMaxX = previewX - 1
			}
			putClipped(s, labelX, y, labelMaxX, gm.String(), ls)
			if previewX < previewEnd {
				openDelim, closeDelim := glyphPreviewDelims(gm)
				innerX := previewX + 1
				innerMaxX := previewEnd - 1
				preview := glyphModePreview(gm, shading.CustomGlyphs)
				innerW := min(textCellWidth(preview), max(innerMaxX-innerX, 0))
				s.Put(previewX, y, openDelim, theme.sep)
				if innerX < innerMaxX {
					for col := innerX; col < innerX+innerW; col++ {
						s.Put(col, y, " ", previewSt)
					}
					rowShading := shading
					rowShading.GlyphMode = gm
					putGlyphPreview(s, innerX, y, innerMaxX, preview, previewSt, rowShading)
				}
				closeX := innerX + innerW
				if closeX < previewEnd {
					s.Put(closeX, y, closeDelim, theme.sep)
				}
				if i == selectedIdx {
					s.Put(previewEnd, y, "◂", theme.key)
				}
			}
		}
		drawScrollIndicators(s, x0+w-1, y0+1, y0+visible, layout.start, layout.end, n, theme)
	}

	drawPickerDivider(s, layout, sliderY, glyphToggleRows, theme)

	drawPickerSliderRow(s, layout, sliderY, pickerSliderSpec{
		label:       "Aspect",
		val:         charAspect,
		minVal:      fractal.MinCharAspect,
		defVal:      fractal.DefaultCharAspect,
		maxVal:      fractal.MaxCharAspect,
		valText:     fmt.Sprintf("%.2f", charAspect),
		hintText:    "(←/→)",
		rightMargin: 13,
		dragging:    draggingAspect,
	}, theme)

	attrsSupported := shading.supportsAttrs()
	glowSupported := shading.supportsGlow()
	glowActive := shading.effectiveGlow(shading.wideRamp())
	if !glowSupported {
		glowActive = shading.GlowMode == palette.GlowOn
	}
	drawModalToggleRow(s, layout, []modalToggle{
		{label: checkboxLabel(shading.UseAttrs, glyphAttrsOnLabel, glyphAttrsOffLabel), ulIdx: 4, active: shading.UseAttrs, disabled: !attrsSupported},
		{label: checkboxLabel(glowActive, glyphGlowOnLabel, glyphGlowOffLabel), ulIdx: 5, active: glowActive, disabled: !glowSupported},
		{label: checkboxLabel(shading.Invert, glyphInvertOnLabel, glyphInvertOffLabel), ulIdx: 4, active: shading.Invert},
	}, theme)

	footerY := y0 + h - 1
	if footerY > y0 && textCellWidth(paletteFooterLabel) < w-2 {
		putClipped(s, x0+2, footerY, x0+w-1, paletteFooterLabel, theme.footer)
	}
}

func paletteAt(sw, sh, selectedIdx, count, x, y int) (int, bool) {
	layout, _, ok := computePaletteModalLayout(sw, sh, count, selectedIdx)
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
	footer := fmt.Sprintf("↑/↓ Enter: go  0-%d: jump  Esc: close", max(min(len(bookmarks)-1, 9), 0))
	drawListModal(s, listModalSpec{
		Title:       " Bookmarks ",
		Footer:      footer,
		Items:       items,
		SelectedIdx: selectedIdx,
		BoxW:        bookmarksBoxW,
		LabelWidth:  13,
	}, cellWidth, theme)
}

func putLabelWithUnderline(s tcell.Screen, x, y, maxX int, label string, ulIdx int, st tcell.Style) {
	col := x
	for i, r := range label {
		if col >= maxX {
			break
		}
		cs := st
		if i == ulIdx {
			cs = st.Underline(true)
		}
		s.Put(col, y, string(r), cs)
		col++
	}
}

func drawPalettesOverlay(s tcell.Screen, shading ShadingState, draggingDensity bool, cellWidth int, theme overlayTheme) {
	sw, sh := s.Size()
	n := palette.Count()
	if n <= 0 {
		return
	}
	selectedIdx := min(max(shading.PaletteIdx, 0), n-1)
	layout, sliderY, ok := computePaletteModalLayout(sw, sh, n, selectedIdx)
	if !ok {
		return
	}

	visible := layout.end - layout.start
	if layout.compact {
		maxX := prepareCompactOverlay(s, sw, sh, cellWidth, layout.start, layout.end, n)
		for rowIdx, i := 0, layout.start; i < layout.end; rowIdx, i = rowIdx+1, i+1 {
			ls := theme.itemLabel
			if i == selectedIdx {
				ls = theme.selLabel
			}
			for x := range sw {
				s.Put(x, rowIdx, " ", ls)
			}
			putClipped(s, 0, rowIdx, maxX, palette.At(i).Name, ls)
		}
		drawScrollIndicators(s, sw-1, 0, visible-1, layout.start, layout.end, n, theme)
		return
	}

	x0, y0, w, h := layout.x0, layout.y0, layout.w, layout.h
	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
	drawBox(s, x0, y0, w, h, theme.border, theme.itemDesc)

	if textCellWidth(palettesTitle) < w-2 {
		putClipped(s, x0+2, y0, x0+w-1, palettesTitle, theme.title)
	}

	if visible > 0 {
		labelX := x0 + 3 // "▸ " (2 cells) after left border
		labelW := 9
		for i := range n {
			if lw := textCellWidth(palette.At(i).Name); lw > labelW {
				labelW = lw
			}
		}
		swatchX := labelX + labelW + 1
		swatchEnd := x0 + w - 3 // leave room for active "◂" marker before right border
		swatchW := max(swatchEnd-swatchX, 0)

		for rowIdx, i := 0, layout.start; i < layout.end; rowIdx, i = rowIdx+1, i+1 {
			y := layout.itemY0 + rowIdx
			pal := palette.At(i).WithReversed(shading.ReversePalette).WithSmoothDiscrete(shading.SmoothDiscrete)
			ks, ls := theme.itemKey, theme.itemLabel
			prefix := "  "
			if i == selectedIdx {
				ks, ls = theme.selKey, theme.selLabel
				prefix = "▸ "
				hlEnd := x0 + w - 1
				if swatchW > 0 && shading.ColorMode != palette.ModeMono {
					hlEnd = swatchX
				}
				for col := x0 + 1; col < hlEnd; col++ {
					s.Put(col, y, " ", ls)
				}
			}
			putClipped(s, x0+1, y, x0+w-1, prefix, ks)
			labelMaxX := x0 + w - 1
			if swatchW > 0 && swatchX-1 < labelMaxX {
				labelMaxX = swatchX - 1
			}
			putClipped(s, labelX, y, labelMaxX, pal.Name, ls)
			if swatchW > 0 && shading.ColorMode != palette.ModeMono {
				swatchBG := theme.itemDesc.GetBackground()
				for sx := range swatchW {
					t := (float64(sx) + 0.5) / float64(swatchW)
					c := pal.SwatchColor(t, shading.ColorMode, shading.ColorScheme)
					s.Put(swatchX+sx, y, "▆", tcell.StyleDefault.Foreground(c).Background(swatchBG))
				}
				if i == selectedIdx {
					s.Put(swatchEnd, y, "◂", theme.key)
				}
			}
		}
		drawScrollIndicators(s, x0+w-1, y0+1, y0+visible, layout.start, layout.end, n, theme)
	}

	drawPickerDivider(s, layout, sliderY, paletteToggleRows, theme)

	monotonic := palette.At(selectedIdx).IsMonotonic() && (!shading.DualFreq || !shading.supportsDualFreq())
	hintStr := "(←/→)"
	if monotonic {
		hintStr = "(n/a)"
	}
	drawPickerSliderRow(s, layout, sliderY, pickerSliderSpec{
		label:       "Density",
		val:         shading.ColorScale,
		minVal:      palette.MinColorScale,
		defVal:      palette.DefaultColorScale,
		maxVal:      palette.MaxColorScale,
		valText:     fmt.Sprintf("%.2f×", shading.ColorScale),
		hintText:    hintStr,
		rightMargin: 14,
		dragging:    draggingDensity,
		disabled:    monotonic,
	}, theme)

	toggles := make([]modalToggle, len(paletteModalToggles))
	for i, def := range paletteModalToggles {
		disabled := def.disabledReason != nil && def.disabledReason(shading) != ""
		toggles[i] = modalToggle{
			label:    def.label(shading),
			ulIdx:    def.ulIdx,
			active:   def.active(shading),
			disabled: disabled,
		}
	}
	drawModalToggleGrid(s, layout, toggles, theme)

	footerY := y0 + h - 1
	if footerY > y0 && textCellWidth(paletteFooterLabel) < w-2 {
		putClipped(s, x0+2, footerY, x0+w-1, paletteFooterLabel, theme.footer)
	}
}
