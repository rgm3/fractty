// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"fmt"
	"math"
)

const (
	DefaultX0       = -2.2
	DefaultX1       = 1.0
	DefaultY0       = -1.25
	DefaultY1       = 1.25
	DefaultCenterRe = (DefaultX0 + DefaultX1) / 2.0
	DefaultCenterIm = (DefaultY0 + DefaultY1) / 2.0

	MinViewportSpan        = 1e-28
	DeepZoomThreshold      = 1e-12
	DeepZoomPixelThreshold = 2.5e-14
	MaxViewportSpan        = 40.0
	MaxCenterAbs           = MaxViewportSpan * 0.5 // keep center within [-20, 20] along Re and Im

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
// Angle is the clockwise visual rotation of the fractal on screen in radians,
// normalized to [0, 2π).
type Viewport struct {
	X0, X1, Y0, Y1 float64
	CX, CY         DD
	SpanX, SpanY   float64
	Angle          float64
}

const (
	twoPi          = 2.0 * math.Pi
	angleZeroTol   = 1e-9
	reprojectAngTol = 1e-7
)

// NormalizeAngle wraps an angle in radians into [0, 2π), snapping values
// within floating-point noise of 0 or 2π to exact 0.
func NormalizeAngle(a float64) float64 {
	if math.IsNaN(a) || math.IsInf(a, 0) {
		return 0
	}
	a = math.Mod(a, twoPi)
	if a < 0 {
		a += twoPi
	}
	if a < angleZeroTol || twoPi-a < angleZeroTol {
		return 0
	}
	return a
}

// NormalizeAngleSigned wraps an angle in radians into (-π, π].
func NormalizeAngleSigned(a float64) float64 {
	if math.IsNaN(a) || math.IsInf(a, 0) {
		return 0
	}
	a = math.Mod(a, twoPi)
	if a <= -math.Pi {
		a += twoPi
	} else if a > math.Pi {
		a -= twoPi
	}
	return a
}

// NewViewportCenter constructs an unrotated Viewport from a double-double center and spans.
func NewViewportCenter(cx, cy DD, spanX, spanY float64) Viewport {
	return NewViewportCenterRotated(cx, cy, spanX, spanY, 0)
}

// NewViewportCenterRotated constructs a Viewport from a double-double center,
// spans, and clockwise visual rotation angle in radians.
func NewViewportCenterRotated(cx, cy DD, spanX, spanY, angle float64) Viewport {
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
		Angle: NormalizeAngle(angle),
	}
}

// LocalToComplexOffset rotates a viewport-local offset (u, v) into the
// complex plane using v.Angle (clockwise visual rotation of the fractal).
func (v Viewport) LocalToComplexOffset(u, vy float64) (float64, float64) {
	if v.Angle == 0 {
		return u, vy
	}
	sinA, cosA := math.Sincos(v.Angle)
	return u*cosA + vy*sinA, -u*sinA + vy*cosA
}

// ComplexToLocalOffset rotates a complex-plane offset (dRe, dIm) relative to
// the viewport center into viewport-local screen-aligned coordinates (u, v).
func (v Viewport) ComplexToLocalOffset(dRe, dIm float64) (float64, float64) {
	if v.Angle == 0 {
		return dRe, dIm
	}
	sinA, cosA := math.Sincos(v.Angle)
	return dRe*cosA - dIm*sinA, dRe*sinA + dIm*cosA
}

// WithAngle returns a copy of v rotated to angle (in radians, normalized to [0, 2π)).
func (v Viewport) WithAngle(angle float64) Viewport {
	return NewViewportCenterRotated(v.CX, v.CY, v.SpanX, v.SpanY, angle)
}

// RotatedBy returns a copy of v rotated clockwise by delta radians.
func (v Viewport) RotatedBy(delta float64) Viewport {
	return v.WithAngle(v.Angle + delta)
}

// NewViewport constructs a Viewport from float64 corner coordinates.
func NewViewport(x0, x1, y0, y1 float64) Viewport {
	cx := DDFromFloat((x0 + x1) / 2.0)
	cy := DDFromFloat((y0 + y1) / 2.0)
	vp := NewViewportCenter(cx, cy, x1-x0, y1-y0)
	vp.X0, vp.X1, vp.Y0, vp.Y1 = x0, x1, y0, y1
	return vp
}

