// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"fmt"
	"math"
)

const (
	DefaultX0 = -2.0
	DefaultX1 = 1.0
	DefaultY0 = -1.0
	DefaultY1 = 1.0

	MinViewportSpan   = 1e-28
	DeepZoomThreshold = 1e-12
	MaxViewportSpan   = 40.0

	// DefaultCharAspect is the full character cell width:height ratio
	// (0.50 = 1:2 full cell, i.e. square half-blocks).
	DefaultCharAspect = 0.50
	CharAspectStep    = 0.02
	MinCharAspect     = 0.25
	MaxCharAspect     = 1.00

	PanStepFraction = 0.1
)

// Viewport represents a rectangular region of the complex plane, storing its
// center in double-double precision so deep zooms remain accurate.
type Viewport struct {
	X0, X1, Y0, Y1 float64
	CX, CY         DD
	SpanX, SpanY   float64
}

// NewViewportCenter constructs a Viewport from a double-double center and spans.
func NewViewportCenter(cx, cy DD, spanX, spanY float64) Viewport {
	halfW := spanX / 2.0
	halfH := spanY / 2.0
	return Viewport{
		X0:    DDAddFloat(cx, -halfW).Float64(),
		X1:    DDAddFloat(cx, halfW).Float64(),
		Y0:    DDAddFloat(cy, -halfH).Float64(),
		Y1:    DDAddFloat(cy, halfH).Float64(),
		CX:    cx,
		CY:    cy,
		SpanX: spanX,
		SpanY: spanY,
	}
}

// NewViewport constructs a Viewport from float64 corner coordinates.
func NewViewport(x0, x1, y0, y1 float64) Viewport {
	cx := DDFromFloat((x0 + x1) / 2.0)
	cy := DDFromFloat((y0 + y1) / 2.0)
	vp := NewViewportCenter(cx, cy, x1-x0, y1-y0)
	vp.X0, vp.X1, vp.Y0, vp.Y1 = x0, x1, y0, y1
	return vp
}

// DefaultViewport returns the canonical Mandelbrot bounds [-2, 1] x [-1, 1].
func DefaultViewport() Viewport {
	return NewViewport(DefaultX0, DefaultX1, DefaultY0, DefaultY1)
}

// DefaultViewportForSize fits the canonical Mandelbrot bounds [-2, 1] x [-1, 1]
// into a (w x h) terminal with character cell aspect ratio charAspect (cellWidth / cellHeight)
// without stretching either axis.
func DefaultViewportForSize(w, h int, charAspect float64) Viewport {
	base := DefaultViewport()
	if w <= 0 || h <= 0 || charAspect <= 0 {
		return base
	}
	screenAspect := (float64(w) / float64(h)) * charAspect
	baseAspect := base.Width() / base.Height()

	if screenAspect >= baseAspect {
		return NewViewportCenter(base.CX, base.CY, base.Height()*screenAspect, base.Height())
	}
	return NewViewportCenter(base.CX, base.CY, base.Width(), base.Width()/screenAspect)
}

// ViewportFromCenterZoom creates a Viewport centered at (re, im) with the given
// magnification factor relative to the default vertical span of 2.0.
func ViewportFromCenterZoom(re, im, zoom float64, w, h int, charAspect float64) Viewport {
	if zoom <= 0 {
		zoom = 1.0
	}
	spanY := min(max(2.0/zoom, MinViewportSpan), MaxViewportSpan)
	screenAspect := 1.5
	if w > 0 && h > 0 && charAspect > 0 {
		screenAspect = (float64(w) / float64(h)) * charAspect
	}
	spanX := max(spanY*screenAspect, MinViewportSpan)
	return NewViewportCenter(DDFromFloat(re), DDFromFloat(im), spanX, spanY)
}

// Width returns the real-axis span of the viewport.
func (v Viewport) Width() float64 {
	return v.SpanX
}

// Height returns the imaginary-axis span of the viewport.
func (v Viewport) Height() float64 {
	return v.SpanY
}

// Zoom returns the magnification relative to the default vertical span of 2.0.
func (v Viewport) Zoom() float64 {
	if v.SpanY <= 0 {
		return 1.0
	}
	return 2.0 / v.SpanY
}

// FormatStatus formats the viewport's center coordinate and zoom magnification
// with enough decimal digits to reflect the current zoom depth.
func (v Viewport) FormatStatus() string {
	zoom := v.Zoom()
	prec := 4
	if zoom > 1 {
		prec = min(max(int(math.Ceil(math.Log10(zoom)))+3, 4), 28)
	}
	var zoomStr string
	switch {
	case zoom >= 1e4:
		zoomStr = fmt.Sprintf("%.2ex", zoom)
	case zoom >= 100:
		zoomStr = fmt.Sprintf("%.0fx", zoom)
	case zoom >= 10:
		zoomStr = fmt.Sprintf("%.1fx", zoom)
	default:
		zoomStr = fmt.Sprintf("%.2fx", zoom)
	}
	return fmt.Sprintf("%s, %s  %s", v.CX.Format(prec), v.CY.Format(prec), zoomStr)
}

