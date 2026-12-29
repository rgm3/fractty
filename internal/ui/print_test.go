// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func TestPrintMonoBinaryMask(t *testing.T) {
	var buf bytes.Buffer
	opts := config.Options{
		ColorMode:    "mono",
		GlyphMode:    palette.GlyphCustom,
		CustomGlyphs: " *",
		HasGlyphMode: true,
		PaletteIndex: -1,
		Print:        true,
	}
	caps := palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono}
	if err := Print(&buf, opts, 30, 12, caps); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	if strings.Contains(out, "\x1b[") || strings.Contains(out, "\x1b_") {
		t.Fatalf("mono print output must not contain ANSI or APC escapes")
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 12 {
		t.Fatalf("got %d lines, want 12", len(lines))
	}
	for y, line := range lines {
		if len([]rune(line)) != 30 {
			t.Fatalf("line %d len=%d, want 30", y, len([]rune(line)))
		}
	}
	if !strings.Contains(out, "*") || !strings.Contains(out, " ") {
		t.Fatalf("expected both '*' and ' ' in binary mask output, got:\n%s", out)
	}
}

func TestPrintTrueColorEmitsANSI(t *testing.T) {
	var buf bytes.Buffer
	opts := config.Options{
		ColorMode:    "truecolor",
		GlyphMode:    palette.GlyphHalf,
		HasGlyphMode: true,
		PaletteIndex: 0,
		Print:        true,
	}
	caps := palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}
	if err := Print(&buf, opts, 16, 8, caps); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "\x1b[") || !strings.Contains(out, "\x1b[0m\n") {
		t.Fatalf("expected ANSI escape sequences and line resets in truecolor output")
	}
	if strings.Contains(out, "\x1b_") {
		t.Fatalf("did not expect APC metadata in truecolor output")
	}
}

func TestPrintTwoCharMaskInColorIsVisible(t *testing.T) {
	var buf bytes.Buffer
	opts := config.Options{
		ColorMode:    "truecolor",
		GlyphMode:    palette.GlyphCustom,
		CustomGlyphs: " *",
		HasGlyphMode: true,
		PaletteIndex: 0,
		Print:        true,
	}
	caps := palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}
	if err := Print(&buf, opts, 30, 12, caps); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	// Interior '*' cells must be drawn with the terminal's default foreground
	// (SGR 39) on default background (49) so they remain visible on both dark
	// and light themes.
	if !strings.Contains(out, "\x1b[39m*") && !strings.Contains(out, "\x1b[39;49m*") {
		t.Fatalf("expected visible default foreground (SGR 39) for interior '*' in color mode, got:\n%q", out)
	}
}

func TestPrintCompactANSISkipsSpaceFGAndShortCodes(t *testing.T) {
	var buf bytes.Buffer
	opts := config.Options{
		ColorMode:    "256",
		GlyphMode:    palette.GlyphCustom,
		CustomGlyphs: " *",
		HasGlyphMode: true,
		PaletteIndex: 0,
		Print:        true,
	}
	caps := palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256}
	if err := Print(&buf, opts, 78, 37, caps); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	// Space-only cells must never emit 256-color foreground codes or verbose 48;5;0.
	if strings.Contains(out, "38;5;") {
		t.Fatalf("expected 2-char mask in 256-color mode not to emit 38;5; codes for invisible space fg")
	}
	if strings.Contains(out, "48;5;0") {
		t.Fatalf("expected default background to use compact SGR 49 instead of 48;5;0")
	}
	if !strings.Contains(out, "\x1b[49m") || !strings.Contains(out, "\x1b[39m*") {
		t.Fatalf("expected compact \\x1b[49m and \\x1b[39m* sequences, got:\n%q", out)
	}
}

func TestPrintWideAndMultiRuneEmojiAlignment(t *testing.T) {
	var buf bytes.Buffer
	opts := config.Options{
		ColorMode:    "mono",
		GlyphMode:    palette.GlyphCustom,
		CustomGlyphs: " ❤️",
		HasGlyphMode: true,
		PaletteIndex: -1,
		Print:        true,
	}
	caps := palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono}
	if err := Print(&buf, opts, 31, 12, caps); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "❤️") {
		t.Fatalf("expected intact multi-rune '❤️' in output, got:\n%s", out)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 12 {
		t.Fatalf("got %d lines, want 12", len(lines))
	}
	for y, line := range lines {
		glyphs, _ := palette.SplitRamp(line)
		w := 0
		for _, g := range glyphs {
			w += palette.GlyphWidth(g)
		}
		if w != 31 {
			t.Fatalf("line %d display width = %d, want 31 (%q)", y, w, line)
		}
	}
}

func TestPrintWideCustomRampGetsDimmedTrueColorBG(t *testing.T) {
	var buf bytes.Buffer
	opts := config.Options{
		ColorMode:    "truecolor",
		GlyphMode:    palette.GlyphCustom,
		CustomGlyphs: "🌑🌒🌓🌔🌕",
		HasGlyphMode: true,
		PaletteIndex: 0,
		IterOverride: 24,
		Print:        true,
	}
	caps := palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}
	if err := Print(&buf, opts, 24, 8, caps); err != nil {
		t.Fatalf("Print: %v", err)
	}
	out := buf.String()
	// Exterior wide custom-ramp cells should emit 24-bit background tinting (48;2;...)
	// rather than staying flat black (40) everywhere.
	if !strings.Contains(out, ";48;2;") && !strings.Contains(out, "\x1b[48;2;") {
		t.Fatalf("expected dimmed truecolor background (48;2;...) for wide custom ramp")
	}
}

