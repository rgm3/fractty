// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

// HandleKeyEvent processes a tcell/v3 keyboard event and returns
// (dirtyFlags, shouldQuit).
func (s *State) HandleKeyEvent(ev *tcell.EventKey, w, h int) (DirtyFlags, bool) {
	if !ev.Pressed() {
		return DirtyNone, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setSizeLocked(w, h)

	stepMult := 1
	if ev.Modifiers()&tcell.ModShift != 0 {
		stepMult = fastPanMultiplier
	}

	// Global shortcuts that work regardless of active overlay.
	switch ev.Key() {
	case tcell.KeyCtrlC:
		return DirtyNone, true
	case tcell.KeyF1:
		s.toggleOverlayLocked(OverlayHelp)
		return DirtyChrome, false
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModCtrl != 0 && (ev.Str() == "c" || ev.Str() == "C") {
			return DirtyNone, true
		}
	}

	if s.activeOverlay != OverlayNone {
		return s.handleOverlayKeyLocked(ev, w, h)
	}

	switch ev.Key() {
	case tcell.KeyEscape:
		if s.drag.mode == dragBoxPrimary || s.drag.mode == dragBoxSecondary {
			s.drag = dragSession{}
			s.swallowMouseRelease = true
			return DirtyChrome, false
		}
		return DirtyNone, false
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			return DirtyNone, false
		}
		str := ev.Str()
		switch str {
		case "?", "h", "H":
			s.toggleOverlayLocked(OverlayHelp)
			return DirtyChrome, false
		case "b", "B":
			s.toggleOverlayLocked(OverlayBookmarks)
			return DirtyChrome, false
		case " ":
			s.showHUD = !s.showHUD
			if s.showHUD {
				s.statusMsg = ""
			} else {
				s.setStatusLocked("HUD: off")
			}
			return DirtyChrome, false
		case "q":
			return DirtyNone, true
		case "+", "=":
			return s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / keyZoomFactor)), false
		case "-", "_":
			return s.applyZoomOutLocked(s.vp.ZoomAtCenter(keyZoomFactor)), false
		case "[":
			return s.applyCharAspectLocked(s.charAspect-fractal.CharAspectStep, w, h), false
		case "]":
			return s.applyCharAspectLocked(s.charAspect+fractal.CharAspectStep, w, h), false
		case "c", "C":
			if s.caps.ColorMode == palette.ModeMono {
				s.setStatusLocked("Palette: not used in mono")
				return DirtyChrome, false
			}
			s.openOverlayLocked(OverlayPalettes)
			return DirtyChrome, false
		case "d", "D":
			if str == "d" {
				return s.cycleDitherModeLocked(1), false
			}
			return s.cycleDitherModeLocked(-1), false
		case "s", "S":
			if s.caps.ColorMode != palette.ModeTrueColor && s.caps.ColorMode != palette.Mode256 {
				s.setStatusLocked(fmt.Sprintf("Smooth stops: n/a in %s", s.caps.ColorMode))
				return DirtyChrome, false
			}
			return s.toggleSmoothDiscreteLocked(), false
		case "g", "G":
			s.openOverlayLocked(OverlayGlyphs)
			return DirtyChrome, false
		case "m", "M":
			modes := s.availableColorModesLocked()
			if len(modes) <= 1 {
				s.setStatusLocked(fmt.Sprintf("Color mode: %s", s.caps.ColorMode))
				return DirtyChrome, false
			}
			curIdx := 0
			for i, m := range modes {
				if m == s.caps.ColorMode {
					curIdx = i
					break
				}
			}
			if str == "m" {
				curIdx = (curIdx + 1) % len(modes)
			} else {
				curIdx = (curIdx - 1 + len(modes)) % len(modes)
			}
			next := modes[curIdx]
			s.setColorModeLocked(next)
			if next == palette.ModeTrueColor && palette.At(s.paletteIdx).IsDiscrete() {
				s.ditherMode = palette.DitherBayer
			} else {
				s.ditherMode = palette.DefaultDitherForMode(next)
			}
			s.setStatusLocked(fmt.Sprintf("Color mode: %s", next))
			dirty := DirtyShading | DirtyChrome
			if usesQuincunxSS(next, s.paletteIdx, s.glyphMode) {
				dirty |= DirtyView
			}
			return dirty, false
		case "a", "A":
			return s.toggleAttrsLocked(), false
		case "l", "L":
			if str == "l" {
				return s.toggleGlowLocked(), false
			}
			return s.resetGlowAutoLocked(), false
		case "v", "V":
			if s.caps.ColorMode == palette.ModeMono {
				s.setStatusLocked("Palette: not used in mono")
				return DirtyChrome, false
			}
			return s.toggleReversePaletteLocked(), false
		case "i", "I":
			return s.toggleInvertLocked(), false
		case ",", "<":
			s.adjustColorDensityLocked(-1, ev.Repeat(), ev.When())
			return DirtyShading | DirtyChrome, false
		case ".", ">":
			s.adjustColorDensityLocked(1, ev.Repeat(), ev.When())
			return DirtyShading | DirtyChrome, false
		case "n":
			return s.adjustMaxIterLocked(1), false
		case "N":
			return s.adjustMaxIterLocked(-1), false
		case "r":
			return s.applyRotateByLocked(keyRotateStepRad), false
		case "R":
			return s.applyRotateByLocked(-keyRotateStepRad), false
		case "k", "K":
			return s.saveKeyframeLocked(), false
		default:
			if len(str) == 1 && str[0] >= '0' && str[0] <= '9' {
				idx := int(str[0] - '0')
				if idx < len(config.BuiltinBookmarks) {
					s.bookmarkIdx = idx
					if s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h) {
						return DirtyView | DirtyChrome, false
					}
					return DirtyChrome, false
				}
			}
		}
	case tcell.KeyUp:
		if next := fractal.PanViewport(s.vp, 0, -stepMult, w, h); next != s.vp {
			s.vp = next
			s.showViewStatusLocked()
			s.markViewportChangedLocked()
			return DirtyView | DirtyChrome, false
		}
		return DirtyNone, false
	case tcell.KeyDown:
		if next := fractal.PanViewport(s.vp, 0, stepMult, w, h); next != s.vp {
			s.vp = next
			s.showViewStatusLocked()
			s.markViewportChangedLocked()
			return DirtyView | DirtyChrome, false
		}
		return DirtyNone, false
	case tcell.KeyLeft:
		if next := fractal.PanViewport(s.vp, -stepMult, 0, w, h); next != s.vp {
			s.vp = next
			s.showViewStatusLocked()
			s.markViewportChangedLocked()
			return DirtyView | DirtyChrome, false
		}
		return DirtyNone, false
	case tcell.KeyRight:
		if next := fractal.PanViewport(s.vp, stepMult, 0, w, h); next != s.vp {
			s.vp = next
			s.showViewStatusLocked()
			s.markViewportChangedLocked()
			return DirtyView | DirtyChrome, false
		}
		return DirtyNone, false
	case tcell.KeyHome:
		if len(config.BuiltinBookmarks) > 0 {
			s.bookmarkIdx = 0
			if s.startBookmarkAnimationLocked(config.BuiltinBookmarks[0], w, h) {
				return DirtyView | DirtyChrome, false
			}
			return DirtyChrome, false
		}
	case tcell.KeyPgUp:
		return s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / keyZoomFactor)), false
	case tcell.KeyPgDn:
		return s.applyZoomOutLocked(s.vp.ZoomAtCenter(keyZoomFactor)), false
	}

	return DirtyNone, false
}

