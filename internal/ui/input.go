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

	switch ev.Key() {
	case tcell.KeyCtrlC:
		return DirtyNone, true
	case tcell.KeyEscape:
		if s.showBookmarks {
			s.showBookmarks = false
			return DirtyChrome, false
		}
		if s.showHelp {
			s.showHelp = false
			return DirtyChrome, false
		}
		return DirtyNone, true
	case tcell.KeyF1:
		s.showHelp = !s.showHelp
		if s.showHelp {
			s.showBookmarks = false
			s.drag = dragSession{}
		}
		return DirtyChrome, false
	case tcell.KeyBackspace:
		if s.showBookmarks {
			s.showBookmarks = false
			return DirtyChrome, false
		}
		if s.showHelp {
			s.showHelp = false
			return DirtyChrome, false
		}
	case tcell.KeyEnter:
		if s.showBookmarks {
			if len(config.BuiltinBookmarks) > 0 {
				idx := min(max(s.bookmarkIdx, 0), len(config.BuiltinBookmarks)-1)
				s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
				return DirtyView | DirtyChrome, false
			}
			s.showBookmarks = false
			return DirtyChrome, false
		}
		if s.showHelp {
			s.showHelp = false
			return DirtyChrome, false
		}
	case tcell.KeyRune:
		str := ev.Str()
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			if str == "c" || str == "C" {
				return DirtyNone, true
			}
			return DirtyNone, false
		}
		if s.showBookmarks {
			return s.handleBookmarkRuneLocked(str, w, h)
		}
		if s.showHelp {
			return s.handleHelpRuneLocked(str)
		}
		switch str {
		case "?", "h", "H":
			s.showHelp = !s.showHelp
			if s.showHelp {
				s.showBookmarks = false
				s.drag = dragSession{}
			}
			return DirtyChrome, false
		case "b", "B":
			s.showBookmarks = !s.showBookmarks
			if s.showBookmarks {
				s.showHelp = false
				s.drag = dragSession{}
			}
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
			s.charAspect = min(max(s.charAspect-fractal.CharAspectStep, fractal.MinCharAspect), fractal.MaxCharAspect)
			s.vp = s.vp.WithAspect(w, h, s.charAspect)
			s.setStatusLocked(fmt.Sprintf("Char aspect: %.2f (W:H)", s.charAspect))
			s.markViewportChangedLocked()
			return DirtyView | DirtyChrome, false
		case "]":
			s.charAspect = min(max(s.charAspect+fractal.CharAspectStep, fractal.MinCharAspect), fractal.MaxCharAspect)
			s.vp = s.vp.WithAspect(w, h, s.charAspect)
			s.setStatusLocked(fmt.Sprintf("Char aspect: %.2f (W:H)", s.charAspect))
			s.markViewportChangedLocked()
			return DirtyView | DirtyChrome, false
		case "c", "C":
			if s.caps.ColorMode == palette.ModeMono {
				s.setStatusLocked("Palette: not used in mono")
				return DirtyChrome, false
			}
			if str == "c" {
				s.paletteIdx = (s.paletteIdx + 1) % palette.Count()
			} else {
				s.paletteIdx = (s.paletteIdx - 1 + palette.Count()) % palette.Count()
			}
			s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
			return DirtyShading | DirtyChrome, false
		case "d", "D":
			if s.caps.ColorMode == palette.ModeTrueColor {
				s.setStatusLocked(fmt.Sprintf("Dither: not used in %s", s.caps.ColorMode))
				return DirtyChrome, false
			}
			n := palette.DitherMode(palette.DitherCount())
			if s.caps.ColorMode == palette.ModeMono || !s.glyphMode.IsRamp() {
				n = palette.DitherMix // mix only applies to indexed ramp glyphs
			}
			if str == "d" {
				s.ditherMode = (s.ditherMode + 1) % n
			} else {
				s.ditherMode = (s.ditherMode - 1 + n) % n
			}
			s.setStatusLocked(fmt.Sprintf("Dither: %s", s.ditherMode.Description()))
			return DirtyShading | DirtyChrome, false
		case "g", "G":
			oldScaleKey := s.subpixelKey.Load()
			wasRamp := s.glyphMode.IsRamp()
			n := palette.GlyphMode(palette.GlyphCount())
			if s.customGlyphs == "" {
				n-- // skip GlyphCustom when no custom ramp is configured
			}
			if str == "g" {
				s.setGlyphModeLocked((s.glyphMode + 1) % n)
			} else {
				s.setGlyphModeLocked((s.glyphMode - 1 + n) % n)
			}
			if !s.glyphMode.IsRamp() && s.ditherMode == palette.DitherMix {
				s.ditherMode = palette.DefaultDitherForMode(s.caps.ColorMode)
			}
			s.setStatusLocked(fmt.Sprintf("Glyphs: %s", s.glyphMode.Description()))
			dirty := DirtyShading | DirtyChrome
			if s.subpixelKey.Load() != oldScaleKey || (s.caps.ColorMode == palette.ModeTrueColor && wasRamp && !s.glyphMode.IsRamp() && s.glyphMode != palette.GlyphBraille) {
				dirty |= DirtyView
			}
			return dirty, false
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
			s.ditherMode = palette.DefaultDitherForMode(next)
			s.setStatusLocked(fmt.Sprintf("Color mode: %s", next))
			dirty := DirtyShading | DirtyChrome
			if next == palette.ModeTrueColor && !s.glyphMode.IsRamp() && s.glyphMode != palette.GlyphBraille {
				dirty |= DirtyView
			}
			return dirty, false
		case "i", "I":
			s.invert = !s.invert
			if s.invert {
				s.setStatusLocked("Invert: on")
			} else {
				s.setStatusLocked("Invert: off")
			}
			return DirtyShading | DirtyChrome, false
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
		default:
			if len(str) == 1 && str[0] >= '0' && str[0] <= '9' {
				idx := int(str[0] - '0')
				if idx < len(config.BuiltinBookmarks) {
					s.bookmarkIdx = idx
					s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
					return DirtyView | DirtyChrome, false
				}
			}
		}
	case tcell.KeyUp:
		if s.showHelp {
			return DirtyNone, false
		}
		if s.showBookmarks {
			n := len(config.BuiltinBookmarks)
			if n > 0 {
				s.bookmarkIdx = (s.bookmarkIdx - 1 + n) % n
			}
			return DirtyChrome, false
		}
		s.vp = fractal.PanViewport(s.vp, 0, -stepMult, w, h)
		s.showViewStatusLocked()
		s.markViewportChangedLocked()
		return DirtyView | DirtyChrome, false
	case tcell.KeyDown:
		if s.showHelp {
			return DirtyNone, false
		}
		if s.showBookmarks {
			n := len(config.BuiltinBookmarks)
			if n > 0 {
				s.bookmarkIdx = (s.bookmarkIdx + 1) % n
			}
			return DirtyChrome, false
		}
		s.vp = fractal.PanViewport(s.vp, 0, stepMult, w, h)
		s.showViewStatusLocked()
		s.markViewportChangedLocked()
		return DirtyView | DirtyChrome, false
	case tcell.KeyLeft:
		if s.showHelp || s.showBookmarks {
			return DirtyNone, false
		}
		s.vp = fractal.PanViewport(s.vp, -stepMult, 0, w, h)
		s.showViewStatusLocked()
		s.markViewportChangedLocked()
		return DirtyView | DirtyChrome, false
	case tcell.KeyRight:
		if s.showHelp || s.showBookmarks {
			return DirtyNone, false
		}
		s.vp = fractal.PanViewport(s.vp, stepMult, 0, w, h)
		s.showViewStatusLocked()
		s.markViewportChangedLocked()
		return DirtyView | DirtyChrome, false
	case tcell.KeyHome:
		if s.showHelp {
			return DirtyNone, false
		}
		if s.showBookmarks {
			s.bookmarkIdx = 0
			return DirtyChrome, false
		}
		if len(config.BuiltinBookmarks) > 0 {
			s.bookmarkIdx = 0
			s.startBookmarkAnimationLocked(config.BuiltinBookmarks[0], w, h)
			return DirtyView | DirtyChrome, false
		}
	case tcell.KeyPgUp:
		if s.showHelp || s.showBookmarks {
			return DirtyNone, false
		}
		return s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / keyZoomFactor)), false
	case tcell.KeyPgDn:
		if s.showHelp || s.showBookmarks {
			return DirtyNone, false
		}
		return s.applyZoomOutLocked(s.vp.ZoomAtCenter(keyZoomFactor)), false
	}

	return DirtyNone, false
}

