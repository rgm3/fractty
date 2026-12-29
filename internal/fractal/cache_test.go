// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"sync/atomic"
	"testing"
)

func TestCoarsePreviewMatchesFullRefineAndAvoidsDuplication(t *testing.T) {
	vp := DefaultViewport()
	const w, h, maxIter = 33, 25, 200

	ref := NewFrameBufferWithIter(w, h, vp, maxIter)
	ok, _ := RefineBufferParallel(ref, 1, nil, nil)
	if !ok {
		t.Fatal("reference refine did not complete")
	}

	buf := NewFrameBufferWithIter(w, h, vp, maxIter)
	ok, coarseComputed := CoarsePreview(buf, 0, nil)
	if !ok {
		t.Fatal("CoarsePreview did not complete")
	}
	if coarseComputed == 0 {
		t.Fatal("expected CoarsePreview to compute pixels")
	}

	// Every (2x, 2y) pixel must be PixelExact and match the full-res reference;
	// every other pixel must be PixelApprox.
	for y := range h {
		for x := range w {
			idx := y*w + x
			if x%2 == 0 && y%2 == 0 {
				if buf.States[idx] != PixelExact {
					t.Fatalf("(%d,%d) state = %v, want PixelExact", x, y, buf.States[idx])
				}
				if buf.Vals[idx] != ref.Vals[idx] || buf.Dists[idx] != ref.Dists[idx] {
					t.Fatalf("(%d,%d) mismatch: got (%v,%v), want (%v,%v)",
						x, y, buf.Vals[idx], buf.Dists[idx], ref.Vals[idx], ref.Dists[idx])
				}
			} else if buf.States[idx] != PixelApprox {
				t.Fatalf("(%d,%d) state = %v, want PixelApprox", x, y, buf.States[idx])
			}
		}
	}

	// Full refine after CoarsePreview must skip all already-exact (2x, 2y) pixels.
	ok, refineComputed := RefineBuffer(buf, nil, nil)
	if !ok {
		t.Fatal("RefineBuffer after CoarsePreview did not complete")
	}
	if refineComputed >= w*h-coarseComputed+1 {
		t.Fatalf("RefineBuffer recomputed too many pixels: coarse=%d, refine=%d, total=%d",
			coarseComputed, refineComputed, w*h)
	}
	for i := range w * h {
		if buf.States[i] != PixelExact {
			t.Fatalf("pixel %d state = %v after refine, want PixelExact", i, buf.States[i])
		}
		if buf.Vals[i] != ref.Vals[i] {
			t.Fatalf("pixel %d val = %v, want %v", i, buf.Vals[i], ref.Vals[i])
		}
	}
}

func TestFrameCacheGlyphSwitchingExactHit(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	vp := DefaultViewport()
	const maxIter = 200

	// Simulate cycling across ascii (1x1), half (1x2), quad (2x2), braille (2x4)
	// on a 20x10 terminal.
	sizes := [][2]int{{20, 10}, {20, 20}, {40, 20}, {40, 40}}
	for _, sz := range sizes {
		buf := NewFrameBufferWithIter(sz[0], sz[1], vp, maxIter)
		RefineBuffer(buf, nil, nil)
		cache.Put(buf)
	}

	if cache.Len() != len(sizes) {
		t.Fatalf("cache.Len() = %d, want %d", cache.Len(), len(sizes))
	}

	// Switching back to any previously visited glyph resolution should be an
	// instant exact hit requiring zero Mandelbrot evaluations.
	for _, sz := range sizes {
		dst := NewFrameBufferWithIter(sz[0], sz[1], vp, maxIter)
		pop, hit := cache.RestoreExact(dst)
		if !hit {
			t.Fatalf("size %dx%d: expected exact cache hit", sz[0], sz[1])
		}
		if pop != sz[0]*sz[1] {
			t.Fatalf("size %dx%d: populated = %d, want %d", sz[0], sz[1], pop, sz[0]*sz[1])
		}
		ok, computed := RefineBuffer(dst, nil, nil)
		if !ok || computed != 0 {
			t.Fatalf("size %dx%d: expected 0 recomputed pixels after cache hit, got ok=%v computed=%d",
				sz[0], sz[1], ok, computed)
		}
	}
}