func (s *State) handleOverlayKeyLocked(ev *tcell.EventKey, w, h int) (DirtyFlags, bool) {
	switch s.activeOverlay {
	case OverlayHelp:
		return s.handleHelpKeyLocked(ev)
	case OverlayBookmarks:
		return s.handleBookmarksKeyLocked(ev, w, h)
	case OverlayPalettes:
		return s.handlePalettesKeyLocked(ev)
	case OverlayGlyphs:
		return s.handleGlyphsKeyLocked(ev, w, h)
	default:
		return DirtyNone, false
	}
}

func (s *State) handleHelpKeyLocked(ev *tcell.EventKey) (DirtyFlags, bool) {
	page := max(helpVisibleRows(s.scrW, s.scrH)-1, 1)
	scrollBy := func(delta int) DirtyFlags {
		next := clampHelpScroll(s.helpScroll+delta, s.scrW, s.scrH)
		if next == s.helpScroll {
			return DirtyNone
		}
		s.helpScroll = next
		return DirtyChrome
	}
	switch ev.Key() {
	case tcell.KeyEscape, tcell.KeyBackspace, tcell.KeyEnter:
		s.openOverlayLocked(OverlayNone)
		return DirtyChrome, false
	case tcell.KeyUp:
		return scrollBy(-1), false
	case tcell.KeyDown:
		return scrollBy(1), false
	case tcell.KeyPgUp:
		return scrollBy(-page), false
	case tcell.KeyPgDn:
		return scrollBy(page), false
	case tcell.KeyHome:
		return scrollBy(-len(helpEntries)), false
	case tcell.KeyEnd:
		return scrollBy(len(helpEntries)), false
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			return DirtyNone, false
		}
		switch ev.Str() {
		case "?", "h", "H", " ":
			s.openOverlayLocked(OverlayNone)
			return DirtyChrome, false
		case "k":
			return scrollBy(-1), false
		case "j":
			return scrollBy(1), false
		case "b", "B":
			s.openOverlayLocked(OverlayBookmarks)
			return DirtyChrome, false
		case "c", "C":
			if s.caps.ColorMode == palette.ModeMono {
				s.setStatusLocked("Palette: not used in mono")
				return DirtyChrome, false
			}
			s.openOverlayLocked(OverlayPalettes)
			return DirtyChrome, false
		case "g", "G":
			s.openOverlayLocked(OverlayGlyphs)
			return DirtyChrome, false
		case "q":
			return DirtyNone, true
		}
	}
	return DirtyNone, false
}

type listKeyAction uint8

const (
	listActionNone listKeyAction = iota
	listActionMove
	listActionConfirm
	listActionCancel
)

