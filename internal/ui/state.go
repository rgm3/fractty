// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

// Package ui implements the interactive tcell/v3 terminal interface for fractty,
// including application state, keyboard/mouse input handling, overlays, and the
// progressive rendering loop.
package ui

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

const (
	// Click zooms in/out by a full 2x level; wheel/key zooms smoothly.
	clickZoomFactor    = 2.0
	wheelZoomFactor    = 1.2
	keyZoomFactor      = 1.2
	keyRotateStepRad   = 15.0 * math.Pi / 180.0
	wheelRotateStepRad = 5.0 * math.Pi / 180.0
	rotateSnapTolRad   = 3.0 * math.Pi / 180.0
	fastPanMultiplier  = 3
	subpixelsPerRow    = 2 // lower-half-block cells pack 2 vertical pixels per row

	statusDisplayDuration     = 2 * time.Second
	statusClearGrace          = 50 * time.Millisecond
	bookmarkAnimBaseDuration  = 1600 * time.Millisecond
	bookmarkAnimPerDecade     = 220 * time.Millisecond
	bookmarkAnimMinDuration   = 1800 * time.Millisecond
	bookmarkAnimMaxDuration   = 4000 * time.Millisecond
	bookmarkAnimFrameInterval = 45 * time.Millisecond
	bookmarkAnimFrameBudget   = 500 * time.Millisecond
	clickZoomAnimDuration     = 160 * time.Millisecond
	focusClickGrace           = 150 * time.Millisecond

	colorDensityRepeatWindow = 200 * time.Millisecond
	colorDensityRampDelay    = 500 * time.Millisecond
	colorDensityRampDuration = 3 * time.Second
	colorDensityMinRate      = 0.30 // initial hold rate (0.01/tap at 30 Hz)
	colorDensityMaxRate      = 4.50 // top hold rate (~5s to reach 16.0x from 1.0x)
	colorDensityDefaultDT    = 33 * time.Millisecond

	wheelDensityBaseFactor = 1.04
	wheelDensityMaxFactor  = 1.14
	wheelDensityBurstWin   = 120 * time.Millisecond
	wheelDensityRampDur    = 450 * time.Millisecond

	// overlayWheelCoalesceWindow collapses rapid same-direction wheel bursts
	// (such as Windows' default 3-lines-per-notch terminal scroll events) into
	// one step per window while still letting continuous scrolling advance.
	overlayWheelCoalesceWindow = 40 * time.Millisecond
)

// DirtyFlags classifies which tiers of the rendering pipeline are invalidated
// by a state change so the presenter and compute worker only redo the minimum
// necessary work.
type DirtyFlags uint8

const (
	DirtyNone    DirtyFlags = 0
	DirtyChrome  DirtyFlags = 1 << iota // overlays, HUD, status pill, box-zoom marquee
	DirtyShading                        // palette, color mode, dither, glyph, invert, density, auto color scale
	DirtyView                           // viewport, max iterations, subpixel dimensions, animation, resize, SS
)

// Has reports whether all bits in flag are set in d.
func (d DirtyFlags) Has(flag DirtyFlags) bool {
	return d&flag == flag
}

// SelectionBox describes an active box-zoom marquee in terminal cell coordinates.
type SelectionBox struct {
	Active         bool
	X0, Y0, X1, Y1 int
}

// ShadingState holds presentation parameters that control how a Mandelbrot
// FrameBuffer is mapped into terminal cells. Changing it requires re-shading
// the current FrameBuffer into fractalLayer, not recomputing Mandelbrot math.
type ShadingState struct {
	PaletteIdx     int
	ColorMode      palette.ColorMode
	DitherMode     palette.DitherMode
	GlyphMode       palette.GlyphMode
	CustomGlyphs    string
	CustomGlyphMode palette.GlyphMode
	UseAttrs        bool
	GlowMode       palette.GlowMode
	Invert         bool
	DualFreq       bool
	ColorScale     float64
	AutoColorScale float64
	Background     palette.RGB         // terminal background (--bg or OSC 11) that edges blend toward in truecolor
	ColorScheme    palette.ColorScheme // detected terminal dark/light polarity
	ReversePalette bool                // true when palette stop order is reversed (v/V)
	SmoothDiscrete bool                // true when discrete palettes render as wide-stop smooth gradients
}

// OverlayKind identifies which modal overlay, if any, is currently open.
type OverlayKind uint8

const (
	OverlayNone OverlayKind = iota
	OverlayHelp
	OverlayBookmarks
	OverlayPalettes
	OverlayGlyphs
)

// ActivityPhase identifies the active background compute stage shown in the
// bottom-right spinner pill. The three active labels are all 9 characters wide
// so the pill stays constant-width as phases advance.
type ActivityPhase uint8

const (
	ActivityIdle ActivityPhase = iota
	ActivityRendering
	ActivityDeepening
	ActivitySmoothing
)

// Label returns the concise, non-jargon text for p, or "" when idle.
func (p ActivityPhase) Label() string {
	switch p {
	case ActivityRendering:
		return "Rendering"
	case ActivityDeepening:
		return "Deepening"
	case ActivitySmoothing:
		return "Smoothing"
	default:
		return ""
	}
}