// DefaultViewport returns the default Mandelbrot bounds [-2.2, 1.0] x [-1.25, 1.25].
func DefaultViewport() Viewport {
	return NewViewport(DefaultX0, DefaultX1, DefaultY0, DefaultY1)
}

func screenAspectRatio(w, h int, charAspect float64) float64 {
	return (float64(w) / float64(h)) * charAspect
}

// DefaultViewportForSize fits the default Mandelbrot bounds [-2.2, 1.0] x [-1.25, 1.25]
// into a (w x h) terminal with character cell aspect ratio charAspect (cellWidth / cellHeight)
// without stretching either axis.
func DefaultViewportForSize(w, h int, charAspect float64) Viewport {
	base := DefaultViewport()
	if w <= 0 || h <= 0 || charAspect <= 0 {
		return base
	}
	screenAspect := screenAspectRatio(w, h, charAspect)
	baseAspect := base.Width() / base.Height()

	if screenAspect >= baseAspect {
		return NewViewportCenter(base.CX, base.CY, base.Height()*screenAspect, base.Height())
	}
	return NewViewportCenter(base.CX, base.CY, base.Width(), base.Width()/screenAspect)
}

// ViewportFromCenterZoom creates a Viewport centered at (re, im) with the given
// magnification factor relative to the default vertical span.
func ViewportFromCenterZoom(re, im, zoom float64, w, h int, charAspect float64) Viewport {
	return ViewportFromCenterDDZoom(DDFromFloat(re), DDFromFloat(im), zoom, w, h, charAspect)
}

// ViewportFromCenterDDZoom creates a Viewport centered at double-double
// coordinates (re, im) with the given magnification factor relative to the
// default vertical span.
func ViewportFromCenterDDZoom(re, im DD, zoom float64, w, h int, charAspect float64) Viewport {
	if zoom <= 0 {
		zoom = 1.0
	}
	spanY := min(max((DefaultY1-DefaultY0)/zoom, MinViewportSpan), MaxViewportSpan)
	screenAspect := 1.5
	if w > 0 && h > 0 && charAspect > 0 {
		screenAspect = screenAspectRatio(w, h, charAspect)
	}
	spanX := spanY * screenAspect
	if spanX < MinViewportSpan {
		spanX = MinViewportSpan
		spanY = min(spanX/screenAspect, MaxViewportSpan)
	}
	return NewViewportCenter(re, im, spanX, spanY)
}

// Width returns the real-axis span of the viewport.
func (v Viewport) Width() float64 {
	return v.SpanX
}

// Height returns the imaginary-axis span of the viewport.
func (v Viewport) Height() float64 {
	return v.SpanY
}

// Zoom returns the magnification relative to the default vertical span.
func (v Viewport) Zoom() float64 {
	if v.SpanY <= 0 {
		return 1.0
	}
	return (DefaultY1 - DefaultY0) / v.SpanY
}

// FormatZoom formats the viewport's zoom magnification compactly (e.g. "1.00x", "1.2e4x").
func (v Viewport) FormatZoom() string {
	zoom := v.Zoom()
	switch {
	case zoom >= 1e4:
		return fmt.Sprintf("%.2ex", zoom)
	case zoom >= 100:
		return fmt.Sprintf("%.0fx", zoom)
	case zoom >= 10:
		return fmt.Sprintf("%.1fx", zoom)
	default:
		return fmt.Sprintf("%.2fx", zoom)
	}
}

// FormatAngle formats the viewport's rotation angle in degrees (e.g. "45°", "12.5°").
func (v Viewport) FormatAngle() string {
	deg := v.Angle * (180.0 / math.Pi)
	if deg >= 359.95 || deg < 0.05 {
		return "0°"
	}
	if math.Abs(deg-math.Round(deg)) < 0.05 {
		return fmt.Sprintf("%.0f°", math.Round(deg))
	}
	return fmt.Sprintf("%.1f°", deg)
}

// FormatStatus formats the viewport's center coordinate, zoom magnification,
// and rotation angle (when non-zero) with enough decimal digits to reflect
// the current zoom depth.
func (v Viewport) FormatStatus() string {
	zoom := v.Zoom()
	prec := 4
	if zoom > 1 {
		prec = min(max(int(math.Ceil(math.Log10(zoom)))+3, 4), 28)
	}
	s := fmt.Sprintf("%s, %s  %s", v.CX.Format(prec), v.CY.Format(prec), v.FormatZoom())
	if v.Angle != 0 {
		s += "  " + v.FormatAngle()
	}
	return s
}