func handleListKey(ev *tcell.EventKey, curIdx, count int) (int, listKeyAction) {
	clamp := func(idx int) int {
		if count <= 0 {
			return 0
		}
		return min(max(idx, 0), count-1)
	}
	switch ev.Key() {
	case tcell.KeyEscape, tcell.KeyBackspace:
		return curIdx, listActionCancel
	case tcell.KeyEnter:
		return clamp(curIdx), listActionConfirm
	case tcell.KeyUp:
		if count <= 0 {
			return 0, listActionMove
		}
		return (clamp(curIdx) - 1 + count) % count, listActionMove
	case tcell.KeyDown:
		if count <= 0 {
			return 0, listActionMove
		}
		return (clamp(curIdx) + 1) % count, listActionMove
	case tcell.KeyHome:
		return 0, listActionMove
	case tcell.KeyEnd:
		if count <= 0 {
			return 0, listActionMove
		}
		return count - 1, listActionMove
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			return curIdx, listActionNone
		}
		str := ev.Str()
		switch str {
		case "k":
			if count <= 0 {
				return 0, listActionMove
			}
			return (clamp(curIdx) - 1 + count) % count, listActionMove
		case "j":
			if count <= 0 {
				return 0, listActionMove
			}
			return (clamp(curIdx) + 1) % count, listActionMove
		case " ":
			return clamp(curIdx), listActionConfirm
		default:
			if len(str) == 1 && str[0] >= '0' && str[0] <= '9' {
				idx := int(str[0] - '0')
				if idx < count {
					return idx, listActionConfirm
				}
			}
		}
	}
	return curIdx, listActionNone
}

func (s *State) handleBookmarksKeyLocked(ev *tcell.EventKey, w, h int) (DirtyFlags, bool) {
	if ev.Key() == tcell.KeyRune && ev.Modifiers()&tcell.ModCtrl == 0 {
		switch ev.Str() {
		case "b", "B":
			s.openOverlayLocked(OverlayNone)
			return DirtyChrome, false
		case "c", "C":
			if s.caps.ColorMode == palette.ModeMono {
				s.setStatusLocked("Palette: not used in mono")
				return DirtyChrome, false
			}
			s.openOverlayLocked(OverlayPalettes)
			return DirtyChrome, false
		case "g", "G":
			s.openOverlayLocked(OverlayGlyphs)
			return DirtyChrome, false
		case "?", "h", "H":
			s.openOverlayLocked(OverlayHelp)
			return DirtyChrome, false
		case "q":
			return DirtyNone, true
		}
	}

	n := len(config.BuiltinBookmarks)
	nextIdx, action := handleListKey(ev, s.bookmarkIdx, n)
	switch action {
	case listActionCancel:
		s.openOverlayLocked(OverlayNone)
		return DirtyChrome, false
	case listActionMove:
		if n > 0 {
			s.bookmarkIdx = nextIdx
		}
		return DirtyChrome, false
	case listActionConfirm:
		if n > 0 {
			s.bookmarkIdx = nextIdx
			if s.startBookmarkAnimationLocked(config.BuiltinBookmarks[nextIdx], w, h) {
				return DirtyView | DirtyChrome, false
			}
			return DirtyChrome, false
		}
		s.openOverlayLocked(OverlayNone)
		return DirtyChrome, false
	}
	return DirtyNone, false
}

func (s *State) applyGlyphModeLocked(gm palette.GlyphMode) DirtyFlags {
	oldScaleKey := s.subpixelKey.Load()
	hadSS := usesQuincunxSS(s.caps.ColorMode, s.paletteIdx, s.glyphMode)
	s.setGlyphModeLocked(gm)
	s.setStatusLocked(fmt.Sprintf("Glyphs: %s", s.glyphMode.Description()))
	dirty := DirtyShading | DirtyChrome
	if s.subpixelKey.Load() != oldScaleKey || (!hadSS && usesQuincunxSS(s.caps.ColorMode, s.paletteIdx, s.glyphMode)) {
		dirty |= DirtyView
	}
	return dirty
}

func (s *State) applyCharAspectLocked(next float64, w, h int) DirtyFlags {
	s.charAspect = min(max(next, fractal.MinCharAspect), fractal.MaxCharAspect)
	s.vp = s.vp.WithAspect(w, h, s.charAspect)
	s.setStatusLocked(fmt.Sprintf("Char aspect: %.2f (W:H)", s.charAspect))
	s.markViewportChangedLocked()
	return DirtyView | DirtyChrome
}

func (s *State) toggleAttrsLocked() DirtyFlags {
	s.useAttrs = !s.useAttrs
	if s.useAttrs {
		s.setStatusLocked("Attrs (bold/dim): on")
	} else {
		s.setStatusLocked("Attrs (bold/dim): off")
	}
	return DirtyShading | DirtyChrome
}

func (s *State) toggleGlowLocked() DirtyFlags {
	sh := s.shadingLocked()
	wasAuto := s.glowMode == palette.GlowAuto
	suffix := ""
	if wasAuto {
		suffix = " (was auto)"
	}
	currentlyOn := sh.effectiveGlow(sh.wideRamp())
	if !sh.supportsGlow() {
		currentlyOn = s.glowMode == palette.GlowOn
	}
	if currentlyOn {
		s.glowMode = palette.GlowOff
		s.setStatusLocked("Background glow: off" + suffix)
	} else {
		s.glowMode = palette.GlowOn
		s.setStatusLocked("Background glow: on" + suffix)
	}
	if sh.supportsGlow() {
		return DirtyShading | DirtyChrome
	}
	return DirtyChrome
}

func (s *State) resetGlowAutoLocked() DirtyFlags {
	sh := s.shadingLocked()
	s.glowMode = palette.GlowAuto
	s.setStatusLocked("Background glow: auto")
	if sh.supportsGlow() {
		return DirtyShading | DirtyChrome
	}
	return DirtyChrome
}