// NeedsDeepPrecision reports whether the viewport span is narrow enough to
// require double-double arithmetic.
func (v Viewport) NeedsDeepPrecision() bool {
	return v.SpanX < DeepZoomThreshold || v.SpanY < DeepZoomThreshold
}

// WithAspect adjusts the viewport's width-to-height ratio to match the terminal's
// physical aspect ratio (w/h * charAspect), keeping the center and vertical span fixed.
func (v Viewport) WithAspect(w, h int, charAspect float64) Viewport {
	if w <= 0 || h <= 0 || charAspect <= 0 {
		return v
	}
	screenAspect := (float64(w) / float64(h)) * charAspect
	return NewViewportCenter(v.CX, v.CY, v.Height()*screenAspect, v.Height())
}

// ZoomToBox zooms into the bounding box defined by terminal cells (x0, y0) and (x1, y1).
// If the dragged box has a different aspect ratio than the viewport, it clamps to the
// larger dimension (expanding the smaller dimension) so the entire selected region fits
// without stretching.
func (v Viewport) ZoomToBox(x0, y0, x1, y1, w, h int, charAspect float64) Viewport {
	if w <= 0 || h <= 0 {
		return v
	}
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	x0 = max(x0, 0)
	y0 = max(y0, 0)
	x1 = min(x1, w-1)
	y1 = min(y1, h-1)

	minFracX := float64(x0) / float64(w)
	maxFracX := float64(x1+1) / float64(w)
	minFracY := float64(y0) / float64(h)
	maxFracY := float64(y1+1) / float64(h)

	boxW := (maxFracX - minFracX) * v.SpanX
	boxH := (maxFracY - minFracY) * v.SpanY
	if boxW <= 0 || boxH <= 0 {
		return v
	}

	screenAspect := v.SpanX / v.SpanY
	if charAspect > 0 {
		screenAspect = (float64(w) / float64(h)) * charAspect
	}

	newW, newH := boxW, boxH
	if boxW/boxH >= screenAspect {
		newH = boxW / screenAspect
	} else {
		newW = boxH * screenAspect
	}

	if newW < MinViewportSpan || newH < MinViewportSpan {
		return v
	}

	centerOffsetX := ((minFracX+maxFracX)/2.0 - 0.5) * v.SpanX
	centerOffsetY := ((minFracY+maxFracY)/2.0 - 0.5) * v.SpanY
	newCX := DDAddFloat(v.CX, centerOffsetX)
	newCY := DDAddFloat(v.CY, centerOffsetY)
	return NewViewportCenter(newCX, newCY, newW, newH)
}

// SubpixelXToReal maps a horizontal pixel index [0, w) to the real axis using pixel centers.
func (v Viewport) SubpixelXToReal(px, w int) float64 {
	return v.SubpixelXToRealDD(px, w).Float64()
}

// SubpixelYToImag maps a vertical subpixel index [0, subH) to the imaginary axis using subpixel centers.
func (v Viewport) SubpixelYToImag(py, subH int) float64 {
	return v.SubpixelYToImagDD(py, subH).Float64()
}

// SubpixelXToRealDD maps a horizontal pixel index [0, w) to the real axis in double-double precision.
func (v Viewport) SubpixelXToRealDD(px, w int) DD {
	return v.SubpixelFracXToRealDD(float64(px)+0.5, w)
}

// SubpixelYToImagDD maps a vertical subpixel index [0, subH) to the imaginary axis in double-double precision.
func (v Viewport) SubpixelYToImagDD(py, subH int) DD {
	return v.SubpixelFracYToImagDD(float64(py)+0.5, subH)
}

// SubpixelFracXToRealDD maps a fractional horizontal pixel coordinate to the real axis in double-double precision.
func (v Viewport) SubpixelFracXToRealDD(px float64, w int) DD {
	return DDAddFloat(v.CX, (px/float64(w)-0.5)*v.SpanX)
}

// SubpixelFracYToImagDD maps a fractional vertical subpixel coordinate to the imaginary axis in double-double precision.
func (v Viewport) SubpixelFracYToImagDD(py float64, subH int) DD {
	return DDAddFloat(v.CY, (py/float64(subH)-0.5)*v.SpanY)
}

// CellToComplex maps a terminal cell (x, y) to the complex coordinate at the center of that cell.
func (v Viewport) CellToComplex(x, y, w, h int) (float64, float64) {
	re, im := v.CellToComplexDD(x, y, w, h)
	return re.Float64(), im.Float64()
}