func TestFrameCacheByteBudgetEvictsLRU(t *testing.T) {
	// Each 10x10 base buffer is 100 * 9 = 900 bytes; budget 2000 holds at most 2.
	const budget = 2000
	cache := NewFrameCache(budget)

	vp1 := DefaultViewport()
	vp2 := vp1.ZoomAtCenter(0.5)
	vp3 := vp2.ZoomAtCenter(0.5)
	vp4 := vp3.ZoomAtCenter(0.5)

	put := func(vp Viewport) {
		b := NewFrameBufferWithIter(10, 10, vp, 100)
		RefineBuffer(b, nil, nil)
		cache.Put(b)
	}

	put(vp1)
	put(vp2)
	put(vp3) // evicts vp1

	if cache.Len() != 2 || cache.Bytes() > budget {
		t.Fatalf("len=%d bytes=%d (budget=%d), want len=2 bytes<=budget", cache.Len(), cache.Bytes(), budget)
	}
	if _, hit := cache.RestoreExact(NewFrameBufferWithIter(10, 10, vp1, 100)); hit {
		t.Fatal("expected vp1 to be evicted")
	}

	// Touch vp2 (older of the two remaining), then insert vp4 -> vp3 should be evicted.
	if _, hit := cache.RestoreExact(NewFrameBufferWithIter(10, 10, vp2, 100)); !hit {
		t.Fatal("expected vp2 hit before eviction")
	}
	put(vp4)

	if _, hit := cache.RestoreExact(NewFrameBufferWithIter(10, 10, vp2, 100)); !hit {
		t.Fatal("expected touched vp2 to remain in cache")
	}
	if _, hit := cache.RestoreExact(NewFrameBufferWithIter(10, 10, vp3, 100)); hit {
		t.Fatal("expected untouched vp3 to be evicted")
	}

	// Oversized buffer and empty/approx-only buffer must be ignored.
	big := NewFrameBufferWithIter(30, 30, vp1, 100) // 900*9 = 8100 > budget
	RefineBuffer(big, nil, nil)
	cache.Put(big)
	if cache.Bytes() > budget {
		t.Fatalf("oversized buffer exceeded budget: %d > %d", cache.Bytes(), budget)
	}

	approxOnly := NewFrameBufferWithIter(10, 10, vp1, 100)
	for i := range approxOnly.States {
		approxOnly.States[i] = PixelApprox
	}
	before := cache.Len()
	cache.Put(approxOnly)
	if cache.Len() != before {
		t.Fatal("approx-only buffer should not be cached")
	}
}

func TestFrameCacheMultiSourceZoomOutReprojection(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	vpWide := DefaultViewport()
	vpZoom := vpWide.ZoomAtCenter(0.25)
	vpMid := vpWide.ZoomAtCenter(0.5)

	bufWide := NewFrameBufferWithIter(24, 24, vpWide, 200)
	RefineBuffer(bufWide, nil, nil)
	cache.Put(bufWide)

	bufZoom := NewFrameBufferWithIter(24, 24, vpZoom, 200)
	RefineBuffer(bufZoom, nil, nil)
	cache.Put(bufZoom)

	// Reprojecting into an intermediate zoom-out viewport must populate every
	// pixel (outer borders from vpWide, center from vpZoom).
	dst := NewFrameBufferWithIter(24, 24, vpMid, 200)
	if pop := cache.ReprojectInto(dst); pop == 0 {
		t.Fatal("expected ReprojectInto to populate dst")
	}
	for i, st := range dst.States {
		if st == PixelEmpty {
			t.Fatalf("pixel %d remained PixelEmpty after multi-source zoom-out reprojection", i)
		}
	}
}