// NeedsDeepPrecision reports whether the viewport span is narrow enough to
// require double-double arithmetic.
func (v Viewport) NeedsDeepPrecision() bool {
	return v.SpanX < DeepZoomThreshold || v.SpanY < DeepZoomThreshold
}

// NeedsDeepPrecisionForSize reports whether rendering v into a (w x h)
// framebuffer requires double-double arithmetic, accounting for subpixel
// spacing on large terminals and high-density glyph modes (quad/braille).
func (v Viewport) NeedsDeepPrecisionForSize(w, h int) bool {
	if v.NeedsDeepPrecision() {
		return true
	}
	if w > 0 && v.SpanX/float64(w) < DeepZoomPixelThreshold {
		return true
	}
	if h > 0 && v.SpanY/float64(h) < DeepZoomPixelThreshold {
		return true
	}
	return false
}

// WithAspect adjusts the viewport's width-to-height ratio to match the terminal's
// physical aspect ratio (w/h * charAspect), keeping the center, vertical span,
// and rotation fixed.
func (v Viewport) WithAspect(w, h int, charAspect float64) Viewport {
	if w <= 0 || h <= 0 || charAspect <= 0 {
		return v
	}
	screenAspect := screenAspectRatio(w, h, charAspect)
	return NewViewportCenterRotated(v.CX, v.CY, v.Height()*screenAspect, v.Height(), v.Angle)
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
		screenAspect = screenAspectRatio(w, h, charAspect)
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
	dRe, dIm := v.LocalToComplexOffset(centerOffsetX, centerOffsetY)
	newCX := DDAddFloat(v.CX, dRe)
	newCY := DDAddFloat(v.CY, dIm)
	return NewViewportCenterRotated(newCX, newCY, newW, newH, v.Angle)
}

// SubpixelFracToComplexDD maps a fractional subpixel coordinate (px, py) to
// its complex-plane coordinate in double-double precision, respecting v.Angle.
func (v Viewport) SubpixelFracToComplexDD(px, py float64, w, subH int) (DD, DD) {
	u := (px/float64(w) - 0.5) * v.SpanX
	vy := (py/float64(subH) - 0.5) * v.SpanY
	dRe, dIm := v.LocalToComplexOffset(u, vy)
	return DDAddFloat(v.CX, dRe), DDAddFloat(v.CY, dIm)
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
	return v.SubpixelFracToComplexDD(float64(x)+0.5, float64(y)+0.5, w, h)
}

func (v Viewport) clampedScale(scale float64) float64 {
	if scale <= 0 || scale == 1.0 || v.SpanX <= 0 || v.SpanY <= 0 {
		return 1.0
	}
	if scale < 1.0 {
		minScale := max(MinViewportSpan/v.SpanX, MinViewportSpan/v.SpanY)
		if minScale >= 1.0 {
			return 1.0
		}
		return max(scale, minScale)
	}
	maxScale := min(MaxViewportSpan/v.SpanX, MaxViewportSpan/v.SpanY)
	if maxScale <= 1.0 {
		return 1.0
	}
	return min(scale, maxScale)
}

// ZoomAtCenter scales the viewport around its center. scale < 1 zooms in, scale > 1 zooms out.
func (v Viewport) ZoomAtCenter(scale float64) Viewport {
	scale = v.clampedScale(scale)
	return NewViewportCenterRotated(v.CX, v.CY, v.SpanX*scale, v.SpanY*scale, v.Angle)
}

// clampCenterDD keeps viewport centers inside [-MaxCenterAbs, MaxCenterAbs]
// without perturbing double-double precision for coordinates already in bounds.
func clampCenterDD(c DD) DD {
	if f := c.Float64(); f < -MaxCenterAbs {
		return DDFromFloat(-MaxCenterAbs)
	} else if f > MaxCenterAbs {
		return DDFromFloat(MaxCenterAbs)
	}
	return c
}

