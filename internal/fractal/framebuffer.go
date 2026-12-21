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
// Vals and SSVals store smooth escape counts as float32 rather than float64:
// escape counts lie in [0, MaxMaxIter] (50000) where float32's 24-bit
// significand resolves ~0.004 iteration differences—far finer than 8-bit RGB
// palette steps—while halving memory bandwidth and cache footprint.
type FrameBuffer struct {
	W, H    int
	VP      Viewport
	MaxIter int
	Vals    []float32    // >= 0 is smooth escape count; SmoothConverged / SmoothUnresolved (< 0) are drawn as interior
	Dists   []float32    // escaped pixels: distance estimate to the set boundary, in pixels (see MaxDistPx)
	States  []PixelState // PixelEmpty, PixelApprox, or PixelExact
	SSVals  [][4]float32 // 2x2 supersampled smooth values for anti-aliased edge pixels
	SSDists [][4]float32 // distance estimates (pixels) for the SSVals samples
	HasSS   []bool       // true when SSVals[i] has been computed for this viewport
	SSDone  bool         // true when the edge supersampling pass has completed
}

const (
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

// NewFrameBufferWithIter allocates a FrameBuffer sized (w x h) with an explicit iteration limit.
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
		SSVals:  make([][4]float32, n),
		SSDists: make([][4]float32, n),
		HasSS:   make([]bool, n),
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

	// Check whether subpixel step sizes match (same zoom & density -> potential exact pan reuse).
	srcDx := srcW / float64(src.W)
	srcDy := srcH / float64(src.H)
	dstDx := dstW / float64(dst.W)
	dstDy := dstH / float64(dst.H)
	sameScale := math.Abs(dstDx/srcDx-1.0) < reprojectScaleTol && math.Abs(dstDy/srcDy-1.0) < reprojectScaleTol
	// Distances are stored in pixels, so rescale them when the pixel size changes.
	distScale := float32(srcDy / dstDy)

	// Precompute horizontal mapping in double-double precision so deep zooms reproject accurately.
	srcXIdx := make([]int, dst.W)
	srcXExact := make([]bool, dst.W)
	for x := range dst.W {
		reDD := dst.VP.SubpixelXToRealDD(x, dst.W)
		fx := DDSub(reDD, src.VP.CX).Float64()/srcW*float64(src.W) + float64(src.W)/2.0 - 0.5
		ix := int(math.Round(fx))
		if ix >= 0 && ix < src.W {
			srcXIdx[x] = ix
			srcXExact[x] = sameScale && math.Abs(fx-float64(ix)) < reprojectPixelTol
		} else {
			srcXIdx[x] = -1
		}
	}

	populated := 0
	for y := range dst.H {
		imDD := dst.VP.SubpixelYToImagDD(y, dst.H)
		fy := DDSub(imDD, src.VP.CY).Float64()/srcH*float64(src.H) + float64(src.H)/2.0 - 0.5
		iy := int(math.Round(fy))
		if iy < 0 || iy >= src.H {
			continue
		}
		yExact := sameScale && math.Abs(fy-float64(iy)) < reprojectPixelTol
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
			dst.Vals[dstIdx] = val
			dst.Dists[dstIdx] = min(src.Dists[srcRow+ix]*distScale, MaxDistPx)
			// Preserve PixelExact on 1:1 pan reuse. When MaxIter increases, already-escaped
			// pixels (val >= 0) and proven interior pixels (SmoothConverged) remain exact;
			// only SmoothUnresolved needs re-evaluation.
			iterCompatible := dst.MaxIter == src.MaxIter || (dst.MaxIter > src.MaxIter && val != SmoothUnresolved)
			if srcState == PixelExact && yExact && srcXExact[x] && iterCompatible {
				dst.States[dstIdx] = PixelExact
				if dst.MaxIter == src.MaxIter && src.HasSS[srcRow+ix] {
					dst.SSVals[dstIdx] = src.SSVals[srcRow+ix]
					dst.SSDists[dstIdx] = src.SSDists[srcRow+ix]
					dst.HasSS[dstIdx] = true
				}
			} else {
				dst.States[dstIdx] = PixelApprox
			}
			populated++
		}
	}
	return populated
}

// FillApproxFrom upscales a coarser same-viewport buffer src into dst, filling
// only pixels that are not already PixelExact. Existing exact pixels (e.g. from
// pan reuse or already-escaped pixels after an iteration boost) are preserved.
func (dst *FrameBuffer) FillApproxFrom(src *FrameBuffer) int {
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
			if dst.States[dstIdx] == PixelExact {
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
