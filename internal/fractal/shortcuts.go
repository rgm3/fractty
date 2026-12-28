// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import "math"

// Mathematical and algorithmic shortcuts for Mandelbrot set evaluation.
//
// Points inside the Mandelbrot set are the most expensive to evaluate because
// they run all the way to the iteration limit without escaping. The helpers
// below eliminate most of that work in O(1) or early in the orbit:
//
//  1. Analytical cardioid and period-2 bulb membership tests skip the iteration
//     loop altogether for the two largest interior components of the set.
//  2. Brent's cycle detection terminates early when an orbit falls into a
//     periodic attracting cycle inside any smaller hyperbolic component.
//
// A third, spatial shortcut—Mariani-Silver rectangle subdivision—lives in
// render.go and exploits the simple connectedness of the Mandelbrot set to
// flood-fill regions whose perimeter is entirely convergent.

// inMainCardioidOrBulb reports whether c = ca + cb*i lies inside the main
// cardioid or the period-2 bulb of the Mandelbrot set in O(1) time.
//
// Derivation:
//   - Main cardioid: points c = μ/2 - μ²/4 with |μ| <= 1 satisfy the implicit
//     algebraic inequality q*(q + (ca - 1/4)) <= (1/4)*cb², where
//     q = (ca - 1/4)² + cb².
//   - Period-2 bulb: the circular disk of radius 1/4 centered at (-1, 0),
//     given by (ca + 1)² + cb² <= 1/16.
//
// Together these two components account for the vast majority of interior
// pixels at low-to-medium zoom levels, avoiding up to maxIter iterations per pixel.
func inMainCardioidOrBulb(ca, cb float64) bool {
	cb2 := cb * cb
	x := ca - 0.25
	q := x*x + cb2
	if q*(q+x) <= 0.25*cb2 {
		return true
	}
	x1 := ca + 1.0
	return x1*x1+cb2 <= 0.0625
}

// inMainCardioidOrBulbStrict is a conservative variant of inMainCardioidOrBulb
// intended for double-double deep-zoom evaluation.
//
// Because the check evaluates only the high float64 limbs (ca.Hi, cb.Hi), a
// deep-zoom point lying within ~1e-16 of the cardioid or period-2 boundary
// could round inside the boundary in float64 even though its full 106-bit
// coordinate escapes. Subtracting a 1e-11 safety margin guarantees zero false
// positives near the boundary while still skipping the deep interior in O(1).
func inMainCardioidOrBulbStrict(ca, cb float64) bool {
	const margin = 1e-11
	cb2 := cb * cb
	x := ca - 0.25
	q := x*x + cb2
	if q*(q+x) < 0.25*cb2-margin {
		return true
	}
	x1 := ca + 1.0
	return x1*x1+cb2 < 0.0625-margin
}

// brentCycleDetector implements Brent's power-of-two cycle detection for
// float64 orbits.
//
// Inside any hyperbolic component (bulb) of the Mandelbrot set, the orbit
// z_{n+1} = z_n² + c converges toward an attracting periodic cycle. By saving
// an orbit checkpoint every 2^k iterations (starting at 20) and comparing the
// current iterate against the checkpoint, periodic orbits are detected and
// terminated long before reaching maxIter—typically within a few dozen
// iterations—with negligible per-step overhead.
type brentCycleDetector struct {
	oldA, oldB float64
	period     int
	checkEvery int
}

const brentInitialPeriod = 20

func newBrentCycleDetector() brentCycleDetector {
	return brentCycleDetector{checkEvery: brentInitialPeriod}
}

// step checks whether (a, b) has returned within eps (epsilon, a small
// tolerance) of the saved checkpoint and periodically advances the checkpoint
// at doubling intervals.
func (d *brentCycleDetector) step(a, b float64) bool {
	const eps = 1e-12
	if math.Abs(a-d.oldA) < eps && math.Abs(b-d.oldB) < eps {
		return true
	}
	d.period++
	if d.period >= d.checkEvery {
		d.period = 0
		d.oldA, d.oldB = a, b
		d.checkEvery *= 2
	}
	return false
}

// brentCycleDetectorDD is the double-double counterpart of brentCycleDetector,
// using a tighter tolerance (1e-26) appropriate for ~106-bit precision so
// closely-spaced deep-zoom orbits are not prematurely classified as periodic.
type brentCycleDetectorDD struct {
	oldA, oldB DD
	period     int
	checkEvery int
}

func newBrentCycleDetectorDD() brentCycleDetectorDD {
	return brentCycleDetectorDD{checkEvery: brentInitialPeriod}
}

func (d *brentCycleDetectorDD) step(a, b DD) bool {
	const (
		eps = 1e-26
		// Inside EvalDEDD, |z| < BailoutSq + |c| < 260, so |Lo| <= 0.5*ulp(260)
		// < 3e-14; a 1e-12 Hi-limb filter safely skips DDSub unless the full
		// 106-bit coordinates could plausibly be within eps.
		hiEps = 1e-12
	)
	if math.Abs(a.Hi-d.oldA.Hi) < hiEps && math.Abs(b.Hi-d.oldB.Hi) < hiEps {
		da := DDSub(a, d.oldA)
		db := DDSub(b, d.oldB)
		if math.Abs(da.Hi) < eps && math.Abs(db.Hi) < eps {
			return true
		}
	}
	d.period++
	if d.period >= d.checkEvery {
		d.period = 0
		d.oldA, d.oldB = a, b
		d.checkEvery *= 2
	}
	return false
}