// ChromeState holds pure UI overlay state composited on top of fractalLayer.
// Changing it requires neither Mandelbrot math nor subpixel shading.
type ChromeState struct {
	Overlay      OverlayKind
	BookmarkIdx  int
	HelpScroll   int
	Status       string
	HUD          string // pinned coordinate & zoom readout when showHUD is enabled
	Selection    SelectionBox
	Rotating        bool          // true while actively dragging to rotate around the viewport center
	DraggingDensity bool          // true while actively dragging the palette density slider
	DraggingAspect  bool          // true while actively dragging the glyph aspect slider
	CharAspect      float64       // current character cell W:H aspect ratio
	Activity        ActivityPhase // active background compute stage for the bottom-right spinner
	SpinnerFrame int           // braille spinner animation frame index while Activity != ActivityIdle
}

// OverlayState combines ShadingState and ChromeState for presentation helpers
// and snapshots.
type OverlayState struct {
	ShadingState
	ChromeState
}

// RenderSnapshot captures a consistent view of fractal parameters, terminal
// dimensions, and presentation state for a single compute iteration.
type RenderSnapshot struct {
	VP         fractal.Viewport
	ScrW, ScrH int
	Generation uint64
	MaxIter    int
	Overlay    OverlayState

	Animating          bool
	AnimID             uint64
	AnimStart          time.Time
	AnimDuration       time.Duration
	AnimFrom           fractal.Viewport
	AnimOverview       fractal.Viewport
	AnimTo             fractal.Viewport
	AnimToDefault      bool
	AnimFromColorScale float64
}

type dragMode uint8

const (
	dragNone dragMode = iota
	dragPan
	dragBoxPrimary
	dragBoxSecondary
	dragRotate
	dragDensitySlider
	dragAspectSlider
)

// dragSession tracks a single active mouse gesture so drag state, anchor
// viewport, and selection marquee can never drift out of sync.
type dragSession struct {
	mode          dragMode
	startX        int
	startY        int
	curX          int
	curY          int
	moved         bool
	hasStartAngle bool
	startAngle    float64
	anchorVP      fractal.Viewport
}

func (d dragSession) selectionBox() SelectionBox {
	if d.mode == dragBoxPrimary || d.mode == dragBoxSecondary {
		return SelectionBox{Active: true, X0: d.startX, Y0: d.startY, X1: d.curX, Y1: d.curY}
	}
	return SelectionBox{}
}

// autoColorState tracks the active auto color density, the zoom span where it
// was measured, whether that measurement came from a full-resolution frame,
// and the pre-step baseline used for small-zoom damping so a preview followed
// by a full-resolution refine never double-blends.
type autoColorState struct {
	scale     float64
	spanY     float64
	fullRes   bool
	baseScale float64
	baseSpanY float64
}

// State holds thread-safe interactive application state shared between the
// event loop and the progressive rendering loop.
type State struct {
	mu              sync.Mutex
	vp              fractal.Viewport
	caps            palette.TerminalCaps
	maxCaps         palette.TerminalCaps // detected terminal ceiling for runtime mode switching
	ditherMode      palette.DitherMode
	ditherExplicit  bool // true once user explicitly chose --dither or toggled Dither
	glyphMode       palette.GlyphMode
	customGlyphs    string
	customGlyphMode palette.GlyphMode
	useAttrs        bool
	glowMode        palette.GlowMode
	invert          bool
	dualFreq        bool
	paletteIdx      int
	colorScale      float64
	autoColor       autoColorState
	background      palette.RGB
	colorScheme     palette.ColorScheme
	reversePalette      bool
	smoothDiscrete      bool
	iterBonus           int
	charAspect          float64
	scrW, scrH          int // last known terminal size in cells (iteration limits depend on resolution)
	activeOverlay  OverlayKind
	bookmarkIdx    int
	helpScroll     int
	showHUD         bool
	unfocused       bool
	focusGainedAt   time.Time

	animActive         bool
	animToDefault      bool
	animID             uint64
	animStart          time.Time
	animDuration       time.Duration
	animFrom           fractal.Viewport
	animOverview       fractal.Viewport
	animTo             fractal.Viewport
	animFromColorScale float64

	lastDensityDir   int
	lastDensityAt    time.Time
	densityHoldStart time.Time

	lastWheelDensityDir    int
	lastWheelDensityAt     time.Time
	wheelDensityBurstStart time.Time

	lastOverlayWheelOverlay OverlayKind
	lastOverlayWheelDir     int
	lastOverlayWheelAt      time.Time

	// Automatic iteration tuning (see maxIterLocked / AutoTuneIterations).
	// manualIter is set once the user picks a limit with i/I or --iter; it
	// disables auto-boosting until the view is reset.
	manualIter      bool
	autoLevel       int     // auto boost: base limit is multiplied by 2^autoLevel
	autoDepth       float64 // PixelDepth at which autoLevel was last raised
	statusMsg       string
	statusUntil     time.Time
	activity        ActivityPhase
	userMoved       bool
	gen         atomic.Uint64
	subpixelKey atomic.Uint32
	colorMode   atomic.Uint32

	drag                dragSession
	swallowMouseRelease bool
}

func packSubpixelScale(g palette.GlyphMode) uint32 {
	sx, sy := g.SubpixelScale()
	return uint32(sx)<<16 | uint32(sy)
}

// NewState initializes an interactive application State with sensible defaults.
func NewState() *State {
	caps := palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256}
	gm := palette.DefaultGlyphForMode(caps.ColorMode)
	st := &State{
		vp:         fractal.DefaultViewport(),
		caps:       caps,
		maxCaps:    caps,
		ditherMode: palette.DefaultDitherForMode(caps.ColorMode),
		glyphMode:  gm,
		useAttrs:   true,
		colorScale: palette.DefaultColorScale,
		autoColor:  autoColorState{scale: 1.0},
		charAspect: fractal.DefaultCharAspect,
	}
	st.subpixelKey.Store(packSubpixelScale(gm))
	st.colorMode.Store(uint32(caps.ColorMode))
	return st
}

