// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"math"
	"strings"
	"sync/atomic"
	"testing"
)

const eps = 1e-9

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= eps
}

func TestCellToComplexMatchesSubpixelCenters(t *testing.T) {
	vp := DefaultViewport()
	w, h := 80, 24

	for _, tc := range [][2]int{{0, 0}, {39, 11}, {40, 12}, {79, 23}} {
		cx, cy := tc[0], tc[1]
		re, im := vp.CellToComplex(cx, cy, w, h)
		gotRe := vp.SubpixelXToRealDD(cx, w).Float64()
		topIm := vp.SubpixelYToImagDD(cy*2, h*2).Float64()
		botIm := vp.SubpixelYToImagDD(cy*2+1, h*2).Float64()
		midIm := (topIm + botIm) / 2.0

		if !almostEqual(re, gotRe) {
			t.Errorf("cell (%d,%d): re=%v, want %v", cx, cy, re, gotRe)
		}
		if !almostEqual(im, midIm) {
			t.Errorf("cell (%d,%d): im=%v, want midpoint %v", cx, cy, im, midIm)
		}
	}
}

func TestAspectRatioFitting(t *testing.T) {
	// Tall terminal (80x40) with 0.50 char aspect has physical aspect 1.0 (< 1.28):
	// should expand Y so the default [DefaultX0, DefaultX1] x [DefaultY0, DefaultY1] box fits without vertical stretching.
	vpTall := DefaultViewportForSize(80, 40, 0.50)
	if !almostEqual(vpTall.Width()/vpTall.Height(), (80.0/40.0)*0.50) {
		t.Fatalf("tall viewport aspect = %v, want 1.0", vpTall.Width()/vpTall.Height())
	}
	if vpTall.X0 > DefaultX0+eps || vpTall.X1 < DefaultX1-eps || vpTall.Y0 > DefaultY0+eps || vpTall.Y1 < DefaultY1-eps {
		t.Fatalf("tall viewport does not contain default Mandelbrot bounds: %+v", vpTall)
	}

	// Wide terminal (120x24) with 0.50 char aspect has physical aspect 2.5 (> 1.28):
	// should expand X while keeping Y = [DefaultY0, DefaultY1].
	vpWide := DefaultViewportForSize(120, 24, 0.50)
	if !almostEqual(vpWide.Width()/vpWide.Height(), (120.0/24.0)*0.50) {
		t.Fatalf("wide viewport aspect = %v, want 2.5", vpWide.Width()/vpWide.Height())
	}
	if !almostEqual(vpWide.Y0, DefaultY0) || !almostEqual(vpWide.Y1, DefaultY1) {
		t.Fatalf("wide viewport should preserve Y=[%v,%v], got [%v,%v]", DefaultY0, DefaultY1, vpWide.Y0, vpWide.Y1)
	}
}

func naiveEval(ca, cb float64, limit int) float32 {
	var a, b float64
	for i := range limit {
		as, bs := a*a, b*b
		magSq := as + bs
		if magSq > BailoutSq {
			return SmoothEscape(i, magSq)
		}
		a, b = as-bs+ca, 2*a*b+cb
	}
	return SmoothConverged
}

func TestCardioidBulbAndPeriodicityMatchReference(t *testing.T) {
	vp := DefaultViewport()
	const grid = 60
	for x := range grid {
		ca := vp.SubpixelXToRealDD(x, grid).Float64()
		for y := range grid {
			cb := vp.SubpixelYToImagDD(y, grid).Float64()
			got, _ := EvalDE(ca, cb, DefaultMaxIter)
			want := naiveEval(ca, cb, DefaultMaxIter)
			if (got < 0) != (want < 0) || (got >= 0 && math.Abs(float64(got-want)) > 1e-4) {
				t.Fatalf("point (%v, %v): got %v, want %v", ca, cb, got, want)
			}
		}
	}
}

func TestMarianiSilverSkipsBlackInterior(t *testing.T) {
	// Fully inside the main cardioid: only the perimeter pixels should be evaluated.
	w, h := 40, 40
	vpInterior := NewViewport(-0.5, 0.0, -0.2, 0.2)
	buf := NewFrameBuffer(w, h, vpInterior)
	completed, computed := RefineBuffer(buf, nil, nil)
	if !completed {
		t.Fatalf("expected interior refine to complete")
	}

	wantPerimeter := 2*w + 2*(h-2)
	if computed != wantPerimeter {
		t.Fatalf("black interior computed = %d, want only perimeter %d (out of %d total)", computed, wantPerimeter, w*h)
	}
	for i := range buf.Vals {
		if buf.Vals[i] >= 0 || buf.States[i] != PixelExact {
			t.Fatalf("pixel %d: got (val=%v, state=%v), want (<0, exact)", i, buf.Vals[i], buf.States[i])
		}
	}

	// Zoomed-out view that encloses the entire Mandelbrot set must NOT erase the set.
	vpWide := NewViewport(-5.0, 5.0, -5.0, 5.0)
	wideBuf := NewFrameBuffer(40, 40, vpWide)
	RefineBuffer(wideBuf, nil, nil)
	convergentFound := false
	for _, v := range wideBuf.Vals {
		if v < 0 {
			convergentFound = true
			break
		}
	}
	if !convergentFound {
		t.Fatalf("zoomed-out view erroneously erased the Mandelbrot set")
	}
}

