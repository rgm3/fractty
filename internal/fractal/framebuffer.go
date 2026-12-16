// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import "math"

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
// escape counts lie in [0, MaxMaxIter] (~12000) where float32's 24-bit
// significand resolves sub-0.001 iteration differences—far finer than 8-bit RGB
// palette steps—while halving memory bandwidth and cache footprint.
type FrameBuffer struct {
	W, H    int
	VP      Viewport
	MaxIter int
	Vals    []float32    // < 0 means converged (in set); >= 0 is smooth continuous escape count
	States  []PixelState // PixelEmpty, PixelApprox, or PixelExact
	SSVals  [][4]float32 // 2x2 supersampled smooth values for anti-aliased edge pixels
	HasSS   []bool       // true when SSVals[i] has been computed for this viewport
	SSDone  bool         // true when the edge supersampling pass has completed
}

// NewFrameBuffer allocates a FrameBuffer sized (w x h) using the adaptive iteration limit for vp.
func NewFrameBuffer(w, h int, vp Viewport) *FrameBuffer {
	return NewFrameBufferWithIter(w, h, vp, EffectiveMaxIter(vp, 0))
}

// NewFrameBufferWithIter allocates a FrameBuffer sized (w x h) with an explicit iteration limit.
func NewFrameBufferWithIter(w, h int, vp Viewport, limit int) *FrameBuffer {
	limit = max(limit, MinMaxIter)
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
		States:  make([]PixelState, n),
		SSVals:  make([][4]float32, n),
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
	sameScale := math.Abs(dstDx/srcDx-1.0) < 1e-6 && math.Abs(dstDy/srcDy-1.0) < 1e-6

	// Precompute horizontal mapping in double-double precision so deep zooms reproject accurately.
	srcXIdx := make([]int, dst.W)
	srcXExact := make([]bool, dst.W)
	for x := range dst.W {
		reDD := dst.VP.SubpixelXToRealDD(x, dst.W)
		fx := DDSub(reDD, src.VP.CX).Float64()/srcW*float64(src.W) + float64(src.W)/2.0 - 0.5
		ix := int(math.Round(fx))
		if ix >= 0 && ix < src.W {
			srcXIdx[x] = ix
			srcXExact[x] = sameScale && math.Abs(fx-float64(ix)) < 1e-4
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
		yExact := sameScale && math.Abs(fy-float64(iy)) < 1e-4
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
			// Preserve PixelExact on 1:1 pan reuse. If MaxIter increased, already-escaped
			// pixels (val >= 0) stay exact while converged pixels (< 0) are re-evaluated.
			iterCompatible := dst.MaxIter == src.MaxIter || (dst.MaxIter > src.MaxIter && val >= 0)
			if srcState == PixelExact && yExact && srcXExact[x] && iterCompatible {
				dst.States[dstIdx] = PixelExact
				if dst.MaxIter == src.MaxIter && src.HasSS[srcRow+ix] {
					dst.SSVals[dstIdx] = src.SSVals[srcRow+ix]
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
