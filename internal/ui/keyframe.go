// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

// DefaultKeyframeFile is the JSONL path used by the interactive 'k' keyframe
// recorder and the '--last' resume helper.
const DefaultKeyframeFile = "keyframes.jsonl"

// Keyframe captures the complete visual and camera state of a single frame
// as a JSONL record for choreographing demo animations.
type Keyframe struct {
	Index          int     `json:"index"`
	Timestamp      string  `json:"timestamp"`
	Re             string  `json:"re"`
	Im             string  `json:"im"`
	Zoom           float64 `json:"zoom"`
	AngleDeg       float64 `json:"angle_deg,omitempty"`
	MaxIter        int     `json:"max_iter"`
	ManualIter     bool    `json:"manual_iter,omitempty"`
	ColorMode      string  `json:"color"`
	Palette        string  `json:"palette"`
	ReversePalette bool    `json:"reverse_palette,omitempty"`
	Dither         string  `json:"dither"`
	Glyphs         string  `json:"glyphs"`
	CustomGlyphs   string  `json:"custom_glyphs,omitempty"`
	Attrs          bool    `json:"attrs"`
	Glow           string  `json:"glow"`
	Invert         bool    `json:"invert,omitempty"`
	ColorScale     float64 `json:"color_scale"`
	AutoColorScale float64 `json:"auto_color_scale"`
	Aspect         float64 `json:"aspect"`
	ScreenW        int     `json:"screen_w"`
	ScreenH        int     `json:"screen_h"`
	HoldMs         int     `json:"hold_ms,omitempty"`
	TweenMs        int     `json:"tween_ms,omitempty"`
	Snap           bool    `json:"snap,omitempty"`
}

func (s *State) keyframeSnapshotLocked() Keyframe {
	angleDeg := 0.0
	if s.vp.Angle != 0 {
		angleDeg = math.Round(s.vp.Angle*180.0/math.Pi*1000.0) / 1000.0
	}
	kf := Keyframe{
		Timestamp:      time.Now().UTC().Format(time.RFC3339),
		Re:             s.vp.CX.Format(30),
		Im:             s.vp.CY.Format(30),
		Zoom:           s.vp.Zoom(),
		AngleDeg:       angleDeg,
		MaxIter:        s.maxIterLocked(),
		ManualIter:     s.manualIter,
		ColorMode:      s.caps.ColorMode.String(),
		Palette:        palette.At(s.paletteIdx).Name,
		ReversePalette: s.reversePalette,
		Dither:         s.ditherMode.String(),
		Glyphs:         s.glyphMode.String(),
		Attrs:          s.useAttrs,
		Glow:           s.glowMode.String(),
		Invert:         s.invert,
		ColorScale:     math.Round(s.colorScale*10000.0) / 10000.0,
		AutoColorScale: math.Round(s.autoColor.scale*10000.0) / 10000.0,
		Aspect:         math.Round(s.charAspect*1000.0) / 1000.0,
		ScreenW:        s.scrW,
		ScreenH:        s.scrH,
	}
	if s.glyphMode == palette.GlyphCustom || s.glyphMode == palette.GlyphCustomBag {
		kf.CustomGlyphs = s.customGlyphs
	}
	return kf
}

func newJSONLScanner(f *os.File) *bufio.Scanner {
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return sc
}

func countJSONLLines(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	n := 0
	sc := newJSONLScanner(f)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	return n
}

func marshalKeyframeLine(kf Keyframe) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// Keep literal characters like <, >, & unescaped in custom ASCII ramps.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(kf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func appendKeyframe(path string, kf Keyframe) (int, error) {
	kf.Index = countJSONLLines(path) + 1
	data, err := marshalKeyframeLine(kf)
	if err != nil {
		return 0, err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return 0, err
	}
	return kf.Index, nil
}

// LoadKeyframes reads and parses all non-empty JSONL entries from path.
func LoadKeyframes(path string) ([]Keyframe, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []Keyframe
	sc := newJSONLScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var kf Keyframe
		if err := json.Unmarshal([]byte(line), &kf); err != nil {
			return nil, fmt.Errorf("line %d: invalid keyframe JSON: %w", lineNo, err)
		}
		out = append(out, kf)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("no keyframes found")
	}
	return out, nil
}

// LoadLastKeyframe reads and parses the last non-empty JSONL entry from path.
func LoadLastKeyframe(path string) (Keyframe, error) {
	kfs, err := LoadKeyframes(path)
	if err != nil {
		return Keyframe{}, err
	}
	return kfs[len(kfs)-1], nil
}

func parseKeyframeColorMode(val string) (palette.ColorMode, bool) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "mono", "none", "off", "0", "1", "2":
		return palette.ModeMono, true
	case "16", "16-color":
		return palette.Mode16, true
	case "256", "256-color":
		return palette.Mode256, true
	case "truecolor", "24bit":
		return palette.ModeTrueColor, true
	default:
		return palette.ModeTrueColor, false
	}
}

func parseKeyframeGlyphMode(name, custom string) (palette.GlyphMode, string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "custom":
		if custom == "" {
			return palette.GlyphHalf, "", false
		}
		return palette.GlyphCustom, custom, true
	case "custom-set", "custom-bag":
		if custom == "" {
			return palette.GlyphHalf, "", false
		}
		return palette.GlyphCustomBag, custom, true
	default:
		gm, _, isAuto, err := palette.ParseGlyphMode(name)
		if err != nil || isAuto {
			return palette.GlyphHalf, "", false
		}
		return gm, "", true
	}
}

