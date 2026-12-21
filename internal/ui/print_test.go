// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rgm3/fractty/internal/config"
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
	if !strings.Contains(out, "\x1b_fractty --center -0.6,0 --zoom ") || !strings.Contains(out, " --print 16x8 ") || !strings.HasSuffix(out, "\x1b\\") {
		t.Fatalf("expected clean trailing APC/ST metadata in truecolor output, got suffix %q", out[max(0, len(out)-160):])
	}
}

func TestPosixShellQuoteAndEscapeCustomGlyphs(t *testing.T) {
	raw := ` .'"$!\` + "]"
	escaped := "[" + escapeCustomGlyphs(raw) + "]"
	quoted := posixShellQuote(escaped)
	want := `'[ .'\''"$!\\\]]'`
	if quoted != want {
		t.Fatalf("posixShellQuote(escaped) = %s, want %s", quoted, want)
	}
	// Confirm ParseGlyphMode round-trips the escaped ramp verbatim.
	mode, ramp, _, err := palette.ParseGlyphMode(escaped)
	if err != nil {
		t.Fatalf("ParseGlyphMode(%q): %v", escaped, err)
	}
	if mode != palette.GlyphCustom {
		t.Fatalf("got mode %v, want GlyphCustom", mode)
	}
	if got := strings.Join(ramp, ""); got != raw {
		t.Fatalf("round-tripped ramp = %q, want %q", got, raw)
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
	// Interior '*' cells must be drawn with a visible foreground (Silver = SGR 37)
	// on black background (40). Because fg is skipped on leading spaces, bg=40 is
	// emitted first and '*' only needs SGR 37 (or 37;40 if starting a row).
	if !strings.Contains(out, "\x1b[37m*") && !strings.Contains(out, "\x1b[37;40m*") {
		t.Fatalf("expected visible non-black foreground for interior '*' in color mode, got:\n%q", out)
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
		t.Fatalf("expected ANSI black background to use compact SGR 40 instead of 48;5;0")
	}
	if !strings.Contains(out, "\x1b[40m") || !strings.Contains(out, "\x1b[37m*") {
		t.Fatalf("expected compact \\x1b[40m and \\x1b[37m* sequences")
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

func TestPrintAPCMetadataUsesASCIIEscapesForEmojiAndHanzi(t *testing.T) {
	for _, ramp := range []string{"🤍💛🧡❤️💜🤎🖤", "一十口日月田晶龘", " ❤️"} {
		var buf bytes.Buffer
		opts := config.Options{
			ColorMode:    "truecolor",
			GlyphMode:    palette.GlyphCustom,
			CustomGlyphs: ramp,
			HasGlyphMode: true,
			PaletteIndex: 0,
			Print:        true,
		}
		caps := palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}
		if err := Print(&buf, opts, 20, 6, caps); err != nil {
			t.Fatalf("Print(%q): %v", ramp, err)
		}
		out := buf.String()
		start := strings.LastIndex(out, "\x1b_")
		end := strings.LastIndex(out, "\x1b\\")
		if start < 0 || end <= start {
			t.Fatalf("missing APC/ST metadata for ramp %q", ramp)
		}
		payload := out[start+2 : end]
		for i := range len(payload) {
			if payload[i] < 0x20 || payload[i] > 0x7e {
				t.Fatalf("APC payload for %q contains non-ASCII/control byte 0x%02x at %d: %q", ramp, payload[i], i, payload)
			}
		}
		if !strings.Contains(payload, "--glyphs $'[") {
			t.Fatalf("expected $'...' ANSI-C quoting in APC payload for %q, got %q", ramp, payload)
		}
	}
	// Verify literal backslash/bracket escaping survives $'...' quoting.
	got := posixShellQuote(`[a\\b\]` + "❤️")
	want := `$'[a\\\\b\\]\u2764\ufe0f'`
	if got != want {
		t.Fatalf("posixShellQuote = %q, want %q", got, want)
	}
}

func TestPrintAPCMetadataColorFlagsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		mode     string
		wantFlag string
		caps     palette.TerminalCaps
	}{
		{"16", "16", palette.TerminalCaps{Colors: 16, ColorMode: palette.Mode16}},
		{"256", "256", palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256}},
		{"truecolor", "truecolor", palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}},
	} {
		var buf bytes.Buffer
		opts := config.Options{
			ColorMode:    tc.mode,
			GlyphMode:    palette.GlyphHalf,
			HasGlyphMode: true,
			PaletteIndex: 0,
			Print:        true,
		}
		if err := Print(&buf, opts, 16, 6, tc.caps); err != nil {
			t.Fatalf("Print(%s): %v", tc.mode, err)
		}
		out := buf.String()
		start := strings.LastIndex(out, "\x1b_")
		end := strings.LastIndex(out, "\x1b\\")
		if start < 0 || end <= start {
			t.Fatalf("missing APC metadata for mode %s", tc.mode)
		}
		payload := out[start+2 : end]
		fields := strings.Fields(payload)
		if len(fields) < 2 || fields[0] != "fractty" {
			t.Fatalf("unexpected APC payload for mode %s: %q", tc.mode, payload)
		}
		var stderr bytes.Buffer
		parsed, err := config.ParseFlags(fields[1:], &stderr)
		if err != nil {
			t.Fatalf("APC payload for mode %s failed config.ParseFlags (%q): %v", tc.mode, payload, err)
		}
		if parsed.ColorMode != tc.wantFlag {
			t.Fatalf("APC mode %s parsed ColorMode=%q, want %q", tc.mode, parsed.ColorMode, tc.wantFlag)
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
		CenterRe:        -0.75,
		CenterIm:        0,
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