// CenterAndZoom centers the viewport on terminal cell (x, y) and scales by scale.
func (v Viewport) CenterAndZoom(x, y, w, h int, scale float64) Viewport {
	if w <= 0 || h <= 0 {
		return v.ZoomAtCenter(scale)
	}
	scale = v.clampedScale(scale)
	cx, cy := v.CellToComplexDD(x, y, w, h)
	return NewViewportCenterRotated(clampCenterDD(cx), clampCenterDD(cy), v.SpanX*scale, v.SpanY*scale, v.Angle)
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
	// Keep anchor = cx + R(fx*spanX, fy*spanY) == newCX + R(fx*newW, fy*newH)
	dRe, dIm := v.LocalToComplexOffset(fx*(v.SpanX-newW), fy*(v.SpanY-newH))
	newCX := clampCenterDD(DDAddFloat(v.CX, dRe))
	newCY := clampCenterDD(DDAddFloat(v.CY, dIm))
	return NewViewportCenterRotated(newCX, newCY, newW, newH, v.Angle)
}

// PannedByCells shifts the viewport as if the user grabbed the canvas and dragged by (dx, dy) cells.
// Dragging right (dx > 0) moves the fractal right, so the viewport shifts left (along screen -X).
func (v Viewport) PannedByCells(dx, dy, w, h int) Viewport {
	if w <= 0 || h <= 0 {
		return v
	}
	shiftX := -float64(dx) / float64(w) * v.SpanX
	shiftY := -float64(dy) / float64(h) * v.SpanY
	dRe, dIm := v.LocalToComplexOffset(shiftX, shiftY)
	return NewViewportCenterRotated(clampCenterDD(DDAddFloat(v.CX, dRe)), clampCenterDD(DDAddFloat(v.CY, dIm)), v.SpanX, v.SpanY, v.Angle)
}

