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

// HandleKeyEvent processes a tcell/v3 keyboard event and returns (needsRedraw, shouldQuit).
func (s *State) HandleKeyEvent(ev *tcell.EventKey, w, h int) (bool, bool) {
	if !ev.Pressed() {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setSizeLocked(w, h)

	vpChanged := false
	uiChanged := false

	stepMult := 1
	if ev.Modifiers()&tcell.ModShift != 0 {
		stepMult = fastPanMultiplier
	}

	switch ev.Key() {
	case tcell.KeyCtrlC:
		return false, true
	case tcell.KeyEscape:
		if s.showBookmarks {
			s.showBookmarks = false
			return true, false
		}
		if s.showHelp {
			s.showHelp = false
			return true, false
		}
		return false, true
	case tcell.KeyF1:
		s.showHelp = !s.showHelp
		if s.showHelp {
			s.showBookmarks = false
			s.drag = dragSession{}
		}
		return true, false
	case tcell.KeyBackspace:
		if s.showBookmarks {
			s.showBookmarks = false
			return true, false
		}
		if s.showHelp {
			s.showHelp = false
			return true, false
		}
	case tcell.KeyEnter:
		if s.showBookmarks {
			if len(config.BuiltinBookmarks) > 0 {
				idx := min(max(s.bookmarkIdx, 0), len(config.BuiltinBookmarks)-1)
				s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
			} else {
				s.showBookmarks = false
			}
			return true, false
		}
		if s.showHelp {
			s.showHelp = false
			return true, false
		}
	case tcell.KeyRune:
		str := ev.Str()
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			if str == "c" || str == "C" {
				return false, true
			}
			return false, false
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
			uiChanged = true
		case "b", "B":
			s.showBookmarks = !s.showBookmarks
			if s.showBookmarks {
				s.showHelp = false
				s.drag = dragSession{}
			}
			uiChanged = true
		case " ":
			s.showHUD = !s.showHUD
			if s.showHUD {
				s.statusMsg = ""
			} else {
				s.setStatusLocked("HUD: off")
			}
			uiChanged = true
		case "q":
			return false, true
		case "+", "=":
			vpChanged, uiChanged = s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / keyZoomFactor))
		case "-", "_":
			vpChanged, uiChanged = s.applyZoomOutLocked(s.vp.ZoomAtCenter(keyZoomFactor))
		case "[":
			s.charAspect = min(max(s.charAspect-fractal.CharAspectStep, fractal.MinCharAspect), fractal.MaxCharAspect)
			s.vp = s.vp.WithAspect(w, h, s.charAspect)
			s.setStatusLocked(fmt.Sprintf("Char aspect: %.2f (W:H)", s.charAspect))
			vpChanged = true
		case "]":
			s.charAspect = min(max(s.charAspect+fractal.CharAspectStep, fractal.MinCharAspect), fractal.MaxCharAspect)
			s.vp = s.vp.WithAspect(w, h, s.charAspect)
			s.setStatusLocked(fmt.Sprintf("Char aspect: %.2f (W:H)", s.charAspect))
			vpChanged = true
		case "c", "C":
			if s.caps.ColorMode == palette.ModeMono {
				s.setStatusLocked("Palette: not used in mono")
				uiChanged = true
				break
			}
			if str == "c" {
				s.paletteIdx = (s.paletteIdx + 1) % palette.Count()
			} else {
				s.paletteIdx = (s.paletteIdx - 1 + palette.Count()) % palette.Count()
			}
			s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
			uiChanged = true
		case "d", "D":
			if s.caps.ColorMode == palette.ModeTrueColor || s.caps.ColorMode == palette.ModeMono {
				s.setStatusLocked(fmt.Sprintf("Dither: not used in %s", s.caps.ColorMode))
				uiChanged = true
				break
			}
			n := palette.DitherMode(palette.DitherCount())
			if str == "d" {
				s.ditherMode = (s.ditherMode + 1) % n
			} else {
				s.ditherMode = (s.ditherMode - 1 + n) % n
			}
			s.setStatusLocked(fmt.Sprintf("Dither: %s", s.ditherMode.Description()))
			uiChanged = true
		case "g", "G":
			n := palette.GlyphMode(palette.GlyphCount())
			if s.customGlyphs == "" {
				n-- // skip GlyphCustom when no custom ramp is configured
			}
			if str == "g" {
				s.setGlyphModeLocked((s.glyphMode + 1) % n)
			} else {
				s.setGlyphModeLocked((s.glyphMode - 1 + n) % n)
			}
			s.setStatusLocked(fmt.Sprintf("Glyphs: %s", s.glyphMode.Description()))
			uiChanged = true
		case "m", "M":
			modes := s.availableColorModesLocked()
			if len(modes) <= 1 {
				s.setStatusLocked(fmt.Sprintf("Color mode: %s", s.caps.ColorMode))
				uiChanged = true
				break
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
			s.caps.ColorMode = next
			s.ditherMode = palette.DefaultDitherForMode(next)
			if next == palette.Mode16 {
				s.paletteIdx = palette.DefaultIndexForMode(next)
			}
			s.setStatusLocked(fmt.Sprintf("Color mode: %s", next))
			uiChanged = true
		case "i", "I":
			s.invert = !s.invert
			if s.invert {
				s.setStatusLocked("Invert: on")
			} else {
				s.setStatusLocked("Invert: off")
			}
			uiChanged = true
		case ",", "<":
			s.adjustColorDensityLocked(-1, ev.Repeat(), ev.When())
			uiChanged = true
		case ".", ">":
			s.adjustColorDensityLocked(1, ev.Repeat(), ev.When())
			uiChanged = true
		case "n":
			vpChanged, uiChanged = s.adjustMaxIterLocked(1)
		case "N":
			vpChanged, uiChanged = s.adjustMaxIterLocked(-1)
		default:
			if len(str) == 1 && str[0] >= '0' && str[0] <= '9' {
				idx := int(str[0] - '0')
				if idx < len(config.BuiltinBookmarks) {
					s.bookmarkIdx = idx
					s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
					return true, false
				}
			}
		}
	case tcell.KeyUp:
		if s.showHelp {
			return false, false
		}
		if s.showBookmarks {
			n := len(config.BuiltinBookmarks)
			if n > 0 {
				s.bookmarkIdx = (s.bookmarkIdx - 1 + n) % n
			}
			return true, false
		}
		s.vp = fractal.PanViewport(s.vp, 0, -stepMult, w, h)
		s.showViewStatusLocked()
		vpChanged = true
	case tcell.KeyDown:
		if s.showHelp {
			return false, false
		}
		if s.showBookmarks {
			n := len(config.BuiltinBookmarks)
			if n > 0 {
				s.bookmarkIdx = (s.bookmarkIdx + 1) % n
			}
			return true, false
		}
		s.vp = fractal.PanViewport(s.vp, 0, stepMult, w, h)
		s.showViewStatusLocked()
		vpChanged = true
	case tcell.KeyLeft:
		if s.showHelp || s.showBookmarks {
			return false, false
		}
		s.vp = fractal.PanViewport(s.vp, -stepMult, 0, w, h)
		s.showViewStatusLocked()
		vpChanged = true
	case tcell.KeyRight:
		if s.showHelp || s.showBookmarks {
			return false, false
		}
		s.vp = fractal.PanViewport(s.vp, stepMult, 0, w, h)
		s.showViewStatusLocked()
		vpChanged = true
	case tcell.KeyHome:
		if s.showHelp {
			return false, false
		}
		if s.showBookmarks {
			s.bookmarkIdx = 0
			return true, false
		}
		if len(config.BuiltinBookmarks) > 0 {
			s.bookmarkIdx = 0
			s.startBookmarkAnimationLocked(config.BuiltinBookmarks[0], w, h)
			return true, false
		}
	case tcell.KeyPgUp:
		if s.showHelp || s.showBookmarks {
			return false, false
		}
		vpChanged, uiChanged = s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / keyZoomFactor))
	case tcell.KeyPgDn:
		if s.showHelp || s.showBookmarks {
			return false, false
		}
		vpChanged, uiChanged = s.applyZoomOutLocked(s.vp.ZoomAtCenter(keyZoomFactor))
	}

	if vpChanged {
		s.stopAnimationLocked()
		s.userMoved = true
		s.gen.Add(1)
	}
	return vpChanged || uiChanged, false
}

