// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"

	"github.com/gdamore/tcell/v3"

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
		if s.showHelp {
			s.showHelp = false
			return true, false
		}
		return false, true
	case tcell.KeyF1:
		s.showHelp = !s.showHelp
		return true, false
	case tcell.KeyBackspace, tcell.KeyEnter:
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
		switch str {
		case "?":
			s.showHelp = !s.showHelp
			uiChanged = true
		case " ":
			if s.showHelp {
				s.showHelp = false
				uiChanged = true
			}
		case "q":
			return false, true
		case "z", "+", "=":
			vpChanged, uiChanged = s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / keyZoomFactor))
		case "Z":
			vpChanged, uiChanged = s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / fastKeyZoomFactor))
		case "x", "-", "_":
			s.vp = s.vp.ZoomAtCenter(keyZoomFactor)
			vpChanged = true
		case "X":
			s.vp = s.vp.ZoomAtCenter(fastKeyZoomFactor)
			vpChanged = true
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
			s.setStatusLocked(fmt.Sprintf("Palette: %s (%s)", palette.At(s.paletteIdx).Name, s.caps.ColorMode))
			uiChanged = true
		case "C":
			s.paletteIdx = (s.paletteIdx - 1 + palette.Count()) % palette.Count()
			s.setStatusLocked(fmt.Sprintf("Palette: %s (%s)", palette.At(s.paletteIdx).Name, s.caps.ColorMode))
			uiChanged = true
		case ",", "<":
			s.colorScale = min(max(s.colorScale/palette.ColorScaleFactor, palette.MinColorScale), palette.MaxColorScale)
			s.setStatusLocked(fmt.Sprintf("Color density: %.2fx", s.colorScale))
			uiChanged = true
		case ".", ">":
			s.colorScale = min(max(s.colorScale*palette.ColorScaleFactor, palette.MinColorScale), palette.MaxColorScale)
			s.setStatusLocked(fmt.Sprintf("Color density: %.2fx", s.colorScale))
			uiChanged = true
		case "i":
			vpChanged, uiChanged = s.adjustMaxIterLocked(fractal.IterStep)
		case "I":
			vpChanged, uiChanged = s.adjustMaxIterLocked(-fractal.IterStep)
		case "r", "0":
			s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
			vpChanged = true
		case "w":
			s.vp = fractal.PanViewport(s.vp, 0, -1, w, h)
			vpChanged = true
		case "W":
			s.vp = fractal.PanViewport(s.vp, 0, -fastPanMultiplier, w, h)
			vpChanged = true
		case "a":
			s.vp = fractal.PanViewport(s.vp, -1, 0, w, h)
			vpChanged = true
		case "A":
			s.vp = fractal.PanViewport(s.vp, -fastPanMultiplier, 0, w, h)
			vpChanged = true
		case "s":
			s.vp = fractal.PanViewport(s.vp, 0, 1, w, h)
			vpChanged = true
		case "S":
			s.vp = fractal.PanViewport(s.vp, 0, fastPanMultiplier, w, h)
			vpChanged = true
		case "d":
			s.vp = fractal.PanViewport(s.vp, 1, 0, w, h)
			vpChanged = true
		case "D":
			s.vp = fractal.PanViewport(s.vp, fastPanMultiplier, 0, w, h)
			vpChanged = true
		}
	case tcell.KeyUp:
		s.vp = fractal.PanViewport(s.vp, 0, -stepMult, w, h)
		vpChanged = true
	case tcell.KeyDown:
		s.vp = fractal.PanViewport(s.vp, 0, stepMult, w, h)
		vpChanged = true
	case tcell.KeyLeft:
		s.vp = fractal.PanViewport(s.vp, -stepMult, 0, w, h)
		vpChanged = true
	case tcell.KeyRight:
		s.vp = fractal.PanViewport(s.vp, stepMult, 0, w, h)
		vpChanged = true
	case tcell.KeyHome:
		s.vp = fractal.DefaultViewportForSize(w, h, s.charAspect)
		vpChanged = true
	case tcell.KeyPgUp:
		vpChanged, uiChanged = s.applyZoomInLocked(s.vp.ZoomAtCenter(1.0 / keyZoomFactor))
	case tcell.KeyPgDn:
		s.vp = s.vp.ZoomAtCenter(keyZoomFactor)
		vpChanged = true
	}

	if vpChanged {
		isReset := ev.Key() == tcell.KeyHome || (ev.Key() == tcell.KeyRune && (ev.Str() == "r" || ev.Str() == "0"))
		s.userMoved = !isReset
		s.gen.Add(1)
	}
	return vpChanged || uiChanged, false
}

