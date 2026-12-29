// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import "math"

// Perturbation theory speeds up deep Mandelbrot zooms by computing a single
// high-precision reference orbit once per frame (at the viewport center c0) and
// tracking every nearby pixel as a small offset from that reference using fast
// standard float64 math, rather than running slow double-double arithmetic from
// scratch on every pixel.
//
// If Z_n is the reference orbit for c0 and z_n = Z_n + δ_n is a nearby pixel's
// orbit for c = c0 + Δc, then:
//
//	z_{n+1} = (Z_n + δ_n)² + (c0 + Δc)
//	        = (Z_n² + c0) + 2·Z_n·δ_n + δ_n² + Δc
//	        = Z_{n+1}     + 2·Z_n·δ_n + δ_n² + Δc
//
// Subtracting the reference orbit cancels the huge Z_n² term analytically, so
// only the tiny delta survives:
//
//	δ_{n+1} = 2·Z_n·δ_n + δ_n² + Δc
//
// Because we never subtract two large, nearly equal numbers, float64 keeps full
// precision for δ even when neighboring pixels differ by only 1e-28. With W*H
// pixels, N iterations, and double-double costing K× more than float64, total
// work drops from O(K·N·W·H) to O(K·N + N·W·H).
//
// When a pixel's dynamics diverge from the reference (especially near zero),
// classic perturbation renderers detect "glitches" after the fact using
// Pauldelbrot's heuristic (|Z_n + δ_n| << |Z_n|) and recompute those pixels with
// extra reference orbits. Instead, we use Zhuoran's rebasing: whenever the
// reconstructed iterate z is closer to zero than δ is (|z| < |δ|), or the
// reference orbit runs out, we reset δ = z and restart at Z_0 = 0. That needs
// no arbitrary glitch threshold and only one reference orbit per frame.

// refPoint stores one iterate Z_n of the double-double reference orbit, rounded
// to float64 for fast perturbation evaluation.
type refPoint struct {
	re, im float64
}

// orbitState captures the perturbation loop state of a SmoothUnresolved pixel
// so subsequent auto-iteration boosts can resume from the last iteration
// instead of restarting from 0. Only valid with the refOrbit that produced it.
type orbitState struct {
	dr, di       float64
	da, db       float64
	oldDr, oldDi float64
	refIter      int32
	oldRef       int32
	period       int32
	checkEvery   int32
	iter         int32
}

type indexedOrbitState struct {
	idx int
	st  orbitState
}

// refOrbit holds a single Mandelbrot reference orbit computed in double-double
// precision at (cx, cy), offset by (offX, offY) from the viewport center.
// Once constructed/extended, workers read it concurrently with zero allocations
// and no synchronization.
type refOrbit struct {
	cx, cy       DD
	offX, offY   float64 // offset of (cx, cy) from viewport center in complex-plane units
	pts          []refPoint
	maxRef       int // index of the last valid iterate in pts (len(pts) - 1)
	limit        int
	lastA, lastB DD   // next iterate Z_{len(pts)} for lazy extension on MaxIter boosts
	escaped      bool // true if the reference orbit exceeded BailoutSq
	probed       bool // true if off-center candidates were already probed for this viewport
}

// cancelCheckMask controls how often long perturbation loops poll isCancelled
// (every 4096 iterations), keeping cancellation latency sub-millisecond with
// negligible branch overhead.
const cancelCheckMask = 4095

// newRefOrbit computes the Mandelbrot orbit of c0 = (cx, cy) in double-double
// precision up to limit iterations, stopping early if the orbit escapes past
// BailoutSq.
func newRefOrbit(cx, cy DD, limit int) *refOrbit {
	r, _ := newRefOrbitCancel(cx, cy, limit, nil)
	return r
}

func newRefOrbitCancel(cx, cy DD, limit int, isCancelled func() bool) (*refOrbit, bool) {
	r := &refOrbit{cx: cx, cy: cy}
	if !r.extendCancel(limit, isCancelled) {
		return nil, false
	}
	return r, true
}

// extend advances the reference orbit up to limit iterations, resuming from
// (lastA, lastB) so auto-iteration boosts do not recompute the prefix.
func (r *refOrbit) extend(limit int) {
	r.extendCancel(limit, nil)
}

