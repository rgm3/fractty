// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

// Tests and benchmarks for the deep-zoom perturbation theory optimization,
// which evaluates nearby pixels as small float64 offsets from one shared
// double-double reference orbit instead of recalculating every pixel's full
// Mandelbrot orbit from scratch in double-double precision.

import (
	"math"
	"testing"
)

func mustParseDD(t *testing.T, s string) DD {
	t.Helper()
	v, err := ParseDD(s)
	if err != nil {
		t.Fatalf("ParseDD(%q): %v", s, err)
	}
	return v
}

func TestPerturbationMatchesEvalDEDD(t *testing.T) {
	cases := []struct {
		name           string
		cx             string
		cy             string
		span           float64
		limit          int
		maxChaoticDiff int // allowed float64 divergence count on ultra-deep chaotic filaments
	}{
		{
			name:  "seahorse_1e-14",
			cx:    "-0.7436438870371587",
			cy:    "0.13182590420531197",
			span:  1e-14,
			limit: 4000,
		},
		{
			name:           "seahorse_1e-22",
			cx:             "-0.743643887037158704752191506114774",
			cy:             "0.131825904205311970493132056385139",
			span:           1e-22,
			limit:          12000,
			maxChaoticDiff: 20, // <5% of deep chaotic points after ~10k+ iterations
		},
		{
			name:  "minibrot_deep_1e-20",
			cx:    "-1.749998410993740817490024831624283",
			cy:    "0.0",
			span:  1e-20,
			limit: 6000,
		},
		{
			name:  "early_escaping_center",
			cx:    "-0.7436438870371587",
			cy:    "0.13182590420531197",
			span:  1e-12,
			limit: 1000,
		},
		{
			name:  "very_early_escape_outside",
			cx:    "2.5",
			cy:    "1.5",
			span:  1e-16,
			limit: 500,
		},
	}

	const grid = 20
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cx := mustParseDD(t, tc.cx)
			cy := mustParseDD(t, tc.cy)
			vp := NewViewportCenter(cx, cy, tc.span, tc.span)
			ref := newRefOrbit(cx, cy, tc.limit)

			mismatches := 0
			classMismatches := 0
			for y := range grid {
				py := float64(y) + 0.5
				dcb := (py/float64(grid) - 0.5) * vp.SpanY
				im := vp.SubpixelFracYToImagDD(py, grid)
				for x := range grid {
					px := float64(x) + 0.5
					dca := (px/float64(grid) - 0.5) * vp.SpanX
					re := vp.SubpixelFracXToRealDD(px, grid)

					wantV, wantD := EvalDEDD(re, im, tc.limit)
					gotV, gotD := ref.eval(dca, dcb, tc.limit)

					if (gotV < 0) != (wantV < 0) {
						t.Errorf("(%d,%d) classification mismatch: got %v, want %v", x, y, gotV, wantV)
						classMismatches++
						continue
					}
					if wantV >= 0 {
						if math.Abs(float64(gotV-wantV)) > 1e-2 {
							mismatches++
							if tc.maxChaoticDiff == 0 {
								t.Errorf("(%d,%d) smooth mismatch: got %v, want %v", x, y, gotV, wantV)
							}
						}
						relD := math.Abs(gotD-wantD) / math.Max(wantD, 1e-30)
						if relD > 1e-2 && math.Abs(gotD-wantD) > 1e-30 {
							mismatches++
							if tc.maxChaoticDiff == 0 {
								t.Errorf("(%d,%d) dist mismatch: got %e, want %e (rel=%e)", x, y, gotD, wantD, relD)
							}
						}
					}
				}
			}
			if classMismatches > 0 {
				t.Fatalf("%d classification mismatches out of %d points", classMismatches, grid*grid)
			}
			if mismatches > tc.maxChaoticDiff {
				t.Fatalf("%d mismatches out of %d points (allowed %d)", mismatches, grid*grid, tc.maxChaoticDiff)
			}
		})
	}
}

