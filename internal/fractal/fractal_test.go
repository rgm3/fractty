// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"math"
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
		gotRe := vp.SubpixelXToReal(cx, w)
		topIm := vp.SubpixelYToImag(cy*2, h*2)
		botIm := vp.SubpixelYToImag(cy*2+1, h*2)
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
	// Tall terminal (80x40) with 0.50 char aspect has physical aspect 1.0 (< 1.5):
	// should expand Y so the canonical [-2, 1] x [-1, 1] box fits without vertical stretching.
	vpTall := DefaultViewportForSize(80, 40, 0.50)
	if !almostEqual(vpTall.Width()/vpTall.Height(), (80.0/40.0)*0.50) {
		t.Fatalf("tall viewport aspect = %v, want 1.0", vpTall.Width()/vpTall.Height())
	}
	if vpTall.X0 > -2.0+eps || vpTall.X1 < 1.0-eps || vpTall.Y0 > -1.0+eps || vpTall.Y1 < 1.0-eps {
		t.Fatalf("tall viewport does not contain canonical Mandelbrot bounds: %+v", vpTall)
	}

	// Wide terminal (120x24) with 0.50 char aspect has physical aspect 2.5 (> 1.5):
	// should expand X while keeping Y = [-1, 1].
	vpWide := DefaultViewportForSize(120, 24, 0.50)
	if !almostEqual(vpWide.Width()/vpWide.Height(), (120.0/24.0)*0.50) {
		t.Fatalf("wide viewport aspect = %v, want 2.5", vpWide.Width()/vpWide.Height())
	}
	if !almostEqual(vpWide.Y0, -1.0) || !almostEqual(vpWide.Y1, 1.0) {
		t.Fatalf("wide viewport should preserve Y=[-1,1], got [%v,%v]", vpWide.Y0, vpWide.Y1)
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
		ca := vp.SubpixelXToReal(x, grid)
		for y := range grid {
			cb := vp.SubpixelYToImag(y, grid)
			got := Eval(ca, cb, DefaultMaxIter)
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

	checks := 0
	completed, computed := RefineBuffer(buf2, nil, func() bool {
		checks++
		return checks > 5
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

	// Verify EvalDD matches float64 Eval across a test grid.
	vp := DefaultViewport()
	for x := range 20 {
		re := vp.SubpixelXToReal(x, 20)
		for y := range 20 {
			im := vp.SubpixelYToImag(y, 20)
			v1 := Eval(re, im, DefaultMaxIter)
			v2 := EvalDD(DDFromFloat(re), DDFromFloat(im), DefaultMaxIter)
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
	baseIter := BaseMaxIter(DefaultViewport(), 80, 48)
	if baseIter != DefaultMaxIter {
		t.Fatalf("default view on 80x24 terminal: maxIter=%d, want %d", baseIter, DefaultMaxIter)
	}

	// Each IterDoublingDecades of magnification doubles the limit.
	deepVP := NewViewportCenter(DDFromFloat(-0.7436), DDFromFloat(0.1318), 2e-8, 2e-8)
	if got := BaseMaxIter(deepVP, 48, 48); got != 4*DefaultMaxIter {
		t.Fatalf("zoom 1e8: maxIter=%d, want %d", got, 4*DefaultMaxIter)
	}

	// Higher resolution (smaller font) behaves like extra zoom.
	hiRes := BaseMaxIter(DefaultViewport(), 800, 480)
	if !(hiRes > baseIter) {
		t.Fatalf("expected higher resolution to increase maxIter: hiRes=%d <= base=%d", hiRes, baseIter)
	}

	// Zoomed far out clamps to the floor; the deepest zoom clamps to the cap.
	if got := BaseMaxIter(NewViewport(-5e5, 5e5, -5e5, 5e5), 80, 48); got != MinMaxIter {
		t.Fatalf("far zoom-out: maxIter=%d, want %d", got, MinMaxIter)
	}
	if got := BaseMaxIter(NewViewportCenter(DDFromFloat(-0.7436), DDFromFloat(0.1318), MinViewportSpan, MinViewportSpan), 80, 48); got != MaxMaxIter {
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