func TestPanBufferOnlyRecalculatesNewlyVisiblePixels(t *testing.T) {
	termW, termH := 40, 20
	subH := termH * 2
	vp1 := DefaultViewport()

	buf1 := NewFrameBuffer(termW, subH, vp1)
	completed, computed1 := RefineBuffer(buf1, nil, nil)
	if !completed || computed1 == 0 || computed1 > termW*subH {
		t.Fatalf("initial refine: completed=%v computed=%d, want 1..%d", completed, computed1, termW*subH)
	}

	// Pan viewport right by 3 cells and down by 1 cell (2 subpixel rows).
	vp2 := vp1.PannedByCells(-3, -1, termW, termH)
	buf2 := NewFrameBuffer(termW, subH, vp2)
	populated := buf2.ReprojectFrom(buf1)

	wantReused := (termW - 3) * (subH - 2)
	if populated != wantReused {
		t.Fatalf("reprojected pixels = %d, want %d", populated, wantReused)
	}

	exactCount := 0
	for _, st := range buf2.States {
		if st == PixelExact {
			exactCount++
		}
	}
	if exactCount != wantReused {
		t.Fatalf("exact reused pixels = %d, want %d", exactCount, wantReused)
	}

	completed, computed2 := RefineBuffer(buf2, nil, nil)
	maxNewlyVisible := termW*subH - wantReused
	if !completed || computed2 == 0 || computed2 > maxNewlyVisible {
		t.Fatalf("pan refine: completed=%v computed=%d, want 1..%d", completed, computed2, maxNewlyVisible)
	}

	fresh := NewFrameBuffer(termW, subH, vp2)
	RefineBuffer(fresh, nil, nil)
	for i := range buf2.Vals {
		if buf2.States[i] != PixelExact || (buf2.Vals[i] < 0) != (fresh.Vals[i] < 0) || math.Abs(float64(buf2.Vals[i]-fresh.Vals[i])) > 0.1 {
			t.Fatalf("pixel %d mismatch after pan: got (val=%v, state=%v), want (val=%v, state=exact)",
				i, buf2.Vals[i], buf2.States[i], fresh.Vals[i])
		}
	}
}

func TestZoomInRendersPreviewThenRefinesToExact(t *testing.T) {
	termW, termH := 32, 16
	subH := termH * 2
	vp1 := DefaultViewport()

	buf1 := NewFrameBuffer(termW, subH, vp1)
	RefineBuffer(buf1, nil, nil)

	vp2 := vp1.CenterAndZoom(10, 6, termW, termH, 0.5)
	buf2 := NewFrameBuffer(termW, subH, vp2)
	populated := buf2.ReprojectFrom(buf1)

	if populated != termW*subH {
		t.Fatalf("zoom-in preview populated = %d, want %d", populated, termW*subH)
	}
	for i, st := range buf2.States {
		if st != PixelApprox {
			t.Fatalf("pixel %d state after zoom-in reproject = %v, want PixelApprox", i, st)
		}
	}

	flushes := 0
	completed, computed := RefineBuffer(buf2, func() { flushes++ }, nil)
	if !completed {
		t.Fatalf("expected zoom-in refinement to complete")
	}
	if computed == 0 || computed > termW*subH {
		t.Fatalf("zoom-in refinement computed = %d, want 1..%d", computed, termW*subH)
	}
	if flushes < 1 {
		t.Fatalf("expected at least 1 flush during zoom-in refinement, got %d", flushes)
	}

	fresh := NewFrameBuffer(termW, subH, vp2)
	RefineBuffer(fresh, nil, nil)
	for i := range buf2.Vals {
		if buf2.Vals[i] != fresh.Vals[i] || buf2.States[i] != PixelExact {
			t.Fatalf("pixel %d mismatch after zoom refine: got (val=%v, state=%v), want (val=%v, state=exact)",
				i, buf2.Vals[i], buf2.States[i], fresh.Vals[i])
		}
	}
}

func TestRefineCancellationAndChainedZoomPreview(t *testing.T) {
	termW, termH := 32, 16
	subH := termH * 2
	vp1 := DefaultViewport()

	buf1 := NewFrameBuffer(termW, subH, vp1)
	RefineBuffer(buf1, nil, nil)

	vp2 := vp1.ZoomAtCenter(0.5)
	buf2 := NewFrameBuffer(termW, subH, vp2)
	buf2.ReprojectFrom(buf1)

	var checks atomic.Int64
	completed, computed := RefineBuffer(buf2, nil, func() bool {
		return checks.Add(1) > 5
	})
	if completed {
		t.Fatalf("expected refinement to cancel early")
	}
	if computed >= termW*subH {
		t.Fatalf("expected partial refinement, got %d/%d", computed, termW*subH)
	}

	vp3 := vp2.ZoomAtCenter(0.5)
	buf3 := NewFrameBuffer(termW, subH, vp3)
	if got := buf3.ReprojectFrom(buf2); got != termW*subH {
		t.Fatalf("chained zoom preview populated = %d, want %d", got, termW*subH)
	}
}

func TestDoubleDoublePrecisionAndDeepZoom(t *testing.T) {
	one := DDFromFloat(1.0)
	tiny := 1e-22
	sum := DDAddFloat(one, tiny)
	diff := DDSub(sum, one).Float64()
	if math.Abs(diff-tiny) > 1e-30 {
		t.Fatalf("dd (1 + 1e-22) - 1 = %e, want %e", diff, tiny)
	}

	// Verify EvalDEDD matches float64 EvalDE across a test grid.
	vp := DefaultViewport()
	for x := range 20 {
		re := vp.SubpixelXToRealDD(x, 20).Float64()
		for y := range 20 {
			im := vp.SubpixelYToImagDD(y, 20).Float64()
			v1, _ := EvalDE(re, im, DefaultMaxIter)
			v2, _ := EvalDEDD(DDFromFloat(re), DDFromFloat(im), DefaultMaxIter)
			if (v1 < 0) != (v2 < 0) || (v1 >= 0 && math.Abs(float64(v1-v2)) > 1e-4) {
				t.Fatalf("dd mismatch at (%v,%v): dd=%v vs f64=%v", re, im, v2, v1)
			}
		}
	}

	// Verify deep zoom at span=1e-20 resolves distinct subpixels and reprojects cleanly on pan.
	deepVP := NewViewportCenter(DDFromFloat(-0.7436438870371587), DDFromFloat(0.13182590420531197), 1e-20, 1e-20)
	if !deepVP.NeedsDeepPrecision() {
		t.Fatalf("expected NeedsDeepPrecision() true at span 1e-20")
	}
	// Resolution-aware precision check triggers earlier on large/high-density buffers.
	borderlineVP := NewViewportCenter(DDFromFloat(-0.7436), DDFromFloat(0.1318), 3e-12, 2e-12)
	if borderlineVP.NeedsDeepPrecisionForSize(80, 48) {
		t.Fatalf("expected 80x48 at span 2e-12 not to need deep precision yet")
	}
	if !borderlineVP.NeedsDeepPrecisionForSize(320, 240) {
		t.Fatalf("expected high-res 320x240 at span 2e-12 to need deep precision")
	}
	p0 := deepVP.SubpixelXToRealDD(0, 20)
	p1 := deepVP.SubpixelXToRealDD(1, 20)
	step := DDSub(p1, p0).Float64()
	if math.Abs(step-1e-20/20.0) > 1e-30 {
		t.Fatalf("deep subpixel step = %e, want %e", step, 1e-20/20.0)
	}

	buf1 := NewFrameBuffer(16, 16, deepVP)
	completed, _ := RefineBuffer(buf1, nil, nil)
	if !completed {
		t.Fatalf("expected deep zoom refine to complete")
	}

	panned := deepVP.PannedByCells(-2, 0, 16, 8)
	buf2 := NewFrameBuffer(16, 16, panned)
	reused := buf2.ReprojectFrom(buf1)
	if reused != 14*16 {
		t.Fatalf("deep zoom pan reused = %d, want %d", reused, 14*16)
	}
}