func TestPerturbationPipelineDeepZoom(t *testing.T) {
	cx := mustParseDD(t, "-0.743643887037158704752191506114774")
	cy := mustParseDD(t, "0.131825904205311970493132056385139")
	vp := NewViewportCenter(cx, cy, 1e-18*1.5, 1e-18)
	buf := NewFrameBufferWithIter(32, 24, vp, 4000)

	ev, ok := newPixelEvaluator(buf, nil)
	if !ok || !ev.deep || ev.ref == nil {
		t.Fatalf("expected deep evaluator with perturbation refOrbit")
	}

	ok, _ = CoarsePreview(buf, 2, nil)
	if !ok {
		t.Fatalf("CoarsePreview failed")
	}
	ok, _ = RefineBufferParallel(buf, 2, nil, nil)
	if !ok {
		t.Fatalf("RefineBufferParallel failed")
	}
	ok, _ = SupersampleEdges(buf, 2, nil, nil)
	if !ok {
		t.Fatalf("SupersampleEdges failed")
	}
	if !buf.SSDone {
		t.Fatalf("expected SSDone true after SupersampleEdges")
	}
	if buf.ref != ev.ref {
		t.Fatalf("expected same refOrbit pointer reused across passes")
	}

	// Simulate an auto-iteration boost on the same viewport: AdoptRefOrbit
	// should carry the reference orbit and extend it in place.
	boosted := NewFrameBufferWithIter(32, 24, vp, 8000)
	boosted.AdoptRefOrbit(buf)
	ev2, _ := newPixelEvaluator(boosted, nil)
	if ev2.ref != ev.ref {
		t.Fatalf("expected AdoptRefOrbit to reuse existing refOrbit pointer")
	}
	if ev2.ref.limit < 8000 {
		t.Fatalf("expected refOrbit extended to at least 8000, got %d", ev2.ref.limit)
	}
}

func TestRefOrbitExtendMatchesFresh(t *testing.T) {
	cases := []struct {
		name   string
		cx, cy string
	}{
		{"bounded_minibrot", "-1.749998410993740817490024831624283", "0.0"},
		{"escaping_seahorse", "-0.743643887037158704752191506114774", "0.131825904205311970493132056385139"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cx := mustParseDD(t, tc.cx)
			cy := mustParseDD(t, tc.cy)
			fresh := newRefOrbit(cx, cy, 4000)
			ext := newRefOrbit(cx, cy, 500)
			ext.extend(1500)
			ext.extend(4000)

			if ext.escaped != fresh.escaped || ext.maxRef != fresh.maxRef || len(ext.pts) != len(fresh.pts) {
				t.Fatalf("mismatch: ext=(escaped=%v maxRef=%d len=%d) fresh=(escaped=%v maxRef=%d len=%d)",
					ext.escaped, ext.maxRef, len(ext.pts), fresh.escaped, fresh.maxRef, len(fresh.pts))
			}
			for i := range fresh.pts {
				if ext.pts[i] != fresh.pts[i] {
					t.Fatalf("pts[%d] mismatch: ext=%v fresh=%v", i, ext.pts[i], fresh.pts[i])
				}
			}
		})
	}
}