func (s *State) handleHelpRuneLocked(str string) (bool, bool) {
	switch str {
	case "?", "h", "H", " ":
		s.showHelp = false
		return true, false
	case "b", "B":
		s.showHelp = false
		s.showBookmarks = true
		return true, false
	case "q":
		return false, true
	}
	return false, false
}

func (s *State) handleBookmarkRuneLocked(str string, w, h int) (bool, bool) {
	n := len(config.BuiltinBookmarks)
	switch str {
	case "b", "B":
		s.showBookmarks = false
		return true, false
	case "?", "h", "H":
		s.showBookmarks = false
		s.showHelp = true
		return true, false
	case "q":
		return false, true
	case "k":
		if n > 0 {
			s.bookmarkIdx = (s.bookmarkIdx - 1 + n) % n
		}
		return true, false
	case "j":
		if n > 0 {
			s.bookmarkIdx = (s.bookmarkIdx + 1) % n
		}
		return true, false
	case " ":
		if n > 0 {
			idx := min(max(s.bookmarkIdx, 0), n-1)
			s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
		} else {
			s.showBookmarks = false
		}
		return true, false
	default:
		if len(str) == 1 && str[0] >= '0' && str[0] <= '9' {
			idx := int(str[0] - '0')
			if idx < n {
				s.bookmarkIdx = idx
				s.startBookmarkAnimationLocked(config.BuiltinBookmarks[idx], w, h)
				return true, false
			}
		}
	}
	return false, false
}