func (r *refOrbit) extendCancel(limit int, isCancelled func() bool) bool {
	if limit <= 0 {
		if len(r.pts) == 0 {
			r.pts = []refPoint{{}}
			r.maxRef = 0
		}
		if limit > r.limit {
			r.limit = limit
		}
		return true
	}
	if limit <= r.limit || r.escaped {
		if limit > r.limit {
			r.limit = limit
		}
		return true
	}
	if isCancelled != nil && isCancelled() {
		return false
	}
	if r.pts == nil {
		r.pts = make([]refPoint, 0, min(limit, 1024))
	}
	a, b := r.lastA, r.lastB
	for len(r.pts) < limit {
		if isCancelled != nil && len(r.pts)&cancelCheckMask == 0 && len(r.pts) > 0 && isCancelled() {
			r.lastA, r.lastB = a, b
			r.maxRef = len(r.pts) - 1
			if len(r.pts) > r.limit {
				r.limit = len(r.pts)
			}
			return false
		}
		as := DDSqr(a)
		bs := DDSqr(b)
		magSq := as.Hi + bs.Hi
		if magSq > BailoutSq {
			r.escaped = true
			break
		}
		r.pts = append(r.pts, refPoint{re: a.Hi, im: b.Hi})
		a, b = ddAddFast(ddSubFast(as, bs), r.cx), ddAddFast(DDMul2(DDMul(a, b)), r.cy)
	}
	r.lastA, r.lastB = a, b
	if len(r.pts) == 0 {
		r.pts = append(r.pts, refPoint{})
	}
	r.maxRef = len(r.pts) - 1
	r.limit = limit
	return true
}

// refProbeOffsets are normalized viewport offsets (relative to center) tested
// when the center escapes early or lies inside the main cardioid/period-2 bulb.
var refProbeOffsets = [8][2]float64{
	{-0.25, 0}, {0.25, 0}, {0, -0.25}, {0, 0.25},
	{-0.3, -0.3}, {0.3, -0.3}, {-0.3, 0.3}, {0.3, 0.3},
}

// selectRefOrbitCancel chooses a reference orbit for vp up to limit iterations,
// aborting early if isCancelled returns true. Normally it uses the viewport
// center. If the center is inside the main cardioid/period-2 bulb (and not the
// whole viewport) or escapes early, it probes a small ring of off-center
// candidates and keeps the longest orbit so pixels do not rebase repeatedly
// against a short reference.
func selectRefOrbitCancel(vp Viewport, limit int, isCancelled func() bool) (*refOrbit, bool) {
	if limit <= 0 {
		return nil, true
	}
	if isCancelled != nil && isCancelled() {
		return nil, false
	}
	centerInCardioid := inMainCardioidOrBulbStrict(vp.CX.Hi, vp.CY.Hi)
	if centerInCardioid {
		// If all four corners are also inside the cardioid/bulb, every pixel
		// resolves in O(1) via EvalDEDD's analytical check—no reference needed.
		allIn := true
		for _, c := range [4][2]float64{{-0.5, -0.5}, {0.5, -0.5}, {-0.5, 0.5}, {0.5, 0.5}} {
			ox, oy := vp.LocalToComplexOffset(c[0]*vp.SpanX, c[1]*vp.SpanY)
			if !inMainCardioidOrBulbStrict(vp.CX.Hi+ox, vp.CY.Hi+oy) {
				allIn = false
				break
			}
		}
		if allIn {
			return nil, true
		}
	}

	var best *refOrbit
	if !centerInCardioid {
		var ok bool
		best, ok = newRefOrbitCancel(vp.CX, vp.CY, limit, isCancelled)
		if !ok {
			return nil, false
		}
		if !best.escaped || best.maxRef >= limit/4 {
			return best, true
		}
	}

	// Center either escaped early or sat inside the cardioid/bulb near its
	// boundary: probe off-center candidates for a longer-lived reference orbit.
	goodEnough := limit / 2
	for _, off := range refProbeOffsets {
		if isCancelled != nil && isCancelled() {
			return nil, false
		}
		ox, oy := vp.LocalToComplexOffset(off[0]*vp.SpanX, off[1]*vp.SpanY)
		if inMainCardioidOrBulbStrict(vp.CX.Hi+ox, vp.CY.Hi+oy) {
			continue
		}
		cand, ok := newRefOrbitCancel(DDAddFloat(vp.CX, ox), DDAddFloat(vp.CY, oy), limit, isCancelled)
		if !ok {
			return nil, false
		}
		cand.offX = ox
		cand.offY = oy
		if best == nil || cand.maxRef > best.maxRef {
			best = cand
			if !best.escaped || best.maxRef >= goodEnough {
				break
			}
		}
	}
	if best == nil || best.maxRef == 0 {
		return nil, true
	}
	best.probed = true
	return best, true
}

// eval evaluates a pixel at offset (dca, dcb) from the reference center c0 by
// tracking only its small delta δ from the precomputed reference orbit in
// float64, down to MinViewportSpan (1e-28). It returns the smooth escape value
// and exterior distance estimate, matching EvalDEDD's contract.
func (r *refOrbit) eval(dca, dcb float64, limit int) (float32, float64) {
	v, dist, _ := r.evalCancel(dca, dcb, limit, nil)
	return v, dist
}

