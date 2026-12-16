// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

// Package fractal implements the Mandelbrot set mathematics, double-double
// precision arithmetic, viewport geometry, frame buffering, and parallel
// Mariani-Silver rendering engine.
package fractal

import "math"

const (
	DefaultMaxIter = 1000
	MinMaxIter     = 200
	MaxMaxIter     = 12000
	IterStep       = 500

	// BailoutSq is the squared escape radius (16² = 256). Using a larger bailout
	// than the minimum required 4 (|z| > 2) makes the continuous normalized
	// iteration count formula in SmoothEscape virtually free of banding seams.
	BailoutSq = 256.0

	// SmoothConverged is the sentinel stored in FrameBuffer.Vals for points that
	// did not escape within the iteration limit (points inside the set).
	SmoothConverged = float32(-1.0)
)

// EffectiveMaxIter computes an adaptive iteration cap that scales linearly with
// log10 zoom depth plus any user-applied bonus, clamped to [MinMaxIter, MaxMaxIter].
func EffectiveMaxIter(vp Viewport, iterBonus int) int {
	depth := 0.0
	span := math.Min(vp.SpanX, vp.SpanY)
	if span > 0 && span < 1.0 {
		depth = -math.Log10(span)
	}
	iters := min(max(DefaultMaxIter+int(depth*250.0)+iterBonus, MinMaxIter), MaxMaxIter)
	return iters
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

// Eval evaluates the smooth Mandelbrot escape value at c = ca + cb*i using
// float64 arithmetic with cardioid/bulb short-circuiting and Brent's cycle
// detection. Returns SmoothConverged (< 0) for points in the set.
func Eval(ca, cb float64, limit int) float32 {
	if inMainCardioidOrBulb(ca, cb) {
		return SmoothConverged
	}
	var a, b float64
	cycle := newBrentCycleDetector()
	for i := range limit {
		as, bs := a*a, b*b
		magSq := as + bs
		if magSq > BailoutSq {
			return SmoothEscape(i, magSq)
		}
		a, b = as-bs+ca, 2*a*b+cb
		if cycle.step(a, b) {
			return SmoothConverged
		}
	}
	return SmoothConverged
}

// EvalDD evaluates the smooth Mandelbrot escape value at c = ca + cb*i in
// double-double precision (~106 bits) with conservative cardioid/bulb
// short-circuiting and Brent's cycle detection. Returns SmoothConverged (< 0)
// for points in the set.
func EvalDD(ca, cb DD, limit int) float32 {
	if inMainCardioidOrBulbStrict(ca.Hi, cb.Hi) {
		return SmoothConverged
	}
	var a, b DD
	cycle := newBrentCycleDetectorDD()
	for i := range limit {
		as := DDSqr(a)
		bs := DDSqr(b)
		magSq := as.Hi + bs.Hi
		if magSq > BailoutSq {
			return SmoothEscape(i, magSq)
		}
		a, b = DDAdd(DDSub(as, bs), ca), DDAdd(DDMul2(DDMul(a, b)), cb)
		if cycle.step(a, b) {
			return SmoothConverged
		}
	}
	return SmoothConverged
}
