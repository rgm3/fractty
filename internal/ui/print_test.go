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
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("mono print output must not contain ANSI escapes")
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