func (r *refOrbit) evalCancel(dca, dcb float64, limit int, isCancelled func() bool) (float32, float64, bool) {
	v, dist, _, ok := r.evalResume(dca, dcb, limit, nil, isCancelled)
	return v, dist, ok
}

// evalResume evaluates or resumes a perturbation orbit at (dca, dcb) up to
// limit iterations. If resume is non-nil with resume.iter < limit, iteration
// picks up directly from the saved state. On reaching limit without escaping
// or proving periodicity, the returned *orbitState allows future boosts to
// continue from limit.
func (r *refOrbit) evalResume(dca, dcb float64, limit int, resume *orbitState, isCancelled func() bool) (float32, float64, *orbitState, bool) {
	// If the reference escaped immediately (pts only holds Z_0 = 0), fall back
	// to direct double-double evaluation for this pixel.
	if r.maxRef == 0 {
		v, dist := EvalDEDD(DDAddFloat(r.cx, dca), DDAddFloat(r.cy, dcb), limit)
		return v, dist, nil, true
	}
	if inMainCardioidOrBulbStrict(r.cx.Hi+dca, r.cy.Hi+dcb) {
		return SmoothConverged, 0, nil, true
	}

	pts := r.pts
	maxRef := r.maxRef

	var dr, di float64 // perturbation delta δ = z - Z_{refIter}
	var da, db float64 // orbit derivative dz/dc for distance estimation
	var oldDr, oldDi float64
	refIter := 0
	oldRef := -1
	period := 0
	checkEvery := brentInitialPeriod
	startIter := 0

	if resume != nil && int(resume.iter) < limit && int(resume.refIter) <= maxRef {
		dr, di = resume.dr, resume.di
		da, db = resume.da, resume.db
		oldDr, oldDi = resume.oldDr, resume.oldDi
		refIter = int(resume.refIter)
		oldRef = int(resume.oldRef)
		period = int(resume.period)
		checkEvery = max(int(resume.checkEvery), brentInitialPeriod)
		startIter = int(resume.iter)
	}

	// Brent's cycle detection adapted for perturbation. Checking the full z = Z + δ
	// in float64 would lose δ's precision when |δ| is tiny (e.g. 1e-20), falsely
	// marking slowly escaping boundary points as periodic. Requiring the same
	// refIter cancels Z identically (z_i - z_old = δ_i - δ_old), and scaling the
	// tolerance by |Δc| keeps distinct deep-zoom orbits from colliding.
	deltaMag := math.Hypot(dca, dcb)
	checkCycle := deltaMag > 0
	cycleTol := 1e-12 * deltaMag

	for i := startIter; i < limit; i++ {
		if isCancelled != nil && i&cancelCheckMask == 0 && i > startIter && isCancelled() {
			return 0, 0, nil, false
		}
		// Reconstruct the pixel's true iterate z = Z_{refIter} + δ to test
		// escape and drive the distance-estimate derivative.
		rp := pts[refIter]
		zr, zi := rp.re, rp.im
		fr := zr + dr
		fi := zi + di
		magSq := fr*fr + fi*fi
		if magSq > BailoutSq {
			return SmoothEscape(i, magSq), DistanceEstimate(magSq, da, db), nil, true
		}

		if checkCycle {
			if refIter == oldRef &&
				math.Abs(dr-oldDr) < cycleTol && math.Abs(di-oldDi) < cycleTol {
				return SmoothConverged, 0, nil, true
			}
			period++
			if period >= checkEvery {
				period = 0
				oldRef = refIter
				oldDr, oldDi = dr, di
				checkEvery *= 2
			}
		}

		// Zhuoran rebasing: if the full iterate is closer to zero than δ is
		// (or the reference orbit has ended), restart from Z_0 = 0 with δ = z.
		// This prevents perturbation glitches with no magic threshold and only
		// one reference orbit.
		if magSq < dr*dr+di*di || refIter == maxRef {
			dr, di = fr, fi
			zr, zi = 0, 0
			refIter = 0
		}

		da, db = 2*(fr*da-fi*db)+1, 2*(fr*db+fi*da)

		// Advance δ_{n+1} = (2·Z + δ)·δ + Δc. Factoring out δ avoids computing
		// (Z + δ)² - Z², preserving precision when |δ| is very small.
		tr := 2*zr + dr
		ti := 2*zi + di
		nr := tr*dr - ti*di + dca
		ni := tr*di + ti*dr + dcb
		dr, di = nr, ni
		// Safe without a bounds check: r.maxRef == 0 returned early above.
		refIter++
	}
	return SmoothUnresolved, 0, &orbitState{
		dr:         dr,
		di:         di,
		da:         da,
		db:         db,
		oldDr:      oldDr,
		oldDi:      oldDi,
		refIter:    int32(refIter),
		oldRef:     int32(oldRef),
		period:     int32(period),
		checkEvery: int32(checkEvery),
		iter:       int32(limit),
	}, true
}
