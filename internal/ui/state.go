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
	clickZoomFactor   = 2.0
	wheelZoomFactor   = 1.2
	keyZoomFactor     = 1.2
	fastPanMultiplier = 3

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
	ShowHelp    bool
	Status      string
	HUD         string // pinned coordinate & zoom readout when showHUD is enabled
	Selection   SelectionBox
	PaletteIdx  int
	ColorMode   palette.ColorMode
	ColorScale  float64
	EdgeShading bool // darken pixels near the set boundary using the distance estimate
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
	noEdgeShade bool // edge shading is on by default
	iterBonus   int
	charAspect  float64
	scrW, scrH  int // last known terminal size in cells (iteration limits depend on resolution)
	showHelp    bool
	showHUD     bool

	// Automatic iteration tuning (see maxIterLocked / AutoTuneIterations).
	// manualIter is set once the user picks a limit with i/I or --iter; it
	// disables auto-boosting until the view is reset.
	manualIter  bool
	autoLevel   int     // auto boost: base limit is multiplied by 2^autoLevel
	autoDepth   float64 // PixelDepth at which autoLevel was last raised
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

// ResetForSize resets the viewport to the aspect-fitted default Mandelbrot bounds
// and restores automatic iteration limits.
func (s *State) ResetForSize(w, h int) {
	s.mu.Lock()
	s.setSizeLocked(w, h)
	s.resetViewLocked(w, h)
	s.gen.Add(1)
	s.mu.Unlock()
}

func (s *State) setSizeLocked(w, h int) {
	if w > 0 && h > 0 {
		s.scrW, s.scrH = w, h
	}
}

// resetViewLocked restores the default view and automatic iteration limits.
func (s *State) resetViewLocked(w, h int) {
	s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
	s.userMoved = false
	s.manualIter = false
	s.iterBonus = 0
	s.autoLevel = 0
}

// ApplyStartupOptions configures the initial viewport, palette, and iteration limit
// from parsed CLI options.
func (s *State) ApplyStartupOptions(w, h int, opts config.Options) {
	s.mu.Lock()
	s.setSizeLocked(w, h)
	s.manualIter = false
	s.iterBonus = 0
	s.autoLevel = 0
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
		s.setManualMaxIterLocked(fractal.ClampMaxIter(opts.IterOverride))
	}
	s.gen.Add(1)
	s.mu.Unlock()
}

// AdjustForResize updates the viewport aspect ratio when the terminal is resized.
func (s *State) AdjustForResize(w, h int) {
	s.mu.Lock()
	s.setSizeLocked(w, h)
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
		MaxIter:    s.maxIterLocked(),
		Overlay:    s.overlayLocked(time.Now()),
	}
}

// Generation returns the monotonically increasing viewport/iteration generation counter.
func (s *State) Generation() uint64 {
	return s.gen.Load()
}

func (s *State) overlayLocked(now time.Time) OverlayState {
	hud := ""
	if s.showHUD {
		hud = s.vp.FormatStatus()
	}
	return OverlayState{
		ShowHelp:    s.showHelp,
		Status:      s.activeStatusLocked(now),
		HUD:         hud,
		Selection:   s.box,
		PaletteIdx:  s.paletteIdx,
		ColorMode:   s.caps.ColorMode,
		ColorScale:  s.colorScale,
		EdgeShading: !s.noEdgeShade,
	}
}

func (s *State) setStatusLocked(msg string) {
	s.statusMsg = msg
	s.statusUntil = time.Now().Add(statusDisplayDuration)
}

// showViewStatusLocked displays the current coordinate and zoom briefly unless
// the HUD is already pinned on screen.
func (s *State) showViewStatusLocked() {
	if !s.showHUD {
		s.setStatusLocked(s.vp.FormatStatus())
	}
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
	s.showViewStatusLocked()
	return true, false
}

func (s *State) applyZoomOutLocked(newVP fractal.Viewport) (vpChanged, uiChanged bool) {
	if newVP.Width() <= s.vp.Width() {
		s.setStatusLocked("Max zoom-out reached")
		return false, true
	}
	s.vp = newVP
	s.showViewStatusLocked()
	return true, false
}

// baseMaxIterLocked returns the zoom- and resolution-aware automatic limit
// for the current viewport, before auto-boost or manual adjustments.
func (s *State) baseMaxIterLocked() int {
	return fractal.BaseMaxIter(s.vp, s.scrW, s.scrH*2)
}

// effectiveAutoLevelLocked returns the auto boost that applies to the current
// viewport. A boost earned at some depth is dropped once the user zooms out by
// more than 10x from there, since shallower views need far fewer iterations.
func (s *State) effectiveAutoLevelLocked() int {
	if s.manualIter || s.autoLevel <= 0 {
		return 0
	}
	if fractal.PixelDepth(s.vp, s.scrW, s.scrH*2) < s.autoDepth-1 {
		return 0
	}
	return s.autoLevel
}

// maxIterLocked returns the iteration limit to render the current viewport with:
//
//	clamp(BaseMaxIter * 2^autoLevel + iterBonus)
//
// In automatic mode iterBonus is 0; in manual mode autoLevel is 0 and
// iterBonus holds the user's offset from the base so it carries across zooms.
func (s *State) maxIterLocked() int {
	return fractal.ClampMaxIter(s.baseMaxIterLocked()<<s.effectiveAutoLevelLocked() + s.iterBonus)
}

// setManualMaxIterLocked pins the current limit to n and disables auto-boosting.
func (s *State) setManualMaxIterLocked(n int) {
	s.manualIter = true
	s.autoLevel = 0
	s.iterBonus = n - s.baseMaxIterLocked()
}

// adjustMaxIterLocked doubles (dir > 0) or halves (dir < 0) the iteration limit
// and switches to manual iteration control until the view is reset.
func (s *State) adjustMaxIterLocked(dir int) (vpChanged, uiChanged bool) {
	cur := s.maxIterLocked()
	next := cur * 2
	if dir < 0 {
		next = cur / 2
	}
	next = fractal.ClampMaxIter(next)
	s.setManualMaxIterLocked(next)
	s.setStatusLocked(fmt.Sprintf("Max iterations: %d (manual, r resets)", next))
	return next != cur, true
}

// AutoTuneIterations inspects a fully refined frame rendered for generation gen
// and, if it looks under-iterated (see fractal.IterStats.NeedsMoreIterations),
// doubles the iteration limit and bumps the generation so the frame is refined
// again. Escaped pixels are reused by FrameBuffer.ReprojectFrom, so only the
// pixels that did not escape are recomputed. Returns true if the limit was raised.
func (s *State) AutoTuneIterations(gen uint64, stats fractal.IterStats) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manualIter || gen != s.gen.Load() || !stats.NeedsMoreIterations() {
		return false
	}
	cur := s.maxIterLocked()
	if cur >= fractal.MaxMaxIter {
		return false
	}
	s.autoLevel = s.effectiveAutoLevelLocked() + 1
	s.autoDepth = fractal.PixelDepth(s.vp, s.scrW, s.scrH*2)
	s.setStatusLocked(fmt.Sprintf("Auto iterations: %d", s.maxIterLocked()))
	s.gen.Add(1)
	return true
}
