// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bufio"
	"io"
	"runtime"
	"strconv"

	"github.com/clipperhouse/uax29/v2/graphemes"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

const (
	// DefaultPrintWidth and DefaultPrintHeight are used in print mode
	// when --print is given without WxH and stdout is not a TTY.
	DefaultPrintWidth  = 80
	DefaultPrintHeight = 23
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

func (c *captureScreen) LockRegion(int, int, int, int, bool) {}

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
	// In --print mode, --attrs auto keeps mono output pure plain text (no ANSI
	// escapes) while enabling SGR attributes for color output.
	if opts.AttrMode == palette.AttrAuto && caps.ColorMode == palette.ModeMono {
		opts.AttrMode = palette.AttrOff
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
	if usesQuincunxSS(caps.ColorMode, snap.Overlay.PaletteIdx, snap.Overlay.GlyphMode) {
		fractal.SupersampleEdges(buf, runtime.NumCPU(), nil, nil)
	}

	shading := app.ShadingSnapshot()
	overlay := OverlayState{ShadingState: shading}

	cs := newCaptureScreen(cols, rows)
	PresentBuffer(cs, buf, overlay)

	return writeCaptureScreen(w, cs, caps.ColorMode, shading.UseAttrs)
}

func writeCaptureScreen(w io.Writer, cs *captureScreen, mode palette.ColorMode, useAttrs bool) error {
	bw := bufio.NewWriter(w)
	plain := mode == palette.ModeMono && !useAttrs
	emitColors := mode != palette.ModeMono

	for y := range cs.h {
		var prevFG, prevBG color.Color
		hasFG, hasBG := false, false
		prevBold, prevDim := false, false
		anySGR := false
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
				bold := cell.style.HasBold()
				dim := cell.style.HasDim()
				// Weight attributes (bold/dim) are invisible on spaces;
				// preserve the previous weight to avoid redundant transitions.
				if ch == " " {
					bold = prevBold
					dim = prevDim
				}
				needResetWeight := (prevBold && !bold) || (prevDim && !dim)
				needBold := bold && (!prevBold || needResetWeight)
				needDim := dim && (!prevDim || needResetWeight)

				var fg, bg color.Color
				needFG, needBG := false, false
				if emitColors {
					fg = cell.style.GetForeground()
					bg = cell.style.GetBackground()
					needFG = ch != " " && (!hasFG || fg != prevFG)
					needBG = !hasBG || bg != prevBG
				}

				if needResetWeight || needBold || needDim || needFG || needBG {
					writeSGRDiff(bw, needResetWeight, needBold, needDim, fg, needFG, bg, needBG, mode)
					prevBold, prevDim = bold, dim
					if needFG {
						prevFG = fg
						hasFG = true
					}
					if needBG {
						prevBG = bg
						hasBG = true
					}
					anySGR = true
				}
			}
			if _, err := bw.WriteString(ch); err != nil {
				return err
			}
		}
		if !plain && anySGR {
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

func writeSGRDiff(bw *bufio.Writer, resetWeight, bold, dim bool, fg color.Color, emitFG bool, bg color.Color, emitBG bool, mode palette.ColorMode) {
	// bufio.Writer retains any write error and surfaces it on the caller's Flush.
	_, _ = bw.WriteString("\x1b[")
	needSep := false
	writeCode := func(code string) {
		if needSep {
			_ = bw.WriteByte(';')
		}
		_, _ = bw.WriteString(code)
		needSep = true
	}
	if resetWeight {
		writeCode("22")
	}
	if bold {
		writeCode("1")
	}
	if dim {
		writeCode("2")
	}
	if emitFG {
		if needSep {
			_ = bw.WriteByte(';')
		}
		writeColorParam(bw, fg, false, mode)
		needSep = true
	}
	if emitBG {
		if needSep {
			_ = bw.WriteByte(';')
		}
		writeColorParam(bw, bg, true, mode)
	}
	_ = bw.WriteByte('m')
}

func writeColorParam(bw *bufio.Writer, c color.Color, isBG bool, mode palette.ColorMode) {
	if c == color.Default || c == color.None || !c.Valid() {
		if isBG {
			_, _ = bw.WriteString("49")
		} else {
			_, _ = bw.WriteString("39")
		}
		return
	}
	if mode == palette.ModeTrueColor && c.IsRGB() {
		r, g, b := c.RGB()
		if isBG {
			_, _ = bw.WriteString("48;2;")
		} else {
			_, _ = bw.WriteString("38;2;")
		}
		_, _ = bw.WriteString(strconv.Itoa(int(r)))
		_ = bw.WriteByte(';')
		_, _ = bw.WriteString(strconv.Itoa(int(g)))
		_ = bw.WriteByte(';')
		_, _ = bw.WriteString(strconv.Itoa(int(b)))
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
		_, _ = bw.WriteString(strconv.Itoa(code))
		return
	}
	if mode == palette.Mode256 {
		if c >= color.XTerm0 && c < color.XTerm0+256 {
			idx := int(c - color.XTerm0)
			if isBG {
				_, _ = bw.WriteString("48;5;")
			} else {
				_, _ = bw.WriteString("38;5;")
			}
			_, _ = bw.WriteString(strconv.Itoa(idx))
			return
		}
	}
	// Fallback for RGB colors in indexed modes.
	r, g, b := c.RGB()
	if isBG {
		_, _ = bw.WriteString("48;2;")
	} else {
		_, _ = bw.WriteString("38;2;")
	}
	_, _ = bw.WriteString(strconv.Itoa(int(r)))
	_ = bw.WriteByte(';')
	_, _ = bw.WriteString(strconv.Itoa(int(g)))
	_ = bw.WriteByte(';')
	_, _ = bw.WriteString(strconv.Itoa(int(b)))
}
