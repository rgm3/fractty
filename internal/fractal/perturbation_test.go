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

	ev := newPixelEvaluator(buf)
	if !ev.deep || ev.ref == nil {
		t.Fatalf("expected deep evaluator with perturbation refOrbit")
	}

	ok, _ := CoarsePreview(buf, 2, nil)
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
	ev2 := newPixelEvaluator(boosted)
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

	ev := newPixelEvaluator(buf)
	if ev.ref == nil {
		t.Fatalf("expected non-nil refOrbit")
	}

	// Verify off-center reference produces values matching EvalDEDD.
	for y := range 16 {
		for x := range 16 {
			gotV, _ := ev.at(x, y)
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

func benchmarkDeepZoomFrame(b *testing.B, span float64, usePerturbation bool) {
	cx, _ := ParseDD("-0.743643887037158704752191506114774")
	cy, _ := ParseDD("0.131825904205311970493132056385139")
	w, h := 160, 96
	vp := NewViewportCenter(cx, cy, span*1.5, span)
	limit := BaseMaxIter(vp, w, h)

	b.ResetTimer()
	for range b.N {
		buf := NewFrameBufferWithIter(w, h, vp, limit)
		ev := newPixelEvaluator(buf)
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