func TestFrameCacheHigherMaxIterPreservesEscapedAndConverged(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	vp := DefaultViewport()

	src := NewFrameBufferWithIter(4, 1, vp, 100)
	src.Vals = []float32{12.5, SmoothConverged, SmoothUnresolved, 42.0}
	src.Dists = []float32{3.0, 0, 0, 1.0}
	src.States = []PixelState{PixelExact, PixelExact, PixelExact, PixelExact}
	cache.Put(src)

	// Lower MaxIter must not hit exact cache.
	lower := NewFrameBufferWithIter(4, 1, vp, 50)
	if _, hit := cache.RestoreExact(lower); hit {
		t.Fatal("expected RestoreExact miss when dst.MaxIter < cached.MaxIter")
	}

	// Higher MaxIter must preserve escaped and SmoothConverged as PixelExact
	// and demote SmoothUnresolved to PixelApprox.
	higher := NewFrameBufferWithIter(4, 1, vp, 200)
	pop, hit := cache.RestoreExact(higher)
	if !hit || pop != 4 {
		t.Fatalf("RestoreExact(higher) = (%d, %v), want (4, true)", pop, hit)
	}
	wantStates := []PixelState{PixelExact, PixelExact, PixelApprox, PixelExact}
	for i, want := range wantStates {
		if higher.States[i] != want {
			t.Fatalf("pixel %d state = %v, want %v", i, higher.States[i], want)
		}
	}
}

func TestFrameCacheDoesNotOverwriteCompleteWithPartial(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	vp := DefaultViewport()

	full := NewFrameBufferWithIter(16, 16, vp, 200)
	RefineBuffer(full, nil, nil)
	cache.Put(full)

	partial := NewFrameBufferWithIter(16, 16, vp, 200)
	partial.Vals[0] = 5.0
	partial.States[0] = PixelExact
	cache.Put(partial)

	dst := NewFrameBufferWithIter(16, 16, vp, 200)
	pop, hit := cache.RestoreExact(dst)
	if !hit || pop != 16*16 {
		t.Fatalf("expected full cached frame to be preserved, got pop=%d hit=%v", pop, hit)
	}
}

func TestFrameCacheLookupViewport(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	vp := DefaultViewport()

	small := NewFrameBufferWithIter(16, 16, vp, 200)
	RefineBuffer(small, nil, nil)
	cache.Put(small)

	large := NewFrameBufferWithIter(32, 32, vp, 200)
	RefineBuffer(large, nil, nil)
	cache.Put(large)

	got := cache.LookupViewport(vp)
	if got == nil || got.W != 32 || got.H != 32 {
		t.Fatalf("LookupViewport returned %v, want 32x32 buffer", got)
	}
}

func TestFrameCacheReprojectPrioritizesSameScaleOverDeepZooms(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	const w, h, maxIter = 20, 20, 200

	vpWide := DefaultViewport()
	vpMid := vpWide.ZoomAtCenter(0.5)
	put := func(vp Viewport) {
		b := NewFrameBufferWithIter(w, h, vp, maxIter)
		RefineBuffer(b, nil, nil)
		cache.Put(b)
	}

	put(vpWide)
	put(vpMid)
	// Populate more than maxReprojectSources deeper zooms inside vpMid.
	z := vpMid
	for range 5 {
		z = z.ZoomAtCenter(0.5)
		put(z)
	}

	// Pan by 2 subpixels at vpMid's scale: overlapping 18x20 region must be
	// PixelExact (reused from vpMid, not crowded out by deep zooms), and the
	// newly exposed 2x20 strip must be filled from vpWide as PixelApprox.
	vpPanned := vpMid.PannedByCells(-2, 0, w, h)
	dst := NewFrameBufferWithIter(w, h, vpPanned, maxIter)
	pop := cache.ReprojectInto(dst)
	if pop != w*h {
		t.Fatalf("ReprojectInto populated = %d, want %d (must not double-count or leave gaps)", pop, w*h)
	}

	exactCount := 0
	for _, st := range dst.States {
		if st == PixelExact {
			exactCount++
		}
	}
	wantExact := (w - 2) * h
	if exactCount != wantExact {
		t.Fatalf("exact pixels = %d, want %d (same-scale pan neighbor was crowded out)", exactCount, wantExact)
	}
}