func (s *State) setGlyphModeLocked(g palette.GlyphMode) {
	s.glyphMode = g
	s.subpixelKey.Store(packSubpixelScale(g))
}

func (s *State) setColorModeLocked(m palette.ColorMode) {
	s.caps.ColorMode = m
	switch m {
	case palette.ModeTrueColor:
		s.caps.Colors = 1 << 24
	case palette.Mode256:
		s.caps.Colors = 256
	case palette.ModeMono:
		s.caps.Colors = 1
	default:
		s.caps.Colors = 16
	}
	s.colorMode.Store(uint32(m))
}

func (s *State) setPaletteIdxLocked(idx int) {
	s.paletteIdx = idx
}

// ColorMode returns the active terminal color mode lock-free so render workers
// can abort truecolor-only AA work immediately when the user switches modes.
func (s *State) ColorMode() palette.ColorMode {
	return palette.ColorMode(s.colorMode.Load())
}

// SubpixelScaleKey returns a packed atomic identifier of the active glyph mode's
// subpixel multiplier so render workers can abort obsolete-resolution work lock-free.
func (s *State) SubpixelScaleKey() uint32 {
	return s.subpixelKey.Load()
}

// SetCaps sets the active terminal color capabilities (and ceiling) and selects
// the default palette, dithering, and glyph geometry for that color mode.
func (s *State) SetCaps(caps palette.TerminalCaps) {
	s.mu.Lock()
	s.caps = caps
	s.colorMode.Store(uint32(caps.ColorMode))
	s.maxCaps = caps
	s.setPaletteIdxLocked(palette.DefaultIndexForMode(caps.ColorMode))
	s.ditherMode = palette.DefaultDitherForMode(caps.ColorMode)
	s.setGlyphModeLocked(palette.DefaultGlyphForMode(caps.ColorMode))
	s.mu.Unlock()
}

// SetMaxCaps records the terminal's detected capability ceiling so runtime
// color-mode cycling can downgrade or return up to what the terminal supports,
// while preserving any higher --color override explicitly requested by the user.
func (s *State) SetMaxCaps(detected palette.TerminalCaps) {
	s.mu.Lock()
	if s.caps.ColorMode > detected.ColorMode {
		s.maxCaps = s.caps
	} else {
		s.maxCaps = detected
	}
	s.mu.Unlock()
}

// availableColorModesLocked returns color modes supported by the terminal in
// ascending capability order: mono, 16, 256, truecolor (capped at maxCaps).
func (s *State) availableColorModesLocked() []palette.ColorMode {
	modes := []palette.ColorMode{palette.ModeMono}
	if s.maxCaps.ColorMode >= palette.Mode16 {
		modes = append(modes, palette.Mode16)
	}
	if s.maxCaps.ColorMode >= palette.Mode256 {
		modes = append(modes, palette.Mode256)
	}
	if s.maxCaps.ColorMode >= palette.ModeTrueColor {
		modes = append(modes, palette.ModeTrueColor)
	}
	return modes
}

// availableGlyphModes returns the glyph modes cyclable in the picker,
// including any custom [...] ramp or {...} bag configured at startup.
func availableGlyphModes(customGlyphs string, customMode palette.GlyphMode) []palette.GlyphMode {
	modes := []palette.GlyphMode{
		palette.GlyphHalf,
		palette.GlyphQuad,
		palette.GlyphMosaic,
		palette.GlyphBraille,
		palette.GlyphShade,
		palette.GlyphASCII,
		palette.GlyphASCIIFine,
		palette.GlyphASCIIHD,
		palette.GlyphMetro,
		palette.GlyphPCB,
		palette.GlyphHalftone,
		palette.GlyphHatch,
		palette.GlyphBars,
	}
	if customGlyphs != "" {
		if customMode == palette.GlyphCustomBag {
			modes = append(modes, palette.GlyphCustomBag)
		} else {
			modes = append(modes, palette.GlyphCustom)
		}
	}
	return modes
}

