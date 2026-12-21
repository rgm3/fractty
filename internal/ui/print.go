// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"runtime"
	"strconv"
	"strings"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

const (
	// DefaultPrintWidth and DefaultPrintHeight are used in print/output mode
	// when --size is omitted and stdout is not a TTY.
	DefaultPrintWidth  = 80
	DefaultPrintHeight = 24
)

// captureScreen is a minimal in-memory tcell.Screen used by Print to capture
// PresentBuffer output without touching a real terminal.
type captureScreen struct {
	tcell.Screen
	w, h  int
	cells []captureCell
}

type captureCell struct {
	str   string
	style tcell.Style
	skip  bool // true for trailing continuation cells of wide glyphs
}

func newCaptureScreen(w, h int) *captureScreen {
	return &captureScreen{
		w:     w,
		h:     h,
		cells: make([]captureCell, w*h),
	}
}

func (c *captureScreen) Size() (int, int) { return c.w, c.h }

func (c *captureScreen) Put(x, y int, str string, style tcell.Style) (string, int) {
	if str == "" {
		return "", 0
	}
	it := graphemes.FromString(str)
	if !it.Next() {
		return "", 0
	}
	g := it.Value()
	gw := palette.GlyphWidth(g)
	if x >= 0 && x < c.w && y >= 0 && y < c.h {
		rowOff := y * c.w
		c.cells[rowOff+x] = captureCell{str: g, style: style}
		for k := 1; k < gw && x+k < c.w; k++ {
			c.cells[rowOff+x+k] = captureCell{skip: true}
		}
	}
	return str[len(g):], gw
}

func (c *captureScreen) Show() {}

// Print renders a single static frame synchronously at cols x rows cells and
// writes it to w without initializing a real terminal screen. Mono mode emits
// plain UTF-8 text; 16, 256, and truecolor modes emit ANSI SGR sequences.
func Print(w io.Writer, opts config.Options, cols, rows int, detected palette.TerminalCaps) error {
	if cols < 1 {
		cols = DefaultPrintWidth
	}
	if rows < 1 {
		rows = DefaultPrintHeight
	}

	app := NewState()
	caps := palette.ParseColorMode(opts.ColorMode, detected)
	app.SetCaps(caps)
	app.SetMaxCaps(detected)
	if opts.PaletteIndex < 0 {
		opts.PaletteIndex = palette.RandomIndexForMode(caps.ColorMode)
	}
	app.ApplyStartupOptions(cols, rows, opts)

	snap := app.Snapshot()
	sx, sy := snap.Overlay.GlyphMode.SubpixelScale()
	bufW, subH := cols*sx, rows*sy

	buf := fractal.NewFrameBufferWithIter(bufW, subH, snap.VP, snap.MaxIter)
	fractal.RefineBuffer(buf, nil, nil)
	for app.AutoTuneIterations(snap.Generation, buf.IterStats()) {
		snap = app.Snapshot()
		next := fractal.NewFrameBufferWithIter(bufW, subH, snap.VP, snap.MaxIter)
		next.ReprojectFrom(buf)
		buf = next
		fractal.RefineBuffer(buf, nil, nil)
	}
	app.UpdateAutoColorScale(snap.Generation, buf)
	if caps.ColorMode == palette.ModeTrueColor && !snap.Overlay.GlyphMode.IsRamp() {
		fractal.SupersampleEdges(buf, runtime.NumCPU(), nil, nil)
	}

	overlay := app.OverlaySnapshot()
	overlay.Status = ""
	overlay.HUD = ""
	overlay.ShowBookmarks = false
	overlay.ShowHelp = false
	overlay.Selection = SelectionBox{}

	cs := newCaptureScreen(cols, rows)
	PresentBuffer(cs, buf, overlay)

	var meta string
	if caps.ColorMode != palette.ModeMono {
		meta = formatReconstructCommand(snap, opts, cols, rows)
	}
	return writeCaptureScreen(w, cs, caps.ColorMode, meta)
}

func posixShellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	hasNonASCII := false
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			safe = false
			hasNonASCII = true
			break
		}
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' || r == '.' || r == ',' || r == '/' || r == ':' || r == '+') {
			safe = false
		}
	}
	if safe {
		return s
	}
	if !hasNonASCII {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return ansiCQuoteASCII(s)
}

