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
	if err != nil || math.Abs(re.Float64()-(-0.7436438870371587)) > 1e-12 || math.Abs(im.Float64()-0.13182590420531197) > 1e-12 {
		t.Fatalf("ParseCenter failed: re=%v im=%v err=%v", re, im, err)
	}
	// Deep-zoom HUD coordinates must round-trip past float64 precision.
	const deepReStr = "-1.2691105037217689476055387"
	const deepImStr = "-0.1802284350963585009514812"
	deepRe, deepIm, err := ParseCenter(deepReStr + "," + deepImStr)
	if err != nil {
		t.Fatalf("ParseCenter deep failed: %v", err)
	}
	if deepRe.Lo == 0 || deepIm.Lo == 0 {
		t.Fatalf("expected non-zero DD Lo component for deep coordinates: re=%+v im=%+v", deepRe, deepIm)
	}
	if got := deepRe.Format(25); got != deepReStr {
		t.Fatalf("deepRe round-trip = %s, want %s", got, deepReStr)
	}
	if got := deepIm.Format(25); got != deepImStr {
		t.Fatalf("deepIm round-trip = %s, want %s", got, deepImStr)
	}
	if _, _, err := ParseCenter("bad"); err == nil {
		t.Fatalf("expected ParseCenter error on malformed input")
	}
	if _, _, err := ParseCenter("NaN,0"); err == nil {
		t.Fatalf("expected ParseCenter error on NaN")
	}
	if _, _, err := ParseCenter("Inf,0"); err == nil {
		t.Fatalf("expected ParseCenter error on Inf")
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
	if !opts.HasCustomCenter || opts.Zoom != 5e4 || opts.IterOverride != 3500 || opts.ColorMode != "truecolor" {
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

	// --palette list / --bookmark list
	lpOpts, err := ParseFlags([]string{"--palette", "list"}, &stderr)
	if err != nil || !lpOpts.ListPalettes || lpOpts.ListBookmarks {
		t.Fatalf("--palette list: opts=%+v err=%v", lpOpts, err)
	}
	lbOpts, err := ParseFlags([]string{"--bookmark", "LIST"}, &stderr)
	if err != nil || !lbOpts.ListBookmarks || lbOpts.ListPalettes {
		t.Fatalf("--bookmark LIST: opts=%+v err=%v", lbOpts, err)
	}
	bothOpts, err := ParseFlags([]string{"--palette", "list", "--bookmark", "list"}, &stderr)
	if err != nil || !bothOpts.ListPalettes || !bothOpts.ListBookmarks {
		t.Fatalf("--palette list --bookmark list: opts=%+v err=%v", bothOpts, err)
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
	dgOpts, err := ParseFlags([]string{"--color", "mono", "--dither", "bayer", "--glyphs", "[ .:*]", "--attrs", "on", "--invert"}, &stderr)
	if err != nil || dgOpts.ColorMode != "mono" || !dgOpts.HasDitherMode || dgOpts.DitherMode != palette.DitherBayer || !dgOpts.HasGlyphMode || dgOpts.GlyphMode != palette.GlyphCustom || dgOpts.CustomGlyphs != " .:*" || dgOpts.AttrMode != palette.AttrOn || !dgOpts.Invert {
		t.Fatalf("--color/--dither/--glyphs/--attrs/--invert explicit: opts=%+v err=%v", dgOpts, err)
	}
	pOpts, err := ParseFlags([]string{"--print", "100x30"}, &stderr)
	if err != nil || !pOpts.Print || !pOpts.HasSize || pOpts.Width != 100 || pOpts.Height != 30 {
		t.Fatalf("--print 100x30: opts=%+v err=%v", pOpts, err)
	}
	eqOpts, err := ParseFlags([]string{"--print=40X12"}, &stderr)
	if err != nil || !eqOpts.Print || !eqOpts.HasSize || eqOpts.Width != 40 || eqOpts.Height != 12 {
		t.Fatalf("--print=40X12: opts=%+v err=%v", eqOpts, err)
	}
	bareOpts, err := ParseFlags([]string{"--print", "--palette", "Ocean"}, &stderr)
	if err != nil || !bareOpts.Print || bareOpts.HasSize {
		t.Fatalf("--print --palette Ocean: opts=%+v err=%v", bareOpts, err)
	}
	retroOpts, err := ParseFlags([]string{"--iter", "24", "--aspect", "0.60"}, &stderr)
	if err != nil || retroOpts.IterOverride != 24 || !retroOpts.HasCharAspect || retroOpts.CharAspect != 0.60 {
		t.Fatalf("--iter 24 --aspect 0.60: opts=%+v err=%v", retroOpts, err)
	}
	rotOpts, err := ParseFlags([]string{"--rotate", "-45.5"}, &stderr)
	if err != nil || rotOpts.RotateDeg != -45.5 {
		t.Fatalf("--rotate -45.5: opts=%+v err=%v", rotOpts, err)
	}
	if _, err := ParseFlags([]string{"--rotate", "NaN"}, &stderr); err == nil {
		t.Fatalf("expected error on NaN --rotate")
	}
	if _, err := ParseFlags([]string{"--rotate", "Inf"}, &stderr); err == nil {
		t.Fatalf("expected error on Inf --rotate")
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
		{"--dither", "mix"},
		{"--dither", "shade"},
		{"--dither", "quad-bayer"},
		{"--glyphs", "mix"},
		{"--attrs", "banana"},
		{"--center", "NaN,0"},
		{"--zoom", "-5"},
		{"--zoom", "Inf"},
		{"--iter", "-10"},
		{"--iter", "9"},
		{"--iter", "100001"},
		{"--aspect", "0.1"},
		{"--aspect", "1.5"},
		{"--aspect", "NaN"},
		{"--print=80"},
		{"--print=0x24"},
		{"--print=80x0"},
		{"--print=10001x24"},
		{"--print=80x10001"},
		{"--print=axb"},
		{"--print="},
		{"--zoom", "0"},
		{"--iter", "0"},
		{"--aspect", "0"},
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
