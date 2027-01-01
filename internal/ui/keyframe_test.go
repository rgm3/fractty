// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func TestAppendAndLoadLastKeyframeJSONL(t *testing.T) {
	st := NewState()
	st.ResetForSize(120, 40)
	st.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})

	st.mu.Lock()
	st.vp = fractal.ViewportFromCenterZoom(-0.7436438870371587, 0.13182590420531197, 1e4, 120, 40, fractal.DefaultCharAspect)
	st.colorScale = 1.42
	st.reversePalette = true
	st.glowMode = palette.GlowOn
	st.setGlyphModeLocked(palette.GlyphCustom)
	st.customGlyphs = " 🌑🌒🌓🌔🌕<>&"
	st.customGlyphMode = palette.GlyphCustom
	kf1 := st.keyframeSnapshotLocked()
	st.mu.Unlock()

	path := filepath.Join(t.TempDir(), "keyframes.jsonl")
	idx1, err := appendKeyframe(path, kf1)
	if err != nil {
		t.Fatalf("appendKeyframe #1: %v", err)
	}
	if idx1 != 1 {
		t.Fatalf("idx1 = %d, want 1", idx1)
	}

	idx2, err := appendKeyframe(path, kf1)
	if err != nil {
		t.Fatalf("appendKeyframe #2: %v", err)
	}
	if idx2 != 2 {
		t.Fatalf("idx2 = %d, want 2", idx2)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(raw), "<>&") {
		t.Fatalf("expected literal unescaped <>& in JSONL, got: %s", string(raw))
	}
	if !strings.Contains(string(raw), "🌑🌒🌓🌔🌕") {
		t.Fatalf("expected literal UTF-8 emoji in JSONL, got: %s", string(raw))
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2", len(lines))
	}

	decoded, err := LoadLastKeyframe(path)
	if err != nil {
		t.Fatalf("LoadLastKeyframe: %v", err)
	}
	if decoded.Index != 2 || decoded.ColorScale != 1.42 || !decoded.ReversePalette || decoded.Glow != "on" || decoded.CustomGlyphs != " 🌑🌒🌓🌔🌕<>&" {
		t.Fatalf("unexpected decoded keyframe: %+v", decoded)
	}

	var recheck Keyframe
	if err := json.Unmarshal([]byte(lines[1]), &recheck); err != nil {
		t.Fatalf("Unmarshal line 2: %v", err)
	}
}

func TestApplyKeyframeWithGlyphOverride(t *testing.T) {
	var stderr bytes.Buffer
	opts, err := config.ParseFlags([]string{"--last", "--glyphs", "[空水山木火金石雨風花森黑雷]", "--invert"}, &stderr)
	if err != nil {
		t.Fatalf("ParseFlags: %v", err)
	}
	if !opts.FromLastKeyframe {
		t.Fatalf("expected FromLastKeyframe=true")
	}

	kf := Keyframe{
		Index:          3,
		Re:             "-0.743643887037158700000000000000",
		Im:             "0.131825904205311970000000000000",
		Zoom:           1e4,
		AngleDeg:       30,
		MaxIter:        640,
		ManualIter:     true,
		ColorMode:      "256-color",
		Palette:        "Emerald",
		ReversePalette: true,
		Dither:         "bayer",
		Glyphs:         "custom",
		CustomGlyphs:   " 🌑🌒🌓🌔🌕",
		Attrs:          true,
		Glow:           "on",
		Invert:         false,
		ColorScale:     1.35,
		AutoColorScale: 2.1,
		Aspect:         0.52,
	}

	st := NewState()
	st.SetCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	st.SetMaxCaps(palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor})
	st.ApplyKeyframe(120, 40, kf, opts)

	sh := st.ShadingSnapshot()
	if sh.ColorMode != palette.Mode256 {
		t.Fatalf("ColorMode = %v, want Mode256 from keyframe", sh.ColorMode)
	}
	if palette.At(sh.PaletteIdx).Name != "Emerald" || !sh.ReversePalette {
		t.Fatalf("unexpected palette: %s reversed=%v", palette.At(sh.PaletteIdx).Name, sh.ReversePalette)
	}
	if sh.GlyphMode != palette.GlyphCustom || sh.CustomGlyphs != "空水山木火金石雨風花森黑雷" {
		t.Fatalf("expected overridden hanzi glyphs, got mode=%v glyphs=%q", sh.GlyphMode, sh.CustomGlyphs)
	}
	if !sh.Invert {
		t.Fatalf("expected --invert override to take effect")
	}
	if sh.ColorScale != 1.35 || sh.AutoColorScale != 2.1 {
		t.Fatalf("expected color scales (1.35, 2.1), got (%v, %v)", sh.ColorScale, sh.AutoColorScale)
	}
	if st.CharAspectRatio() != 0.52 {
		t.Fatalf("CharAspectRatio = %v, want 0.52", st.CharAspectRatio())
	}
	vp := st.ViewportSnapshot()
	if vp.Zoom() < 9999 || vp.Zoom() > 10001 {
		t.Fatalf("Zoom = %v, want ~10000", vp.Zoom())
	}
}