// HandleMouseEvent processes a mouse event and returns whether a redraw is needed.
func (s *State) HandleMouseEvent(ev *tcell.EventMouse, w, h int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	x, y := ev.Position()
	buttons := ev.Buttons()
	mods := ev.Modifiers()

	// If the help overlay is open, clicking dismisses it instead of zooming behind the dialog.
	if s.showHelp {
		if buttons&(tcell.ButtonPrimary|tcell.ButtonSecondary) != 0 {
			s.showHelp = false
			s.primaryDown = false
			s.secondaryDown = false
			s.dragging = false
			return true
		}
		return false
	}

	// Handle scroll wheel impulses first (wheel events do not have release events).
	const wheelMask = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight
	if buttons&wheelMask != 0 {
		return s.handleWheelLocked(x, y, w, h, buttons, mods)
	}

	vpChanged := false
	uiChanged := false

	// Primary button:
	// - Plain click: center on tile and zoom in one level.
	// - Plain click+drag: pan the viewport.
	// - Alt/Ctrl + click+drag: draw a bounding box and zoom into that region.
	if buttons&tcell.ButtonPrimary != 0 {
		if !s.primaryDown {
			s.primaryDown = true
			s.dragging = false
			s.boxSelecting = mods&(tcell.ModAlt|tcell.ModCtrl) != 0
			s.dragStartX = x
			s.dragStartY = y
			s.dragAnchorVP = s.vp
			if s.boxSelecting {
				s.box = SelectionBox{Active: true, X0: x, Y0: y, X1: x, Y1: y}
				uiChanged = true
			}
		} else if s.boxSelecting {
			if s.box.X1 != x || s.box.Y1 != y {
				s.dragging = true
				s.box.X1 = x
				s.box.Y1 = y
				uiChanged = true
			}
		} else if s.dragging || x != s.dragStartX || y != s.dragStartY {
			s.dragging = true
			newVP := s.dragAnchorVP.PannedByCells(x-s.dragStartX, y-s.dragStartY, w, h)
			if newVP != s.vp {
				s.vp = newVP
				vpChanged = true
			}
		}
	} else if s.primaryDown {
		s.primaryDown = false
		if s.boxSelecting {
			s.boxSelecting = false
			s.box.Active = false
			uiChanged = true
			if s.dragging || x != s.dragStartX || y != s.dragStartY {
				vc, uc := s.applyZoomInLocked(s.vp.ZoomToBox(s.dragStartX, s.dragStartY, x, y, w, h, s.charAspect))
				vpChanged = vpChanged || vc
				uiChanged = uiChanged || uc
			} else {
				vc, uc := s.applyZoomInLocked(s.vp.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor))
				vpChanged = vpChanged || vc
				uiChanged = uiChanged || uc
			}
		} else if s.dragging || x != s.dragStartX || y != s.dragStartY {
			newVP := s.dragAnchorVP.PannedByCells(x-s.dragStartX, y-s.dragStartY, w, h)
			if newVP != s.vp {
				s.vp = newVP
				vpChanged = true
			}
		} else {
			vc, uc := s.applyZoomInLocked(s.vp.CenterAndZoom(x, y, w, h, 1.0/clickZoomFactor))
			vpChanged = vpChanged || vc
			uiChanged = uiChanged || uc
		}
		s.dragging = false
	}

	// Secondary button:
	// - Plain click: zoom out one level anchored at the clicked tile.
	// - Click+drag: draw a bounding box and zoom into that region.
	if buttons&tcell.ButtonSecondary != 0 {
		if !s.secondaryDown {
			s.secondaryDown = true
			s.secDragging = false
			s.secStartX = x
			s.secStartY = y
			s.box = SelectionBox{Active: true, X0: x, Y0: y, X1: x, Y1: y}
			uiChanged = true
		} else if s.secDragging || x != s.secStartX || y != s.secStartY {
			if s.box.X1 != x || s.box.Y1 != y {
				s.secDragging = true
				s.box.X1 = x
				s.box.Y1 = y
				uiChanged = true
			}
		}
	} else if s.secondaryDown {
		s.secondaryDown = false
		s.box.Active = false
		uiChanged = true
		if s.secDragging || x != s.secStartX || y != s.secStartY {
			vc, uc := s.applyZoomInLocked(s.vp.ZoomToBox(s.secStartX, s.secStartY, x, y, w, h, s.charAspect))
			vpChanged = vpChanged || vc
			uiChanged = uiChanged || uc
		} else {
			s.vp = s.vp.ZoomAtCell(x, y, w, h, clickZoomFactor)
			vpChanged = true
		}
		s.secDragging = false
	}

	if vpChanged {
		s.userMoved = true
		s.gen.Add(1)
	}
	return vpChanged || uiChanged
}

func (s *State) handleWheelLocked(x, y, w, h int, buttons tcell.ButtonMask, mods tcell.ModMask) bool {
	if buttons&tcell.WheelLeft != 0 {
		s.vp = fractal.PanViewport(s.vp, -1, 0, w, h)
		s.userMoved = true
		s.gen.Add(1)
		return true
	}
	if buttons&tcell.WheelRight != 0 {
		s.vp = fractal.PanViewport(s.vp, 1, 0, w, h)
		s.userMoved = true
		s.gen.Add(1)
		return true
	}

	// Shift + vertical wheel pans left/right at the current zoom level.
	if mods&tcell.ModShift != 0 {
		if buttons&tcell.WheelUp != 0 {
			s.vp = fractal.PanViewport(s.vp, -1, 0, w, h)
			s.userMoved = true
			s.gen.Add(1)
			return true
		}
		if buttons&tcell.WheelDown != 0 {
			s.vp = fractal.PanViewport(s.vp, 1, 0, w, h)
			s.userMoved = true
			s.gen.Add(1)
			return true
		}
	}

	// Vertical wheel zooms in (WheelUp) or out (WheelDown) anchored at pointer position.
	factor := wheelZoomFactor
	if mods&(tcell.ModAlt|tcell.ModCtrl) != 0 {
		factor = fastWheelZoomFactor
	}
	if buttons&tcell.WheelUp != 0 {
		vpChanged, uiChanged := s.applyZoomInLocked(s.vp.ZoomAtCell(x, y, w, h, 1.0/factor))
		if vpChanged {
			s.userMoved = true
			s.gen.Add(1)
		}
		return vpChanged || uiChanged
	}
	if buttons&tcell.WheelDown != 0 {
		s.vp = s.vp.ZoomAtCell(x, y, w, h, factor)
		s.userMoved = true
		s.gen.Add(1)
		return true
	}
	return false
}