// availableGlyphModesLocked returns the glyph modes cyclable with g/G,
// including any custom [...] ramp or {...} bag configured at startup.
func (s *State) availableGlyphModesLocked() []palette.GlyphMode {
	return availableGlyphModes(s.customGlyphs, s.customGlyphMode)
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

func (s *State) subpixelSizeLocked() (int, int) {
	return s.scrW, s.scrH * subpixelsPerRow
}

func (s *State) resetIterModeLocked() {
	s.manualIter = false
	s.iterBonus = 0
	s.autoLevel = 0
	s.autoColor = autoColorState{scale: 1.0}
}

func (s *State) stopAnimationLocked() {
	s.animActive = false
	s.animToDefault = false
}

func (s *State) markViewportChangedLocked() {
	s.stopAnimationLocked()
	s.userMoved = true
	s.gen.Add(1)
}

// resetViewLocked restores the default view and automatic iteration limits.
func (s *State) resetViewLocked(w, h int) {
	s.stopAnimationLocked()
	s.drag = dragSession{}
	s.swallowMouseRelease = false
	s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
	s.userMoved = false
	s.resetIterModeLocked()
}

// ApplyStartupOptions configures the initial viewport, palette, and iteration limit
// from parsed CLI options.
func (s *State) ApplyStartupOptions(w, h int, opts config.Options) {
	s.mu.Lock()
	s.setSizeLocked(w, h)
	s.resetIterModeLocked()
	if opts.HasCharAspect {
		s.charAspect = min(max(opts.CharAspect, fractal.MinCharAspect), fractal.MaxCharAspect)
	}
	if opts.HasCustomCenter {
		s.vp = fractal.ViewportFromCenterDDZoom(opts.CenterRe, opts.CenterIm, opts.Zoom, w, h, s.charAspect)
		s.userMoved = true
	} else if opts.Zoom > 0 {
		s.vp = fractal.ViewportFromCenterZoom(fractal.DefaultCenterRe, fractal.DefaultCenterIm, opts.Zoom, w, h, s.charAspect)
		s.userMoved = true
	} else {
		s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
		s.userMoved = false
	}
	if opts.RotateDeg != 0 {
		s.vp = s.vp.WithAngle(opts.RotateDeg * math.Pi / 180.0)
		if s.vp.Angle != 0 {
			s.userMoved = true
		}
	}
	if opts.PaletteIndex >= 0 && opts.PaletteIndex < palette.Count() {
		s.setPaletteIdxLocked(opts.PaletteIndex)
	}
	if opts.IterOverride > 0 {
		s.setManualMaxIterLocked(fractal.ClampManualMaxIter(opts.IterOverride))
	}
	s.background = opts.Background
	s.colorScheme = opts.ColorScheme
	if opts.HasGlyphMode {
		s.setGlyphModeLocked(opts.GlyphMode)
		s.customGlyphs = opts.CustomGlyphs
		if opts.GlyphMode == palette.GlyphCustom || opts.GlyphMode == palette.GlyphCustomBag {
			s.customGlyphMode = opts.GlyphMode
		}
	}
	if opts.HasDitherMode {
		s.ditherMode = opts.DitherMode
		s.ditherExplicit = true
	} else if s.caps.ColorMode == palette.ModeTrueColor && palette.At(s.paletteIdx).IsDiscrete() {
		s.ditherMode = palette.DitherBayer
		s.ditherExplicit = false
	} else {
		s.ditherExplicit = false
	}
	s.useAttrs = opts.AttrMode != palette.AttrOff
	s.glowMode = opts.GlowMode
	s.invert = opts.Invert
	s.dualFreq = opts.DualFreq
	s.gen.Add(1)
	s.mu.Unlock()
}

// AdjustForResize updates the viewport aspect ratio when the terminal is resized.
func (s *State) AdjustForResize(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	s.mu.Lock()
	s.setSizeLocked(w, h)
	s.drag = dragSession{}
	s.swallowMouseRelease = false
	if s.activeOverlay != OverlayNone && !canShowOverlay(w, h) {
		s.activeOverlay = OverlayNone
		s.setStatusLocked("Too small")
	}
	s.helpScroll = clampHelpScroll(s.helpScroll, w, h)
	if !s.userMoved {
		s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
	} else {
		s.vp = s.vp.WithAspect(w, h, s.charAspect)
	}
	if s.animActive {
		s.animFrom = s.animFrom.WithAspect(w, h, s.charAspect)
		s.animOverview = s.animOverview.WithAspect(w, h, s.charAspect)
		if s.animToDefault {
			s.animTo = fractal.DefaultViewportForSize(w, h, s.charAspect)
		} else {
			s.animTo = s.animTo.WithAspect(w, h, s.charAspect)
		}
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

// ActiveOverlay returns the currently open modal overlay, or OverlayNone.
func (s *State) ActiveOverlay() OverlayKind {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeOverlay
}

func canShowOverlay(w, h int) bool {
	if w <= 0 || h <= 0 {
		return true
	}
	return w >= minCompactOverlayW && h >= minCompactOverlayH
}

func (s *State) openOverlayLocked(kind OverlayKind) {
	if kind != OverlayNone && !canShowOverlay(s.scrW, s.scrH) {
		s.activeOverlay = OverlayNone
		s.setStatusLocked("Too small")
		return
	}
	if kind == OverlayHelp && s.activeOverlay != OverlayHelp {
		s.helpScroll = 0
	}
	s.activeOverlay = kind
	s.lastOverlayWheelAt = time.Time{}
	if kind != OverlayNone {
		s.drag = dragSession{}
		s.swallowMouseRelease = false
	}
}

func (s *State) toggleOverlayLocked(kind OverlayKind) {
	if s.activeOverlay == kind {
		s.activeOverlay = OverlayNone
		return
	}
	s.openOverlayLocked(kind)
}

// ShadingSnapshot returns a consistent copy of the fractal shading state.
func (s *State) ShadingSnapshot() ShadingState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shadingLocked()
}

// ChromeSnapshot returns a consistent copy of the UI chrome overlay state.
func (s *State) ChromeSnapshot() ChromeState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chromeLocked(time.Now())
}

// OverlaySnapshot returns a consistent copy of the presentation-only UI state.
func (s *State) OverlaySnapshot() OverlayState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.overlayLocked(time.Now())
}

