// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"math"
	"slices"
)

// PixelState tracks the computation accuracy of a cached subpixel.
type PixelState uint8

const (
	PixelEmpty  PixelState = iota // Not yet computed for this viewport
	PixelApprox                   // Resampled/upscaled from a previous viewport; display immediately, refine later
	PixelExact                    // Computed accurately for this viewport
)

// FrameBuffer caches computed Mandelbrot subpixels (W columns by 2*termH subpixel rows)
// for a specific viewport so pans only compute newly exposed regions and zooms can
// immediately display a resampled preview while full-resolution pixels fill in.
//
// Vals and CornerVals store smooth escape counts as float32 rather than float64:
// escape counts lie in [0, MaxMaxIter] (100000) where float32's 24-bit
// significand resolves ~0.008 iteration differences—far finer than 8-bit RGB
// palette steps—while halving memory bandwidth and cache footprint.
type FrameBuffer struct {
	W, H    int
	VP      Viewport
	MaxIter int
	Vals    []float32    // >= 0 is smooth escape count; SmoothConverged / SmoothUnresolved (< 0) are drawn as interior
	Dists   []float32    // escaped pixels: distance estimate to the set boundary, in pixels (see MaxDistPx)
	States  []PixelState // PixelEmpty, PixelApprox, or PixelExact

	// Quincunx shared-corner anti-aliasing grid: (W+1) x (H+1) corners at integer
	// subpixel coordinates (cx, cy), lazily allocated via EnsureSS (~10 bytes/px).
	CornerVals   []float32    // smooth escape count at corner (cx, cy)
	CornerDists  []float32    // distance estimate (pixels) at corner (cx, cy)
	CornerStates []PixelState // PixelEmpty or PixelExact
	HasSS        []bool       // true when edge pixel (x, y) has all 4 corners exact
	SSDone       bool         // true when the edge supersampling pass has completed

	// Optional dirty-block tracking for incremental progressive flushes.
	// When DirtyTracked is true, DirtyBlocks marks DirtyBlockSize x DirtyBlockSize
	// subpixel tiles modified since the last ConsumeDirty call.
	DirtyTracked bool
	DirtyW       int
	DirtyH       int
	DirtyFull    bool
	DirtyBlocks  []bool

	// Cached double-double perturbation reference orbit for this buffer's VP,
	// reused across CoarsePreview, RefineBuffer, SupersampleEdges, and extended
	// lazily on auto-iteration boosts. Never copied into FrameCache snapshots.
	ref *refOrbit

	// Transient saved perturbation states for SmoothUnresolved pixels, keyed by
	// linear subpixel index so auto-iteration boosts can resume without
	// restarting from iteration 0. Only valid while unresolvedRef == ref.
	// Never copied into FrameCache snapshots.
	unresolved    map[int]orbitState
	unresolvedRef *refOrbit
}

// AdoptRefOrbit transfers an existing deep-zoom reference orbit (and any saved
// unresolved perturbation states) from prev when both buffers share the same
// viewport (e.g. after an auto-iteration boost), allowing the next pass to
// extend and resume instead of recomputing from iteration 0.
func (buf *FrameBuffer) AdoptRefOrbit(prev *FrameBuffer) {
	if buf == nil || prev == nil || prev.ref == nil || buf.VP != prev.VP {
		return
	}
	buf.ref = prev.ref
	if prev.unresolvedRef == prev.ref && len(prev.unresolved) > 0 {
		buf.unresolved = prev.unresolved
		buf.unresolvedRef = prev.unresolvedRef
	}
}

const (
	// DirtyBlockSize is the subpixel width and height of one dirty-tracking tile.
	// It is a multiple of 4 so it aligns cleanly with half (1x2), quad (2x2),
	// and braille (2x4) terminal cell boundaries.
	DirtyBlockSize = 16

	// MaxDistPx caps stored distance estimates. Anything this far from the
	// boundary is shaded identically, and the cap keeps values finite in float32.
	MaxDistPx = 1e6

	// Tolerances for deciding whether a reprojected pixel maps 1:1 to a source pixel.
	reprojectScaleTol = 1e-6
	reprojectPixelTol = 1e-4
)

// PixelSize returns the complex-plane height of one subpixel of buf.
func (buf *FrameBuffer) PixelSize() float64 {
	if buf == nil || buf.H <= 0 {
		return 0
	}
	return buf.VP.SpanY / float64(buf.H)
}

