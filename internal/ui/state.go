// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

// Package ui implements the interactive tcell/v3 terminal interface for fractty,
// including application state, keyboard/mouse input handling, overlays, and the
// progressive rendering loop.
package ui

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

const (
	// Click zooms in/out by a full 2x level; wheel/key zooms smoothly.
	clickZoomFactor     = 2.0
	wheelZoomFactor     = 1.2
	fastWheelZoomFactor = 2.0
	keyZoomFactor       = 1.2
	fastKeyZoomFactor   = 2.0
	fastPanMultiplier   = 3

	statusDisplayDuration = 2 * time.Second
)

// SelectionBox describes an active box-zoom marquee in terminal cell coordinates.
type SelectionBox struct {
	Active         bool
	X0, Y0, X1, Y1 int
}

// OverlayState holds all presentation-only state that can change without
// recalculating the underlying Mandelbrot framebuffer.
type OverlayState struct {
	ShowHelp   bool
	Status     string
	Selection  SelectionBox
	PaletteIdx int
	ColorMode  palette.ColorMode
	ColorScale float64
}

// RenderSnapshot captures a consistent view of both fractal parameters and
// UI overlay state for a single render iteration.
type RenderSnapshot struct {
	VP         fractal.Viewport
	Generation uint64
	MaxIter    int
	Overlay    OverlayState
}

// State holds thread-safe interactive application state shared between the
// event loop and the progressive rendering loop.
type State struct {
	mu          sync.Mutex
	vp          fractal.Viewport
	caps        palette.TerminalCaps
	paletteIdx  int
	colorScale  float64
	iterBonus   int
	charAspect  float64
	showHelp    bool
	statusMsg   string
	statusUntil time.Time
	box         SelectionBox
	userMoved   bool
	gen         atomic.Uint64

	primaryDown   bool
	dragging      bool
	boxSelecting  bool
	dragStartX    int
	dragStartY    int
	dragAnchorVP  fractal.Viewport
	secondaryDown bool
	secDragging   bool
	secStartX     int
	secStartY     int
}

// NewState initializes an interactive application State with sensible defaults.
func NewState() *State {
	return &State{
		vp:         fractal.DefaultViewport(),
		caps:       palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256},
		colorScale: palette.DefaultColorScale,
		charAspect: fractal.DefaultCharAspect,
	}
}

// SetCaps sets the active terminal color capabilities and selects the default
// palette for that color mode.
func (s *State) SetCaps(caps palette.TerminalCaps) {
	s.mu.Lock()
	s.caps = caps
	s.paletteIdx = palette.DefaultIndexForMode(caps.ColorMode)
	s.mu.Unlock()
}

// ResetForSize resets the viewport to the aspect-fitted default Mandelbrot bounds.
func (s *State) ResetForSize(w, h int) {
	s.mu.Lock()
	s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
	s.userMoved = false
	s.gen.Add(1)
	s.mu.Unlock()
}

// ApplyStartupOptions configures the initial viewport, palette, and iteration limit
// from parsed CLI options.
func (s *State) ApplyStartupOptions(w, h int, opts config.Options) {
	s.mu.Lock()
	if opts.HasCustomCenter {
		s.vp = fractal.ViewportFromCenterZoom(opts.CenterRe, opts.CenterIm, opts.Zoom, w, h, s.charAspect)
		s.userMoved = true
	} else if opts.Zoom > 0 {
		s.vp = fractal.ViewportFromCenterZoom(-0.5, 0.0, opts.Zoom, w, h, s.charAspect)
		s.userMoved = true
	} else {
		s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
		s.userMoved = false
	}
	if opts.PaletteIndex >= 0 && opts.PaletteIndex < palette.Count() {
		s.paletteIdx = opts.PaletteIndex
	}
	if opts.IterOverride > 0 {
		clamped := min(max(opts.IterOverride, fractal.MinMaxIter), fractal.MaxMaxIter)
		s.iterBonus = clamped - fractal.EffectiveMaxIter(s.vp, 0)
	}
	s.gen.Add(1)
	s.mu.Unlock()
}

// AdjustForResize updates the viewport aspect ratio when the terminal is resized.
func (s *State) AdjustForResize(w, h int) {
	s.mu.Lock()
	if !s.userMoved {
		s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
	} else {
		s.vp = s.vp.WithAspect(w, h, s.charAspect)
	}
	s.gen.Add(1)
	s.mu.Unlock()
}

// CharAspectRatio returns the current terminal cell width:height ratio.
func (s *State) CharAspectRatio() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.charAspect
}

// ViewportSnapshot returns a copy of the current viewport.
func (s *State) ViewportSnapshot() fractal.Viewport {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vp
}

// HelpVisible reports whether the help overlay is currently open.
func (s *State) HelpVisible() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.showHelp
}

// OverlaySnapshot returns a consistent copy of the presentation-only UI state.
func (s *State) OverlaySnapshot() OverlayState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.overlayLocked(time.Now())
}

// Snapshot returns a full RenderSnapshot for the render loop.
func (s *State) Snapshot() RenderSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return RenderSnapshot{
		VP:         s.vp,
		Generation: s.gen.Load(),
		MaxIter:    fractal.EffectiveMaxIter(s.vp, s.iterBonus),
		Overlay:    s.overlayLocked(time.Now()),
	}
}

// Generation returns the monotonically increasing viewport/iteration generation counter.
func (s *State) Generation() uint64 {
	return s.gen.Load()
}

func (s *State) overlayLocked(now time.Time) OverlayState {
	return OverlayState{
		ShowHelp:   s.showHelp,
		Status:     s.activeStatusLocked(now),
		Selection:  s.box,
		PaletteIdx: s.paletteIdx,
		ColorMode:  s.caps.ColorMode,
		ColorScale: s.colorScale,
	}
}

func (s *State) setStatusLocked(msg string) {
	s.statusMsg = msg
	s.statusUntil = time.Now().Add(statusDisplayDuration)
}

func (s *State) activeStatusLocked(now time.Time) string {
	if s.statusMsg != "" && now.Before(s.statusUntil) {
		return s.statusMsg
	}
	return ""
}

func (s *State) applyZoomInLocked(newVP fractal.Viewport) (vpChanged, uiChanged bool) {
	if newVP.Width() >= s.vp.Width() {
		s.setStatusLocked("Max zoom reached (double-double limit)")
		return false, true
	}
	s.vp = newVP
	return true, false
}

func (s *State) adjustMaxIterLocked(delta int) (vpChanged, uiChanged bool) {
	base := fractal.EffectiveMaxIter(s.vp, 0)
	cur := fractal.EffectiveMaxIter(s.vp, s.iterBonus)
	next := min(max(cur+delta, fractal.MinMaxIter), fractal.MaxMaxIter)
	s.iterBonus = next - base
	s.setStatusLocked(fmt.Sprintf("Max iterations: %d", next))
	return next != cur, true
}