func TestParallelRefineMatchesSequential(t *testing.T) {
	vp := DefaultViewport()
	w, h := 80, 60

	seq := NewFrameBuffer(w, h, vp)
	okSeq, _ := RefineBufferParallel(seq, 1, nil, nil)
	if !okSeq {
		t.Fatalf("sequential refine did not complete")
	}

	par := NewFrameBuffer(w, h, vp)
	flushes := 0
	okPar, _ := RefineBufferParallel(par, 4, func() { flushes++ }, nil)
	if !okPar {
		t.Fatalf("parallel refine did not complete")
	}
	if flushes < 1 {
		t.Fatalf("expected at least 1 flush from parallel refine")
	}

	for i := range seq.Vals {
		if seq.Vals[i] != par.Vals[i] || par.States[i] != PixelExact {
			t.Fatalf("pixel %d mismatch: par=(%v,%v), seq=(%v,%v)", i, par.Vals[i], par.States[i], seq.Vals[i], seq.States[i])
		}
	}
}

func TestAdaptiveMaxIter(t *testing.T) {
	baseIter := BaseMaxIter(DefaultViewportForSize(80, 24, DefaultCharAspect), 80, 48)
	if baseIter != DefaultMaxIter {
		t.Fatalf("default view on 80x24 terminal: maxIter=%d, want %d", baseIter, DefaultMaxIter)
	}

	// Each IterDoublingDecades of magnification doubles the limit.
	span1e8 := (DefaultY1 - DefaultY0) * 1e-8
	deepVP := NewViewportCenter(DDFromFloat(-0.7436), DDFromFloat(0.1318), span1e8, span1e8)
	if got := BaseMaxIter(deepVP, 48, 48); got != 4*DefaultMaxIter {
		t.Fatalf("zoom 1e8: maxIter=%d, want %d", got, 4*DefaultMaxIter)
	}

	// Higher resolution (smaller font) behaves like extra zoom.
	hiRes := BaseMaxIter(DefaultViewport(), 800, 480)
	if !(hiRes > baseIter) {
		t.Fatalf("expected higher resolution to increase maxIter: hiRes=%d <= base=%d", hiRes, baseIter)
	}

	// Zoomed far out clamps to the floor; extreme zoom + resolution clamps to the cap.
	if got := BaseMaxIter(NewViewport(-5e5, 5e5, -5e5, 5e5), 80, 48); got != MinMaxIter {
		t.Fatalf("far zoom-out: maxIter=%d, want %d", got, MinMaxIter)
	}
	if got := BaseMaxIter(NewViewportCenter(DDFromFloat(-0.7436), DDFromFloat(0.1318), MinViewportSpan, MinViewportSpan), 10000, 10000); got != MaxMaxIter {
		t.Fatalf("max zoom: maxIter=%d, want %d", got, MaxMaxIter)
	}
}

func TestNeedsMoreIterations(t *testing.T) {
	cases := []struct {
		name string
		st   IterStats
		want bool
	}{
		{"empty", IterStats{}, false},
		{"healthy tail", IterStats{Total: 10000, Escaped: 8000, NearLimit: 10, Unresolved: 50}, false},
		{"truncated tail", IterStats{Total: 10000, Escaped: 8000, NearLimit: 100, Unresolved: 50}, true},
		{"all black, unresolved", IterStats{Total: 10000, Unresolved: 400}, true},
		{"all black, proven interior", IterStats{Total: 10000}, false},
	}
	for _, c := range cases {
		if got := c.st.NeedsMoreIterations(); got != c.want {
			t.Errorf("%s: NeedsMoreIterations()=%v, want %v", c.name, got, c.want)
		}
	}
}

func TestFrameBufferIterStats(t *testing.T) {
	// Deep in Seahorse Valley every orbit needs >1000 iterations to escape, so a
	// 200-iteration render is solid black and must request more iterations.
	vp := NewViewportCenter(DDFromFloat(-0.7436438870371587), DDFromFloat(0.13182590420531197), 2e-8, 2e-8)
	buf := NewFrameBufferWithIter(24, 24, vp, MinMaxIter)
	RefineBuffer(buf, nil, nil)
	st := buf.IterStats()
	if st.Escaped != 0 || st.Unresolved == 0 || !st.NeedsMoreIterations() {
		t.Fatalf("low-limit deep render: stats=%+v, want no escapes and a request for more iterations", st)
	}

	buf = NewFrameBufferWithIter(24, 24, vp, 8000)
	RefineBuffer(buf, nil, nil)
	if st := buf.IterStats(); st.Escaped == 0 || st.NeedsMoreIterations() {
		t.Fatalf("high-limit deep render: stats=%+v, want escapes and no further request", st)
	}
}