func (s *State) toggleInvertLocked() DirtyFlags {
	s.invert = !s.invert
	if s.invert {
		s.setStatusLocked("Invert: on")
	} else {
		s.setStatusLocked("Invert: off")
	}
	return DirtyShading | DirtyChrome
}

func (s *State) applyPaletteIdxLocked(idx int) DirtyFlags {
	wasDiscrete := palette.At(s.paletteIdx).WithSmoothDiscrete(s.smoothDiscrete).IsDiscrete()
	s.setPaletteIdxLocked(idx)
	dirty := DirtyShading | DirtyChrome
	if s.caps.ColorMode == palette.ModeTrueColor {
		if palette.At(s.paletteIdx).WithSmoothDiscrete(s.smoothDiscrete).IsDiscrete() {
			s.ditherMode = palette.DitherBayer
		} else if wasDiscrete {
			s.ditherMode = palette.DitherNone
			if usesQuincunxSS(s.caps.ColorMode, s.paletteIdx, s.glyphMode) {
				dirty |= DirtyView
			}
		}
	}
	return dirty
}

func (s *State) cycleDitherModeLocked(dir int) DirtyFlags {
	n := palette.DitherMode(palette.DitherCount())
	if dir >= 0 {
		s.ditherMode = (s.ditherMode + 1) % n
	} else {
		s.ditherMode = (s.ditherMode - 1 + n) % n
	}
	s.setStatusLocked(fmt.Sprintf("Dither: %s", s.ditherMode.Description()))
	return DirtyShading | DirtyChrome
}

func (s *State) toggleReversePaletteLocked() DirtyFlags {
	s.reversePalette = !s.reversePalette
	if s.reversePalette {
		s.setStatusLocked("Palette order: reversed")
	} else {
		s.setStatusLocked("Palette order: normal")
	}
	return DirtyShading | DirtyChrome
}

func (s *State) toggleSmoothDiscreteLocked() DirtyFlags {
	s.smoothDiscrete = !s.smoothDiscrete
	if s.smoothDiscrete {
		s.setStatusLocked("Smooth stops: on")
	} else {
		s.setStatusLocked("Smooth stops: off")
	}
	return DirtyShading | DirtyChrome
}

func (s *State) closePalettesOverlayLocked() DirtyFlags {
	s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
	s.openOverlayLocked(OverlayNone)
	return DirtyChrome
}

func (s *State) handlePalettesKeyLocked(ev *tcell.EventKey) (DirtyFlags, bool) {
	switch ev.Key() {
	case tcell.KeyLeft:
		s.adjustColorDensityLocked(-1, ev.Repeat(), ev.When())
		return DirtyShading | DirtyChrome, false
	case tcell.KeyRight:
		s.adjustColorDensityLocked(1, ev.Repeat(), ev.When())
		return DirtyShading | DirtyChrome, false
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModCtrl == 0 {
			switch ev.Str() {
			case "c", "C":
				s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
				s.openOverlayLocked(OverlayNone)
				return DirtyChrome, false
			case "b", "B":
				s.openOverlayLocked(OverlayBookmarks)
				return DirtyChrome, false
			case "g", "G":
				s.openOverlayLocked(OverlayGlyphs)
				return DirtyChrome, false
			case "?", "h", "H":
				s.openOverlayLocked(OverlayHelp)
				return DirtyChrome, false
			case "v", "V":
				return s.toggleReversePaletteLocked(), false
			case "s", "S":
				return s.toggleSmoothDiscreteLocked(), false
			case "d", "D":
				if ev.Str() == "d" {
					return s.cycleDitherModeLocked(1), false
				}
				return s.cycleDitherModeLocked(-1), false
			case ",", "<":
				s.adjustColorDensityLocked(-1, ev.Repeat(), ev.When())
				return DirtyShading | DirtyChrome, false
			case ".", ">":
				s.adjustColorDensityLocked(1, ev.Repeat(), ev.When())
				return DirtyShading | DirtyChrome, false
			case "q":
				return DirtyNone, true
			}
		}
	}

	n := palette.Count()
	nextIdx, action := handleListKey(ev, s.paletteIdx, n)
	switch action {
	case listActionCancel:
		return s.closePalettesOverlayLocked(), false
	case listActionMove:
		if n > 0 && nextIdx != s.paletteIdx {
			return s.applyPaletteIdxLocked(nextIdx), false
		}
		return DirtyNone, false
	case listActionConfirm:
		dirty := DirtyChrome
		if n > 0 && nextIdx != s.paletteIdx {
			dirty |= s.applyPaletteIdxLocked(nextIdx)
		}
		s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
		s.openOverlayLocked(OverlayNone)
		return dirty, false
	}
	return DirtyNone, false
}

func glyphModeIndex(modes []palette.GlyphMode, target palette.GlyphMode) int {
	for i, gm := range modes {
		if gm == target {
			return i
		}
	}
	return 0
}

func (s *State) closeGlyphsOverlayLocked() DirtyFlags {
	s.setStatusLocked(fmt.Sprintf("Glyphs: %s", s.glyphMode.Description()))
	s.openOverlayLocked(OverlayNone)
	return DirtyChrome
}