// ansiCQuoteASCII formats s as a 7-bit printable ASCII $'...' string using
// \uXXXX / \UXXXXXXXX escapes for non-ASCII runes so ECMA-48 APC/ST payloads
// never contain raw C1 bytes (such as 0x9C) inside UTF-8 sequences.
func ansiCQuoteASCII(s string) string {
	var b strings.Builder
	b.WriteString("$'")
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\'':
			b.WriteString(`\'`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r <= 0x7e:
			b.WriteRune(r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

func escapeCustomGlyphs(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r == '\\' || r == ']' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func coordPrecision(zoom float64) int {
	if zoom <= 1 {
		return 4
	}
	return min(max(int(math.Ceil(math.Log10(zoom)))+3, 4), 28)
}

func formatCoord(d fractal.DD, prec int) string {
	s := d.Format(prec)
	if strings.ContainsRune(s, '.') {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

func formatReconstructCommand(snap RenderSnapshot, opts config.Options, cols, rows int) string {
	ov := snap.Overlay
	zoom := snap.VP.Zoom()
	prec := coordPrecision(zoom)
	parts := []string{
		"fractty",
		"--print",
		"--center", formatCoord(snap.VP.CX, prec) + "," + formatCoord(snap.VP.CY, prec),
		"--zoom", fmt.Sprintf("%.6g", zoom),
		"--color", ov.ColorMode.String(),
		"--size", fmt.Sprintf("%dx%d", cols, rows),
	}
	if ov.ColorMode != palette.ModeMono {
		parts = append(parts, "--palette", posixShellQuote(palette.At(ov.PaletteIdx).Name))
	}
	if ov.ColorMode == palette.Mode16 || ov.ColorMode == palette.Mode256 {
		parts = append(parts, "--dither", ov.DitherMode.String())
	}
	if ov.GlyphMode == palette.GlyphCustom {
		parts = append(parts, "--glyphs", posixShellQuote("["+escapeCustomGlyphs(ov.CustomGlyphs)+"]"))
	} else {
		parts = append(parts, "--glyphs", ov.GlyphMode.String())
	}
	if ov.Invert {
		parts = append(parts, "--invert")
	}
	if opts.IterOverride > 0 {
		parts = append(parts, "--iter", strconv.Itoa(opts.IterOverride))
	}
	if opts.HasCharAspect {
		parts = append(parts, "--aspect", fmt.Sprintf("%.2f", opts.CharAspect))
	}
	if opts.HasBackground {
		parts = append(parts, "--bg", fmt.Sprintf("%02x%02x%02x", ov.Background.R, ov.Background.G, ov.Background.B))
	}
	return strings.Join(parts, " ")
}

func writeCaptureScreen(w io.Writer, cs *captureScreen, mode palette.ColorMode, apcMeta string) error {
	bw := bufio.NewWriter(w)
	plain := mode == palette.ModeMono

	for y := range cs.h {
		var prevFG, prevBG color.Color
		hasFG, hasBG := false, false
		rowOff := y * cs.w
		for x := range cs.w {
			cell := cs.cells[rowOff+x]
			if cell.skip {
				continue
			}
			ch := cell.str
			if ch == "" {
				ch = " "
			}
			if !plain {
				fg := cell.style.GetForeground()
				bg := cell.style.GetBackground()
				// Foreground color is invisible on plain space cells, so only track/emit
				// bg changes for spaces and emit fg/bg independently when they change.
				needFG := ch != " " && (!hasFG || fg != prevFG)
				needBG := !hasBG || bg != prevBG
				if needFG || needBG {
					writeSGRDiff(bw, fg, needFG, bg, needBG, mode)
					if needFG {
						prevFG = fg
						hasFG = true
					}
					if needBG {
						prevBG = bg
						hasBG = true
					}
				}
			}
			if _, err := bw.WriteString(ch); err != nil {
				return err
			}
		}
		if !plain && (hasFG || hasBG) {
			if _, err := bw.WriteString("\x1b[0m"); err != nil {
				return err
			}
		}
		if err := bw.WriteByte('\n'); err != nil {
			return err
		}
	}
	if !plain && apcMeta != "" {
		if _, err := bw.WriteString("\x1b_" + apcMeta + "\x1b\\"); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func writeSGRDiff(bw *bufio.Writer, fg color.Color, emitFG bool, bg color.Color, emitBG bool, mode palette.ColorMode) {
	bw.WriteString("\x1b[")
	if emitFG {
		writeColorParam(bw, fg, false, mode)
	}
	if emitFG && emitBG {
		bw.WriteByte(';')
	}
	if emitBG {
		writeColorParam(bw, bg, true, mode)
	}
	bw.WriteByte('m')
}

func writeColorParam(bw *bufio.Writer, c color.Color, isBG bool, mode palette.ColorMode) {
	if c == color.Default || c == color.None || !c.Valid() {
		if isBG {
			bw.WriteString("49")
		} else {
			bw.WriteString("39")
		}
		return
	}
	if mode == palette.ModeTrueColor && c.IsRGB() {
		r, g, b := c.RGB()
		if isBG {
			bw.WriteString("48;2;")
		} else {
			bw.WriteString("38;2;")
		}
		bw.WriteString(strconv.Itoa(int(r)))
		bw.WriteByte(';')
		bw.WriteString(strconv.Itoa(int(g)))
		bw.WriteByte(';')
		bw.WriteString(strconv.Itoa(int(b)))
		return
	}
	// Check the 16 standard ANSI slots before 38;5;N / 48;5;N: indices 0-15
	// refer to the exact same themeable palette slots either way, and short
	// SGR codes (e.g. 40 vs 48;5;0) save 4 bytes per transition.
	if c >= color.XTerm0 && c < color.XTerm0+16 {
		idx := int(c - color.XTerm0)
		var code int
		if idx < 8 {
			if isBG {
				code = 40 + idx
			} else {
				code = 30 + idx
			}
		} else {
			if isBG {
				code = 100 + (idx - 8)
			} else {
				code = 90 + (idx - 8)
			}
		}
		bw.WriteString(strconv.Itoa(code))
		return
	}
	if mode == palette.Mode256 {
		if c >= color.XTerm0 && c < color.XTerm0+256 {
			idx := int(c - color.XTerm0)
			if isBG {
				bw.WriteString("48;5;")
			} else {
				bw.WriteString("38;5;")
			}
			bw.WriteString(strconv.Itoa(idx))
			return
		}
	}
	// Fallback for RGB colors in indexed modes.
	r, g, b := c.RGB()
	if isBG {
		bw.WriteString("48;2;")
	} else {
		bw.WriteString("38;2;")
	}
	bw.WriteString(strconv.Itoa(int(r)))
	bw.WriteByte(';')
	bw.WriteString(strconv.Itoa(int(g)))
	bw.WriteByte(';')
	bw.WriteString(strconv.Itoa(int(b)))
}