// HandleMouseEvent processes a mouse event and returns whether a redraw is needed.
func (s *State) HandleMouseEvent(ev *tcell.EventMouse, w, h int) bool {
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
			return true
		}
		if buttons == tcell.ButtonNone && s.drag.mode != dragNone {
			s.drag = dragSession{}
			return true
		}
		return false
	}

	// Handle scroll wheel impulses first (wheel events do not have release events).
	const wheelMask = tcell.WheelUp | tcell.WheelDown
	if buttons&wheelMask != 0 {
		return s.handleWheelLocked(x, y, w, h, buttons, mods, ev.When())
	}

	vpChanged, uiChanged := s.handleDragMouseLocked(x, y, w, h, buttons, mods)
	if vpChanged {
		s.stopAnimationLocked()
		s.userMoved = true
		s.gen.Add(1)
	}
	return vpChanged || uiChanged
}

// handleDragMouseLocked drives the single active dragSession state machine:
//   - Left button: plain click centers & zooms in, plain drag pans,
//     Alt/Ctrl/Meta+drag draws a box-zoom marquee.
//   - Right button: plain click zooms out at pointer, drag draws a box-zoom marquee.
//
// Starting any gesture freezes an active bookmark flight and snapshots anchorVP
// so the viewport cannot move underneath the cursor or selection box.
func (s *State) handleDragMouseLocked(x, y, w, h int, buttons tcell.ButtonMask, mods tcell.ModMask) (vpChanged, uiChanged bool) {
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
			s.startDragLocked(mode, x, y)
			return false, mode == dragBoxPrimary
		case secDown:
			s.startDragLocked(dragBoxSecondary, x, y)
			return false, true
		case midDown && mods&(tcell.ModAlt|tcell.ModMeta) != 0:
			s.resetColorDensityLocked()
			return false, true
		default:
			return false, false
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
					return true, false
				}
			}
			return false, false
		}
		if (s.drag.moved || x != s.drag.startX || y != s.drag.startY) && (s.drag.curX != x || s.drag.curY != y) {
			s.drag.moved = true
			s.drag.curX, s.drag.curY = x, y
			return false, true
		}
		return false, false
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
				return true, false
			}
			return false, false
		}
		return s.startClickZoomAnimLocked(d.anchorVP.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor), "Max zoom reached (double-double limit)")

	case dragBoxPrimary:
		if moved {
			vc, _ := s.applyZoomInLocked(d.anchorVP.ZoomToBox(d.startX, d.startY, x, y, w, h, s.charAspect))
			return vc, true
		}
		return s.startClickZoomAnimLocked(d.anchorVP.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor), "Max zoom reached (double-double limit)")

	case dragBoxSecondary:
		if moved {
			vc, _ := s.applyZoomInLocked(d.anchorVP.ZoomToBox(d.startX, d.startY, x, y, w, h, s.charAspect))
			return vc, true
		}
		return s.startClickZoomAnimLocked(d.anchorVP.ZoomAtCell(x, y, w, h, clickZoomFactor), "Max zoom-out reached")
	}
	return false, false
}

func (s *State) startDragLocked(mode dragMode, x, y int) {
	if s.animActive {
		s.stopAnimationLocked()
		s.userMoved = true
		s.gen.Add(1)
	}
	s.drag = dragSession{
		mode:     mode,
		startX:   x,
		startY:   y,
		curX:     x,
		curY:     y,
		anchorVP: s.vp,
	}
}

func (s *State) handleWheelLocked(x, y, w, h int, buttons tcell.ButtonMask, mods tcell.ModMask, now time.Time) bool {
	if mods&(tcell.ModAlt|tcell.ModMeta) != 0 {
		if buttons&tcell.WheelUp != 0 {
			s.adjustColorDensityWheelLocked(1, now)
			return true
		}
		if buttons&tcell.WheelDown != 0 {
			s.adjustColorDensityWheelLocked(-1, now)
			return true
		}
		return false
	}
	// Vertical wheel zooms in (WheelUp) or out (WheelDown) anchored at pointer position.
	if buttons&tcell.WheelUp != 0 {
		vpChanged, uiChanged := s.applyZoomInLocked(s.vp.ZoomAtCell(x, y, w, h, 1.0/wheelZoomFactor))
		if vpChanged {
			s.stopAnimationLocked()
			s.userMoved = true
			s.gen.Add(1)
		}
		return vpChanged || uiChanged
	}
	if buttons&tcell.WheelDown != 0 {
		vpChanged, uiChanged := s.applyZoomOutLocked(s.vp.ZoomAtCell(x, y, w, h, wheelZoomFactor))
		if vpChanged {
			s.stopAnimationLocked()
			s.userMoved = true
			s.gen.Add(1)
		}
		return vpChanged || uiChanged
	}
	return false
}