func TestFrameCacheReprojectExtraPreservesSSAndScaleOrder(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	const w, h, maxIter = 16, 16, 200

	vp := DefaultViewport()
	prev := NewFrameBufferWithIter(w, h, vp, maxIter)
	RefineBuffer(prev, nil, nil)
	// Cache base-only prev first, then populate Quincunx corners on live prev.
	cache.Put(prev)
	prev.EnsureSS()
	cw := w + 1
	for _, cIdx := range []int{5*cw + 5, 5*cw + 6, 6*cw + 5, 6*cw + 6} {
		prev.CornerVals[cIdx] = 1.5
		prev.CornerDists[cIdx] = 0.2
		prev.CornerStates[cIdx] = PixelExact
	}
	prev.HasSS[5*w+5] = true

	// Pan by 1 pixel right (viewport shifts left by 1 pixel -> src (5,5) maps to dst (6,5)).
	dst := NewFrameBufferWithIter(w, h, vp.PannedByCells(1, 0, w, h), maxIter)
	cache.ReprojectInto(dst, prev)
	if dst.States[5*w+6] != PixelExact || len(dst.HasSS) == 0 || !dst.HasSS[5*w+6] || !dst.HasAllCornersExact(6, 5) {
		t.Fatalf("expected live prevBuf to preserve PixelExact and Quincunx SS on pan, got state=%v hasSS=%v corners=%v",
			dst.States[5*w+6], len(dst.HasSS) > 0 && dst.HasSS[5*w+6], dst.HasAllCornersExact(6, 5))
	}

	// Approx-only finer prevBuf (not in cache) must not be overwritten by coarser cached vp.
	vpWide := DefaultViewport()
	vpZoom := vpWide.ZoomAtCenter(0.5)
	vpMid := vpWide.ZoomAtCenter(0.75)

	cache2 := NewFrameCache(DefaultFrameCacheBytes)
	wide := NewFrameBufferWithIter(w, h, vpWide, maxIter)
	for i := range wide.Vals {
		wide.Vals[i] = 1.0
		wide.States[i] = PixelExact
	}
	cache2.Put(wide)

	approxFiner := NewFrameBufferWithIter(w, h, vpZoom, maxIter)
	for i := range approxFiner.Vals {
		approxFiner.Vals[i] = 99.0
		approxFiner.States[i] = PixelApprox
	}

	dst2 := NewFrameBufferWithIter(w, h, vpMid, maxIter)
	cache2.ReprojectInto(dst2, approxFiner)
	centerVal := dst2.Vals[(h/2)*w+(w/2)]
	if centerVal != 99.0 {
		t.Fatalf("center val = %v, want 99.0 from finer approx prevBuf (coarser cache overwrote it)", centerVal)
	}
}

func TestFrameCachePutProtectsCompleteHighIterFromPartialLowerIter(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	vp := DefaultViewport()
	const w, h = 16, 16

	high := NewFrameBufferWithIter(w, h, vp, 400)
	RefineBuffer(high, nil, nil)
	cache.Put(high)

	// A partial lower-MaxIter buffer must not clobber the complete 400-iter entry.
	partialLow := NewFrameBufferWithIter(w, h, vp, 200)
	partialLow.Vals[0] = 3.0
	partialLow.States[0] = PixelExact
	cache.Put(partialLow)

	dstHigh := NewFrameBufferWithIter(w, h, vp, 400)
	if pop, hit := cache.RestoreExact(dstHigh); !hit || pop != w*h {
		t.Fatalf("complete high-MaxIter entry was clobbered by partial lower-MaxIter Put: pop=%d hit=%v", pop, hit)
	}

	// A complete lower-MaxIter buffer (e.g. user intentionally lowered manual MaxIter)
	// should replace it.
	fullLow := NewFrameBufferWithIter(w, h, vp, 200)
	RefineBuffer(fullLow, nil, nil)
	cache.Put(fullLow)

	dstLow := NewFrameBufferWithIter(w, h, vp, 200)
	if pop, hit := cache.RestoreExact(dstLow); !hit || pop != w*h {
		t.Fatalf("expected complete lower-MaxIter Put to replace entry: pop=%d hit=%v", pop, hit)
	}
}

