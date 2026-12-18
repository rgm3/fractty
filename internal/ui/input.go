// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"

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
			}
			uiChanged = true
		case "b", "B":
			s.showBookmarks = !s.showBookmarks
			if s.showBookmarks {
				s.showHelp = false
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
		case "c":
			s.paletteIdx = (s.paletteIdx + 1) % palette.Count()
			s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
			uiChanged = true
		case "C":
			s.paletteIdx = (s.paletteIdx - 1 + palette.Count()) % palette.Count()
			s.setStatusLocked(fmt.Sprintf("Palette: %s", palette.At(s.paletteIdx).Name))
			uiChanged = true
		case ",", "<":
			s.adjustColorDensityLocked(-1, ev.Repeat(), ev.When())
			uiChanged = true
		case ".", ">":
			s.adjustColorDensityLocked(1, ev.Repeat(), ev.When())
			uiChanged = true
		case "i":
			vpChanged, uiChanged = s.adjustMaxIterLocked(1)
		case "I":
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
		s.animActive = false
		s.animToDefault = false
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
			s.primaryDown = false
			s.secondaryDown = false
			s.dragging = false
			return true
		}
		return false
	}

	// Handle scroll wheel impulses first (wheel events do not have release events).
	const wheelMask = tcell.WheelUp | tcell.WheelDown
	if buttons&wheelMask != 0 {
		return s.handleWheelLocked(x, y, w, h, buttons)
	}

	vpChanged, uiChanged := s.handlePrimaryMouseLocked(x, y, w, h, buttons, mods)
	vc, uc := s.handleSecondaryMouseLocked(x, y, w, h, buttons)
	vpChanged = vpChanged || vc
	uiChanged = uiChanged || uc

	if vpChanged {
		s.animActive = false
		s.animToDefault = false
		s.userMoved = true
		s.gen.Add(1)
	}
	return vpChanged || uiChanged
}

// handlePrimaryMouseLocked handles left button interactions:
// plain click centers & zooms in, plain drag pans, and Alt/Ctrl+drag box-zooms.
func (s *State) handlePrimaryMouseLocked(x, y, w, h int, buttons tcell.ButtonMask, mods tcell.ModMask) (vpChanged, uiChanged bool) {
	if buttons&tcell.ButtonPrimary != 0 {
		if !s.primaryDown {
			s.primaryDown = true
			s.dragging = false
			s.boxSelecting = mods&(tcell.ModAlt|tcell.ModCtrl|tcell.ModMeta) != 0
			s.dragStartX = x
			s.dragStartY = y
			s.dragAnchorVP = s.vp
			if s.boxSelecting {
				s.box = SelectionBox{Active: true, X0: x, Y0: y, X1: x, Y1: y}
				uiChanged = true
			}
			return
		}
		if s.boxSelecting {
			if s.box.X1 != x || s.box.Y1 != y {
				s.dragging = true
				s.box.X1 = x
				s.box.Y1 = y
				uiChanged = true
			}
			return
		}
		if s.dragging || x != s.dragStartX || y != s.dragStartY {
			s.dragging = true
			if newVP := s.dragAnchorVP.PannedByCells(x-s.dragStartX, y-s.dragStartY, w, h); newVP != s.vp {
				s.vp = newVP
				s.showViewStatusLocked()
				vpChanged = true
			}
		}
		return
	}

	if !s.primaryDown {
		return
	}
	s.primaryDown = false
	moved := s.dragging || x != s.dragStartX || y != s.dragStartY
	s.dragging = false

	if s.boxSelecting {
		s.boxSelecting = false
		s.box.Active = false
		uiChanged = true
		if moved {
			vc, uc := s.applyZoomInLocked(s.vp.ZoomToBox(s.dragStartX, s.dragStartY, x, y, w, h, s.charAspect))
			return vc, uiChanged || uc
		}
		vc, uc := s.applyZoomInLocked(s.vp.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor))
		return vc, uiChanged || uc
	}
	if moved {
		if newVP := s.dragAnchorVP.PannedByCells(x-s.dragStartX, y-s.dragStartY, w, h); newVP != s.vp {
			s.vp = newVP
			s.showViewStatusLocked()
			vpChanged = true
		}
		return
	}
	return s.applyZoomInLocked(s.vp.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor))
}

// handleSecondaryMouseLocked handles right button interactions:
// plain click zooms out at pointer, and drag draws a box zoom marquee.
func (s *State) handleSecondaryMouseLocked(x, y, w, h int, buttons tcell.ButtonMask) (vpChanged, uiChanged bool) {
	if buttons&tcell.ButtonSecondary != 0 {
		if !s.secondaryDown {
			s.secondaryDown = true
			s.secDragging = false
			s.secStartX = x
			s.secStartY = y
			s.box = SelectionBox{Active: true, X0: x, Y0: y, X1: x, Y1: y}
			return false, true
		}
		if (s.secDragging || x != s.secStartX || y != s.secStartY) && (s.box.X1 != x || s.box.Y1 != y) {
			s.secDragging = true
			s.box.X1 = x
			s.box.Y1 = y
			return false, true
		}
		return false, false
	}

	if !s.secondaryDown {
		return false, false
	}
	s.secondaryDown = false
	s.box.Active = false
	moved := s.secDragging || x != s.secStartX || y != s.secStartY
	s.secDragging = false
	if moved {
		vc, _ := s.applyZoomInLocked(s.vp.ZoomToBox(s.secStartX, s.secStartY, x, y, w, h, s.charAspect))
		return vc, true
	}
	vc, _ := s.applyZoomOutLocked(s.vp.ZoomAtCell(x, y, w, h, clickZoomFactor))
	return vc, true
}

func (s *State) handleWheelLocked(x, y, w, h int, buttons tcell.ButtonMask) bool {
	// Vertical wheel zooms in (WheelUp) or out (WheelDown) anchored at pointer position.
	if buttons&tcell.WheelUp != 0 {
		vpChanged, uiChanged := s.applyZoomInLocked(s.vp.ZoomAtCell(x, y, w, h, 1.0/wheelZoomFactor))
		if vpChanged {
			s.animActive = false
			s.animToDefault = false
			s.userMoved = true
			s.gen.Add(1)
		}
		return vpChanged || uiChanged
	}
	if buttons&tcell.WheelDown != 0 {
		vpChanged, uiChanged := s.applyZoomOutLocked(s.vp.ZoomAtCell(x, y, w, h, wheelZoomFactor))
		if vpChanged {
			s.animActive = false
			s.animToDefault = false
			s.userMoved = true
			s.gen.Add(1)
		}
		return vpChanged || uiChanged
	}
	return false
}
