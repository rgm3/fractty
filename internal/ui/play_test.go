// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

func TestBuildPlayPlanAndPrecompute(t *testing.T) {
	kfs := []Keyframe{
		{
			Index:      1,
			Re:         "-1.0",
			Im:         "0.0",
			Zoom:       3.2,
			AngleDeg:   0,
			ColorMode:  "mono",
			Palette:    "Grayscale",
			Dither:     "none",
			Glyphs:     "ascii",
			Attrs:      true,
			Glow:       "off",
			ColorScale: 1,
			Aspect:     0.5,
		},
		{
			// Same camera, style upgrade only -> should emit 0 tween frames.
			Index:      2,
			Re:         "-1.0",
			Im:         "0.0",
			Zoom:       3.2,
			AngleDeg:   0,
			ColorMode:  "truecolor",
			Palette:    "Grayscale",
			Dither:     "none",
			Glyphs:     "ascii",
			Attrs:      true,
			Glow:       "on",
			ColorScale: 1,
			Aspect:     0.5,
		},
		{
			// Rotated hop -> should emit ~29 tween frames with continuous rotation.
			Index:      3,
			Re:         "-0.122561",
			Im:         "0.744862",
			Zoom:       7,
			AngleDeg:   90,
			ColorMode:  "mono",
			Palette:    "Grayscale",
			Dither:     "none",
			Glyphs:     "shade",
			Attrs:      true,
			Glow:       "off",
			ColorScale: 1,
			Aspect:     0.5,
		},
	}

	specs := buildPlayPlan(kfs, 40, 12, palette.ModeTrueColor, palette.RGB{}, palette.SchemeDark)
	if len(specs) < 10 {
		t.Fatalf("expected tween + keyframe specs, got %d", len(specs))
	}
	if !specs[0].isKeyframe || !specs[1].isKeyframe {
		t.Fatalf("expected in-place style upgrade (kf1 -> kf2) to have no tween frames")
	}
	if !specs[len(specs)-1].isKeyframe {
		t.Fatalf("expected final spec to be a held keyframe")
	}

	// Verify angles progress monotonically from 0 -> pi/2 across the tween.
	prevAng := 0.0
	for _, sp := range specs[2:] {
		if sp.vp.Angle < prevAng-1e-6 || sp.vp.Angle > math.Pi/2+1e-6 {
			t.Fatalf("angle out of monotonic [0, pi/2] range: %v (prev %v)", sp.vp.Angle, prevAng)
		}
		prevAng = sp.vp.Angle
	}

	// Hops use a uniform 500ms duration unless overridden via tween_ms.
	fromVP := fractal.ViewportFromCenterZoom(-1.768, 0, 55, 80, 23, 0.5)
	toVP := fractal.ViewportFromCenterZoom(-1.40115329, 0, 682000, 80, 23, 0.5)
	ov := fractal.OverviewViewport(fromVP, toVP, 80, 23, 0.5)
	if d := playTweenDuration(fromVP, ov, toVP); d != playBaseTween {
		t.Fatalf("expected hop duration %v, got %v", playBaseTween, d)
	}

	// Precompute a tiny 3-frame subset to verify parallel rendering + autoScale.
	mini := []playFrameSpec{specs[0], specs[1], specs[len(specs)-1]}
	frames, ok := precomputePlayFrames(mini, 40, 12, nil, nil)
	if !ok || len(frames) != 3 {
		t.Fatalf("precomputePlayFrames failed: ok=%v len=%d", ok, len(frames))
	}
	for i, f := range frames {
		if f.buf == nil || !f.buf.IsComplete() {
			t.Fatalf("frame %d buffer incomplete", i)
		}
		if f.spec.hold != playHoldBeat {
			t.Fatalf("frame %d hold = %v, want %v", i, f.spec.hold, playHoldBeat)
		}
	}

	// Verify ExportCast writes a valid asciinema v2 header + event stream.
	castPath := filepath.Join(t.TempDir(), "demo.cast")
	nFrames, dur, err := ExportCast(castPath, config.Options{}, kfs[:2], 40, 12)
	if err != nil {
		t.Fatalf("ExportCast: %v", err)
	}
	if nFrames != 2 || dur != 2*playHoldBeat {
		t.Fatalf("ExportCast = (%d, %v), want (2, %v)", nFrames, dur, 2*playHoldBeat)
	}
	raw, err := os.ReadFile(castPath)
	if err != nil {
		t.Fatalf("ReadFile(cast): %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 4 { // header + 2 frames + trailing hold event
		t.Fatalf("got %d cast lines, want 4", len(lines))
	}
	var hdr struct {
		Version int `json:"version"`
		Width   int `json:"width"`
		Height  int `json:"height"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &hdr); err != nil {
		t.Fatalf("Unmarshal header: %v", err)
	}
	if hdr.Version != 2 || hdr.Width != 40 || hdr.Height != 12 {
		t.Fatalf("unexpected cast header: %+v", hdr)
	}
	_ = time.Second
}

func TestPrecomputeLocksAutoColorScaleAcrossRotation(t *testing.T) {
	kfs := []Keyframe{
		{Index: 1, Re: "-0.159981715159505", Im: "1.034622069508045", Zoom: 128, AngleDeg: 38.2, ColorMode: "truecolor", Palette: "Ocean", Dither: "none", Glyphs: "quad", Attrs: true, Glow: "on", ColorScale: 1, Aspect: 0.5, HoldMs: 50, Snap: true},
		{Index: 2, Re: "-0.159981715159505", Im: "1.034622069508045", Zoom: 128, AngleDeg: 83.2, ColorMode: "truecolor", Palette: "Ocean", Dither: "none", Glyphs: "quad", Attrs: true, Glow: "on", ColorScale: 1, Aspect: 0.5, HoldMs: 50, Snap: true},
		{Index: 3, Re: "-0.159981715159505", Im: "1.034622069508045", Zoom: 128, AngleDeg: 128.2, ColorMode: "truecolor", Palette: "Ocean", Dither: "none", Glyphs: "quad", Attrs: true, Glow: "on", ColorScale: 1, Aspect: 0.5, HoldMs: 50, Snap: true},
	}
	specs := buildPlayPlan(kfs, 40, 12, palette.ModeTrueColor, palette.RGB{}, palette.SchemeDark)
	frames, ok := precomputePlayFrames(specs, 40, 12, nil, nil)
	if !ok || len(frames) != 3 {
		t.Fatalf("precomputePlayFrames failed: ok=%v len=%d", ok, len(frames))
	}
	sc0 := frames[0].spec.shading.AutoColorScale
	if sc0 <= 0 {
		t.Fatalf("expected positive AutoColorScale, got %v", sc0)
	}
	for i := 1; i < len(frames); i++ {
		if frames[i].spec.shading.AutoColorScale != sc0 {
			t.Fatalf("frame %d AutoColorScale = %v, want locked %v", i, frames[i].spec.shading.AutoColorScale, sc0)
		}
	}
}