// NewFrameBuffer allocates a FrameBuffer sized (w x h) using the automatic
// zoom- and resolution-aware iteration limit for vp (see BaseMaxIter).
func NewFrameBuffer(w, h int, vp Viewport) *FrameBuffer {
	return NewFrameBufferWithIter(w, h, vp, BaseMaxIter(vp, w, h))
}

// IterStats tallies how the exact pixels of buf terminated relative to
// buf.MaxIter. Callers use it after a completed refine to decide whether the
// iteration limit should be raised (see IterStats.NeedsMoreIterations).
func (buf *FrameBuffer) IterStats() IterStats {
	var st IterStats
	if buf == nil {
		return st
	}
	nearLimit := float32(buf.MaxIter) * AutoIterNearLimitRatio
	for i, v := range buf.Vals {
		if buf.States[i] != PixelExact {
			continue
		}
		st.Total++
		switch {
		case v >= 0:
			st.Escaped++
			if v > nearLimit {
				st.NearLimit++
			}
		case v == SmoothUnresolved:
			st.Unresolved++
		}
	}
	return st
}

// LogEscapeRange returns the 5th and 95th percentiles of log2(smooth + 1)
// across escaped pixels in buf (exact or approximated), along with the escaped
// pixel count. Returns (0, 0, count) if fewer than 16 escaped pixels exist.
func (buf *FrameBuffer) LogEscapeRange() (lo, hi float64, count int) {
	if buf == nil {
		return 0, 0, 0
	}
	logs := make([]float64, 0, len(buf.Vals)/2)
	for i, v := range buf.Vals {
		if buf.States[i] != PixelEmpty && v >= 0 {
			logs = append(logs, math.Log2(float64(v)+1.0))
		}
	}
	n := len(logs)
	if n < 16 {
		return 0, 0, n
	}
	slices.Sort(logs)
	lo = logs[n*5/100]
	hi = logs[min(n*95/100, n-1)]
	return lo, hi, n
}

// LogEscapeSpread returns the 5th-to-95th percentile span of log2(smooth + 1)
// across exact escaped pixels in buf, along with the number of escaped pixels.
// Returns (0, count) if fewer than 32 escaped pixels are present.
func (buf *FrameBuffer) LogEscapeSpread() (float64, int) {
	if buf == nil {
		return 0, 0
	}
	logs := make([]float64, 0, len(buf.Vals)/2)
	for i, v := range buf.Vals {
		if buf.States[i] == PixelExact && v >= 0 {
			logs = append(logs, math.Log2(float64(v)+1.0))
		}
	}
	n := len(logs)
	if n < 32 {
		return 0, n
	}
	slices.Sort(logs)
	lo := logs[n*5/100]
	hi := logs[min(n*95/100, n-1)]
	return max(hi-lo, 0), n
}

// NewFrameBufferWithIter allocates a FrameBuffer sized (w x h) with an explicit
// iteration limit. Only the base subpixel arrays (9 bytes/subpixel) are
// allocated upfront; Quincunx corner AA arrays (~10 bytes/subpixel) are allocated
// lazily via EnsureSS when truecolor edge anti-aliasing is actually needed.
func NewFrameBufferWithIter(w, h int, vp Viewport, limit int) *FrameBuffer {
	limit = ClampManualMaxIter(limit)
	if w <= 0 || h <= 0 {
		return &FrameBuffer{VP: vp, MaxIter: limit}
	}
	n := w * h
	return &FrameBuffer{
		W:       w,
		H:       h,
		VP:      vp,
		MaxIter: limit,
		Vals:    make([]float32, n),
		Dists:   make([]float32, n),
		States:  make([]PixelState, n),
	}
}

// CornerCount returns the number of corner vertices in the (W+1) x (H+1)
// Quincunx anti-aliasing grid.
func (buf *FrameBuffer) CornerCount() int {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return 0
	}
	return (buf.W + 1) * (buf.H + 1)
}

// EnsureSS lazily allocates the Quincunx shared-corner anti-aliasing arrays
// (~10 bytes/subpixel) on demand so buffers that never run truecolor edge
// anti-aliasing (coarse previews, animation frames, indexed/mono/ramp modes)
// stay at 9 bytes/subpixel.
func (buf *FrameBuffer) EnsureSS() {
	if buf == nil || buf.W <= 0 || buf.H <= 0 || len(buf.HasSS) > 0 {
		return
	}
	n := buf.W * buf.H
	cn := (buf.W + 1) * (buf.H + 1)
	buf.CornerVals = make([]float32, cn)
	buf.CornerDists = make([]float32, cn)
	buf.CornerStates = make([]PixelState, cn)
	buf.HasSS = make([]bool, n)
}