// Snapshot returns a full RenderSnapshot for the compute worker.
func (s *State) Snapshot() RenderSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return RenderSnapshot{
		VP:                 s.vp,
		ScrW:               s.scrW,
		ScrH:               s.scrH,
		Generation:         s.gen.Load(),
		MaxIter:            s.maxIterLocked(),
		Overlay:            s.overlayLocked(time.Now()),
		Animating:          s.animActive,
		AnimID:             s.animID,
		AnimStart:          s.animStart,
		AnimDuration:       s.animDuration,
		AnimFrom:           s.animFrom,
		AnimOverview:       s.animOverview,
		AnimTo:             s.animTo,
		AnimToDefault:      s.animToDefault,
		AnimFromColorScale: s.animFromColorScale,
	}
}

// Generation returns the monotonically increasing viewport/iteration generation counter.
func (s *State) Generation() uint64 {
	return s.gen.Load()
}

func (s *State) shadingLocked() ShadingState {
	return ShadingState{
		PaletteIdx:     s.paletteIdx,
		ColorMode:      s.caps.ColorMode,
		DitherMode:     s.ditherMode,
		GlyphMode:       s.glyphMode,
		CustomGlyphs:    s.customGlyphs,
		CustomGlyphMode: s.customGlyphMode,
		UseAttrs:        s.useAttrs,
		GlowMode:       s.glowMode,
		Invert:         s.invert,
		DualFreq:       s.dualFreq,
		ColorScale:     s.colorScale,
		AutoColorScale: s.autoColor.scale,
		Background:     s.background,
		ColorScheme:    s.colorScheme,
		ReversePalette: s.reversePalette,
		SmoothDiscrete: s.smoothDiscrete,
	}
}

func (s *State) formatStatusForWidthLocked() string {
	if s.scrW > 0 && s.scrW < narrowStatusWidth {
		return s.vp.FormatZoom()
	}
	return s.vp.FormatStatus()
}

func (s *State) chromeLocked(now time.Time) ChromeState {
	hud := ""
	if s.showHUD {
		hud = s.formatStatusForWidthLocked()
	}
	return ChromeState{
		Overlay:     s.activeOverlay,
		BookmarkIdx: s.bookmarkIdx,
		HelpScroll:  s.helpScroll,
		Status:      s.activeStatusLocked(now),
		HUD:         hud,
		Selection:   s.drag.selectionBox(),
		Rotating:        s.drag.mode == dragRotate,
		DraggingDensity: s.drag.mode == dragDensitySlider,
		DraggingAspect:  s.drag.mode == dragAspectSlider,
		CharAspect:      s.charAspect,
		Activity:        s.activity,
	}
}

func (s *State) overlayLocked(now time.Time) OverlayState {
	return OverlayState{
		ShadingState: s.shadingLocked(),
		ChromeState:  s.chromeLocked(now),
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
		s.setStatusLocked(s.formatStatusForWidthLocked())
	}
}

func (s *State) activeStatusLocked(now time.Time) string {
	if s.statusMsg != "" && now.Before(s.statusUntil) {
		return s.statusMsg
	}
	return ""
}

func (s *State) applyZoomInLocked(newVP fractal.Viewport) DirtyFlags {
	if newVP.Width() >= s.vp.Width() {
		s.setStatusLocked("Max zoom")
		return DirtyChrome
	}
	s.vp = newVP
	s.showViewStatusLocked()
	s.markViewportChangedLocked()
	return DirtyView | DirtyChrome
}

// applyBoxZoomLocked animates a box-zoom selection via a short direct tween,
// only reporting the zoom limit when a strictly sub-screen box was clamped at
// MinViewportSpan (not when the user dragged across an entire axis of the
// terminal).
func (s *State) applyBoxZoomLocked(anchor fractal.Viewport, x0, y0, x1, y1, w, h int) DirtyFlags {
	newVP := anchor.ZoomToBox(x0, y0, x1, y1, w, h, s.charAspect)
	if newVP != anchor {
		s.vp = anchor
		return s.startDirectTweenLocked(newVP) | DirtyChrome
	}
	bx0, bx1 := min(x0, x1), max(x0, x1)
	by0, by1 := min(y0, y1), max(y0, y1)
	fullAxis := (bx0 <= 0 && bx1 >= w-1) || (by0 <= 0 && by1 >= h-1)
	if !fullAxis {
		s.setStatusLocked("Max zoom")
	}
	return DirtyChrome
}

func (s *State) applyZoomOutLocked(newVP fractal.Viewport) DirtyFlags {
	if newVP.Width() <= s.vp.Width() {
		s.setStatusLocked("Max zoom-out reached")
		return DirtyChrome
	}
	s.vp = newVP
	s.showViewStatusLocked()
	s.markViewportChangedLocked()
	return DirtyView | DirtyChrome
}

// pointerAngle returns the aspect-corrected angle of terminal cell (x, y)
// relative to the screen center, or (0, false) if it sits at the exact center.
func pointerAngle(x, y, w, h int, charAspect float64) (float64, bool) {
	if w <= 0 || h <= 0 {
		return 0, false
	}
	if charAspect <= 0 {
		charAspect = fractal.DefaultCharAspect
	}
	dx := (float64(x) + 0.5 - float64(w)*0.5) * charAspect
	dy := float64(y) + 0.5 - float64(h)*0.5
	if dx*dx+dy*dy < 1e-6 {
		return 0, false
	}
	return math.Atan2(dy, dx), true
}