func TestFrameBufferLazySSAllocation(t *testing.T) {
	vp := DefaultViewport()
	buf := NewFrameBufferWithIter(16, 16, vp, 200)
	if buf.HasSS != nil || buf.CornerVals != nil || buf.CornerDists != nil || buf.CornerStates != nil {
		t.Fatal("expected NewFrameBufferWithIter to defer SS array allocation")
	}
	RefineBuffer(buf, nil, nil)
	if buf.HasSS != nil {
		t.Fatal("expected RefineBuffer not to allocate SS arrays")
	}

	// Reprojecting from a non-SS buffer must not allocate SS arrays.
	panned := NewFrameBufferWithIter(16, 16, vp.PannedByCells(1, 0, 16, 16), 200)
	panned.ReprojectFrom(buf)
	if panned.HasSS != nil {
		t.Fatal("expected ReprojectFrom non-SS source not to allocate SS arrays")
	}

	// SupersampleEdges allocates SS arrays only when edge pixels exist.
	ok, ssCount := SupersampleEdges(buf, 1, nil, nil)
	if !ok || ssCount == 0 || len(buf.HasSS) != 16*16 || len(buf.CornerStates) != 17*17 {
		t.Fatalf("expected SupersampleEdges to lazily allocate Quincunx SS arrays, ok=%v ssCount=%d len(HasSS)=%d len(CornerStates)=%d",
			ok, ssCount, len(buf.HasSS), len(buf.CornerStates))
	}
}

func TestFrameCacheStoresSSAndStripsBeforeEvictingBase(t *testing.T) {
	const w, h, maxIter = 16, 16, 200
	baseBytes := w * h * basePixelBytes
	ssBytes := (w+1)*(h+1)*cornerPixelBytes + w*h*hasSSPixelBytes
	// Budget fits 2 base buffers + 1 SS grid (so inserting a 2nd AA frame strips
	// AA from the 1st frame instead of evicting its base pixels).
	budget := 2*baseBytes + ssBytes
	cache := NewFrameCache(budget)

	vp1 := DefaultViewport()
	vp2 := vp1.PannedByCells(4, 0, w, h)

	b1 := NewFrameBufferWithIter(w, h, vp1, maxIter)
	RefineBuffer(b1, nil, nil)
	cache.Put(b1) // base-only initially
	ok, corners1 := SupersampleEdges(b1, 2, nil, nil)
	if !ok || corners1 == 0 {
		t.Fatalf("expected SupersampleEdges to compute corners for b1, got ok=%v corners=%d", ok, corners1)
	}
	cache.Put(b1) // upgrades existing entry with AA

	// Restoring vp1 immediately yields SSDone=true and zero further AA work.
	r1 := NewFrameBufferWithIter(w, h, vp1, maxIter)
	if _, hit := cache.RestoreExact(r1); !hit || !r1.SSDone {
		t.Fatalf("expected vp1 exact restore with SSDone=true, got hit=%v SSDone=%v", hit, r1.SSDone)
	}
	if ok, extra := SupersampleEdges(r1, 2, nil, nil); !ok || extra != 0 {
		t.Fatalf("expected 0 extra corners on cached AA frame, got ok=%v extra=%d", ok, extra)
	}

	// Insert a 2nd full-AA frame: vp1's AA should be stripped while vp1's base remains cached.
	b2 := NewFrameBufferWithIter(w, h, vp2, maxIter)
	RefineBuffer(b2, nil, nil)
	SupersampleEdges(b2, 2, nil, nil)
	cache.Put(b2)

	if cache.Len() != 2 || cache.Bytes() > budget {
		t.Fatalf("len=%d bytes=%d (budget=%d), want 2 entries within budget", cache.Len(), cache.Bytes(), budget)
	}
	r1After := NewFrameBufferWithIter(w, h, vp1, maxIter)
	if pop, hit := cache.RestoreExact(r1After); !hit || pop != w*h || r1After.SSDone {
		t.Fatalf("expected vp1 base preserved with AA stripped, got pop=%d hit=%v SSDone=%v", pop, hit, r1After.SSDone)
	}
	r2 := NewFrameBufferWithIter(w, h, vp2, maxIter)
	if _, hit := cache.RestoreExact(r2); !hit || !r2.SSDone {
		t.Fatalf("expected newest vp2 to keep SSDone=true, got hit=%v SSDone=%v", hit, r2.SSDone)
	}
}