// ClearSS releases the Quincunx anti-aliasing arrays and clears SSDone.
func (buf *FrameBuffer) ClearSS() {
	if buf == nil {
		return
	}
	buf.CornerVals = nil
	buf.CornerDists = nil
	buf.CornerStates = nil
	buf.HasSS = nil
	buf.SSDone = false
}

// EnableDirtyTracking allocates the dirty-block mask for buf and marks the
// full frame dirty so the first publish copies everything.
func (buf *FrameBuffer) EnableDirtyTracking() {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return
	}
	dw := (buf.W + DirtyBlockSize - 1) / DirtyBlockSize
	dh := (buf.H + DirtyBlockSize - 1) / DirtyBlockSize
	if !buf.DirtyTracked || buf.DirtyW != dw || buf.DirtyH != dh || len(buf.DirtyBlocks) != dw*dh {
		buf.DirtyW = dw
		buf.DirtyH = dh
		buf.DirtyBlocks = make([]bool, dw*dh)
		buf.DirtyTracked = true
	}
	buf.DirtyFull = true
}

// MarkFullDirty marks the entire buffer dirty for the next incremental publish.
func (buf *FrameBuffer) MarkFullDirty() {
	if buf == nil || !buf.DirtyTracked {
		return
	}
	buf.DirtyFull = true
}

// MarkDirtyPixel marks the dirty block containing subpixel (x, y).
func (buf *FrameBuffer) MarkDirtyPixel(x, y int) {
	if buf == nil || !buf.DirtyTracked || buf.DirtyFull {
		return
	}
	if x < 0 || x >= buf.W || y < 0 || y >= buf.H {
		return
	}
	bx := x / DirtyBlockSize
	by := y / DirtyBlockSize
	buf.DirtyBlocks[by*buf.DirtyW+bx] = true
}