// snapCardinalAngle snaps a normalized angle to the nearest 90° multiple when
// within rotateSnapTolRad so users can easily level the horizon during drag.
func snapCardinalAngle(a float64) float64 {
	norm := fractal.NormalizeAngle(a)
	const step = math.Pi / 2.0
	nearest := math.Round(norm/step) * step
	if math.Abs(norm-nearest) <= rotateSnapTolRad {
		return fractal.NormalizeAngle(nearest)
	}
	return norm
}

func (s *State) applyRotateByLocked(delta float64) DirtyFlags {
	next := s.vp.RotatedBy(delta)
	s.vp = next
	s.setStatusLocked(fmt.Sprintf("Rotate: %s", next.FormatAngle()))
	s.markViewportChangedLocked()
	return DirtyView | DirtyChrome
}

func (s *State) resetRotationLocked() DirtyFlags {
	if s.vp.Angle == 0 {
		s.setStatusLocked("Rotate: 0°")
		return DirtyChrome
	}
	s.vp = s.vp.WithAngle(0)
	s.setStatusLocked("Rotate: 0°")
	s.markViewportChangedLocked()
	return DirtyView | DirtyChrome
}

// startClickZoomAnimLocked starts a short direct tween to newVP for left/right
// clicks. Setting animOverview equal to newVP makes FlightViewport interpolate
// directly without pulling out or pausing.
func (s *State) startClickZoomAnimLocked(newVP fractal.Viewport, limitMsg string) DirtyFlags {
	if newVP.Width() == s.vp.Width() {
		s.setStatusLocked(limitMsg)
		return DirtyChrome
	}
	return s.startDirectTweenLocked(newVP)
}

func (s *State) startDirectTweenLocked(newVP fractal.Viewport) DirtyFlags {
	s.animActive = true
	s.animToDefault = false
	s.animFromColorScale = max(s.autoColor.scale, 1.0)
	s.animID++
	s.animStart = time.Now()
	s.animFrom = s.vp
	s.animTo = newVP
	s.animOverview = newVP
	s.animDuration = clickZoomAnimDuration
	s.userMoved = true
	s.gen.Add(1)
	return DirtyView
}

// baseMaxIterLocked returns the zoom- and resolution-aware automatic limit
// for the current viewport, before auto-boost or manual adjustments.
func (s *State) baseMaxIterLocked() int {
	w, subH := s.subpixelSizeLocked()
	return fractal.BaseMaxIter(s.vp, w, subH)
}

// effectiveAutoLevelLocked returns the auto boost that applies to the current
// viewport. A boost earned at some depth is dropped once the user zooms out by
// more than 10x from there, since shallower views need far fewer iterations.
func (s *State) effectiveAutoLevelLocked() int {
	if s.manualIter || s.autoLevel <= 0 {
		return 0
	}
	w, subH := s.subpixelSizeLocked()
	if fractal.PixelDepth(s.vp, w, subH) < s.autoDepth-1 {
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
	raw := s.baseMaxIterLocked()<<s.effectiveAutoLevelLocked() + s.iterBonus
	if s.manualIter {
		return fractal.ClampManualMaxIter(raw)
	}
	return fractal.ClampMaxIter(raw)
}

// setManualMaxIterLocked pins the current limit to n and disables auto-boosting.
func (s *State) setManualMaxIterLocked(n int) {
	s.manualIter = true
	s.autoLevel = 0
	s.iterBonus = n - s.baseMaxIterLocked()
}

// adjustMaxIterLocked doubles (dir > 0) or halves (dir < 0) the iteration limit
// and switches to manual iteration control until the view is reset.
func (s *State) adjustMaxIterLocked(dir int) DirtyFlags {
	cur := s.maxIterLocked()
	next := cur * 2
	if dir < 0 {
		next = cur / 2
	}
	next = fractal.ClampManualMaxIter(next)
	s.setManualMaxIterLocked(next)
	s.setStatusLocked(fmt.Sprintf("Max iterations: %d (manual)", next))
	if next != cur {
		s.markViewportChangedLocked()
		return DirtyView | DirtyChrome
	}
	return DirtyChrome
}

// SetActivity updates the active background compute stage shown in the
// bottom-right spinner pill. Returns true if the phase changed.
func (s *State) SetActivity(phase ActivityPhase) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activity == phase {
		return false
	}
	s.activity = phase
	return true
}

// Activity returns the current background compute phase.
func (s *State) Activity() ActivityPhase {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activity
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
	w, subH := s.subpixelSizeLocked()
	s.autoDepth = fractal.PixelDepth(s.vp, w, subH)
	s.activity = ActivityDeepening
	s.gen.Add(1)
	return true
}

func (s *State) startBookmarkAnimationLocked(bm config.Bookmark, w, h int) bool {
	s.activeOverlay = OverlayNone
	s.drag = dragSession{}
	dest := fractal.ViewportFromCenterZoom(bm.Re, bm.Im, bm.Zoom, w, h, s.charAspect)
	if bm.IsDefault {
		dest = fractal.DefaultViewportForSize(w, h, s.charAspect)
	}
	// Already sitting at this bookmark (and not mid-flight elsewhere): treat as
	// a no-op so auto-tuned iterations and the rendered buffer stay untouched,
	// except bookmark 0 still resets an explicit manual iteration limit.
	if !s.animActive && s.vp == dest {
		if bm.IsDefault && s.manualIter {
			s.resetViewLocked(w, h)
			s.showViewStatusLocked()
			s.gen.Add(1)
			return true
		}
		s.setStatusLocked(fmt.Sprintf("Bookmark: %s", bm.Name))
		return false
	}
	prevColorScale := max(s.autoColor.scale, 1.0)
	s.resetIterModeLocked()
	s.animActive = true
	s.animToDefault = bm.IsDefault
	s.animFromColorScale = prevColorScale
	s.autoColor.scale = prevColorScale
	s.animID++
	s.animStart = time.Now()
	s.animFrom = s.vp
	s.animTo = dest
	s.animOverview = fractal.OverviewViewport(s.vp, dest, w, h, s.charAspect)
	s.animDuration = bookmarkFlightDuration(s.animFrom, s.animOverview, s.animTo)
	s.userMoved = true
	s.setStatusLocked(fmt.Sprintf("Bookmark: %s", bm.Name))
	s.gen.Add(1)
	return true
}