func TestFrameCachePanBackAndForthReusesBaseAndAA(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	const w, h, maxIter = 32, 32, 200

	vpA := DefaultViewport()
	vpB := vpA.PannedByCells(w/2, 0, w, h)

	// Render and cache A with full AA.
	bufA := NewFrameBufferWithIter(w, h, vpA, maxIter)
	RefineBuffer(bufA, nil, nil)
	SupersampleEdges(bufA, 2, nil, nil)
	cache.Put(bufA)

	// Pan half a screen to B, refine + AA, and cache B.
	bufB := NewFrameBufferWithIter(w, h, vpB, maxIter)
	cache.ReprojectInto(bufB, bufA)
	RefineBuffer(bufB, nil, nil)
	SupersampleEdges(bufB, 2, nil, nil)
	cache.Put(bufB)

	// Pan to an intermediate offset between A and B: combining cached A + live B
	// must cover 100% of pixels as PixelExact and require 0 base evaluations and
	// 0 new AA corner evaluations.
	vpMid := vpA.PannedByCells(w/4, 0, w, h)
	bufMid := NewFrameBufferWithIter(w, h, vpMid, maxIter)
	cache.ReprojectInto(bufMid, bufB)
	if !bufMid.IsComplete() {
		t.Fatalf("expected intermediate pan between cached A and B to be 100%% PixelExact")
	}
	if ok, computed := RefineBuffer(bufMid, nil, nil); !ok || computed != 0 {
		t.Fatalf("expected 0 base recomputations on cached strip, got ok=%v computed=%d", ok, computed)
	}
	if ok, corners := SupersampleEdges(bufMid, 2, nil, nil); !ok || corners != 0 {
		t.Fatalf("expected 0 new AA corner evaluations on cached strip, got ok=%v corners=%d", ok, corners)
	}
}

func TestFrameCacheReprojectNeverCrowdsOutLivePrevBuf(t *testing.T) {
	cache := NewFrameCache(DefaultFrameCacheBytes)
	const w, h, maxIter = 20, 20, 200
	vp0 := DefaultViewport()

	// Insert more than maxReprojectSources partial frames clustered near dst.
	for dx := 1; dx <= maxReprojectSources+3; dx++ {
		b := NewFrameBufferWithIter(w, h, vp0.PannedByCells(dx, 0, w, h), maxIter)
		// Only 1 exact pixel so they are nearly empty.
		b.Vals[0] = 5.0
		b.States[0] = PixelExact
		cache.Put(b)
	}

	// Live prevBuf is farther away (lower geometric overlap) but complete with AA.
	prev := NewFrameBufferWithIter(w, h, vp0.PannedByCells(-4, 0, w, h), maxIter)
	RefineBuffer(prev, nil, nil)
	SupersampleEdges(prev, 2, nil, nil)

	dst := NewFrameBufferWithIter(w, h, vp0.PannedByCells(2, 0, w, h), maxIter)
	cache.ReprojectInto(dst, prev)

	exactFromPrev := 0
	for _, st := range dst.States {
		if st == PixelExact {
			exactFromPrev++
		}
	}
	// Shift from -4 to +2 is 6 columns, so at least (w-6)*h = 280 exact pixels must survive from prev.
	if exactFromPrev < (w-6)*h {
		t.Fatalf("live prevBuf was crowded out: got %d exact pixels, want >= %d", exactFromPrev, (w-6)*h)
	}
	if len(dst.CornerStates) == 0 {
		t.Fatal("expected live prevBuf to transfer Quincunx AA corners despite many cached frames")
	}
}