func TestAdaptiveEdgeSupersampling(t *testing.T) {
	vp := DefaultViewport()
	w, h := 40, 40
	buf := NewFrameBuffer(w, h, vp)
	RefineBuffer(buf, nil, nil)

	completed, ssCount := SupersampleEdges(buf, 4, nil, nil)
	if !completed || !buf.SSDone {
		t.Fatalf("expected SupersampleEdges to complete")
	}
	if ssCount == 0 || ssCount >= w*h {
		t.Fatalf("expected only edge subset to be supersampled, got %d/%d", ssCount, w*h)
	}

	// Second call is a no-op once SSDone is true.
	_, ssAgain := SupersampleEdges(buf, 4, nil, nil)
	if ssAgain != 0 {
		t.Fatalf("expected 0 work on repeated SupersampleEdges, got %d", ssAgain)
	}

	// Panning reuses existing supersampled edge pixels.
	vp2 := vp.PannedByCells(-2, 0, w, h/2)
	buf2 := NewFrameBuffer(w, h, vp2)
	buf2.ReprojectFrom(buf)
	reusedSS := 0
	for _, ok := range buf2.HasSS {
		if ok {
			reusedSS++
		}
	}
	if reusedSS == 0 {
		t.Fatalf("expected pan reprojection to reuse supersampled edge pixels")
	}
}

func TestDistanceEstimate(t *testing.T) {
	// c = 0.5 lies on the real axis 0.25 beyond the cardioid cusp at 0.25, the
	// nearest point of the set. Asymptotically b/2 lies within [d/2, 2d]; this
	// orbit escapes after only a few iterations, so allow a little slack.
	v, d := EvalDE(0.5, 0, DefaultMaxIter)
	if v < 0 || d < 0.1 || d > 0.5 {
		t.Fatalf("EvalDE(0.5) = (%v, %v), want escape with distance in [0.1, 0.5]", v, d)
	}
	// Far points are farther than near ones; interior points report 0.
	_, far := EvalDE(3, 3, DefaultMaxIter)
	if !(far > d) {
		t.Fatalf("expected distance at 3+3i (%v) > at 0.5 (%v)", far, d)
	}
	if v, d := EvalDE(-0.1, 0.1, DefaultMaxIter); v >= 0 || d != 0 {
		t.Fatalf("interior EvalDE = (%v, %v), want (<0, 0)", v, d)
	}

	// The double-double path agrees with float64 at shallow zoom.
	for _, c := range [][2]float64{{0.5, 0}, {-0.75, 0.11}, {0.3, 0.5}, {-1.77, 0.01}} {
		v1, d1 := EvalDE(c[0], c[1], DefaultMaxIter)
		v2, d2 := EvalDEDD(DDFromFloat(c[0]), DDFromFloat(c[1]), DefaultMaxIter)
		if (v1 < 0) != (v2 < 0) || math.Abs(float64(v1-v2)) > 1e-3 || math.Abs(d1-d2) > 1e-6*math.Max(d1, 1e-12) {
			t.Fatalf("c=%v: float64 (%v, %v) vs DD (%v, %v)", c, v1, d1, v2, d2)
		}
	}

	// Derivative overflow (Inf or 0*Inf NaN) must yield 0 distance rather than NaN.
	if got := DistanceEstimate(300, math.Inf(1), math.NaN()); got != 0 {
		t.Fatalf("DistanceEstimate(Inf, NaN) = %v, want 0", got)
	}
	if got := DistanceEstimate(300, math.NaN(), math.NaN()); got != 0 {
		t.Fatalf("DistanceEstimate(NaN, NaN) = %v, want 0", got)
	}
}