// ApplyKeyframe restores s from kf and then applies any CLI flags explicitly
// passed in opts.SetFlags (such as --glyphs or --palette) on top.
func (s *State) ApplyKeyframe(w, h int, kf Keyframe, opts config.Options) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.setSizeLocked(w, h)
	s.resetIterModeLocked()
	s.background = opts.Background
	s.colorScheme = opts.ColorScheme

	if kf.Aspect >= fractal.MinCharAspect && kf.Aspect <= fractal.MaxCharAspect {
		s.charAspect = kf.Aspect
	}
	if opts.HasCharAspect {
		s.charAspect = min(max(opts.CharAspect, fractal.MinCharAspect), fractal.MaxCharAspect)
	}

	re, reErr := fractal.ParseDD(kf.Re)
	im, imErr := fractal.ParseDD(kf.Im)
	zoom := kf.Zoom
	angleDeg := kf.AngleDeg

	if opts.SetFlags["center"] || opts.SetFlags["bookmark"] {
		if opts.HasCustomCenter {
			re, im = opts.CenterRe, opts.CenterIm
			reErr, imErr = nil, nil
		} else if opts.SetFlags["bookmark"] {
			re, im = fractal.DDFromFloat(fractal.DefaultCenterRe), fractal.DDFromFloat(fractal.DefaultCenterIm)
			reErr, imErr = nil, nil
			zoom = 1.0
		}
	}
	if opts.SetFlags["zoom"] && opts.Zoom > 0 {
		zoom = opts.Zoom
	} else if opts.SetFlags["bookmark"] && opts.Zoom > 0 {
		zoom = opts.Zoom
	}
	if opts.SetFlags["rotate"] {
		angleDeg = opts.RotateDeg
	}

	if reErr == nil && imErr == nil && zoom > 0 {
		s.vp = fractal.ViewportFromCenterDDZoom(re, im, zoom, w, h, s.charAspect)
		s.userMoved = true
	} else {
		s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
		s.userMoved = false
	}
	if angleDeg != 0 {
		s.vp = s.vp.WithAngle(angleDeg * math.Pi / 180.0)
		if s.vp.Angle != 0 {
			s.userMoved = true
		}
	}

	if opts.SetFlags["iter"] && opts.IterOverride > 0 {
		s.setManualMaxIterLocked(fractal.ClampManualMaxIter(opts.IterOverride))
	} else if kf.ManualIter && kf.MaxIter > 0 {
		s.setManualMaxIterLocked(fractal.ClampManualMaxIter(kf.MaxIter))
	}

	if !opts.SetFlags["color"] {
		if cm, ok := parseKeyframeColorMode(kf.ColorMode); ok {
			if cm > s.maxCaps.ColorMode {
				cm = s.maxCaps.ColorMode
			}
			s.setColorModeLocked(cm)
		}
	}

	if opts.SetFlags["palette"] && opts.PaletteIndex >= 0 && opts.PaletteIndex < palette.Count() {
		s.setPaletteIdxLocked(opts.PaletteIndex)
	} else if kf.Palette != "" {
		if idx, ok := palette.FindIndex(kf.Palette); ok {
			s.setPaletteIdxLocked(idx)
		}
	}
	s.reversePalette = kf.ReversePalette

	if opts.SetFlags["glyphs"] && opts.HasGlyphMode {
		s.setGlyphModeLocked(opts.GlyphMode)
		s.customGlyphs = opts.CustomGlyphs
		if opts.GlyphMode == palette.GlyphCustom || opts.GlyphMode == palette.GlyphCustomBag {
			s.customGlyphMode = opts.GlyphMode
		}
	} else if gm, custom, ok := parseKeyframeGlyphMode(kf.Glyphs, kf.CustomGlyphs); ok {
		s.setGlyphModeLocked(gm)
		if custom != "" {
			s.customGlyphs = custom
			s.customGlyphMode = gm
		}
	}

	if opts.SetFlags["dither"] && opts.HasDitherMode {
		s.ditherMode = opts.DitherMode
	} else if dm, isAuto, err := palette.ParseDitherMode(kf.Dither); err == nil && !isAuto {
		s.ditherMode = dm
	} else if s.caps.ColorMode == palette.ModeTrueColor && palette.At(s.paletteIdx).IsDiscrete() {
		s.ditherMode = palette.DitherBayer
	}

	if opts.SetFlags["attrs"] {
		s.useAttrs = opts.AttrMode != palette.AttrOff
	} else {
		s.useAttrs = kf.Attrs
	}

	if opts.SetFlags["glow"] {
		s.glowMode = opts.GlowMode
	} else if gm, err := palette.ParseGlowMode(kf.Glow); err == nil {
		s.glowMode = gm
	}

	if opts.SetFlags["invert"] {
		s.invert = opts.Invert
	} else {
		s.invert = kf.Invert
	}

	if kf.ColorScale >= palette.MinColorScale && kf.ColorScale <= palette.MaxColorScale {
		s.colorScale = kf.ColorScale
	}
	if kf.AutoColorScale > 0 && s.vp.SpanY > 0 {
		s.autoColor = autoColorState{
			scale:     kf.AutoColorScale,
			spanY:     s.vp.SpanY,
			fullRes:   true,
			baseScale: kf.AutoColorScale,
			baseSpanY: s.vp.SpanY,
		}
	}

	if kf.Index > 0 {
		s.setStatusLocked(fmt.Sprintf("Resumed keyframe #%d", kf.Index))
	}
	s.gen.Add(1)
}

func (s *State) saveKeyframeLocked() DirtyFlags {
	kf := s.keyframeSnapshotLocked()
	idx, err := appendKeyframe(DefaultKeyframeFile, kf)
	if err != nil {
		s.setStatusLocked(fmt.Sprintf("Keyframe error: %v", err))
		return DirtyChrome
	}
	s.setStatusLocked(fmt.Sprintf("Saved keyframe #%d -> %s", idx, DefaultKeyframeFile))
	return DirtyChrome
}
