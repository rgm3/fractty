// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func TestParseCenterAndBookmarks(t *testing.T) {
	re, im, err := ParseCenter(" -0.7436438870371587 , 0.13182590420531197 ")
	if err != nil || math.Abs(re-(-0.7436438870371587)) > 1e-12 || math.Abs(im-0.13182590420531197) > 1e-12 {
		t.Fatalf("ParseCenter failed: re=%v im=%v err=%v", re, im, err)
	}
	if _, _, err := ParseCenter("bad"); err == nil {
		t.Fatalf("expected ParseCenter error on malformed input")
	}

	if bm, ok := FindBookmark("SEAHORSE"); !ok || bm.Name != "seahorse" {
		t.Fatalf("FindBookmark('SEAHORSE') = (%+v, %v)", bm, ok)
	}
	if bm0 := BuiltinBookmarks[0]; !bm0.IsDefault || bm0.Re != fractal.DefaultCenterRe || bm0.Im != fractal.DefaultCenterIm {
		t.Fatalf("bookmark 0 out of sync with fractal defaults: %+v", bm0)
	}
}

func TestParseFlags(t *testing.T) {
	var stderr bytes.Buffer

	opts, err := ParseFlags([]string{"--bookmark", "seahorse", "--palette", "fire", "--iter", "3500", "--color", "truecolor"}, &stderr)
	if err != nil {
		t.Fatalf("ParseFlags failed: %v", err)
	}
	if !opts.HasCustomCenter || opts.Zoom != 1e4 || opts.IterOverride != 3500 || opts.ColorMode != "truecolor" {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	if palette.At(opts.PaletteIndex).Name != "Fire" {
		t.Fatalf("unexpected palette: %s", palette.At(opts.PaletteIndex).Name)
	}

	// --version flag
	vOpts, err := ParseFlags([]string{"--version"}, &stderr)
	if err != nil || !vOpts.ShowVersion {
		t.Fatalf("expected ShowVersion=true, got opts=%+v err=%v", vOpts, err)
	}

	// --help returns ErrHelp
	stderr.Reset()
	_, err = ParseFlags([]string{"--help"}, &stderr)
	if !errors.Is(err, ErrHelp) {
		t.Fatalf("expected ErrHelp, got %v", err)
	}

	// Unknown bookmark returns error
	if _, err := ParseFlags([]string{"--bookmark", "nope"}, &stderr); err == nil {
		t.Fatalf("expected error on unknown bookmark")
	}

	// --bg parses hex colors and rejects bad input.
	bgOpts, err := ParseFlags([]string{"--bg", "#282828"}, &stderr)
	if err != nil || bgOpts.Background != (palette.RGB{R: 0x28, G: 0x28, B: 0x28}) || !bgOpts.HasBackground {
		t.Fatalf("--bg #282828: opts=%+v err=%v", bgOpts, err)
	}
	if _, err := ParseFlags([]string{"--bg", "grey"}, &stderr); err == nil {
		t.Fatalf("expected error on invalid --bg")
	}
	// --dither and --glyphs defaults (auto) and explicit overrides.
	autoOpts, err := ParseFlags(nil, &stderr)
	if err != nil || autoOpts.HasDitherMode || autoOpts.HasGlyphMode {
		t.Fatalf("default flags should leave dither/glyphs on auto: opts=%+v err=%v", autoOpts, err)
	}
	dgOpts, err := ParseFlags([]string{"--color", "mono", "--dither", "bayer", "--glyphs", "[ .:*]", "--invert"}, &stderr)
	if err != nil || dgOpts.ColorMode != "mono" || !dgOpts.HasDitherMode || dgOpts.DitherMode != palette.DitherBayer || !dgOpts.HasGlyphMode || dgOpts.GlyphMode != palette.GlyphCustom || dgOpts.CustomGlyphs != " .:*" || !dgOpts.Invert {
		t.Fatalf("--color/--dither/--glyphs/--invert explicit: opts=%+v err=%v", dgOpts, err)
	}
	pOpts, err := ParseFlags([]string{"--print", "--size", "100x30"}, &stderr)
	if err != nil || !pOpts.Print || !pOpts.HasSize || pOpts.Width != 100 || pOpts.Height != 30 {
		t.Fatalf("--print/--size: opts=%+v err=%v", pOpts, err)
	}
	oOpts, err := ParseFlags([]string{"--output", "out.txt", "--size", "40X12"}, &stderr)
	if err != nil || !oOpts.Print || oOpts.OutputPath != "out.txt" || !oOpts.HasSize || oOpts.Width != 40 || oOpts.Height != 12 {
		t.Fatalf("--output/--size: opts=%+v err=%v", oOpts, err)
	}
	dashOpts, err := ParseFlags([]string{"--output", "-"}, &stderr)
	if err != nil || !dashOpts.Print || dashOpts.OutputPath != "-" {
		t.Fatalf("--output -: opts=%+v err=%v", dashOpts, err)
	}
	retroOpts, err := ParseFlags([]string{"--iter", "24", "--aspect", "0.60"}, &stderr)
	if err != nil || retroOpts.IterOverride != 24 || !retroOpts.HasCharAspect || retroOpts.CharAspect != 0.60 {
		t.Fatalf("--iter 24 --aspect 0.60: opts=%+v err=%v", retroOpts, err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--colors", "1"}, "1"},
		{[]string{"--colors", "2"}, "2"},
		{[]string{"--color", "16", "--colors", "256"}, "256"},
	} {
		o, err := ParseFlags(tc.args, &stderr)
		if err != nil || o.ColorMode != tc.want {
			t.Fatalf("ParseFlags(%v) = (ColorMode=%q, err=%v), want %q", tc.args, o.ColorMode, err, tc.want)
		}
	}
	for _, badArgs := range [][]string{
		{"--color", "banana"},
		{"--colors", "banana"},
		{"--dither", "shade"},
		{"--dither", "quad-bayer"},
		{"--glyphs", "shade"},
		{"--center", "NaN,0"},
		{"--zoom", "-5"},
		{"--zoom", "Inf"},
		{"--iter", "-10"},
		{"--iter", "9"},
		{"--iter", "100000"},
		{"--aspect", "0.1"},
		{"--aspect", "1.5"},
		{"--aspect", "NaN"},
		{"--size", "80"},
		{"--size", "0x24"},
		{"--size", "80x0"},
		{"--size", "axb"},
		{"--size", ""},
		{"--zoom", "0"},
		{"--iter", "0"},
		{"--aspect", "0"},
		{"--output", ""},
		{"--output", "   "},
		{"--palette", ""},
		{"--bookmark", ""},
		{"--center", ""},
		{"--bg", ""},
		{"seahorse"},
		{"--print", "extra"},
	} {
		if _, err := ParseFlags(badArgs, &stderr); err == nil {
			t.Fatalf("ParseFlags(%v) expected error", badArgs)
		}
	}
}