func TestFrameBufferDistances(t *testing.T) {
	vp := DefaultViewport()
	w, h := 60, 40
	buf := NewFrameBuffer(w, h, vp)
	RefineBuffer(buf, nil, nil)
	near, far := 0, 0
	for i, v := range buf.Vals {
		if v < 0 {
			continue
		}
		d := buf.Dists[i]
		if d <= 0 || d > MaxDistPx {
			t.Fatalf("pixel %d: escaped with distance %v px", i, d)
		}
		if d < 1 {
			near++
		} else {
			far++
		}
	}
	if near == 0 || far == 0 {
		t.Fatalf("expected both near-boundary and far pixels, got near=%d far=%d", near, far)
	}

	// Distances are stored in pixels, so a 2x zoom preview doubles them.
	zoomed := NewFrameBuffer(w, h, vp.ZoomAtCenter(0.5))
	zoomed.ReprojectFrom(buf)
	for i, v := range zoomed.Vals {
		if zoomed.States[i] == PixelEmpty || v < 0 {
			continue
		}
		matched := false
		for j, sv := range buf.Vals {
			if sv == v && math.Abs(float64(zoomed.Dists[i]-2*buf.Dists[j])) <= 1e-4*float64(buf.Dists[j]) {
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("reprojected pixel %d: distance %v is not 2x any source pixel with value %v", i, zoomed.Dists[i], v)
		}
	}
}

func TestInterpolateViewport(t *testing.T) {
	from := DefaultViewportForSize(80, 24, DefaultCharAspect)
	to := ViewportFromCenterZoom(-0.7436438870371587, 0.13182590420531197, 1e4, 80, 24, DefaultCharAspect)

	if got := InterpolateViewport(from, to, 0); got != from {
		t.Fatalf("t=0 should return from")
	}
	if got := InterpolateViewport(from, to, 1); got != to {
		t.Fatalf("t=1 should return to")
	}

	mid := InterpolateViewport(from, to, 0.5)
	wantSpanY := math.Sqrt(from.SpanY * to.SpanY)
	if math.Abs(mid.SpanY-wantSpanY) > 1e-9*wantSpanY {
		t.Fatalf("mid.SpanY = %v, want geometric mean %v", mid.SpanY, wantSpanY)
	}
	// Zoom-coupled panning keeps the destination centered during zoom-in: at t=0.5
	// the center should already be much closer to `to` than to `from`.
	distToDest := math.Hypot(mid.CX.Float64()-to.CX.Float64(), mid.CY.Float64()-to.CY.Float64())
	distFromStart := math.Hypot(mid.CX.Float64()-from.CX.Float64(), mid.CY.Float64()-from.CY.Float64())
	if distToDest >= distFromStart {
		t.Fatalf("expected zoom-coupled pan to approach target early: distToDest=%v distFromStart=%v", distToDest, distFromStart)
	}

	// Pure pan (equal span) should interpolate center to exact midpoint at t=0.5.
	panned := ViewportFromCenterZoom(0.5, 0.5, from.Zoom(), 80, 24, DefaultCharAspect)
	panMid := InterpolateViewport(from, panned, 0.5)
	wantCX := (from.CX.Float64() + panned.CX.Float64()) / 2.0
	wantCY := (from.CY.Float64() + panned.CY.Float64()) / 2.0
	if math.Abs(panMid.CX.Float64()-wantCX) > 1e-9 || math.Abs(panMid.CY.Float64()-wantCY) > 1e-9 {
		t.Fatalf("pure pan midpoint = (%v, %v), want (%v, %v)", panMid.CX.Float64(), panMid.CY.Float64(), wantCX, wantCY)
	}
}

func TestFlightViewport(t *testing.T) {
	from := ViewportFromCenterZoom(-0.7436438870371587, 0.13182590420531197, 1e4, 80, 24, DefaultCharAspect)
	to := ViewportFromCenterZoom(0.275, 0.006, 500, 80, 24, DefaultCharAspect)
	overview := OverviewViewport(from, to, 80, 24, DefaultCharAspect)
	def := DefaultViewportForSize(80, 24, DefaultCharAspect)
	if overview != def {
		t.Fatalf("expected overview to equal default viewport for in-bounds bookmarks, got %+v", overview)
	}

	// For seahorse (1e4) -> elephant (500), zoomOutEnd is ~0.525 and pauseEnd is ~0.645.
	// Pause phase holds steady at overview.
	if got := FlightViewport(from, overview, to, 0.58); got != overview {
		t.Fatalf("t=0.58 should pause at overview, got %+v", got)
	}
	// Zoom-out phase expands SpanY; zoom-in phase shrinks toward destination.
	out := FlightViewport(from, overview, to, 0.25)
	if out.SpanY <= from.SpanY || out.SpanY >= overview.SpanY {
		t.Fatalf("t=0.25 SpanY = %v, expected between %v and %v", out.SpanY, from.SpanY, overview.SpanY)
	}
	in := FlightViewport(from, overview, to, 0.80)
	if in.SpanY >= overview.SpanY || in.SpanY <= to.SpanY {
		t.Fatalf("t=0.80 SpanY = %v, expected between %v and %v", in.SpanY, to.SpanY, overview.SpanY)
	}

	// Starting from overview skips zoom-out/pause and flies directly toward to.
	direct := FlightViewport(overview, overview, to, 0.40)
	if direct.SpanY >= overview.SpanY {
		t.Fatalf("starting at overview should immediately zoom toward destination, got SpanY=%v", direct.SpanY)
	}

	// Returning to overview also flies directly all the way to t=1 without stalling early.
	ret := FlightViewport(from, overview, overview, 0.85)
	if ret.SpanY >= overview.SpanY {
		t.Fatalf("returning to overview at t=0.85 should still be zooming out, got SpanY=%v (overview=%v)", ret.SpanY, overview.SpanY)
	}

	// When destination is already within the current view, only zoom out slightly (1.35x).
	nearFrom := ViewportFromCenterZoom(-0.74, 0.13, 10, 80, 24, DefaultCharAspect)
	nearOverview := OverviewViewport(nearFrom, from, 80, 24, DefaultCharAspect)
	if math.Abs(nearOverview.SpanY-nearFrom.SpanY*1.35) > 1e-9 {
		t.Fatalf("in-view overview SpanY = %v, want %v", nearOverview.SpanY, nearFrom.SpanY*1.35)
	}

	// Two nearby points outside the cardioid use a local overview rather than full default.
	a := ViewportFromCenterZoom(-0.74, 0.13, 200, 80, 24, DefaultCharAspect)
	b := ViewportFromCenterZoom(-0.75, 0.14, 200, 80, 24, DefaultCharAspect)
	localOv := OverviewViewport(a, b, 80, 24, DefaultCharAspect)
	if localOv.SpanY >= def.SpanY*0.5 {
		t.Fatalf("nearby non-cardioid points should use local overview, got SpanY=%v (def=%v)", localOv.SpanY, def.SpanY)
	}
}

func TestFillApproxFromPreservesExact(t *testing.T) {
	vp := DefaultViewport()
	half := NewFrameBuffer(20, 20, vp)
	RefineBuffer(half, nil, nil)

	full := NewFrameBuffer(40, 40, vp)
	full.Vals[0] = 999.0
	full.States[0] = PixelExact

	populated := full.FillApproxFrom(half)
	if populated != 40*40-1 {
		t.Fatalf("populated = %d, want %d", populated, 40*40-1)
	}
	if full.States[0] != PixelExact || full.Vals[0] != 999.0 {
		t.Fatalf("expected existing PixelExact at index 0 to be preserved, got state=%v val=%v", full.States[0], full.Vals[0])
	}
	if full.States[1] != PixelApprox {
		t.Fatalf("expected filled pixel 1 to be PixelApprox, got %v", full.States[1])
	}
}

func TestRefineBufferCenterOutward(t *testing.T) {
	vp := ViewportFromCenterZoom(-0.7436438870371587, 0.13182590420531197, 1e3, 120, 60, DefaultCharAspect)
	buf := NewFrameBufferWithIter(120, 120, vp, 500)

	// Verify tile ordering is strictly non-decreasing from the buffer center.
	tiles := partitionInteriorTiles(buf)
	if len(tiles) < 4 {
		t.Fatalf("expected multiple tiles, got %d", len(tiles))
	}
	cx, cy := float64(buf.W)*0.5, float64(buf.H)*0.5
	dist2 := func(r tileRect) float64 {
		dx := float64(r.x0+r.x1)*0.5 - cx
		dy := float64(r.y0+r.y1)*0.5 - cy
		return dx*dx + dy*dy
	}
	for i := 1; i < len(tiles); i++ {
		if dist2(tiles[i]) < dist2(tiles[i-1]) {
			t.Fatalf("tiles not sorted center-outward at index %d: %v (d2=%v) before %v (d2=%v)",
				i, tiles[i-1], dist2(tiles[i-1]), tiles[i], dist2(tiles[i]))
		}
	}

	// Allow enough checks to finish the top-level perimeter and center tiles
	// before cancelling while outer tiles are still unstarted.
	perimeter := int64(2*buf.W + 2*(buf.H-2))
	var checks atomic.Int64
	completed, _ := RefineBufferParallel(buf, 2, nil, func() bool {
		return checks.Add(1) > perimeter+3000
	})
	if completed {
		t.Fatalf("expected early cancellation")
	}

	// With 2 workers, the scheduler may run tiles[1] ahead of tiles[0] before
	// the shared check budget expires, so require at least one of the first two
	// center-most tiles to finish its center pixel while the far corner stays empty.
	tileCenterIdx := func(r tileRect) int {
		return ((r.y0+r.y1)/2)*buf.W + (r.x0+r.x1)/2
	}
	cornerIdx := 2*buf.W + 2 // interior pixel in top-leftmost tile (not the 1px border)
	if buf.States[tileCenterIdx(tiles[0])] != PixelExact && buf.States[tileCenterIdx(tiles[1])] != PixelExact {
		t.Fatalf("expected one of the two center-most tiles to be refined first (PixelExact), got tiles[0]=%v tiles[1]=%v",
			buf.States[tileCenterIdx(tiles[0])], buf.States[tileCenterIdx(tiles[1])])
	}
	if buf.States[cornerIdx] == PixelExact {
		t.Fatalf("expected far corner interior pixel not to be refined before center under early cancel")
	}
}

func TestEvalBorderCancellation(t *testing.T) {
	vp := DefaultViewport()
	w, h := 100, 100
	buf := NewFrameBufferWithIter(w, h, vp, 500)

	var checks atomic.Int64
	completed, computed := RefineBufferParallel(buf, 2, nil, func() bool {
		return checks.Add(1) > 10
	})
	if completed {
		t.Fatalf("expected top-level border evaluation to cancel early")
	}
	perimeter := 2*w + 2*(h-2)
	if computed >= perimeter {
		t.Fatalf("expected border to abort before evaluating all %d perimeter pixels, got %d", perimeter, computed)
	}
}

func TestReprojectPreservesConvergedOnIterIncrease(t *testing.T) {
	vp := DefaultViewport()
	src := NewFrameBufferWithIter(4, 1, vp, 500)
	src.Vals[0] = 12.5
	src.Vals[1] = SmoothConverged
	src.Vals[2] = SmoothUnresolved
	src.Vals[3] = 20.0
	for i := range src.States {
		src.States[i] = PixelExact
	}

	dst := NewFrameBufferWithIter(4, 1, vp, 1000)
	dst.ReprojectFrom(src)

	if dst.States[0] != PixelExact || dst.States[1] != PixelExact || dst.States[3] != PixelExact {
		t.Fatalf("expected escaped and SmoothConverged pixels to stay PixelExact, got states=%v", dst.States)
	}
	if dst.States[2] != PixelApprox {
		t.Fatalf("expected SmoothUnresolved pixel to become PixelApprox when MaxIter increases, got %v", dst.States[2])
	}
}

func TestMarianiSilverUnresolvedInteriorRefinesOnIterBoost(t *testing.T) {
	// Deep in Seahorse Valley every orbit needs >1000 iterations to escape.
	// At MaxIter=200 all border pixels are SmoothUnresolved; Mariani-Silver must
	// fill the interior as SmoothUnresolved (NOT SmoothConverged) so boosting
	// MaxIter and calling ReprojectFrom recomputes the entire interior instead
	// of leaving a permanent black hole.
	vp := NewViewportCenter(DDFromFloat(-0.7436438870371587), DDFromFloat(0.13182590420531197), 2e-8, 2e-8)
	low := NewFrameBufferWithIter(24, 24, vp, MinMaxIter)
	RefineBuffer(low, nil, nil)
	for i, v := range low.Vals {
		if v != SmoothUnresolved {
			t.Fatalf("low-iter pixel %d = %v, want SmoothUnresolved (%v)", i, v, SmoothUnresolved)
		}
	}

	boosted := NewFrameBufferWithIter(24, 24, vp, 8000)
	boosted.ReprojectFrom(low)
	RefineBuffer(boosted, nil, nil)

	fresh := NewFrameBufferWithIter(24, 24, vp, 8000)
	RefineBuffer(fresh, nil, nil)

	for i := range fresh.Vals {
		if boosted.States[i] != PixelExact || boosted.Vals[i] != fresh.Vals[i] {
			t.Fatalf("pixel %d after iter boost + reproject = (%v, %v), want (%v, PixelExact)",
				i, boosted.Vals[i], boosted.States[i], fresh.Vals[i])
		}
	}
}

func TestParallelFloodFillWithoutNewEvalsFlushesDirty(t *testing.T) {
	// Viewport fully inside the main cardioid, with top-level border and tile
	// borders already PixelExact SmoothConverged while tile interiors are still
	// PixelApprox: workers do zero orbit evaluations (computed == 0) when
	// flood-filling tile interiors, yet must still trigger a dirty flush.
	vp := NewViewport(-0.5, 0.0, -0.2, 0.2)
	w, h := 60, 60
	buf := NewFrameBuffer(w, h, vp)
	for i := range buf.Vals {
		buf.Vals[i] = 42.0
		buf.States[i] = PixelApprox
	}
	// Mark outer perimeter exact convergent plus one escaping outer pixel so
	// top-level border check delegates to parallel interior tiles, and mark
	// tile perimeters exact convergent so workers flood-fill with computed == 0.
	for x := range w {
		buf.Vals[x] = SmoothConverged
		buf.States[x] = PixelExact
		buf.Vals[(h-1)*w+x] = SmoothConverged
		buf.States[(h-1)*w+x] = PixelExact
	}
	for y := range h {
		buf.Vals[y*w] = SmoothConverged
		buf.States[y*w] = PixelExact
		buf.Vals[y*w+(w-1)] = SmoothConverged
		buf.States[y*w+(w-1)] = PixelExact
	}
	buf.Vals[0] = 10.0 // force top-level borderMixed -> tile workers
	for _, tile := range partitionInteriorTiles(buf) {
		for x := tile.x0; x < tile.x1; x++ {
			buf.Vals[tile.y0*w+x] = SmoothConverged
			buf.States[tile.y0*w+x] = PixelExact
			buf.Vals[(tile.y1-1)*w+x] = SmoothConverged
			buf.States[(tile.y1-1)*w+x] = PixelExact
		}
		for y := tile.y0; y < tile.y1; y++ {
			buf.Vals[y*w+tile.x0] = SmoothConverged
			buf.States[y*w+tile.x0] = PixelExact
			buf.Vals[y*w+(tile.x1-1)] = SmoothConverged
			buf.States[y*w+(tile.x1-1)] = PixelExact
		}
	}

	flushes := 0
	ok, computed := RefineBufferParallel(buf, 4, func() { flushes++ }, nil)
	if !ok || computed != 0 {
		t.Fatalf("expected ok=true computed=0, got ok=%v computed=%d", ok, computed)
	}
	if flushes < 1 {
		t.Fatalf("expected dirty flush when tile interiors flood-fill with computed=0, got %d flushes", flushes)
	}
}

func TestClampedScaleAllowsZoomBackFromAspectOverflow(t *testing.T) {
	// Wide terminal at max zoom-out can leave SpanX > MaxViewportSpan; zooming
	// back in must still be allowed while zooming further out stays blocked.
	wide := NewViewportCenter(DDFromFloat(0), DDFromFloat(0), MaxViewportSpan*1.5, MaxViewportSpan)
	if got := wide.ZoomAtCenter(2.0); got.SpanY != wide.SpanY {
		t.Fatalf("expected zoom-out at MaxViewportSpan to be blocked, got SpanY=%v", got.SpanY)
	}
	if got := wide.ZoomAtCenter(0.5); got.SpanY >= wide.SpanY {
		t.Fatalf("expected zoom-in when SpanX > MaxViewportSpan to succeed, got SpanY=%v (was %v)", got.SpanY, wide.SpanY)
	}

	// Narrow terminal at min zoom can leave SpanX < MinViewportSpan; zooming
	// back out must still be allowed while zooming further in stays blocked.
	narrow := NewViewportCenter(DDFromFloat(0), DDFromFloat(0), MinViewportSpan*0.5, MinViewportSpan)
	if got := narrow.ZoomAtCenter(0.5); got.SpanY != narrow.SpanY {
		t.Fatalf("expected zoom-in at MinViewportSpan to be blocked, got SpanY=%v", got.SpanY)
	}
	if got := narrow.ZoomAtCenter(2.0); got.SpanY <= narrow.SpanY {
		t.Fatalf("expected zoom-out when SpanX < MinViewportSpan to succeed, got SpanY=%v (was %v)", got.SpanY, narrow.SpanY)
	}

	// Approaching the bound clamps cleanly onto MinViewportSpan instead of stopping short.
	nearMin := NewViewportCenter(DDFromFloat(0), DDFromFloat(0), MinViewportSpan*1.2, MinViewportSpan*1.2)
	got := nearMin.ZoomAtCenter(0.5)
	if got.SpanY != MinViewportSpan {
		t.Fatalf("expected clamped zoom-in to hit MinViewportSpan (%v), got %v", MinViewportSpan, got.SpanY)
	}
}

func TestPanClampsCenterToMaxCenterAbs(t *testing.T) {
	vp := NewViewportCenter(DDFromFloat(MaxCenterAbs-0.5), DDFromFloat(-MaxCenterAbs+0.5), 4.0, 4.0)
	panned := vp.PannedByFraction(1.0, -1.0)
	if panned.CX.Float64() != MaxCenterAbs || panned.CY.Float64() != -MaxCenterAbs {
		t.Fatalf("PannedByFraction = (%v, %v), want (%v, %v)", panned.CX.Float64(), panned.CY.Float64(), MaxCenterAbs, -MaxCenterAbs)
	}
	again := panned.PannedByFraction(1.0, -1.0)
	if again != panned {
		t.Fatalf("panning past MaxCenterAbs changed viewport: got %+v, want %+v", again, panned)
	}

	cells := vp.PannedByCells(-100, 100, 80, 24)
	if cells.CX.Float64() != MaxCenterAbs || cells.CY.Float64() != -MaxCenterAbs {
		t.Fatalf("PannedByCells = (%v, %v), want (%v, %v)", cells.CX.Float64(), cells.CY.Float64(), MaxCenterAbs, -MaxCenterAbs)
	}
}

func TestDDFormatInfinitiesDoNotPanic(t *testing.T) {
	if got := (DD{Hi: math.Inf(1), Lo: 0}).Format(4); got != "+Inf" {
		t.Fatalf("(+Inf, 0).Format = %q, want +Inf", got)
	}
	if got := (DD{Hi: math.Inf(-1), Lo: 0}).Format(4); got != "-Inf" {
		t.Fatalf("(-Inf, 0).Format = %q, want -Inf", got)
	}
	if got := (DD{Hi: math.Inf(1), Lo: math.Inf(-1)}).Format(4); got != "NaN" {
		t.Fatalf("(+Inf, -Inf).Format = %q, want NaN", got)
	}
}

func TestViewportFromCenterDDZoomPortraitPreservesAspect(t *testing.T) {
	// Portrait terminal: screenAspect = (20/40)*0.5 = 0.25 < 1.
	vp := ViewportFromCenterDDZoom(DDFromFloat(-0.5), DDFromFloat(0), 1e30, 20, 40, DefaultCharAspect)
	gotAspect := vp.SpanX / vp.SpanY
	if math.Abs(gotAspect-0.25) > 1e-9 {
		t.Fatalf("portrait max-zoom aspect = %v, want 0.25 (SpanX=%v, SpanY=%v)", gotAspect, vp.SpanX, vp.SpanY)
	}
	if vp.SpanX < MinViewportSpan || vp.SpanY < MinViewportSpan {
		t.Fatalf("spans below MinViewportSpan: SpanX=%v SpanY=%v", vp.SpanX, vp.SpanY)
	}
}

func TestOverviewViewportDeepZoomInCurrentViewUsesDD(t *testing.T) {
	cx := DD{Hi: -0.75, Lo: 0}
	cy := DDFromFloat(0.1)
	from := NewViewportCenter(cx, cy, 1e-19, 1e-19)
	// Point shifted by 1e-18 (> from.SpanX/2) has the same float64 Hi limb as from.CX,
	// so float64 bounds would falsely classify it as inside from.
	to := NewViewportCenter(DDAddFloat(cx, 1e-18), cy, 1e-19, 1e-19)
	ov := OverviewViewport(from, to, 80, 24, DefaultCharAspect)
	if ov == from {
		t.Fatalf("expected OverviewViewport to pull out for DD-separated deep-zoom point, got unchanged from")
	}
}

func TestViewportRotationTransformsAndReprojection(t *testing.T) {
	base := DefaultViewportForSize(80, 24, DefaultCharAspect)
	rot90 := base.RotatedBy(math.Pi / 2)
	if rot90.FormatAngle() != "90°" {
		t.Fatalf("FormatAngle = %q, want 90°", rot90.FormatAngle())
	}
	if !strings.Contains(rot90.FormatStatus(), "90°") {
		t.Fatalf("FormatStatus = %q, want 90° suffix when rotated", rot90.FormatStatus())
	}
	if strings.Contains(base.FormatStatus(), "°") {
		t.Fatalf("FormatStatus = %q, expected no angle when unrotated", base.FormatStatus())
	}

	// Screen-right at +90° CW corresponds to complex-up (-im) before rotation.
	re, im := rot90.LocalToComplexOffset(1.0, 0.0)
	if math.Abs(re) > 1e-12 || math.Abs(im+1.0) > 1e-12 {
		t.Fatalf("LocalToComplexOffset(1,0) at 90° = (%v, %v), want (0, -1)", re, im)
	}
	u, vy := rot90.ComplexToLocalOffset(re, im)
	if math.Abs(u-1.0) > 1e-12 || math.Abs(vy) > 1e-12 {
		t.Fatalf("ComplexToLocalOffset round-trip = (%v, %v), want (1, 0)", u, vy)
	}

	// Panning screen-right when rotated by 90° shifts the fractal right (center moves toward +im).
	panned := rot90.PannedByCells(8, 0, 80, 24)
	if !(panned.CY.Float64() > rot90.CY.Float64()) || math.Abs(panned.CX.Float64()-rot90.CX.Float64()) > 1e-12 {
		t.Fatalf("rotated PannedByCells(8,0) center = (%v,%v), want same Re and greater Im than (%v,%v)",
			panned.CX.Float64(), panned.CY.Float64(), rot90.CX.Float64(), rot90.CY.Float64())
	}

	// ZoomAtCell preserves the complex coordinate under the anchor cell even when rotated.
	beforeRe, beforeIm := rot90.CellToComplex(60, 6, 80, 24)
	zoomed := rot90.ZoomAtCell(60, 6, 80, 24, 0.5)
	afterRe, afterIm := zoomed.CellToComplex(60, 6, 80, 24)
	if math.Abs(beforeRe-afterRe) > 1e-12 || math.Abs(beforeIm-afterIm) > 1e-12 {
		t.Fatalf("rotated ZoomAtCell moved anchor from (%v,%v) to (%v,%v)", beforeRe, beforeIm, afterRe, afterIm)
	}

	// InterpolateViewport takes the shortest angular arc across 0°.
	from := base.WithAngle(350 * math.Pi / 180)
	mid := InterpolateViewport(from, base, 0.5)
	if got := mid.FormatAngle(); got != "355°" {
		t.Fatalf("InterpolateViewport(350°, 0°, 0.5) angle = %q, want 355°", got)
	}

	// Rotated reprojection populates PixelApprox from unrotated source;
	// pure pan at same non-zero angle preserves PixelExact reuse.
	src := NewFrameBuffer(40, 40, base)
	RefineBuffer(src, nil, nil)
	dstRot := NewFrameBuffer(40, 40, base.RotatedBy(math.Pi/4))
	pop := dstRot.ReprojectFrom(src)
	if pop == 0 {
		t.Fatal("expected rotated reprojection to populate approximate preview pixels")
	}
	for _, st := range dstRot.States {
		if st == PixelExact {
			t.Fatal("expected rotated preview pixels to be PixelApprox, not PixelExact")
		}
	}

	srcRot := NewFrameBuffer(40, 40, base.RotatedBy(math.Pi/4))
	RefineBuffer(srcRot, nil, nil)
	panRot := NewFrameBuffer(40, 40, srcRot.VP.PannedByCells(-2, 0, 40, 40))
	panRot.ReprojectFrom(srcRot)
	exact := 0
	for _, st := range panRot.States {
		if st == PixelExact {
			exact++
		}
	}
	if exact == 0 {
		t.Fatal("expected pure pan while rotated to reuse PixelExact pixels")
	}

	// Deep-zoom perturbation agrees with direct DD evaluation when rotated.
	deepVP := NewViewportCenterRotated(DDFromFloat(-0.7436438870371587), DDFromFloat(0.13182590420531197), 1e-13, 1e-13, math.Pi/3)
	deepBuf := NewFrameBufferWithIter(8, 8, deepVP, 1500)
	RefineBuffer(deepBuf, nil, nil)
	for y := range 8 {
		for x := range 8 {
			re, im := deepVP.SubpixelFracToComplexDD(float64(x)+0.5, float64(y)+0.5, 8, 8)
			wantV, _ := EvalDEDD(re, im, 1500)
			gotV := deepBuf.Vals[y*8+x]
			if (gotV < 0) != (wantV < 0) || (gotV >= 0 && math.Abs(float64(gotV-wantV)) > 0.1) {
				t.Fatalf("rotated deep (%d,%d): perturbation=%v vs DD=%v", x, y, gotV, wantV)
			}
		}
	}
}