func (s *State) handleGlyphsKeyLocked(ev *tcell.EventKey, w, h int) (DirtyFlags, bool) {
	switch ev.Key() {
	case tcell.KeyLeft:
		return s.applyCharAspectLocked(s.charAspect-fractal.CharAspectStep, w, h), false
	case tcell.KeyRight:
		return s.applyCharAspectLocked(s.charAspect+fractal.CharAspectStep, w, h), false
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModCtrl == 0 {
			switch ev.Str() {
			case "g", "G":
				return s.closeGlyphsOverlayLocked(), false
			case "c", "C":
				if s.caps.ColorMode == palette.ModeMono {
					s.setStatusLocked("Palette: not used in mono")
					return DirtyChrome, false
				}
				s.openOverlayLocked(OverlayPalettes)
				return DirtyChrome, false
			case "b", "B":
				s.openOverlayLocked(OverlayBookmarks)
				return DirtyChrome, false
			case "?", "h", "H":
				s.openOverlayLocked(OverlayHelp)
				return DirtyChrome, false
			case "a", "A":
				return s.toggleAttrsLocked(), false
			case "l", "L":
				if ev.Str() == "l" {
					return s.toggleGlowLocked(), false
				}
				return s.resetGlowAutoLocked(), false
			case "i", "I":
				return s.toggleInvertLocked(), false
			case "[":
				return s.applyCharAspectLocked(s.charAspect-fractal.CharAspectStep, w, h), false
			case "]":
				return s.applyCharAspectLocked(s.charAspect+fractal.CharAspectStep, w, h), false
			case "q":
				return DirtyNone, true
			}
		}
	}

	modes := s.availableGlyphModesLocked()
	curIdx := glyphModeIndex(modes, s.glyphMode)
	nextIdx, action := handleListKey(ev, curIdx, len(modes))
	switch action {
	case listActionCancel:
		return s.closeGlyphsOverlayLocked(), false
	case listActionMove:
		if len(modes) > 0 && nextIdx != curIdx {
			return s.applyGlyphModeLocked(modes[nextIdx]), false
		}
		return DirtyNone, false
	case listActionConfirm:
		dirty := DirtyChrome
		if len(modes) > 0 && nextIdx != curIdx {
			dirty |= s.applyGlyphModeLocked(modes[nextIdx])
		}
		s.setStatusLocked(fmt.Sprintf("Glyphs: %s", s.glyphMode.Description()))
		s.openOverlayLocked(OverlayNone)
		return dirty, false
	}
	return DirtyNone, false
}

