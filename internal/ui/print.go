// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bufio"
	"io"
	"runtime"
	"strconv"
	"unicode/utf8"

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
	_, size := utf8.DecodeRuneInString(str)
	if x >= 0 && x < c.w && y >= 0 && y < c.h {
		c.cells[y*c.w+x] = captureCell{str: str[:size], style: style}
	}
	return str[size:], 1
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

	return writeCaptureScreen(w, cs, caps.ColorMode)
}

func writeCaptureScreen(w io.Writer, cs *captureScreen, mode palette.ColorMode) error {
	bw := bufio.NewWriter(w)
	plain := mode == palette.ModeMono

	for y := range cs.h {
		var prevFG, prevBG color.Color
		hasColor := false
		rowOff := y * cs.w
		for x := range cs.w {
			cell := cs.cells[rowOff+x]
			ch := cell.str
			if ch == "" {
				ch = " "
			}
			if !plain {
				fg := cell.style.GetForeground()
				bg := cell.style.GetBackground()
				if !hasColor || fg != prevFG || bg != prevBG {
					writeSGR(bw, fg, bg, mode)
					prevFG, prevBG = fg, bg
					hasColor = true
				}
			}
			if _, err := bw.WriteString(ch); err != nil {
				return err
			}
		}
		if !plain && hasColor {
			if _, err := bw.WriteString("\x1b[0m"); err != nil {
				return err
			}
		}
		if err := bw.WriteByte('\n'); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func writeSGR(bw *bufio.Writer, fg, bg color.Color, mode palette.ColorMode) {
	bw.WriteString("\x1b[")
	writeColorParam(bw, fg, false, mode)
	bw.WriteByte(';')
	writeColorParam(bw, bg, true, mode)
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