func TestReprojectFromHigherMaxIterPreservesResolvedCorners(t *testing.T) {
	const w, h = 8, 8
	vp := DefaultViewport()
	src := NewFrameBufferWithIter(w, h, vp, 100)
	for i := range src.States {
		src.Vals[i] = 12.0
		src.States[i] = PixelExact
	}
	src.EnsureSS()
	cw := w + 1
	// Pixel (2, 2): all 4 corners resolved -> should keep HasSS.
	for _, cIdx := range []int{2*cw + 2, 2*cw + 3, 3*cw + 2, 3*cw + 3} {
		src.CornerVals[cIdx] = 15.0
		src.CornerStates[cIdx] = PixelExact
	}
	src.HasSS[2*w+2] = true
	// Pixel (5, 5): one corner SmoothUnresolved -> must drop that corner and HasSS.
	for _, cIdx := range []int{5*cw + 5, 5*cw + 6, 6*cw + 5} {
		src.CornerVals[cIdx] = 15.0
		src.CornerStates[cIdx] = PixelExact
	}
	src.CornerVals[6*cw+6] = SmoothUnresolved
	src.CornerStates[6*cw+6] = PixelExact
	src.HasSS[5*w+5] = true

	dst := NewFrameBufferWithIter(w, h, vp, 200)
	dst.ReprojectFrom(src)
	if !dst.HasSS[2*w+2] || !dst.HasAllCornersExact(2, 2) {
		t.Fatal("expected resolved Quincunx pixel (2,2) to preserve HasSS and corners across MaxIter increase")
	}
	if dst.HasSS[5*w+5] || dst.CornerStates[6*cw+6] == PixelExact {
		t.Fatal("expected unresolved corner at (6,6) to be dropped across MaxIter increase")
	}
	if dst.CornerStates[5*cw+5] != PixelExact {
		t.Fatal("expected resolved sibling corner (5,5) to be preserved across MaxIter increase")
	}
}

func TestFovealSortScalesByComplexSubpixelSize(t *testing.T) {
	// Simulate quad mode on a square physical viewport (SpanX == SpanY) where
	// subpixels are 2x narrower horizontally than vertically (W = 200, H = 100).
	// A tile 48 subpixels right of center is 0.24*Span away; a tile 36 subpixels
	// below center is 0.36*Span away, so the horizontal tile must sort first.
	vp := NewViewportCenter(DDFromFloat(0), DDFromFloat(0), 2.0, 2.0)
	buf := NewFrameBufferWithIter(200, 100, vp, 100)
	for i := range buf.States {
		buf.States[i] = PixelExact
	}
	// Mark one pixel non-exact in tile (145, 49) [center ~157, dx=+57 -> 0.57]
	// and one in tile (97, 73) [center ~85, dy=+35 -> 0.70].
	horizX, horizY := 145, 49
	vertX, vertY := 97, 73
	buf.States[horizY*buf.W+horizX] = PixelEmpty
	buf.States[vertY*buf.W+vertX] = PixelEmpty

	tiles := partitionInteriorTiles(buf)
	if len(tiles) != 2 {
		t.Fatalf("got %d tiles, want 2", len(tiles))
	}
	if tiles[0].x0 > horizX || horizX >= tiles[0].x1 || tiles[0].y0 > horizY || horizY >= tiles[0].y1 {
		t.Fatalf("expected closer physical horizontal tile first, got %+v then %+v", tiles[0], tiles[1])
	}
}

func TestRefineBufferSkipsFlushesAfterCancel(t *testing.T) {
	vp := DefaultViewport()
	buf := NewFrameBufferWithIter(32, 32, vp, 500)
	var calls atomic.Int64
	flushes := 0
	isCancelled := func() bool {
		return calls.Add(1) > 5
	}
	ok, _ := RefineBufferParallel(buf, 2, func() { flushes++ }, isCancelled)
	if ok {
		t.Fatal("expected RefineBufferParallel to cancel")
	}
	if flushes != 0 {
		t.Fatalf("expected 0 flushes after cancellation, got %d", flushes)
	}
}