func TestSelectRefOrbitOffCenterMatchesEvalDEDD(t *testing.T) {
	// Position viewport near a deep minibrot so the exact center escapes early
	// while an off-center probe lands closer to the minibrot and lives longer.
	cx := mustParseDD(t, "-1.749998410993740817490024831624283")
	cy := mustParseDD(t, "0.0")
	// Shift center so the minibrot sits near the right probe (+0.25*span).
	span := 1e-18
	vp := NewViewportCenter(DDAddFloat(cx, -0.25*span), cy, span, span)
	buf := NewFrameBufferWithIter(16, 16, vp, 4000)

	ev, _ := newPixelEvaluator(buf, nil)
	if ev.ref == nil {
		t.Fatalf("expected non-nil refOrbit")
	}

	// Verify off-center reference produces values matching EvalDEDD.
	for y := range 16 {
		for x := range 16 {
			gotV, _, _ := ev.at(x, y, nil)
			re := vp.SubpixelXToRealDD(x, 16)
			im := vp.SubpixelYToImagDD(y, 16)
			wantV, _ := EvalDEDD(re, im, 4000)
			if (gotV < 0) != (wantV < 0) {
				t.Fatalf("(%d,%d) classification mismatch: got %v, want %v", x, y, gotV, wantV)
			}
			if wantV >= 0 && math.Abs(float64(gotV-wantV)) > 1e-2 {
				t.Fatalf("(%d,%d) smooth mismatch: got %v, want %v", x, y, gotV, wantV)
			}
		}
	}
}

func TestPerturbationZeroMaxRefDoesNotPanic(t *testing.T) {
	cx := DDFromFloat(100.0)
	cy := DDFromFloat(100.0)
	ref := newRefOrbit(cx, cy, 100)
	if ref.maxRef != 0 {
		t.Fatalf("expected maxRef 0 for |c|=141, got %d", ref.maxRef)
	}
	v, _ := ref.eval(1e-16, 1e-16, 100)
	if v < 0 {
		t.Fatalf("expected immediate escape, got %v", v)
	}
}

// TestPerturbationMidOrbitCancellation verifies that long reference-orbit builds
// and per-pixel perturbation loops abort promptly when isCancelled flips true
// mid-orbit, and that a partially extended reference orbit resumes cleanly.
func TestPerturbationMidOrbitCancellation(t *testing.T) {
	cx, err := ParseDD("-1.78644025556362516")
	if err != nil {
		t.Fatalf("ParseDD: %v", err)
	}
	cy, err := ParseDD("-0.00000000000000092")
	if err != nil {
		t.Fatalf("ParseDD: %v", err)
	}

	// Cancel extendCancel after the first mid-loop poll (at 4096 iterations).
	calls := 0
	ref := &refOrbit{cx: cx, cy: cy}
	if ok := ref.extendCancel(50000, func() bool {
		calls++
		return calls >= 2
	}); ok {
		t.Fatal("expected extendCancel to abort mid-orbit")
	}
	if len(ref.pts) != cancelCheckMask+1 {
		t.Fatalf("len(ref.pts) = %d after mid-orbit cancel, want %d", len(ref.pts), cancelCheckMask+1)
	}

	// Resuming the same refOrbit should reach the full limit cleanly.
	if ok := ref.extendCancel(20000, nil); !ok {
		t.Fatal("expected resumed extendCancel to complete")
	}
	if len(ref.pts) != 20000 {
		t.Fatalf("len(ref.pts) = %d after resume, want 20000", len(ref.pts))
	}

	// Cancel evalCancel mid-orbit at a slow-escaping point near the minibrot.
	evalCalls := 0
	if _, _, ok := ref.evalCancel(1e-15, 1e-15, 20000, func() bool {
		evalCalls++
		return evalCalls >= 2
	}); ok {
		t.Fatal("expected evalCancel to abort mid-orbit")
	}
}