// CellToComplexDD maps a terminal cell (x, y) to its complex center in double-double precision.
func (v Viewport) CellToComplexDD(x, y, w, h int) (DD, DD) {
	re := DDAddFloat(v.CX, ((float64(x)+0.5)/float64(w)-0.5)*v.SpanX)
	im := DDAddFloat(v.CY, ((float64(y)+0.5)/float64(h)-0.5)*v.SpanY)
	return re, im
}

func (v Viewport) clampedScale(scale float64) float64 {
	if scale <= 0 {
		return 1.0
	}
	newW := v.SpanX * scale
	newH := v.SpanY * scale
	if newW < MinViewportSpan || newH < MinViewportSpan {
		return 1.0
	}
	if newW > MaxViewportSpan || newH > MaxViewportSpan {
		return 1.0
	}
	return scale
}

// ZoomAtCenter scales the viewport around its center. scale < 1 zooms in, scale > 1 zooms out.
func (v Viewport) ZoomAtCenter(scale float64) Viewport {
	scale = v.clampedScale(scale)
	return NewViewportCenter(v.CX, v.CY, v.SpanX*scale, v.SpanY*scale)
}

// CenterAndZoom centers the viewport on terminal cell (x, y) and scales by scale.
func (v Viewport) CenterAndZoom(x, y, w, h int, scale float64) Viewport {
	if w <= 0 || h <= 0 {
		return v.ZoomAtCenter(scale)
	}
	scale = v.clampedScale(scale)
	cx, cy := v.CellToComplexDD(x, y, w, h)
	return NewViewportCenter(cx, cy, v.SpanX*scale, v.SpanY*scale)
}

// ZoomAtCell scales the viewport while keeping the complex point under cell (x, y) fixed on screen.
// If (x, y) is outside the screen bounds, it falls back to zooming at the viewport center.
func (v Viewport) ZoomAtCell(x, y, w, h int, scale float64) Viewport {
	if w <= 0 || h <= 0 || x < 0 || x >= w || y < 0 || y >= h {
		return v.ZoomAtCenter(scale)
	}
	scale = v.clampedScale(scale)
	fx := (float64(x)+0.5)/float64(w) - 0.5
	fy := (float64(y)+0.5)/float64(h) - 0.5
	newW := v.SpanX * scale
	newH := v.SpanY * scale
	// Keep anchor = cx + fx*spanX == newCX + fx*newW => newCX = cx + fx*(spanX - newW)
	newCX := DDAddFloat(v.CX, fx*(v.SpanX-newW))
	newCY := DDAddFloat(v.CY, fy*(v.SpanY-newH))
	return NewViewportCenter(newCX, newCY, newW, newH)
}

// PannedByCells shifts the viewport as if the user grabbed the canvas and dragged by (dx, dy) cells.
// Dragging right (dx > 0) moves the fractal right, so the viewport shifts left (x decreases).
func (v Viewport) PannedByCells(dx, dy, w, h int) Viewport {
	if w <= 0 || h <= 0 {
		return v
	}
	shiftX := float64(dx) / float64(w) * v.SpanX
	shiftY := float64(dy) / float64(h) * v.SpanY
	return NewViewportCenter(DDAddFloat(v.CX, -shiftX), DDAddFloat(v.CY, -shiftY), v.SpanX, v.SpanY)
}

// PannedByFraction shifts the viewport by a fraction of its current width and height.
// Positive fx moves the viewport right; positive fy moves the viewport down.
func (v Viewport) PannedByFraction(fx, fy float64) Viewport {
	shiftX := fx * v.SpanX
	shiftY := fy * v.SpanY
	return NewViewportCenter(DDAddFloat(v.CX, shiftX), DDAddFloat(v.CY, shiftY), v.SpanX, v.SpanY)
}

// PanStepCells returns the integer cell step for keyboard panning along a dimension.
func PanStepCells(dim int) int {
	if dim <= 0 {
		return 0
	}
	step := int(math.Round(float64(dim) * PanStepFraction))
	return max(step, 1)
}

// PanViewport shifts vp by a directional step (e.g. -1, 0, +1, or scaled by multiplier).
// When screen dimensions (w, h) are positive, it snaps to an integer cell step
// so the framebuffer can reuse all overlapping pixels without recalculation.
func PanViewport(vp Viewport, dirX, dirY, w, h int) Viewport {
	if w > 0 && h > 0 {
		return vp.PannedByCells(-dirX*PanStepCells(w), -dirY*PanStepCells(h), w, h)
	}
	return vp.PannedByFraction(float64(dirX)*PanStepFraction, float64(dirY)*PanStepFraction)
}