// HandleMouseEvent processes a mouse event and returns the resulting DirtyFlags.
func (s *State) HandleMouseEvent(ev *tcell.EventMouse, w, h int) DirtyFlags {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setSizeLocked(w, h)

	x, y := ev.Position()
	buttons := ev.Buttons()
	mods := ev.Modifiers()

	// Ignore wheel events while the terminal window is unfocused.
	if s.unfocused && buttons&(tcell.WheelUp|tcell.WheelDown|tcell.WheelLeft|tcell.WheelRight) != 0 {
		return DirtyNone
	}

	// If an overlay is open, wheel events scroll it, left-clicking a bookmark
	// row selects it, and clicking elsewhere dismisses the dialog.
	if s.activeOverlay != OverlayNone {
		if s.swallowMouseRelease {
			if buttons&(tcell.ButtonPrimary|tcell.ButtonSecondary|tcell.ButtonMiddle) == 0 {
				s.swallowMouseRelease = false
			}
			return DirtyNone
		}
		if buttons&(tcell.WheelUp|tcell.WheelDown) != 0 {
			return s.handleOverlayWheelLocked(x, y, buttons, ev.When())
		}
		if buttons&(tcell.ButtonPrimary|tcell.ButtonSecondary) != 0 {
			if s.inFocusGraceLocked(ev.When()) {
				return DirtyNone
			}
			if s.activeOverlay == OverlayPalettes && buttons&tcell.ButtonPrimary != 0 && s.drag.mode == dragDensitySlider {
				if sy, tx0, tx1, ok := paletteDensitySliderRect(s.scrW, s.scrH, s.paletteIdx, palette.Count()); ok && sy >= 0 {
					next := paletteDensityFromX(x, tx0, tx1)
					s.colorScale = next
					s.setStatusLocked(fmt.Sprintf("Color density: %.2f×", next))
					return DirtyShading | DirtyChrome
				}
				return DirtyNone
			}
			if s.activeOverlay == OverlayGlyphs && buttons&tcell.ButtonPrimary != 0 && s.drag.mode == dragAspectSlider {
				modes := s.availableGlyphModesLocked()
				curIdx := glyphModeIndex(modes, s.glyphMode)
				if sy, tx0, tx1, ok := glyphAspectSliderRect(s.scrW, s.scrH, curIdx, len(modes)); ok && sy >= 0 {
					next := glyphAspectFromX(x, tx0, tx1)
					return s.applyCharAspectLocked(next, w, h)
				}
				return DirtyNone
			}
			s.swallowMouseRelease = true
			if s.activeOverlay == OverlayBookmarks && buttons&tcell.ButtonPrimary != 0 {
				if idx, ok := bookmarkAt(s.scrW, s.scrH, s.bookmarkIdx, len(config.BuiltinBookmarks), x, y); ok {
					s.bookmarkIdx = idx
					if s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h) {
						return DirtyView | DirtyChrome
					}
					return DirtyChrome
				}
			}
			if s.activeOverlay == OverlayPalettes {
				if buttons&tcell.ButtonPrimary != 0 {
					if sy, tx0, tx1, ok := paletteDensitySliderRect(s.scrW, s.scrH, s.paletteIdx, palette.Count()); ok && y == sy && x >= tx0 && x < tx1 {
						s.drag = dragSession{mode: dragDensitySlider, startX: x, startY: y, curX: x, curY: y}
						s.swallowMouseRelease = false
						next := paletteDensityFromX(x, tx0, tx1)
						s.colorScale = next
						s.setStatusLocked(fmt.Sprintf("Color density: %.2f×", next))
						return DirtyShading | DirtyChrome
					}
					if ry, rx0, rx1, ok := paletteReverseRect(s.scrW, s.scrH, s.paletteIdx, palette.Count()); ok && y == ry && x >= rx0 && x < rx1 {
						return s.toggleReversePaletteLocked()
					}
					if sy, sx0, sx1, ok := paletteSmoothRect(s.scrW, s.scrH, s.paletteIdx, palette.Count()); ok && y == sy && x >= sx0 && x < sx1 {
						return s.toggleSmoothDiscreteLocked()
					}
					if dy, dx0, dx1, ok := paletteDitherRect(s.scrW, s.scrH, s.paletteIdx, palette.Count()); ok && y == dy && x >= dx0 && x < dx1 {
						return s.cycleDitherModeLocked(1)
					}
					if idx, ok := paletteAt(s.scrW, s.scrH, s.paletteIdx, palette.Count(), x, y); ok {
						if idx != s.paletteIdx {
							return s.applyPaletteIdxLocked(idx)
						}
						return DirtyNone
					}
				}
				s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
				s.openOverlayLocked(OverlayNone)
				s.drag = dragSession{}
				return DirtyChrome
			}
			if s.activeOverlay == OverlayGlyphs {
				if buttons&tcell.ButtonPrimary != 0 {
					modes := s.availableGlyphModesLocked()
					curIdx := glyphModeIndex(modes, s.glyphMode)
					if sy, tx0, tx1, ok := glyphAspectSliderRect(s.scrW, s.scrH, curIdx, len(modes)); ok && y == sy && x >= tx0 && x < tx1 {
						s.drag = dragSession{mode: dragAspectSlider, startX: x, startY: y, curX: x, curY: y}
						s.swallowMouseRelease = false
						next := glyphAspectFromX(x, tx0, tx1)
						return s.applyCharAspectLocked(next, w, h)
					}
					if rects, ok := glyphToggleRects(s.scrW, s.scrH, curIdx, len(modes)); ok {
						if r := rects[0]; y == r.y && x >= r.x0 && x < r.x1 {
							return s.toggleAttrsLocked()
						}
						if r := rects[1]; y == r.y && x >= r.x0 && x < r.x1 {
							return s.toggleGlowLocked()
						}
						if r := rects[2]; y == r.y && x >= r.x0 && x < r.x1 {
							return s.toggleInvertLocked()
						}
					}
					if idx, ok := glyphAt(s.scrW, s.scrH, curIdx, len(modes), x, y); ok {
						if idx != curIdx {
							return s.applyGlyphModeLocked(modes[idx])
						}
						return DirtyNone
					}
				}
				s.setStatusLocked(fmt.Sprintf("Glyphs: %s", s.glyphMode.Description()))
				s.openOverlayLocked(OverlayNone)
				s.drag = dragSession{}
				return DirtyChrome
			}
			s.openOverlayLocked(OverlayNone)
			s.drag = dragSession{}
			return DirtyChrome
		}
		if buttons == tcell.ButtonNone && s.drag.mode != dragNone {
			s.drag = dragSession{}
			return DirtyChrome
		}
		return DirtyNone
	}

	// Ignore leftover held-button motion and the matching release after an
	// overlay click (bookmark selection or dismissal) so slight pointer jitter
	// never cancels a bookmark flight or triggers a click-zoom behind the modal.
	if s.swallowMouseRelease {
		if buttons&(tcell.ButtonPrimary|tcell.ButtonSecondary|tcell.ButtonMiddle) == 0 {
			s.swallowMouseRelease = false
			if buttons == tcell.ButtonNone {
				return DirtyNone
			}
		} else {
			return DirtyNone
		}
	}

	// Handle scroll wheel impulses first (wheel events do not have release events).
	const wheelMask = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight
	if buttons&wheelMask != 0 {
		return s.handleWheelLocked(x, y, w, h, buttons, mods, ev.When())
	}

	if s.drag.mode == dragNone && buttons&(tcell.ButtonPrimary|tcell.ButtonSecondary|tcell.ButtonMiddle) != 0 && s.inFocusGraceLocked(ev.When()) {
		return DirtyNone
	}

	return s.handleDragMouseLocked(x, y, w, h, buttons, mods)
}

// HandleFocusEvent updates window focus state so click-to-focus events do not
// trigger accidental zooms or drags.
func (s *State) HandleFocusEvent(ev *tcell.EventFocus) DirtyFlags {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !ev.Focused {
		s.unfocused = true
		s.swallowMouseRelease = false
		if s.drag.mode != dragNone {
			s.drag = dragSession{}
			return DirtyChrome
		}
		return DirtyNone
	}
	s.unfocused = false
	when := ev.When()
	if when.IsZero() {
		when = time.Now()
	}
	s.focusGainedAt = when
	return DirtyNone
}

func (s *State) inFocusGraceLocked(now time.Time) bool {
	if s.unfocused {
		return true
	}
	if s.focusGainedAt.IsZero() {
		return false
	}
	if now.IsZero() {
		now = time.Now()
	}
	return now.Before(s.focusGainedAt.Add(focusClickGrace))
}