func (s *State) handleHelpRuneLocked(str string) (DirtyFlags, bool) {
	switch str {
	case "?", "h", "H", " ":
		s.showHelp = false
		return DirtyChrome, false
	case "b", "B":
		s.showHelp = false
		s.showBookmarks = true
		return DirtyChrome, false
	case "q":
		return DirtyNone, true
	}
	return DirtyNone, false
}

func (s *State) handleBookmarkRuneLocked(str string, w, h int) (DirtyFlags, bool) {
	n := len(config.BuiltinBookmarks)
	switch str {
	case "b", "B":
		s.showBookmarks = false
		return DirtyChrome, false
	case "?", "h", "H":
		s.showBookmarks = false
		s.showHelp = true
		return DirtyChrome, false
	case "q":
		return DirtyNone, true
	case "k":
		if n > 0 {
			s.bookmarkIdx = (s.bookmarkIdx - 1 + n) % n
		}
		return DirtyChrome, false
	case "j":
		if n > 0 {
			s.bookmarkIdx = (s.bookmarkIdx + 1) % n
		}
		return DirtyChrome, false
	case " ":
		if n > 0 {
			idx := min(max(s.bookmarkIdx, 0), n-1)
			s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
			return DirtyView | DirtyChrome, false
		}
		s.showBookmarks = false
		return DirtyChrome, false
	default:
		if len(str) == 1 && str[0] >= '0' && str[0] <= '9' {
			idx := int(str[0] - '0')
			if idx < n {
				s.bookmarkIdx = idx
				s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
				return DirtyView | DirtyChrome, false
			}
		}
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

	// If an overlay is open, clicking dismisses it instead of zooming behind the dialog.
	if s.showHelp || s.showBookmarks {
		if buttons&(tcell.ButtonPrimary|tcell.ButtonSecondary) != 0 {
			s.showHelp = false
			s.showBookmarks = false
			s.drag = dragSession{}
			return DirtyChrome
		}
		if buttons == tcell.ButtonNone && s.drag.mode != dragNone {
			s.drag = dragSession{}
			return DirtyChrome
		}
		return DirtyNone
	}

	// Handle scroll wheel impulses first (wheel events do not have release events).
	const wheelMask = tcell.WheelUp | tcell.WheelDown
	if buttons&wheelMask != 0 {
		return s.handleWheelLocked(x, y, w, h, buttons, mods, ev.When())
	}

	return s.handleDragMouseLocked(x, y, w, h, buttons, mods)
}

// handleDragMouseLocked drives the single active dragSession state machine:
//   - Left button: plain click centers & zooms in, plain drag pans,
//     Alt/Ctrl/Meta+drag draws a box-zoom marquee.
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
		case midDown && mods&(tcell.ModAlt|tcell.ModMeta) != 0:
			s.resetColorDensityLocked()
			return DirtyShading | DirtyChrome
		default:
			return DirtyNone
		}
	}

	stillDown := secDown
	if s.drag.mode == dragPan || s.drag.mode == dragBoxPrimary {
		stillDown = primDown
	}

	if stillDown {
		if s.drag.mode == dragPan {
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
		return s.startClickZoomAnimLocked(d.anchorVP.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor), "Max zoom reached (double-double limit)")

	case dragBoxPrimary:
		if moved {
			return s.applyBoxZoomLocked(d.anchorVP, d.startX, d.startY, x, y, w, h)
		}
		return s.startClickZoomAnimLocked(d.anchorVP.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor), "Max zoom reached (double-double limit)") | DirtyChrome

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

func (s *State) handleWheelLocked(x, y, w, h int, buttons tcell.ButtonMask, mods tcell.ModMask, now time.Time) DirtyFlags {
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