// TestPerturbationResumableOrbitsMatchFullRun verifies that resuming saved
// SmoothUnresolved perturbation states across an iteration boost produces the
// exact same results as evaluating from iteration 0 in one shot.
func TestPerturbationResumableOrbitsMatchFullRun(t *testing.T) {
	cx := mustParseDD(t, "-1.78644025556362516")
	cy := mustParseDD(t, "-0.00000000000000092")
	vp := NewViewportCenter(cx, cy, (2.5/5.98e13)*1.5, 2.5/5.98e13)

	const w, h = 16, 12
	// Pass 1: too low (20000), leaving unresolved pixels with saved states.
	buf1 := NewFrameBufferWithIter(w, h, vp, 20000)
	if ok, _ := RefineBufferParallel(buf1, 2, nil, nil); !ok {
		t.Fatal("pass 1 failed")
	}
	if len(buf1.unresolved) == 0 {
		t.Fatal("expected saved unresolved states after under-iterated pass 1")
	}

	// Pass 2: boost to 50000, adopting refOrbit + unresolved states from buf1.
	buf2 := NewFrameBufferWithIter(w, h, vp, 50000)
	buf2.AdoptRefOrbit(buf1)
	buf2.ReprojectFrom(buf1)
	if ok, _ := RefineBufferParallel(buf2, 2, nil, nil); !ok {
		t.Fatal("pass 2 (resumed) failed")
	}

	// Reference: fresh single pass at 50000 from iteration 0.
	want := NewFrameBufferWithIter(w, h, vp, 50000)
	if ok, _ := RefineBufferParallel(want, 2, nil, nil); !ok {
		t.Fatal("reference pass failed")
	}

	for i := range w * h {
		if (buf2.Vals[i] < 0) != (want.Vals[i] < 0) {
			t.Fatalf("pixel %d classification mismatch: resumed=%v, want=%v", i, buf2.Vals[i], want.Vals[i])
		}
		if want.Vals[i] >= 0 && math.Abs(float64(buf2.Vals[i]-want.Vals[i])) > 1.0 {
			t.Fatalf("pixel %d smooth mismatch: resumed=%v, want=%v", i, buf2.Vals[i], want.Vals[i])
		}
	}

	// When the reference orbit is already long enough for both passes (no
	// extra rebase at the pass-1 boundary), evalResume must match bit-for-bit.
	fullRef := newRefOrbit(cx, cy, 50000)
	vPart, _, st, ok := fullRef.evalResume(1e-15, 1e-15, 20000, nil, nil)
	if !ok || vPart != SmoothUnresolved || st == nil {
		t.Fatalf("expected unresolved state at 20000, got v=%v st=%v ok=%v", vPart, st, ok)
	}
	vRes, dRes, _, ok := fullRef.evalResume(1e-15, 1e-15, 50000, st, nil)
	if !ok {
		t.Fatal("resumed evalResume failed")
	}
	vFull, dFull, _, ok := fullRef.evalResume(1e-15, 1e-15, 50000, nil, nil)
	if !ok {
		t.Fatal("full evalResume failed")
	}
	if vRes != vFull || dRes != dFull {
		t.Fatalf("bit-for-bit resume mismatch: resumed=(%v,%v), full=(%v,%v)", vRes, dRes, vFull, dFull)
	}
}

func benchmarkDeepZoomFrame(b *testing.B, span float64, usePerturbation bool) {
	cx, _ := ParseDD("-0.743643887037158704752191506114774")
	cy, _ := ParseDD("0.131825904205311970493132056385139")
	w, h := 160, 96
	vp := NewViewportCenter(cx, cy, span*1.5, span)
	limit := BaseMaxIter(vp, w, h)

	b.ResetTimer()
	for range b.N {
		buf := NewFrameBufferWithIter(w, h, vp, limit)
		ev, _ := newPixelEvaluator(buf, nil)
		if !usePerturbation {
			ev.ref = nil
		}
		refineBufferWithEvaluator(buf, ev, 4, nil, nil)
	}
}

func BenchmarkDeepZoom_EvalDEDD_1e20(b *testing.B) {
	benchmarkDeepZoomFrame(b, 1e-20, false)
}

func BenchmarkDeepZoom_Perturbation_1e20(b *testing.B) {
	benchmarkDeepZoomFrame(b, 1e-20, true)
}

func BenchmarkDeepZoom_EvalDEDD_1e26(b *testing.B) {
	benchmarkDeepZoomFrame(b, 1e-26, false)
}

func BenchmarkDeepZoom_Perturbation_1e26(b *testing.B) {
	benchmarkDeepZoomFrame(b, 1e-26, true)
}