// MarkDirtyRect marks all dirty blocks overlapping [x0, x1) x [y0, y1).
func (buf *FrameBuffer) MarkDirtyRect(x0, y0, x1, y1 int) {
	if buf == nil || !buf.DirtyTracked || buf.DirtyFull {
		return
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > buf.W {
		x1 = buf.W
	}
	if y1 > buf.H {
		y1 = buf.H
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	bx0 := x0 / DirtyBlockSize
	bx1 := (x1 - 1) / DirtyBlockSize
	by0 := y0 / DirtyBlockSize
	by1 := (y1 - 1) / DirtyBlockSize
	for by := by0; by <= by1; by++ {
		row := by * buf.DirtyW
		for bx := bx0; bx <= bx1; bx++ {
			buf.DirtyBlocks[row+bx] = true
		}
	}
}

// ClearDirty resets the dirty-block mask after a successful publish.
func (buf *FrameBuffer) ClearDirty() {
	if buf == nil || !buf.DirtyTracked {
		return
	}
	buf.DirtyFull = false
	clear(buf.DirtyBlocks)
}

// HasDirty reports whether buf has any unconsumed dirty blocks (or DirtyFull).
func (buf *FrameBuffer) HasDirty() bool {
	if buf == nil || !buf.DirtyTracked {
		return false
	}
	if buf.DirtyFull {
		return true
	}
	return slices.Contains(buf.DirtyBlocks, true)
}

// IsComplete reports whether every subpixel in buf has state PixelExact.
func (buf *FrameBuffer) IsComplete() bool {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return false
	}
	for _, st := range buf.States {
		if st != PixelExact {
			return false
		}
	}
	return true
}

// HasAllCornersExact reports whether all 4 corners of subpixel (x, y) are PixelExact.
func (buf *FrameBuffer) HasAllCornersExact(x, y int) bool {
	if buf == nil || len(buf.CornerStates) == 0 {
		return false
	}
	cw := buf.W + 1
	r0 := y*cw + x
	r1 := r0 + cw
	return buf.CornerStates[r0] == PixelExact &&
		buf.CornerStates[r0+1] == PixelExact &&
		buf.CornerStates[r1] == PixelExact &&
		buf.CornerStates[r1+1] == PixelExact
}

// PixelCorners returns the 4 corner (TL, TR, BL, BR) smooth values and distance
// estimates for subpixel (x, y). Caller must ensure SS arrays are allocated.
func (buf *FrameBuffer) PixelCorners(x, y int) ([4]float32, [4]float32) {
	cw := buf.W + 1
	r0 := y*cw + x
	r1 := r0 + cw
	return [4]float32{
			buf.CornerVals[r0], buf.CornerVals[r0+1],
			buf.CornerVals[r1], buf.CornerVals[r1+1],
		}, [4]float32{
			buf.CornerDists[r0], buf.CornerDists[r0+1],
			buf.CornerDists[r1], buf.CornerDists[r1+1],
		}
}

// ReprojectFrom populates dst from src by mapping each destination subpixel's complex
// coordinate back into src.
//   - If a destination subpixel maps to an exact same-scale pixel in src (e.g. pure pan
//     by integer subpixels), its exact state is preserved and it will not be recalculated.
//   - If it maps inside src at a different scale or fractional offset (e.g. zoom or resize),
//     the nearest pixel value is copied as PixelApprox so it can be displayed immediately
//     until higher-resolution calculation replaces it.
//   - Pixels outside src remain PixelEmpty.
//
// Returns the number of pixels populated (exact or approximate).
func (dst *FrameBuffer) ReprojectFrom(src *FrameBuffer) int {
	if dst == nil || src == nil || dst.W <= 0 || dst.H <= 0 || src.W <= 0 || src.H <= 0 {
		return 0
	}
	srcW := src.VP.Width()
	srcH := src.VP.Height()
	dstW := dst.VP.Width()
	dstH := dst.VP.Height()
	if srcW == 0 || srcH == 0 || dstW == 0 || dstH == 0 {
		return 0
	}

	// Check whether subpixel step sizes and angles match (potential exact pan reuse).
	srcDx := srcW / float64(src.W)
	srcDy := srcH / float64(src.H)
	dstDx := dstW / float64(dst.W)
	dstDy := dstH / float64(dst.H)
	sameAngle := src.VP.Angle == dst.VP.Angle || math.Abs(NormalizeAngleSigned(dst.VP.Angle-src.VP.Angle)) < reprojectAngTol
	sameScale := sameAngle && math.Abs(dstDx/srcDx-1.0) < reprojectScaleTol && math.Abs(dstDy/srcDy-1.0) < reprojectScaleTol
	// Distances are stored in pixels, so rescale them when the pixel size changes.
	distScale := float32(srcDy / dstDy)

	dcx := DDSub(dst.VP.CX, src.VP.CX).Float64()
	dcy := DDSub(dst.VP.CY, src.VP.CY).Float64()
	if !sameAngle {
		return dst.reprojectRotatedFrom(src, dcx, dcy, distScale)
	}
	dcxLocal, dcyLocal := src.VP.ComplexToLocalOffset(dcx, dcy)

	// Precompute horizontal mapping in double-double precision so deep zooms reproject accurately.
	srcXIdx := make([]int, dst.W)
	srcXExact := make([]bool, dst.W)
	for x := range dst.W {
		fx := (dcxLocal+((float64(x)+0.5)/float64(dst.W)-0.5)*dstW)/srcW*float64(src.W) + float64(src.W)/2.0 - 0.5
		ix := int(math.Round(fx))
		if ix >= 0 && ix < src.W {
			srcXIdx[x] = ix
			srcXExact[x] = sameScale && math.Abs(fx-float64(ix)) < reprojectPixelTol
		} else {
			srcXIdx[x] = -1
		}
	}

	srcYIdx := make([]int, dst.H)
	srcYExact := make([]bool, dst.H)
	populated := 0
	for y := range dst.H {
		fy := (dcyLocal+((float64(y)+0.5)/float64(dst.H)-0.5)*dstH)/srcH*float64(src.H) + float64(src.H)/2.0 - 0.5
		iy := int(math.Round(fy))
		if iy < 0 || iy >= src.H {
			srcYIdx[y] = -1
			continue
		}
		srcYIdx[y] = iy
		yExact := sameScale && math.Abs(fy-float64(iy)) < reprojectPixelTol
		srcYExact[y] = yExact
		dstRow := y * dst.W
		srcRow := iy * src.W

		for x := range dst.W {
			ix := srcXIdx[x]
			if ix < 0 {
				continue
			}
			srcState := src.States[srcRow+ix]
			if srcState == PixelEmpty {
				continue
			}
			dstIdx := dstRow + x
			val := src.Vals[srcRow+ix]
			// Preserve PixelExact on 1:1 pan reuse. When MaxIter increases, already-escaped
			// pixels (val >= 0) and proven interior pixels (SmoothConverged) remain exact;
			// only SmoothUnresolved needs re-evaluation. Never downgrade an existing
			// PixelExact pixel (e.g. during multi-source cache reprojection).
			iterCompatible := dst.MaxIter == src.MaxIter || (dst.MaxIter > src.MaxIter && val != SmoothUnresolved)
			isExact := srcState == PixelExact && yExact && srcXExact[x] && iterCompatible
			if dst.States[dstIdx] == PixelExact && !isExact {
				continue
			}
			// Never let an under-iterated unresolved pixel clobber an already-
			// resolved approximate pixel from a higher-MaxIter source.
			if dst.States[dstIdx] == PixelApprox && dst.Vals[dstIdx] != SmoothUnresolved &&
				val == SmoothUnresolved && src.MaxIter < dst.MaxIter {
				continue
			}
			dst.Vals[dstIdx] = val
			dst.Dists[dstIdx] = min(src.Dists[srcRow+ix]*distScale, MaxDistPx)
			if isExact {
				dst.States[dstIdx] = PixelExact
			} else {
				dst.States[dstIdx] = PixelApprox
			}
			populated++
		}
	}

	// On exact 1:1 pans (and MaxIter increases), preserve Quincunx corner samples
	// and HasSS flags. Resolved corners (escaped or proven-converged) remain exact
	// even when MaxIter increases; only SmoothUnresolved corners are dropped.
	if sameScale && dst.MaxIter >= src.MaxIter && len(src.CornerStates) == src.CornerCount() {
		srcCW, dstCW := src.W+1, dst.W+1
		srcCXIdx := make([]int, dstCW)
		for cx := range dstCW {
			fcx := (dcxLocal+(float64(cx)/float64(dst.W)-0.5)*dstW)/srcW*float64(src.W) + float64(src.W)/2.0
			icx := int(math.Round(fcx))
			if icx >= 0 && icx < srcCW && math.Abs(fcx-float64(icx)) < reprojectPixelTol {
				srcCXIdx[cx] = icx
			} else {
				srcCXIdx[cx] = -1
			}
		}
		for cy := range dst.H + 1 {
			fcy := (dcyLocal+(float64(cy)/float64(dst.H)-0.5)*dstH)/srcH*float64(src.H) + float64(src.H)/2.0
			icy := int(math.Round(fcy))
			if icy < 0 || icy >= src.H+1 || math.Abs(fcy-float64(icy)) >= reprojectPixelTol {
				continue
			}
			dstCRow := cy * dstCW
			srcCRow := icy * srcCW
			for cx := range dstCW {
				icx := srcCXIdx[cx]
				if icx < 0 {
					continue
				}
				srcCIdx := srcCRow + icx
				if src.CornerStates[srcCIdx] != PixelExact {
					continue
				}
				cval := src.CornerVals[srcCIdx]
				if dst.MaxIter > src.MaxIter && cval == SmoothUnresolved {
					continue
				}
				dstCIdx := dstCRow + cx
				if len(dst.CornerStates) > 0 && dst.CornerStates[dstCIdx] == PixelExact {
					continue
				}
				dst.EnsureSS()
				dst.CornerVals[dstCIdx] = cval
				dst.CornerDists[dstCIdx] = min(src.CornerDists[srcCIdx]*distScale, MaxDistPx)
				dst.CornerStates[dstCIdx] = PixelExact
			}
		}
		if len(dst.HasSS) > 0 && len(src.HasSS) == src.W*src.H {
			for y := range dst.H {
				if !srcYExact[y] {
					continue
				}
				iy := srcYIdx[y]
				dstRow := y * dst.W
				srcRow := iy * src.W
				for x := range dst.W {
					if !srcXExact[x] {
						continue
					}
					ix := srcXIdx[x]
					dstIdx := dstRow + x
					if dst.States[dstIdx] == PixelExact && !dst.HasSS[dstIdx] && src.HasSS[srcRow+ix] && dst.HasAllCornersExact(x, y) {
						dst.HasSS[dstIdx] = true
					}
				}
			}
		}
	}
	return populated
}

// reprojectRotatedFrom fills dst from src using nearest-neighbor inverse affine
// mapping when src and dst have different rotation angles. All populated pixels
// are marked PixelApprox so exact refinement replaces them once settled.
func (dst *FrameBuffer) reprojectRotatedFrom(src *FrameBuffer, dcx, dcy float64, distScale float32) int {
	srcW, srcH := src.VP.Width(), src.VP.Height()
	dstW, dstH := dst.VP.Width(), dst.VP.Height()
	dcxLocal, dcyLocal := src.VP.ComplexToLocalOffset(dcx, dcy)

	// Map dst local basis vectors into src local coordinates:
	// R(-src.Angle) * R(dst.Angle) = R(dst.Angle - src.Angle).
	rel := dst.VP.Angle - src.VP.Angle
	sinR, cosR := math.Sincos(rel)
	invSrcX := float64(src.W) / srcW
	invSrcY := float64(src.H) / srcH
	halfSrcW := float64(src.W)*0.5 - 0.5
	halfSrcH := float64(src.H)*0.5 - 0.5

	dux := dstW / float64(dst.W)
	duy := dstH / float64(dst.H)
	// Per-step increments in src subpixel coordinates when dst x or y increments by 1.
	stepXX := (dux * cosR) * invSrcX
	stepXY := (-dux * sinR) * invSrcY
	stepYX := (duy * sinR) * invSrcX
	stepYY := (duy * cosR) * invSrcY

	u0 := -0.5*dstW + 0.5*dux
	v0 := -0.5*dstH + 0.5*duy
	rowStartX := (dcxLocal+u0*cosR+v0*sinR)*invSrcX + halfSrcW
	rowStartY := (dcyLocal-u0*sinR+v0*cosR)*invSrcY + halfSrcH

	populated := 0
	for y := range dst.H {
		fx := rowStartX + float64(y)*stepYX
		fy := rowStartY + float64(y)*stepYY
		dstRow := y * dst.W
		for x := range dst.W {
			ix := int(math.Round(fx))
			iy := int(math.Round(fy))
			fx += stepXX
			fy += stepXY
			if ix < 0 || ix >= src.W || iy < 0 || iy >= src.H {
				continue
			}
			srcIdx := iy*src.W + ix
			if src.States[srcIdx] == PixelEmpty {
				continue
			}
			dstIdx := dstRow + x
			if dst.States[dstIdx] == PixelExact {
				continue
			}
			val := src.Vals[srcIdx]
			if dst.States[dstIdx] == PixelApprox && dst.Vals[dstIdx] != SmoothUnresolved &&
				val == SmoothUnresolved && src.MaxIter < dst.MaxIter {
				continue
			}
			dst.Vals[dstIdx] = val
			dst.Dists[dstIdx] = min(src.Dists[srcIdx]*distScale, MaxDistPx)
			dst.States[dstIdx] = PixelApprox
			populated++
		}
	}
	return populated
}

// FillApproxFrom upscales a coarser same-viewport buffer src into dst, filling
// only pixels that are not already PixelExact. Existing exact pixels (e.g. from
// pan reuse or already-escaped pixels after an iteration boost) are preserved.
func (dst *FrameBuffer) FillApproxFrom(src *FrameBuffer) int {
	return dst.fillApproxFrom(src, false)
}

// FillEmptyApproxFrom upscales a coarser same-viewport buffer src into dst,
// filling only PixelEmpty pixels so existing exact and reprojected approximate
// pixels are preserved.
func (dst *FrameBuffer) FillEmptyApproxFrom(src *FrameBuffer) int {
	return dst.fillApproxFrom(src, true)
}

func (dst *FrameBuffer) fillApproxFrom(src *FrameBuffer, emptyOnly bool) int {
	if dst == nil || src == nil || dst.W <= 0 || dst.H <= 0 || src.W <= 0 || src.H <= 0 {
		return 0
	}
	distScale := float32(dst.H) / float32(src.H)
	srcX := make([]int, dst.W)
	for x := range dst.W {
		srcX[x] = min((x*src.W)/dst.W, src.W-1)
	}
	populated := 0
	for y := range dst.H {
		iy := min((y*src.H)/dst.H, src.H-1)
		dstRow := y * dst.W
		srcRow := iy * src.W
		for x := range dst.W {
			dstIdx := dstRow + x
			if emptyOnly {
				if dst.States[dstIdx] != PixelEmpty {
					continue
				}
			} else if dst.States[dstIdx] == PixelExact {
				continue
			}
			srcIdx := srcRow + srcX[x]
			if src.States[srcIdx] == PixelEmpty {
				continue
			}
			dst.Vals[dstIdx] = src.Vals[srcIdx]
			dst.Dists[dstIdx] = min(src.Dists[srcIdx]*distScale, MaxDistPx)
			dst.States[dstIdx] = PixelApprox
			populated++
		}
	}
	return populated
}