// bookmarkFlightDuration scales flight time gently with total log10 zoom travel
// so deep landmarks get enough frames to feel fluid without making shallow hops slow.
func bookmarkFlightDuration(from, overview, to fractal.Viewport) time.Duration {
	var decades float64
	if from.SpanY > 0 && to.SpanY > 0 && overview.SpanY > 0 {
		if from.SpanY >= overview.SpanY*0.95 {
			decades = math.Abs(math.Log10(to.SpanY / from.SpanY))
		} else {
			decades = math.Abs(math.Log10(overview.SpanY/from.SpanY)) + math.Abs(math.Log10(overview.SpanY/to.SpanY))
		}
	}
	d := bookmarkAnimBaseDuration + time.Duration(decades*float64(bookmarkAnimPerDecade))
	return min(max(d, bookmarkAnimMinDuration), bookmarkAnimMaxDuration)
}

// AdvanceAnimation updates the live viewport and color scale as each flight
// frame is presented (without bumping generation), so user input mid-flight
// takes over smoothly from the current camera position instead of snapping back
// to where the flight started.
func (s *State) AdvanceAnimation(animID uint64, frameVP fractal.Viewport, frameColorScale float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.animActive || s.animID != animID {
		return
	}
	s.vp = frameVP
	if frameColorScale > 0 {
		s.autoColor = autoColorState{
			scale:     frameColorScale,
			spanY:     frameVP.SpanY,
			fullRes:   false,
			baseScale: frameColorScale,
			baseSpanY: frameVP.SpanY,
		}
	}
}

// FinishAnimationWithColorScale completes an active bookmark flight and, if
// finalAutoScale > 0, locks in the probed destination auto color scale so the
// final full-resolution frame renders with zero palette snap.
func (s *State) FinishAnimationWithColorScale(animID uint64, finalAutoScale float64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.animActive || s.animID != animID {
		return false
	}
	toDefault := s.animToDefault
	s.vp = s.animTo
	s.animActive = false
	s.userMoved = !toDefault
	s.animToDefault = false
	if finalAutoScale > 0 {
		// When returning to bookmark 0 (overview), leave fullRes false with a
		// zero baseline so the final full-resolution frame refines directly to
		// the exact same auto color scale computed on startup.
		if toDefault {
			s.autoColor = autoColorState{
				scale: finalAutoScale,
				spanY: s.vp.SpanY,
			}
		} else {
			s.autoColor = autoColorState{
				scale:     finalAutoScale,
				spanY:     s.vp.SpanY,
				fullRes:   true,
				baseScale: finalAutoScale,
				baseSpanY: s.vp.SpanY,
			}
		}
	} else if toDefault {
		s.autoColor = autoColorState{scale: 1.0}
	}
	s.showViewStatusLocked()
	s.gen.Add(1)
	return true
}

// UpdateAutoColorScale adapts the baseline color density to a completed
// full-resolution frame's escape-count spread whenever the zoom level changes
// (or refines an earlier preview measurement at the same zoom level), keeping
// panning at a fixed zoom 100% color-invariant. Modest zoom steps
// (wheel/click/key) damp changes in log space with a small deadband to avoid
// sudden flashes.
func (s *State) UpdateAutoColorScale(gen uint64, buf *fractal.FrameBuffer) bool {
	return s.updateAutoColorScale(gen, buf, true)
}

// UpdateAutoColorScalePreview seeds auto color density from a coarse preview
// buffer. The subsequent full-resolution frame may refine it once using the
// same pre-step baseline so small-zoom damping is never applied twice.
func (s *State) UpdateAutoColorScalePreview(gen uint64, buf *fractal.FrameBuffer) bool {
	return s.updateAutoColorScale(gen, buf, false)
}

// HasAutoColorSeed reports whether auto color density has been measured for at
// least one viewport yet.
func (s *State) HasAutoColorSeed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.autoColor.spanY > 0
}