// handleDragMouseLocked drives the single active dragSession state machine:
//   - Left button: plain click centers & zooms in, plain drag pans,
//     Alt/Ctrl/Meta+drag draws a box-zoom marquee.
//   - Middle button: plain click resets rotation to 0°, drag rotates around
//     the viewport center; Alt/Meta+click resets color density.
//   - Right button: plain click zooms out at pointer, drag draws a box-zoom marquee.
//
// Starting any gesture freezes an active bookmark flight and snapshots anchorVP
// so the viewport cannot move underneath the cursor or selection box.
func (s *State) handleDragMouseLocked(x, y, w, h int, buttons tcell.ButtonMask, mods tcell.ModMask) DirtyFlags {
	primDown := buttons&tcell.ButtonPrimary != 0
	secDown := buttons&tcell.ButtonSecondary != 0
	midDown := buttons&tcell.ButtonMiddle != 0

	if s.drag.mode == dragNone {
		switch {
		case primDown:
			mode := dragPan
			if mods&(tcell.ModAlt|tcell.ModCtrl|tcell.ModMeta) != 0 {
				mode = dragBoxPrimary
			}
			dirty := s.startDragLocked(mode, x, y)
			if mode == dragBoxPrimary {
				dirty |= DirtyChrome
			}
			return dirty
		case secDown:
			return s.startDragLocked(dragBoxSecondary, x, y) | DirtyChrome
		case midDown:
			if mods&(tcell.ModAlt|tcell.ModMeta) != 0 {
				s.resetColorDensityLocked()
				return DirtyShading | DirtyChrome
			}
			dirty := s.startDragLocked(dragRotate, x, y) | DirtyChrome
			if ang, ok := pointerAngle(x, y, w, h, s.charAspect); ok {
				s.drag.hasStartAngle = true
				s.drag.startAngle = ang
			}
			return dirty
		default:
			return DirtyNone
		}
	}

	stillDown := secDown
	switch s.drag.mode {
	case dragPan, dragBoxPrimary:
		stillDown = primDown
	case dragRotate:
		stillDown = midDown
	}

	if stillDown {
		switch s.drag.mode {
		case dragPan:
			if s.drag.moved || x != s.drag.startX || y != s.drag.startY {
				s.drag.moved = true
				s.drag.curX, s.drag.curY = x, y
				if newVP := s.drag.anchorVP.PannedByCells(x-s.drag.startX, y-s.drag.startY, w, h); newVP != s.vp {
					s.vp = newVP
					s.showViewStatusLocked()
					s.markViewportChangedLocked()
					return DirtyView | DirtyChrome
				}
			}
			return DirtyNone
		case dragRotate:
			if s.drag.moved || x != s.drag.startX || y != s.drag.startY {
				s.drag.moved = true
				s.drag.curX, s.drag.curY = x, y
				ang, ok := pointerAngle(x, y, w, h, s.charAspect)
				if !ok {
					return DirtyNone
				}
				if !s.drag.hasStartAngle {
					s.drag.hasStartAngle = true
					s.drag.startAngle = ang
					return DirtyNone
				}
				target := snapCardinalAngle(s.drag.anchorVP.Angle + (ang - s.drag.startAngle))
				if newVP := s.drag.anchorVP.WithAngle(target); newVP != s.vp {
					s.vp = newVP
					s.setStatusLocked(fmt.Sprintf("Rotate: %s", newVP.FormatAngle()))
					s.markViewportChangedLocked()
					return DirtyView | DirtyChrome
				}
			}
			return DirtyNone
		}
		if (s.drag.moved || x != s.drag.startX || y != s.drag.startY) && (s.drag.curX != x || s.drag.curY != y) {
			s.drag.moved = true
			s.drag.curX, s.drag.curY = x, y
			return DirtyChrome
		}
		return DirtyNone
	}

	d := s.drag
	s.drag = dragSession{}
	moved := d.moved || x != d.startX || y != d.startY

	switch d.mode {
	case dragPan:
		if moved {
			if newVP := d.anchorVP.PannedByCells(x-d.startX, y-d.startY, w, h); newVP != s.vp {
				s.vp = newVP
				s.showViewStatusLocked()
				s.markViewportChangedLocked()
				return DirtyView | DirtyChrome
			}
			return DirtyNone
		}
		return s.startClickZoomAnimLocked(d.anchorVP.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor), "Max zoom")

	case dragRotate:
		if moved {
			return DirtyChrome
		}
		return s.resetRotationLocked()

	case dragBoxPrimary:
		if moved {
			return s.applyBoxZoomLocked(d.anchorVP, d.startX, d.startY, x, y, w, h)
		}
		return s.startClickZoomAnimLocked(d.anchorVP.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor), "Max zoom") | DirtyChrome

	case dragBoxSecondary:
		if moved {
			return s.applyBoxZoomLocked(d.anchorVP, d.startX, d.startY, x, y, w, h)
		}
		return s.startClickZoomAnimLocked(d.anchorVP.ZoomAtCell(x, y, w, h, clickZoomFactor), "Max zoom-out reached") | DirtyChrome
	}
	return DirtyNone
}

func (s *State) startDragLocked(mode dragMode, x, y int) DirtyFlags {
	dirty := DirtyNone
	if s.animActive {
		s.stopAnimationLocked()
		s.userMoved = true
		s.gen.Add(1)
		dirty = DirtyView
	}
	s.drag = dragSession{
		mode:     mode,
		startX:   x,
		startY:   y,
		curX:     x,
		curY:     y,
		anchorVP: s.vp,
	}
	return dirty
}