func TestClearWideEdgesBlanksBisectedHalfCells(t *testing.T) {
	cs := newCaptureScreen(10, 4)
	for y := range 4 {
		for x := 0; x < 10; x += 2 {
			cs.Put(x, y, "🌑", cs.cells[0].style)
		}
	}
	// Box spanning odd left edge x0=3 to even right edge x1=6 touches wide cells [2,3] and [6,7].
	clearWideEdges(cs, 3, 6, 1, 2, 10, 2)
	for _, y := range []int{1, 2} {
		for _, x := range []int{2, 3, 6, 7} {
			if got := cs.cells[y*10+x].str; got != " " {
				t.Fatalf("row %d col %d = %q, want blanked space", y, x, got)
			}
		}
		// Untouched emoji at col 0 stays intact.
		if got := cs.cells[y*10+0].str; got != "🌑" {
			t.Fatalf("row %d col 0 = %q, want intact emoji", y, got)
		}
	}
	// Even left edge x0=2 and odd right edge x1=7 must also clear their full wide cells [2,3] and [6,7].
	cs2 := newCaptureScreen(10, 4)
	for x := 0; x < 10; x += 2 {
		cs2.Put(x, 1, "🌑", cs2.cells[0].style)
	}
	clearWideEdges(cs2, 2, 7, 1, 1, 10, 2)
	for _, x := range []int{2, 3, 6, 7} {
		if got := cs2.cells[10+x].str; got != " " {
			t.Fatalf("even/odd edge col %d = %q, want blanked space", x, got)
		}
	}
}

func TestApplyStartupOptionsLowIterAndAspect(t *testing.T) {
	app := NewState()
	app.ApplyStartupOptions(132, 60, config.Options{
		HasCustomCenter: true,
		CenterRe:        fractal.DDFromFloat(-0.75),
		CenterIm:        fractal.DDFromFloat(0),
		Zoom:            1.15,
		IterOverride:    24,
		HasCharAspect:   true,
		CharAspect:      0.60,
	})
	if got := app.Snapshot().MaxIter; got != 24 {
		t.Fatalf("Snapshot().MaxIter = %d, want 24", got)
	}
	if got := app.CharAspectRatio(); got != 0.60 {
		t.Fatalf("CharAspectRatio() = %v, want 0.60", got)
	}
}

func TestPrintSmallMonoMOTDBanner(t *testing.T) {
	// Locks in the exact output for the small monochrome login-banner/MOTD preset:
	// fractty --center -0.875,0 --zoom 1.37 --iter 100 --aspect 0.58 --glyphs "[ *]" --color mono --print 25x11
	args := []string{
		"--center", "-0.875,0",
		"--zoom", "1.37",
		"--iter", "100",
		"--aspect", "0.58",
		"--glyphs", "[ *]",
		"--color", "mono",
		"--print", "25x11",
	}
	var stderr bytes.Buffer
	opts, err := config.ParseFlags(args, &stderr)
	if err != nil {
		t.Fatalf("ParseFlags: %v (stderr: %s)", err, stderr.String())
	}
	if !opts.Print || opts.Width != 25 || opts.Height != 11 {
		t.Fatalf("unexpected print options: print=%v size=%dx%d", opts.Print, opts.Width, opts.Height)
	}

	var buf bytes.Buffer
	caps := palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono}
	if err := Print(&buf, opts, opts.Width, opts.Height, caps); err != nil {
		t.Fatalf("Print: %v", err)
	}

	const want = "                    *    \n" +
		"                    *    \n" +
		"                *********\n" +
		"              ***********\n" +
		"         **** ***********\n" +
		" *********************** \n" +
		"         **** ***********\n" +
		"              ***********\n" +
		"                *********\n" +
		"                    *    \n" +
		"                    *    \n"

	if got := buf.String(); got != want {
		t.Fatalf("banner output mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestPrintAttrs(t *testing.T) {
	monoCaps := palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono}
	opts := config.Options{
		ColorMode: "mono", GlyphMode: palette.GlyphASCIIFine, HasGlyphMode: true,
		AttrMode: palette.AttrAuto, PaletteIndex: -1, Print: true,
	}
	// Mono --attrs auto stays plain text; --attrs on emits dim/bold without color codes.
	var buf bytes.Buffer
	if err := Print(&buf, opts, 40, 16, monoCaps); err != nil {
		t.Fatalf("mono auto: %v", err)
	}
	if strings.Contains(buf.String(), "\x1b[") {
		t.Fatal("mono --attrs auto should emit plain text")
	}

	buf.Reset()
	opts.AttrMode = palette.AttrOn
	if err := Print(&buf, opts, 40, 16, monoCaps); err != nil {
		t.Fatalf("mono on: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "\x1b[2m") || !strings.Contains(out, "\x1b[1m") || strings.Contains(out, "38;") || strings.Contains(out, "49") {
		t.Fatalf("mono --attrs on should emit dim/bold without color codes, got %q", out)
	}

	// Truecolor emits bold on the dense top end without dim.
	buf.Reset()
	opts.ColorMode, opts.AttrMode, opts.PaletteIndex = "truecolor", palette.AttrAuto, 0
	if err := Print(&buf, opts, 48, 20, palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}); err != nil {
		t.Fatalf("truecolor: %v", err)
	}
	out = buf.String()
	if !strings.Contains(out, "\x1b[1;") && !strings.Contains(out, "\x1b[1m") {
		t.Fatal("expected Bold (SGR 1) in truecolor ascii-fine output")
	}
	if strings.Contains(out, "\x1b[2m") || strings.Contains(out, "\x1b[2;") {
		t.Fatal("did not expect Dim (SGR 2) in truecolor ascii-fine output")
	}
}