func (s *State) updateAutoColorScale(gen uint64, buf *fractal.FrameBuffer, fullRes bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gen != s.gen.Load() || buf == nil || buf.VP.SpanY <= 0 {
		return false
	}
	const (
		panRatioTol           = 0.01
		smallZoomRatio        = 4.0
		smallZoomBlend        = 0.35
		colorDeadband         = 0.05
		previewRefineDeadband = 0.15
	)
	sameSpan := s.autoColor.spanY > 0 && math.Abs(buf.VP.SpanY/s.autoColor.spanY-1.0) < panRatioTol
	if sameSpan && (s.autoColor.fullRes || !fullRes) {
		return false
	}
	spread, count := buf.LogEscapeSpread()
	if count < 32 || spread <= 0 {
		return false
	}
	target := palette.AutoColorScaleForSpread(buf.VP.SpanX, buf.VP.SpanY, spread)

	baseScale, baseSpanY := s.autoColor.scale, s.autoColor.spanY
	if sameSpan {
		baseScale, baseSpanY = s.autoColor.baseScale, s.autoColor.baseSpanY
	} else {
		s.autoColor.baseScale = baseScale
		s.autoColor.baseSpanY = baseSpanY
	}
	// Refining a flight-probe seed (baseSpanY == 0) commits the exact full-res
	// target so returning to bookmark 0 matches startup bit-for-bit.
	refiningSeed := sameSpan && !s.autoColor.fullRes && fullRes && s.autoColor.baseSpanY == 0
	s.autoColor.spanY = buf.VP.SpanY
	s.autoColor.fullRes = fullRes

	deadband := colorDeadband
	if sameSpan && !refiningSeed && fullRes {
		deadband = previewRefineDeadband
	}
	if !refiningSeed && s.autoColor.scale > 0 && math.Abs(target/s.autoColor.scale-1.0) < deadband {
		return false
	}
	next := target
	var zoomRatio float64
	if baseSpanY > 0 {
		zoomRatio = buf.VP.SpanY / baseSpanY
	}
	if zoomRatio > 1.0/smallZoomRatio && zoomRatio < smallZoomRatio && baseScale > 0 {
		next = baseScale * math.Pow(target/baseScale, smallZoomBlend)
		if math.Abs(next/target-1.0) < colorDeadband {
			next = target
		}
	}
	changed := next != s.autoColor.scale
	s.autoColor.scale = next
	return changed
}

// adjustColorDensityLocked changes color density by 0.01 on single taps and
// gently ramps up the additive step when held down so reaching the end-stop
// takes ~5 seconds of typical key-repeat hold time.
func (s *State) adjustColorDensityLocked(dir int, repeat int, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	dt := now.Sub(s.lastDensityAt)
	isRepeat := dir == s.lastDensityDir && !s.lastDensityAt.IsZero() &&
		(repeat > 1 || (dt >= 0 && dt <= colorDensityRepeatWindow))

	step := palette.ColorScaleStep
	if !isRepeat {
		s.lastDensityDir = dir
		s.lastDensityAt = now
		s.densityHoldStart = now
	} else {
		if dt <= 0 {
			dt = colorDensityDefaultDT
			s.densityHoldStart = s.densityHoldStart.Add(-dt)
		}
		s.lastDensityAt = now
		if holdDur := now.Sub(s.densityHoldStart); holdDur >= colorDensityRampDelay {
			p := min((holdDur-colorDensityRampDelay).Seconds()/colorDensityRampDuration.Seconds(), 1.0)
			rate := colorDensityMinRate + (colorDensityMaxRate-colorDensityMinRate)*p
			step = min(max(rate*dt.Seconds(), palette.ColorScaleStep), palette.MaxColorScaleStep)
		}
	}

	if dir < 0 {
		s.colorScale = min(max(s.colorScale-step, palette.MinColorScale), palette.MaxColorScale)
	} else {
		s.colorScale = min(max(s.colorScale+step, palette.MinColorScale), palette.MaxColorScale)
	}
	s.setStatusLocked(fmt.Sprintf("Color density: %.2fx", s.colorScale))
}

func (s *State) resetColorDensityLocked() {
	s.colorScale = palette.DefaultColorScale
	s.lastDensityDir = 0
	s.lastDensityAt = time.Time{}
	s.densityHoldStart = time.Time{}
	s.lastWheelDensityDir = 0
	s.lastWheelDensityAt = time.Time{}
	s.wheelDensityBurstStart = time.Time{}
	s.setStatusLocked(fmt.Sprintf("Color density: %.2fx (auto)", s.colorScale))
}

// adjustColorDensityWheelLocked scales color density multiplicatively so each
// wheel notch feels uniform across the 0.05x–16.0x range. Rapid same-direction
// ticks smoothly ramp the per-tick factor from 1.04x up to a capped 1.14x.
func (s *State) adjustColorDensityWheelLocked(dir int, now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	dt := now.Sub(s.lastWheelDensityAt)
	isBurst := dir == s.lastWheelDensityDir && !s.lastWheelDensityAt.IsZero() &&
		dt >= 0 && dt <= wheelDensityBurstWin

	factor := wheelDensityBaseFactor
	if !isBurst {
		s.lastWheelDensityDir = dir
		s.lastWheelDensityAt = now
		s.wheelDensityBurstStart = now
	} else {
		s.lastWheelDensityAt = now
		p := min(now.Sub(s.wheelDensityBurstStart).Seconds()/wheelDensityRampDur.Seconds(), 1.0)
		factor = wheelDensityBaseFactor + (wheelDensityMaxFactor-wheelDensityBaseFactor)*p
	}

	prev := s.colorScale
	var next float64
	if dir < 0 {
		next = min(max(prev/factor, palette.MinColorScale), palette.MaxColorScale)
	} else {
		next = min(max(prev*factor, palette.MinColorScale), palette.MaxColorScale)
	}
	// Detent at DefaultColorScale (1.00x) so scrolling across 1.00 lands cleanly on it.
	if (prev < palette.DefaultColorScale && next > palette.DefaultColorScale) ||
		(prev > palette.DefaultColorScale && next < palette.DefaultColorScale) {
		next = palette.DefaultColorScale
	}
	s.colorScale = next
	s.setStatusLocked(fmt.Sprintf("Color density: %.2fx", s.colorScale))
}