// allowOverlayWheelLocked applies a leading-edge coalescing window to
// same-direction wheel events inside overlays so OS-multiplied scroll notches
// (e.g. 3 events per notch on Windows) advance by a single item per window.
// Suppressed events do not extend the window, so continuous scrolling still
// advances smoothly and reversing direction responds immediately.
func (s *State) allowOverlayWheelLocked(overlay OverlayKind, dir int, now time.Time) bool {
	if now.IsZero() {
		now = time.Now()
	}
	if s.lastOverlayWheelOverlay == overlay &&
		s.lastOverlayWheelDir == dir &&
		!s.lastOverlayWheelAt.IsZero() &&
		now.Before(s.lastOverlayWheelAt.Add(overlayWheelCoalesceWindow)) {
		return false
	}
	s.lastOverlayWheelOverlay = overlay
	s.lastOverlayWheelDir = dir
	s.lastOverlayWheelAt = now
	return true
}

func (s *State) handleOverlayWheelLocked(x, y int, buttons tcell.ButtonMask, now time.Time) DirtyFlags {
	delta := 0
	if buttons&tcell.WheelUp != 0 {
		delta = -1
	} else if buttons&tcell.WheelDown != 0 {
		delta = 1
	}
	if delta == 0 {
		return DirtyNone
	}
	if s.activeOverlay == OverlayPalettes {
		if layout, sliderY, ok := computePaletteModalLayout(s.scrW, s.scrH, palette.Count(), s.paletteIdx); ok && !layout.compact && y == sliderY && x > layout.x0 && x < layout.x0+layout.w-1 {
			// Wheel up increases density, wheel down decreases (matching Alt+wheel).
			s.adjustColorDensityWheelLocked(-delta, now)
			return DirtyShading | DirtyChrome
		}
	}
	if s.activeOverlay == OverlayGlyphs {
		modes := s.availableGlyphModesLocked()
		curIdx := glyphModeIndex(modes, s.glyphMode)
		if layout, sliderY, ok := computeGlyphModalLayout(s.scrW, s.scrH, len(modes), curIdx); ok && !layout.compact && y == sliderY && x > layout.x0 && x < layout.x0+layout.w-1 {
			// Wheel up increases char aspect, wheel down decreases.
			return s.applyCharAspectLocked(s.charAspect-float64(delta)*fractal.CharAspectStep, s.scrW, s.scrH)
		}
	}
	if !s.allowOverlayWheelLocked(s.activeOverlay, delta, now) {
		return DirtyNone
	}
	switch s.activeOverlay {
	case OverlayHelp:
		next := clampHelpScroll(s.helpScroll+delta, s.scrW, s.scrH)
		if next == s.helpScroll {
			return DirtyNone
		}
		s.helpScroll = next
		return DirtyChrome
	case OverlayBookmarks:
		n := len(config.BuiltinBookmarks)
		if n <= 0 {
			return DirtyNone
		}
		next := min(max(s.bookmarkIdx+delta, 0), n-1)
		if next == s.bookmarkIdx {
			return DirtyNone
		}
		s.bookmarkIdx = next
		return DirtyChrome
	case OverlayPalettes:
		n := palette.Count()
		if n <= 0 {
			return DirtyNone
		}
		next := min(max(s.paletteIdx+delta, 0), n-1)
		if next == s.paletteIdx {
			return DirtyNone
		}
		return s.applyPaletteIdxLocked(next)
	case OverlayGlyphs:
		modes := s.availableGlyphModesLocked()
		if len(modes) <= 0 {
			return DirtyNone
		}
		curIdx := glyphModeIndex(modes, s.glyphMode)
		next := min(max(curIdx+delta, 0), len(modes)-1)
		if next == curIdx {
			return DirtyNone
		}
		return s.applyGlyphModeLocked(modes[next])
	default:
		return DirtyNone
	}
}

func (s *State) handleWheelLocked(x, y, w, h int, buttons tcell.ButtonMask, mods tcell.ModMask, now time.Time) DirtyFlags {
	// Horizontal wheel / trackpad swipe rotates the plane around the center.
	// Swiping left-to-right (WheelLeft under natural scroll) turns clockwise.
	if buttons&tcell.WheelLeft != 0 {
		return s.applyRotateByLocked(wheelRotateStepRad)
	}
	if buttons&tcell.WheelRight != 0 {
		return s.applyRotateByLocked(-wheelRotateStepRad)
	}
	if mods&(tcell.ModAlt|tcell.ModMeta) != 0 {
		if buttons&tcell.WheelUp != 0 {
			s.adjustColorDensityWheelLocked(1, now)
			return DirtyShading | DirtyChrome
		}
		if buttons&tcell.WheelDown != 0 {
			s.adjustColorDensityWheelLocked(-1, now)
			return DirtyShading | DirtyChrome
		}
		return DirtyNone
	}
	// Vertical wheel zooms in (WheelUp) or out (WheelDown) anchored at pointer position.
	if buttons&tcell.WheelUp != 0 {
		return s.applyZoomInLocked(s.vp.ZoomAtCell(x, y, w, h, 1.0/wheelZoomFactor))
	}
	if buttons&tcell.WheelDown != 0 {
		return s.applyZoomOutLocked(s.vp.ZoomAtCell(x, y, w, h, wheelZoomFactor))
	}
	return DirtyNone
}