// PannedByFraction shifts the viewport by a fraction of its current screen-aligned width and height.
// Positive fx moves the viewport right; positive fy moves the viewport down.
func (v Viewport) PannedByFraction(fx, fy float64) Viewport {
	shiftX := fx * v.SpanX
	shiftY := fy * v.SpanY
	dRe, dIm := v.LocalToComplexOffset(shiftX, shiftY)
	return NewViewportCenterRotated(clampCenterDD(DDAddFloat(v.CX, dRe)), clampCenterDD(DDAddFloat(v.CY, dIm)), v.SpanX, v.SpanY, v.Angle)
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

// InterpolateViewport smoothly interpolates between from and to at progress t in [0, 1].
// It uses smoothstep easing with exponential zoom and zoom-coupled center panning
// so the target stays visually centered as magnification changes.
func InterpolateViewport(from, to Viewport, t float64) Viewport {
	if t <= 0 {
		return from
	}
	if t >= 1 {
		return to
	}
	e := t * t * (3.0 - 2.0*t)
	spanY := from.SpanY * math.Pow(to.SpanY/from.SpanY, e)
	aspect := 1.0
	if to.SpanY > 0 {
		aspect = to.SpanX / to.SpanY
	}
	spanX := spanY * aspect

	u := e
	denom := from.SpanY - to.SpanY
	if math.Abs(denom) > 1e-15*max(from.SpanY, to.SpanY) {
		u = min(max((from.SpanY-spanY)/denom, 0.0), 1.0)
		// Bias panning to happen while zoomed out: when zooming in, pan toward
		// the destination slightly earlier; when zooming out, stay centered on
		// the origin slightly longer. This avoids zooming into empty interior
		// regions (like the main cardioid) while crossing them.
		if from.SpanY > to.SpanY {
			u = math.Pow(u, 0.75)
		} else {
			u = math.Pow(u, 1.25)
		}
	}

	cx := DDAdd(from.CX, DDMul(DDSub(to.CX, from.CX), DDFromFloat(u)))
	cy := DDAdd(from.CY, DDMul(DDSub(to.CY, from.CY), DDFromFloat(u)))
	angle := from.Angle
	if from.Angle != to.Angle {
		angle = from.Angle + NormalizeAngleSigned(to.Angle-from.Angle)*e
	}
	return NewViewportCenterRotated(cx, cy, spanX, spanY, angle)
}

// OverviewViewport returns an orientation viewport that frames both from and to:
//   - If to's center is already inside from, it zooms out only slightly (1.35x,
//     capped at the default view) instead of pulling all the way out.
//   - If to is outside from, it frames both locations with margin, snapping to
//     the full default view whenever crossing a wide span or the interior of the
//     main cardioid / period-2 bulb so the camera never pauses over empty space.
func OverviewViewport(from, to Viewport, w, h int, charAspect float64) Viewport {
	def := DefaultViewportForSize(w, h, charAspect)
	aspect := def.SpanX / def.SpanY
	if from.SpanY > 0 && from.SpanX > 0 {
		aspect = from.SpanX / from.SpanY
	}

	toX, toY := to.CX.Float64(), to.CY.Float64()
	fromX, fromY := from.CX.Float64(), from.CY.Float64()

	// If destination is already within the current viewport, only zoom out a
	// little bit (or stay put if already at/wider than default or deeper than from).
	inCurrentView := math.Abs(DDSub(to.CX, from.CX).Float64()) <= from.SpanX*0.5 &&
		math.Abs(DDSub(to.CY, from.CY).Float64()) <= from.SpanY*0.5
	if inCurrentView {
		if from.SpanY >= def.SpanY*0.95 || from.SpanY <= to.SpanY*1.1 {
			return from
		}
		spanY := min(from.SpanY*1.35, def.SpanY)
		cx := DDAdd(from.CX, DDMul(DDSub(to.CX, from.CX), DDFromFloat(0.25)))
		cy := DDAdd(from.CY, DDMul(DDSub(to.CY, from.CY), DDFromFloat(0.25)))
		return NewViewportCenter(cx, cy, spanY*aspect, spanY)
	}

	dx := math.Abs(toX - fromX)
	dy := math.Abs(toY - fromY)
	midX := (fromX + toX) / 2.0
	midY := (fromY + toY) / 2.0

	needSpanY := max(dy*2.2, (dx*2.2)/aspect)
	needSpanY = max(needSpanY, max(from.SpanY*1.5, to.SpanY*1.5))

	// Both inside default view: use a local overview if the two points are close
	// and not crossing empty interior; otherwise snap to the full default view.
	bothInDef := fromX >= def.X0 && fromX <= def.X1 && fromY >= def.Y0 && fromY <= def.Y1 &&
		toX >= def.X0 && toX <= def.X1 && toY >= def.Y0 && toY <= def.Y1 &&
		from.SpanY <= def.SpanY && to.SpanY <= def.SpanY
	if bothInDef {
		if needSpanY >= def.SpanY*0.55 || inMainCardioidOrBulb(midX, midY) {
			return def
		}
		return NewViewportCenter(DDFromFloat(midX), DDFromFloat(midY), needSpanY*aspect, needSpanY)
	}

	minX := min(def.X0, min(fromX, toX))
	maxX := max(def.X1, max(fromX, toX))
	minY := min(def.Y0, min(fromY, toY))
	maxY := max(def.Y1, max(fromY, toY))

	spanY := max(maxY-minY, max(def.SpanY, needSpanY))
	spanX := max(maxX-minX, spanY*aspect)
	spanY = min(max(spanY, spanX/aspect), MaxViewportSpan)
	spanX = spanY * aspect
	cx := DDFromFloat((minX + maxX) / 2.0)
	cy := DDFromFloat((minY + maxY) / 2.0)
	return NewViewportCenter(cx, cy, spanX, spanY)
}

// FlightViewport computes the camera viewport at progress t in [0, 1] for a
// 3-phase bookmark flight: zoom out to overview, pause briefly to orient, then
// zoom into the destination. Zoom-out and zoom-in durations are allocated
// proportionally to their log-zoom distances so apparent zoom speed stays
// consistent. If already starting or ending at the overview (or wider), it
// flies directly from from to to without stalling.
func FlightViewport(from, overview, to Viewport, t float64) Viewport {
	if t <= 0 {
		return from
	}
	if t >= 1 {
		return to
	}
	if from.SpanY >= overview.SpanY*0.95 || to.SpanY >= overview.SpanY*0.95 {
		return InterpolateViewport(from, to, t)
	}
	const (
		pauseFrac = 0.06
		moveFrac  = 1.0 - pauseFrac
	)
	outLog := max(math.Log(overview.SpanY/from.SpanY), 0)
	inLog := max(math.Log(overview.SpanY/to.SpanY), 0)
	zoomOutEnd := moveFrac * 0.5
	if outLog+inLog > 0 {
		zoomOutEnd = moveFrac * min(max(outLog/(outLog+inLog), 0.15), 0.75)
	}
	pauseEnd := zoomOutEnd + pauseFrac
	switch {
	case t < zoomOutEnd:
		return InterpolateViewport(from, overview, t/zoomOutEnd)
	case t <= pauseEnd:
		return overview
	default:
		return InterpolateViewport(overview, to, (t-pauseEnd)/(1.0-pauseEnd))
	}
}
