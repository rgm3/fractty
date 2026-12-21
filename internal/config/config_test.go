// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"bytes"
	"errors"
	"math"
	"testing"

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
	for _, badArgs := range [][]string{
		{"--color", "banana"},
		{"--center", "NaN,0"},
		{"--zoom", "-5"},
		{"--zoom", "Inf"},
		{"--iter", "-10"},
		{"--iter", "50"},
		{"--iter", "100000"},
	} {
		if _, err := ParseFlags(badArgs, &stderr); err == nil {
			t.Fatalf("ParseFlags(%v) expected error", badArgs)
		}
	}
}