func TestCoarsePreviewPreservesExistingApproxNeighbors(t *testing.T) {
	vp := DefaultViewport()
	buf := NewFrameBufferWithIter(8, 8, vp, 200)
	// Seed (1,0) as an existing PixelApprox from a prior reprojection.
	buf.Vals[1] = 123.5
	buf.Dists[1] = 4.0
	buf.States[1] = PixelApprox

	ok, _ := CoarsePreview(buf, 0, nil)
	if !ok {
		t.Fatal("CoarsePreview did not complete")
	}
	if buf.States[1] != PixelApprox || buf.Vals[1] != 123.5 {
		t.Fatalf("CoarsePreview overwrote existing PixelApprox neighbor (1,0): state=%v val=%v, want (PixelApprox, 123.5)",
			buf.States[1], buf.Vals[1])
	}
	// Empty neighbor (0,1) should still receive the coarse splat.
	if buf.States[buf.W] != PixelApprox {
		t.Fatalf("expected empty neighbor (0,1) to be filled as PixelApprox, got %v", buf.States[buf.W])
	}
	// Stale SmoothUnresolved PixelApprox neighbor must be replaced when resolved.
	buf2 := NewFrameBufferWithIter(8, 8, vp, 200)
	buf2.Vals[1] = SmoothUnresolved
	buf2.States[1] = PixelApprox
	if ok, _ := CoarsePreview(buf2, 0, nil); !ok {
		t.Fatal("CoarsePreview (unresolved neighbor) did not complete")
	}
	if buf2.Vals[1] == SmoothUnresolved {
		t.Fatal("expected resolved CoarsePreview sample to replace stale SmoothUnresolved PixelApprox neighbor")
	}
}

func TestSupersampleEdgesMarksDirtyPixelsForReusedCorners(t *testing.T) {
	vp := DefaultViewport()
	buf := NewFrameBufferWithIter(16, 16, vp, 200)
	RefineBuffer(buf, nil, nil)
	ok, computed := SupersampleEdges(buf, 2, nil, nil)
	if !ok || computed == 0 {
		t.Fatalf("initial SupersampleEdges failed: ok=%v computed=%d", ok, computed)
	}

	// Simulate pan reuse where all 4 corners of edge pixels are already exact
	// but HasSS / SSDone have not yet been marked.
	clear(buf.HasSS)
	buf.SSDone = false
	buf.EnableDirtyTracking()
	buf.ClearDirty()
	if buf.HasDirty() {
		t.Fatal("expected HasDirty() == false after ClearDirty()")
	}

	ok, extra := SupersampleEdges(buf, 2, nil, nil)
	if !ok || extra != 0 || !buf.SSDone {
		t.Fatalf("expected reused-corner SupersampleEdges to complete with 0 extra corners, got ok=%v extra=%d SSDone=%v",
			ok, extra, buf.SSDone)
	}
	if !buf.HasDirty() {
		t.Fatal("expected HasDirty() == true after enabling HasSS from reused corners")
	}
}

// TestReprojectDoesNotClobberResolvedApproxWithUnderIteratedUnresolved guards
// against a finer-scale, lower-MaxIter buffer (e.g. a deep-zoom animation frame
// computed at BaseMaxIter where every pixel hits the limit as SmoothUnresolved)
// overwriting valid escaped approximations from a higher-MaxIter cached frame.
func TestReprojectDoesNotClobberResolvedApproxWithUnderIteratedUnresolved(t *testing.T) {
	vpCoarse := DefaultViewport()
	vpMid := vpCoarse.ZoomAtCenter(0.75)
	vpFine := vpCoarse.ZoomAtCenter(0.5)

	const w, h = 16, 16
	// High-MaxIter coarse cached buffer with resolved escaped pixels.
	cached := NewFrameBufferWithIter(w, h, vpCoarse, 40000)
	for i := range cached.Vals {
		cached.Vals[i] = 25000.5
		cached.Dists[i] = 1.0
		cached.States[i] = PixelExact
	}

	// Lower-MaxIter finer live buffer that is completely SmoothUnresolved (black).
	underIter := NewFrameBufferWithIter(w, h, vpMid, 6000)
	for i := range underIter.Vals {
		underIter.Vals[i] = SmoothUnresolved
		underIter.Dists[i] = 0
		underIter.States[i] = PixelApprox
	}

	cache := NewFrameCache(DefaultFrameCacheBytes)
	cache.Put(cached)

	dst := NewFrameBufferWithIter(w, h, vpFine, 40000)
	pop := cache.ReprojectInto(dst, underIter)
	if pop != w*h {
		t.Fatalf("populated = %d, want %d", pop, w*h)
	}
	for i, v := range dst.Vals {
		if v == SmoothUnresolved {
			t.Fatalf("pixel %d was clobbered by under-iterated SmoothUnresolved", i)
		}
		if v != 25000.5 {
			t.Fatalf("pixel %d val = %v, want 25000.5", i, v)
		}
	}
}
