// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

// Package fractal implements the Mandelbrot set mathematics, double-double
// precision arithmetic, viewport geometry, frame buffering, and parallel
// Mariani-Silver rendering engine.
package fractal

import "math"

const (
	// DefaultMaxIter is the iteration limit for the full default view on the
	// reference 80x24 terminal (see RefPixelSize). At that resolution fewer than
	// 0.1% of pixels escape after 500 iterations, so higher limits are wasted work.
	DefaultMaxIter = 500
	MinMaxIter     = 200
	MinManualIter  = 10
	MaxMaxIter     = 50000

	// Reference 80x24 terminal (48 half-block pixel rows) used to normalize
	// effective resolution in PixelDepth.
	refCols = 80
	refRows = 48

	// RefPixelSize is the complex-plane height of one half-block pixel in the
	// default view on the reference 80x24 terminal.
	RefPixelSize = (DefaultY1 - DefaultY0) / float64(refRows)

	// IterDoublingDecades is how many decades of magnification (relative to
	// RefPixelSize) double the base iteration limit: 500 at 1x, 1000 at 10^4,
	// 2000 at 10^8, 4000 at 10^12, 16000 at 10^20.
	IterDoublingDecades = 4.0

	// AutoIterNearLimitRatio and AutoIterNearLimitFrac govern auto-boosting:
	// if more than AutoIterNearLimitFrac of pixels escape above
	// AutoIterNearLimitRatio of the limit (the top quarter), the limit is too low.
	AutoIterNearLimitRatio = 0.75
	AutoIterNearLimitFrac  = 0.003

	// BailoutSq is the squared escape radius (16² = 256). Using a larger bailout
	// than the minimum required 4 (|z| > 2) makes the continuous normalized
	// iteration count formula in SmoothEscape virtually free of banding seams.
	BailoutSq = 256.0

	// SmoothConverged is the sentinel stored in FrameBuffer.Vals for points proven
	// to be inside the set (cardioid/bulb test, attracting cycle detected, or
	// enclosed by a convergent Mariani-Silver border).
	SmoothConverged = float32(-1.0)

	// SmoothUnresolved is the sentinel for points that neither escaped nor were
	// proven periodic before hitting the iteration limit. They are drawn as
	// interior, but a large share of them signals the limit may be too low.
	SmoothUnresolved = float32(-2.0)
)

// PixelDepth returns the effective magnification of a (w x h)-pixel rendering
// of vp in decades relative to RefPixelSize. It accounts for both zoom and
// resolution: a smaller font (more pixels) resolves finer detail, which sits
// closer to the set boundary and needs more iterations, exactly like zooming.
// Non-positive dimensions fall back to the 80x48-pixel reference resolution.
func PixelDepth(vp Viewport, w, h int) float64 {
	if w <= 0 || h <= 0 {
		w, h = refCols, refRows
	}
	pixel := vp.SpanY / float64(h)
	if px := vp.SpanX / float64(w); px > 0 && px < pixel {
		pixel = px
	}
	if !(pixel > 0) {
		return 0
	}
	return math.Log10(RefPixelSize / pixel)
}

// BaseMaxIter returns the automatic iteration limit for rendering vp into a
// (w x h)-pixel framebuffer (h counts half-block pixel rows, i.e. 2x terminal rows).
//
// Points that need many iterations to escape lie very close to the set
// boundary, and the closest point a pixel grid can sample is about one pixel
// away. Each nested level of detail (e.g. minibrot of period p) multiplies
// escape times, so the limit grows geometrically with magnification:
//
//	maxIter = DefaultMaxIter * 2^(PixelDepth / IterDoublingDecades)
//
// The result is rounded to a multiple of 10 and clamped to [MinMaxIter, MaxMaxIter].
func BaseMaxIter(vp Viewport, w, h int) int {
	depth := PixelDepth(vp, w, h)
	iters := float64(DefaultMaxIter) * math.Exp2(depth/IterDoublingDecades)
	return ClampMaxIter(int(math.Round(iters/10)) * 10)
}

// ClampMaxIter clamps an automatic iteration limit to [MinMaxIter, MaxMaxIter].
func ClampMaxIter(n int) int {
	return min(max(n, MinMaxIter), MaxMaxIter)
}

// ClampManualMaxIter clamps an explicit user-supplied iteration limit to
// [MinManualIter, MaxMaxIter], allowing low retro iteration counts such as 24.
func ClampManualMaxIter(n int) int {
	return min(max(n, MinManualIter), MaxMaxIter)
}

// IterStats summarizes how the pixels of a rendered frame terminated, used to
// decide whether the iteration limit was high enough.
type IterStats struct {
	Total      int // exact pixels examined
	Escaped    int // pixels with a finite escape value
	NearLimit  int // escaped pixels whose escape value exceeded 3/4 of the limit
	Unresolved int // pixels that hit the limit without escaping or being proven periodic
}

