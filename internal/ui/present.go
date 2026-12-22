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

func shadedPixelColor(val, distPx float32, state fractal.PixelState, pal palette.Palette, mode palette.ColorMode, colorScale float64, bg palette.RGB) color.Color {
	if state == fractal.PixelEmpty || val < 0 {
		return color.Default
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

// bayerAxisOffset computes floor(coord/step + 0.5) mod 8 in double-double
// precision by reducing Hi and Lo modulo the exact power-of-two period 8*step
// before dividing, preserving pan-stable Bayer offsets across the full 1e28
// deep-zoom range without float64 precision loss or int64 overflow.
func bayerAxisOffset(coord fractal.DD, step float64) int {
	period := 8.0 * step
	if !(period > 0) || math.IsInf(period, 0) {
		return 0
	}
	rem := math.Remainder(coord.Hi, period) + math.Remainder(coord.Lo, period)
	if rem < 0 {
		rem += period
	}
	q := rem / step
	if math.IsNaN(q) || math.IsInf(q, 0) {
		return 0
	}
	return int(int64(math.Floor(q+0.5)) & 7)
}

// worldBayerOffset anchors the 8x8 Bayer matrix to the complex plane so
// ordered dither dots stay fixed to the fractal while panning instead of
// swimming across the screen.
//
// Technique adapted from Lucas Pope's Return of the Obra Dinn devlog
// ("Fullscreen, Round 3", TIGSource Reply #786, Nov 23, 2017):
// https://forums.tigsource.com/index.php?topic=40832.msg1363742#msg1363742
// Keeping the pattern 1:1 with output subpixels while shifting its index by
// camera motion avoids resampling aliasing; on a flat 2D fractal plane with no
// depth parallax, this offset is exact.
func worldBayerOffset(vp fractal.Viewport, w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	dx := vp.Width() / float64(w)
	dy := vp.Height() / float64(h)
	if dx <= 0 || dy <= 0 {
		return 0, 0
	}
	return bayerAxisOffset(vp.SubpixelFracXToRealDD(0, w), dx),
		bayerAxisOffset(vp.SubpixelFracYToImagDD(0, h), dy)
}

// monoPixelOn decides whether a monochrome subpixel at (x, y) is lit.
// With DitherBayer, escaped pixels are normalized against the frame's
// [lo, hi] log2(smooth+1) range and compared against the world-anchored 8x8
// Bayer matrix so deep zooms with no visible interior still render full detail.
// With DitherNone, it falls back to a crisp binary escaped-vs-interior mask.
func monoPixelOn(buf *fractal.FrameBuffer, i, x, y, offX, offY int, lo, hi float64, overlay OverlayState) bool {
	var on bool
	if buf.States[i] != fractal.PixelEmpty && buf.Vals[i] >= 0 {
		if overlay.DitherMode == palette.DitherBayer {
			lv := math.Log2(float64(buf.Vals[i]) + 1.0)
			var t float64
			if hi > lo {
				t = (lv - lo) / (hi - lo)
			} else {
				denom := math.Log2(float64(max(buf.MaxIter, 2)) + 1.0)
				t = lv / denom
			}
			t = min(max(t, 0.0), 1.0)
			on = t > palette.BayerThreshold(x+offX, y+offY)
		} else {
			on = true
		}
	}
	if overlay.Invert {
		on = !on
	}
	return on
}

// pixelColor returns the display color for subpixel (x, y) at linear index i.
// Truecolor always routes through bufferPixelColor so 2x2 edge supersampling is
// preserved regardless of DitherMode; indexed and monochrome modes apply 8x8
// world-anchored Bayer dithering when DitherBayer is active.
func pixelColor(buf *fractal.FrameBuffer, i, x, y, offX, offY int, monoLo, monoHi float64, pal palette.Palette, overlay OverlayState, scale float64) color.Color {
	if overlay.ColorMode == palette.ModeMono {
		if monoPixelOn(buf, i, x, y, offX, offY, monoLo, monoHi, overlay) {
			return color.White
		}
		return color.Black
	}
	var c color.Color
	switch {
	case overlay.ColorMode == palette.ModeTrueColor:
		c = bufferPixelColor(buf, i, pal, overlay, scale)
	case buf.States[i] == fractal.PixelEmpty:
		c = color.Default
	case overlay.DitherMode == palette.DitherBayer:
		c = pal.ColorForSmoothBayer(buf.Vals[i], palette.EdgeShade(buf.Dists[i]), x+offX, y+offY, overlay.ColorMode, scale, overlay.Background)
	default:
		c = shadedPixelColor(buf.Vals[i], buf.Dists[i], buf.States[i], pal, overlay.ColorMode, scale, overlay.Background)
	}
	if overlay.Invert && !overlay.GlyphMode.IsRamp() {
		return invertColor(c, overlay.ColorMode, overlay.Background)
	}
	return c
}

// invertColor flips brightness/polarity for non-ramp modes so the default
// interior becomes contrasting bright/inverted. In truecolor it performs exact
// RGB inversion (resolving color.Default against bg).
func invertColor(c color.Color, mode palette.ColorMode, bg palette.RGB) color.Color {
	if c == color.Default {
		if mode == palette.ModeTrueColor {
			return color.NewRGBColor(255-bg.R, 255-bg.G, 255-bg.B)
		}
		return color.White
	}
	if c == color.Black {
		return color.White
	}
	if c == color.White {
		return color.Black
	}
	if mode == palette.ModeTrueColor {
		r, g, b := c.RGB()
		return color.NewRGBColor(255-r, 255-g, 255-b)
	}
	return c
}

// PresentBuffer renders buf and any active UI overlays onto s using tcell/v3 Put APIs.
func PresentBuffer(s tcell.Screen, buf *fractal.FrameBuffer, overlay OverlayState) {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return
	}
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	// Clear any cell locks left over from a previous wide-glyph frame.
	s.LockRegion(0, 0, sw, sh, false)

	const (
		lowerHalfBlock = "▄" // U+2584 Lower half block
		upperHalfBlock = "▀" // U+2580 Upper half block
	)
	st := tcell.StyleDefault
	pal := palette.At(overlay.PaletteIdx)
	userScale := overlay.ColorScale
	if overlay.AutoColorScale > 0 {
		userScale *= overlay.AutoColorScale
	}
	effScale := palette.EffectiveColorScale(buf.VP.SpanX, buf.VP.SpanY, userScale)

	var offX, offY int
	if overlay.ColorMode != palette.ModeTrueColor && overlay.DitherMode == palette.DitherBayer {
		offX, offY = worldBayerOffset(buf.VP, buf.W, buf.H)
	}
	var monoLo, monoHi float64
	if overlay.ColorMode == palette.ModeMono && !overlay.GlyphMode.IsRamp() && overlay.DitherMode == palette.DitherBayer {
		monoLo, monoHi, _ = buf.LogEscapeRange()
	}

	putStyled := func(x, row int, ch string, bg, fg color.Color) {
		if overlay.ColorMode == palette.ModeMono {
			s.Put(x, row, ch, st)
			return
		}
		s.Put(x, row, ch, st.Background(bg).Foreground(fg))
	}

	sampleAt := func(bx, by int) color.Color {
		return pixelColor(buf, by*buf.W+bx, bx, by, offX, offY, monoLo, monoHi, pal, overlay, effScale)
	}

	wideRamp := 1
	switch {
	case overlay.GlyphMode.IsRamp():
		ramp := palette.DefaultASCIIRamp
		cellWidth := 1
		switch overlay.GlyphMode {
		case palette.GlyphASCIIFine:
			ramp = palette.DefaultASCIIFineRamp
		case palette.GlyphCustom:
			if overlay.CustomGlyphs != "" {
				ramp, cellWidth = palette.SplitRamp(overlay.CustomGlyphs)
			}
		}
		wideRamp = cellWidth
		rampLo, rampHi, _ := buf.LogEscapeRange()
		const fineDimBG = 0.20
		putRampCell := func(x, row int, ch string, cellSt tcell.Style) {
			_, putW := s.Put(x, row, ch, cellSt)
			gw := palette.GlyphWidth(ch)
			if putW > 0 && putW < gw {
				// Work around tcell/displaywidth reporting width 1 for wide
				// emoji (such as text-default bases with skin-tone modifiers
				// like ✌🏼): clear and lock the continuation cells so tcell
				// skips drawing them and emits an explicit cursor move for
				// the following cell instead of shifting the rest of the row.
				for dx := putW; dx < gw && x+dx < sw; dx++ {
					s.Put(x+dx, row, " ", cellSt)
					s.LockRegion(x+dx, row, 1, 1, true)
				}
			}
			if cellWidth > 1 {
				for dx := gw; dx < cellWidth && x+dx < sw; dx++ {
					s.Put(x+dx, row, " ", cellSt)
				}
			}
		}
		for row := range sh {
			sy := (row * buf.H) / sh
			rowOff := sy * buf.W
			for x := 0; x < sw; x += cellWidth {
				if cellWidth > 1 && x+cellWidth > sw {
					for tx := x; tx < sw; tx++ {
						s.Put(tx, row, " ", st)
					}
					break
				}
				sx := (x * buf.W) / sw
				i := rowOff + sx
				v := buf.Vals[i]
				if buf.States[i] == fractal.PixelEmpty {
					v = -1
				}
				ch := palette.RampGlyphRange(v, buf.MaxIter, rampLo, rampHi, ramp, overlay.Invert)
				if overlay.ColorMode == palette.ModeMono {
					putRampCell(x, row, ch, st)
					continue
				}
				isFineTrueColor := overlay.GlyphMode == palette.GlyphASCIIFine && overlay.ColorMode == palette.ModeTrueColor
				isDimBG := isFineTrueColor || (overlay.GlyphMode == palette.GlyphCustom && cellWidth > 1 && overlay.ColorMode == palette.ModeTrueColor)
				if ch == " " && !isDimBG {
					putRampCell(x, row, ch, st)
					continue
				}
				fg := pixelColor(buf, i, sx, sy, offX, offY, monoLo, monoHi, pal, overlay, effScale)
				bg := color.Default
				if v < 0 {
					// Interior non-space glyphs use the terminal's default
					// foreground on its default background so they stay
					// readable on both dark and light themes.
					fg = color.Default
				} else if isDimBG {
					r, g, b := fg.RGB()
					bg = color.NewRGBColor(
						int32(math.Round(float64(overlay.Background.R)+float64(r-overlay.Background.R)*fineDimBG)),
						int32(math.Round(float64(overlay.Background.G)+float64(g-overlay.Background.G)*fineDimBG)),
						int32(math.Round(float64(overlay.Background.B)+float64(b-overlay.Background.B)*fineDimBG)),
					)
				}
				if ch == " " {
					putRampCell(x, row, ch, st.Background(bg))
					continue
				}
				putRampCell(x, row, ch, st.Background(bg).Foreground(fg))
			}
		}
	case overlay.GlyphMode == palette.GlyphBraille:
		subW, subH := sw*2, sh*4
		dotBits := [8]rune{0x01, 0x08, 0x02, 0x10, 0x04, 0x20, 0x40, 0x80}
		for row := range sh {
			y0 := ((row*4 + 0) * buf.H) / subH
			y1 := ((row*4 + 1) * buf.H) / subH
			y2 := ((row*4 + 2) * buf.H) / subH
			y3 := ((row*4 + 3) * buf.H) / subH
			for x := range sw {
				x0 := ((x*2 + 0) * buf.W) / subW
				x1 := ((x*2 + 1) * buf.W) / subW
				cs := [8]color.Color{
					sampleAt(x0, y0), sampleAt(x1, y0),
					sampleAt(x0, y1), sampleAt(x1, y1),
					sampleAt(x0, y2), sampleAt(x1, y2),
					sampleAt(x0, y3), sampleAt(x1, y3),
				}
				if overlay.ColorMode != palette.ModeTrueColor {
					var mask rune
					fg := color.Default
					bestCount := 0
					for k, c := range cs {
						if overlay.ColorMode == palette.ModeMono {
							if c == color.White {
								mask |= dotBits[k]
							}
							continue
						}
						if c == color.Default {
							continue
						}
						mask |= dotBits[k]
						count := 0
						for _, other := range cs {
							if other == c {
								count++
							}
						}
						if count > bestCount {
							bestCount = count
							fg = c
						}
					}
					ch := " "
					if mask != 0 {
						ch = string(0x2800 | mask)
					}
					putStyled(x, row, ch, color.Default, fg)
					continue
				}
				ch, bg, fg := palette.BrailleBlockCellBG(cs, overlay.Background)
				putStyled(x, row, ch, bg, fg)
			}
		}
	case overlay.GlyphMode.IsQuadrant():
		subW, subH := sw*2, sh*2
		for row := range sh {
			topY := ((row*2 + 0) * buf.H) / subH
			botY := ((row*2 + 1) * buf.H) / subH
			for x := range sw {
				leftX := ((x*2 + 0) * buf.W) / subW
				rightX := ((x*2 + 1) * buf.W) / subW
				ul := sampleAt(leftX, topY)
				ur := sampleAt(rightX, topY)
				ll := sampleAt(leftX, botY)
				lr := sampleAt(rightX, botY)
				if overlay.ColorMode == palette.ModeMono {
					mask := 0
					if ul == color.White {
						mask |= 1 << 0
					}
					if ur == color.White {
						mask |= 1 << 1
					}
					if ll == color.White {
						mask |= 1 << 2
					}
					if lr == color.White {
						mask |= 1 << 3
					}
					s.Put(x, row, palette.QuadrantGlyph(mask), st)
					continue
				}
				ch, bg, fg := palette.QuadrantBlockCellBG(ul, ur, ll, lr, overlay.Background)
				putStyled(x, row, ch, bg, fg)
			}
		}
	default:
		// Standard 1x2 lower half-blocks.
		subH := sh * 2
		for row := range sh {
			topY := ((row*2 + 0) * buf.H) / subH
			botY := ((row*2 + 1) * buf.H) / subH
			for x := range sw {
				bx := (x * buf.W) / sw
				bg := sampleAt(bx, topY)
				fg := sampleAt(bx, botY)
				if overlay.ColorMode == palette.ModeMono {
					topOn := bg == color.White
					botOn := fg == color.White
					ch := " "
					switch {
					case topOn && botOn:
						ch = "█"
					case topOn:
						ch = "▀"
					case botOn:
						ch = "▄"
					}
					s.Put(x, row, ch, st)
					continue
				}
				if bg == color.Default && fg == color.Default {
					putStyled(x, row, " ", color.Default, color.Default)
				} else if fg == color.Default {
					// Keep color.Default in the bg slot (SGR 49) by flipping to an upper half-block.
					putStyled(x, row, upperHalfBlock, color.Default, bg)
				} else {
					putStyled(x, row, lowerHalfBlock, bg, fg)
				}
			}
		}
	}

	if overlay.Selection.Active {
		drawSelectionBox(s, overlay.Selection, wideRamp)
	}
	if overlay.Status != "" {
		drawStatusPill(s, overlay.Status, wideRamp)
	} else if overlay.HUD != "" {
		drawStatusPill(s, overlay.HUD, wideRamp)
	}
	if overlay.ShowBookmarks {
		drawBookmarksOverlay(s, overlay.BookmarkIdx, wideRamp)
	}
	if overlay.ShowHelp {
		drawHelpOverlay(s, wideRamp)
	}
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

func drawStatusPill(s tcell.Screen, msg string, cellWidth int) {
	sw, sh := s.Size()
	if sw < 4 || sh < 1 || msg == "" {
		return
	}
	pill := " " + msg + " "
	pillW := 0
	for _, g := range func() []string { gs, _ := palette.SplitRamp(pill); return gs }() {
		pillW += palette.GlyphWidth(g)
	}
	endX := min(max(pillW-1, 0), sw-1)
	s.LockRegion(0, sh-1, endX+1, 1, false)
	clearWideEdges(s, 0, endX, sh-1, sh-1, sw, cellWidth)
	st := tcell.StyleDefault.Background(color.Black).Foreground(color.Yellow).Bold(true)
	putClipped(s, 0, sh-1, sw, pill, st)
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
	{key: "Dither", desc: "d / D (toggle mono/16/256 Bayer)"},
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

	bgColor := color.Black
	borderStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Aqua)
	titleStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	keyStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Yellow).Bold(true)
	descStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.White)
	sepStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Teal)
	footerStyle := tcell.StyleDefault.Background(bgColor).Foreground(color.Silver)

	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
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

func drawBookmarksOverlay(s tcell.Screen, selectedIdx int, cellWidth int) {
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

	clearWideEdges(s, x0, x0+w-1, y0, y0+h-1, sw, cellWidth)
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