// NeedsMoreIterations reports whether a frame rendered with these stats was
// likely under-iterated:
//   - more than AutoIterNearLimitFrac of pixels escaped in the top quarter of the
//     iteration range (the escape-time distribution has a long tail cut off by the
//     limit), or
//   - nothing escaped at all yet some pixels were unresolved (e.g. a deep zoom
//     where every orbit needs more iterations than the limit allows, which would
//     otherwise render as a solid black screen).
func (st IterStats) NeedsMoreIterations() bool {
	if st.Total <= 0 {
		return false
	}
	if st.Escaped == 0 {
		return st.Unresolved > 0
	}
	threshold := max(float64(st.Total)*AutoIterNearLimitFrac, 1.0)
	return float64(st.NearLimit) > threshold
}

// SmoothEscape computes the continuous (renormalized) escape count from an
// integer escape iteration and final squared magnitude |z_n|² > BailoutSq:
//
//	ν = n + 1 - log2(log2(|z_n|))
//
// Because |z_n| grows approximately quadratically near escape (|z_{n+1}| ≈ |z_n|²),
// subtracting log2(log2(|z_n|)) cancels the discrete integer jump between adjacent
// escape bands, producing a smooth gradient suitable for continuous palette mapping.
func SmoothEscape(iter int, magSq float64) float32 {
	logZn := 0.5 * math.Log(magSq)
	nu := float64(iter) + 1.0 - math.Log2(logZn/math.Ln2)
	if nu < 0 {
		nu = 0
	}
	return float32(nu)
}

// DistanceEstimate returns the exterior distance estimate from an escaped
// orbit point z_n (given as |z_n|²) to the Mandelbrot set boundary, using the
// orbit derivative dz_n = d z_n / dc = (dzRe + dzIm·i):
//
//	d ≈ |z_n| · ln|z_n| / |dz_n|
//
// This is half of the classic upper bound b = 2|z|ln|z|/|dz|; by the Koebe
// 1/4 theorem the true distance lies in [b/4, b], so b/2 is the geometric
// midpoint. Returns +Inf if the derivative is zero.
func DistanceEstimate(magSq, dzRe, dzIm float64) float64 {
	dz := math.Hypot(dzRe, dzIm)
	if dz == 0 {
		return math.Inf(1)
	}
	if math.IsNaN(dz) || math.IsInf(dz, 1) {
		return 0
	}
	return math.Sqrt(magSq) * 0.5 * math.Log(magSq) / dz
}

// Eval evaluates the smooth Mandelbrot escape value at c = ca + cb*i. See EvalDE.
func Eval(ca, cb float64, limit int) float32 {
	v, _ := EvalDE(ca, cb, limit)
	return v
}

// EvalDE evaluates c = ca + cb*i using float64 arithmetic with cardioid/bulb
// short-circuiting and Brent's cycle detection. It returns the smooth escape
// value and, for escaping points, the distance estimate to the set boundary in
// complex-plane units (see DistanceEstimate).
//
// Non-escaping points return SmoothConverged when proven to be in the set or
// SmoothUnresolved when the iteration limit is reached first (both < 0), with
// a distance of 0.
//
// Alongside z_{n+1} = z_n² + c it tracks the derivative with respect to c,
// dz_{n+1} = 2·z_n·dz_n + 1, which costs one extra complex multiply-add per
// iteration.
func EvalDE(ca, cb float64, limit int) (float32, float64) {
	if inMainCardioidOrBulb(ca, cb) {
		return SmoothConverged, 0
	}
	var a, b, da, db float64
	cycle := newBrentCycleDetector()
	for i := range limit {
		as, bs := a*a, b*b
		magSq := as + bs
		if magSq > BailoutSq {
			return SmoothEscape(i, magSq), DistanceEstimate(magSq, da, db)
		}
		da, db = 2*(a*da-b*db)+1, 2*(a*db+b*da)
		a, b = as-bs+ca, 2*a*b+cb
		if cycle.step(a, b) {
			return SmoothConverged, 0
		}
	}
	return SmoothUnresolved, 0
}

// EvalDD evaluates the smooth Mandelbrot escape value at c = ca + cb*i in
// double-double precision. See EvalDEDD.
func EvalDD(ca, cb DD, limit int) float32 {
	v, _ := EvalDEDD(ca, cb, limit)
	return v
}

// EvalDEDD is the double-double (~106-bit) counterpart of EvalDE for deep
// zooms, with conservative cardioid/bulb short-circuiting. The orbit itself
// needs double-double precision, but the derivative only feeds a magnitude
// estimate, so it is tracked in float64 from the high limbs of z.
func EvalDEDD(ca, cb DD, limit int) (float32, float64) {
	if inMainCardioidOrBulbStrict(ca.Hi, cb.Hi) {
		return SmoothConverged, 0
	}
	var a, b DD
	var da, db float64
	cycle := newBrentCycleDetectorDD()
	for i := range limit {
		as := DDSqr(a)
		bs := DDSqr(b)
		magSq := as.Hi + bs.Hi
		if magSq > BailoutSq {
			return SmoothEscape(i, magSq), DistanceEstimate(magSq, da, db)
		}
		da, db = 2*(a.Hi*da-b.Hi*db)+1, 2*(a.Hi*db+b.Hi*da)
		a, b = ddAddFast(ddSubFast(as, bs), ca), ddAddFast(DDMul2(DDMul(a, b)), cb)
		if cycle.step(a, b) {
			return SmoothConverged, 0
		}
	}
	return SmoothUnresolved, 0
}
