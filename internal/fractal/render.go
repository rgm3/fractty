// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"cmp"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const (
	ProgressiveFlushInterval = 33 * time.Millisecond
	RenderTileSize           = 24
	minSubRectSize           = 4
	borderChunkSize          = 32
	ssChunkSize              = 64

	// EdgeDistPx flags escaped pixels closer than this many pixels to the set
	// boundary (by distance estimate) for Quincunx anti-aliasing: a filament
	// passes through or right next to them, so a single sample is unreliable.
	// Deliberately aligned with palette.EdgeShadeWidthPx (0.25) so AA covers the
	// same sub-pixel filament band that edge shading darkens.
	EdgeDistPx = 0.25
)

// pixelEvaluator evaluates subpixels of a (w x h)-pixel rendering of vp,
// choosing float64 or double-double arithmetic and converting distance
// estimates from complex-plane units into pixels.
type pixelEvaluator struct {
	vp       Viewport
	w, h     int
	limit    int
	deep     bool
	invPixel float64 // pixels per complex-plane unit
	step     int     // subpixel stride (1 for full-res, 2 for aligned half-res)
	ref      *refOrbit
	saved    map[int]orbitState // read-only during a refine pass
}

func newPixelEvaluator(buf *FrameBuffer, isCancelled func() bool) (pixelEvaluator, bool) {
	if isCancelled != nil && isCancelled() {
		return pixelEvaluator{}, false
	}
	deep := buf.VP.NeedsDeepPrecisionForSize(buf.W, buf.H)
	// For deep zooms, reuse or lazily extend the buffer's double-double
	// reference orbit across CoarsePreview, RefineBuffer, SupersampleEdges,
	// and auto-iteration boosts.
	var ref *refOrbit
	var saved map[int]orbitState
	if deep && buf.MaxIter > 0 {
		if buf.ref != nil {
			if !buf.ref.extendCancel(buf.MaxIter, isCancelled) {
				return pixelEvaluator{}, false
			}
			if buf.ref.escaped && !buf.ref.probed && buf.ref.maxRef < buf.MaxIter/4 {
				nextRef, ok := selectRefOrbitCancel(buf.VP, buf.MaxIter, isCancelled)
				if !ok {
					return pixelEvaluator{}, false
				}
				buf.ref = nextRef
			}
		} else {
			nextRef, ok := selectRefOrbitCancel(buf.VP, buf.MaxIter, isCancelled)
			if !ok {
				return pixelEvaluator{}, false
			}
			buf.ref = nextRef
		}
		if buf.ref != nil && buf.ref.maxRef > 0 {
			ref = buf.ref
			if buf.unresolvedRef == ref && len(buf.unresolved) > 0 {
				saved = buf.unresolved
			}
		}
	}
	return pixelEvaluator{
		vp:       buf.VP,
		w:        buf.W,
		h:        buf.H,
		limit:    buf.MaxIter,
		deep:     deep,
		invPixel: 1.0 / buf.PixelSize(),
		step:     1,
		ref:      ref,
		saved:    saved,
	}, true
}

// evalAt evaluates full-resolution pixel (x, y), resuming from e.saved when
// available and returning a saved *orbitState if the pixel hits limit.
func (e pixelEvaluator) evalAt(x, y int, isCancelled func() bool) (float32, float32, *orbitState, bool) {
	if e.ref != nil && e.step == 1 {
		var resume *orbitState
		if e.saved != nil {
			if st, ok := e.saved[y*e.w+x]; ok {
				resume = &st
			}
		}
		u := ((float64(x)+0.5)/float64(e.w) - 0.5) * e.vp.SpanX
		vy := ((float64(y)+0.5)/float64(e.h) - 0.5) * e.vp.SpanY
		dRe, dIm := e.vp.LocalToComplexOffset(u, vy)
		dca := dRe - e.ref.offX
		dcb := dIm - e.ref.offY
		v, dist, st, ok := e.ref.evalResume(dca, dcb, e.limit, resume, isCancelled)
		if !ok {
			return 0, 0, nil, false
		}
		return v, float32(min(dist*e.invPixel, MaxDistPx)), st, true
	}
	v, d, ok := e.at(x, y, isCancelled)
	return v, d, nil, ok
}

// at evaluates the center of subpixel (x*step, y*step). Returns ok=false if
// cancelled mid-orbit.
func (e pixelEvaluator) at(x, y int, isCancelled func() bool) (float32, float32, bool) {
	return e.atFrac(float64(x*e.step)+0.5, float64(y*e.step)+0.5, isCancelled)
}

// atFrac evaluates a fractional subpixel coordinate (pixel centers are at +0.5).
// Returns ok=false if cancelled mid-orbit.
func (e pixelEvaluator) atFrac(px, py float64, isCancelled func() bool) (float32, float32, bool) {
	var v float32
	var dist float64
	if e.ref != nil {
		u := (px/float64(e.w) - 0.5) * e.vp.SpanX
		vy := (py/float64(e.h) - 0.5) * e.vp.SpanY
		dRe, dIm := e.vp.LocalToComplexOffset(u, vy)
		dca := dRe - e.ref.offX
		dcb := dIm - e.ref.offY
		var ok bool
		v, dist, ok = e.ref.evalCancel(dca, dcb, e.limit, isCancelled)
		if !ok {
			return 0, 0, false
		}
	} else {
		re, im := e.vp.SubpixelFracToComplexDD(px, py, e.w, e.h)
		if e.deep {
			v, dist = EvalDEDD(re, im, e.limit)
		} else {
			v, dist = EvalDE(re.Float64(), im.Float64(), e.limit)
		}
	}
	return v, float32(min(dist*e.invPixel, MaxDistPx)), true
}

// pixelSpan is a strided view of per-pixel buffers (the full framebuffer or an
// isolated per-tile copy).
type pixelSpan struct {
	vals, dists []float32
	states      []PixelState
}

func (p pixelSpan) set(idx int, v, d float32) {
	p.vals[idx] = v
	p.dists[idx] = d
	p.states[idx] = PixelExact
}

func (p pixelSpan) copyRectFrom(dstStride, dstX, dstY int, src pixelSpan, srcStride, srcX, srcY, w, h int) {
	for y := range h {
		dstOff := (dstY+y)*dstStride + dstX
		srcOff := (srcY+y)*srcStride + srcX
		copy(p.vals[dstOff:dstOff+w], src.vals[srcOff:srcOff+w])
		copy(p.dists[dstOff:dstOff+w], src.dists[srcOff:srcOff+w])
		copy(p.states[dstOff:dstOff+w], src.states[srcOff:srcOff+w])
	}
}

type borderResult uint8

const (
	borderMixed borderResult = iota
	borderUniform
	borderCancelled
)

// evalBorderAndFillIfUniform evaluates the perimeter of [x0,x1) x [y0,y1) in px.
// If every perimeter pixel is in the set (convergent), it flood-fills the strict
// interior with SmoothConverged and returns borderUniform. It checks isCancelled
// before evaluating each uncached border pixel so large deep-zoom borders abort
// promptly on pan/zoom/quit.
func evalBorderAndFillIfUniform(
	ev pixelEvaluator,
	baseX, baseY, stride int,
	px pixelSpan,
	x0, y0, x1, y1 int,
	computed *int, dirty *bool, maybeFlush func(bool), isCancelled func() bool,
	onUnresolved func(globalIdx int, st orbitState),
) borderResult {
	allInSet := true
	fillVal := SmoothConverged
	evalBorder := func(x, y int) bool {
		idx := y*stride + x
		if px.states[idx] != PixelExact {
			if isCancelled != nil && isCancelled() {
				return false
			}
			v, d, st, ok := ev.evalAt(baseX+x, baseY+y, isCancelled)
			if !ok {
				return false
			}
			px.set(idx, v, d)
			if st != nil && onUnresolved != nil {
				onUnresolved((baseY+y)*ev.w+(baseX+x), *st)
			}
			*computed++
			*dirty = true
			if maybeFlush != nil {
				maybeFlush(false)
			}
		}
		v := px.vals[idx]
		if v >= 0 {
			allInSet = false
		} else if v == SmoothUnresolved {
			fillVal = SmoothUnresolved
		}
		return true
	}
	for x := x0; x < x1; x++ {
		if !evalBorder(x, y0) || !evalBorder(x, y1-1) {
			return borderCancelled
		}
	}
	for y := y0 + 1; y < y1-1; y++ {
		if !evalBorder(x0, y) || !evalBorder(x1-1, y) {
			return borderCancelled
		}
	}
	if maybeFlush != nil {
		maybeFlush(false)
	}
	if !allInSet {
		return borderMixed
	}
	for y := y0 + 1; y < y1-1; y++ {
		row := y * stride
		for x := x0 + 1; x < x1-1; x++ {
			idx := row + x
			if px.states[idx] != PixelExact {
				px.set(idx, fillVal, 0)
				*dirty = true
			}
		}
	}
	return borderUniform
}

func subpixelScales(buf *FrameBuffer) (float64, float64) {
	if buf != nil && buf.W > 0 && buf.H > 0 && buf.VP.SpanX > 0 && buf.VP.SpanY > 0 {
		return buf.VP.SpanX / float64(buf.W), buf.VP.SpanY / float64(buf.H)
	}
	return 1, 1
}

// partitionInteriorTiles splits the strict interior of buf into RenderTileSize
// tiles that still have non-exact pixels, ordered from the viewport center outward.
func partitionInteriorTiles(buf *FrameBuffer) []tileRect {
	var tiles []tileRect
	for ty := 1; ty < buf.H-1; ty += RenderTileSize {
		y1 := min(ty+RenderTileSize, buf.H-1)
		for tx := 1; tx < buf.W-1; tx += RenderTileSize {
			x1 := min(tx+RenderTileSize, buf.W-1)
			needsWork := false
			for y := ty; y < y1 && !needsWork; y++ {
				row := y * buf.W
				for x := tx; x < x1; x++ {
					if buf.States[row+x] != PixelExact {
						needsWork = true
						break
					}
				}
			}
			if needsWork {
				tiles = append(tiles, tileRect{x0: tx, y0: ty, x1: x1, y1: y1})
			}
		}
	}
	cx := float64(buf.W) * 0.5
	cy := float64(buf.H) * 0.5
	sx, sy := subpixelScales(buf)
	tileDist2 := func(t tileRect) float64 {
		dx := (float64(t.x0+t.x1)*0.5 - cx) * sx
		dy := (float64(t.y0+t.y1)*0.5 - cy) * sy
		return dx*dx + dy*dy
	}
	slices.SortFunc(tiles, func(a, b tileRect) int {
		return cmp.Compare(tileDist2(a), tileDist2(b))
	})
	return tiles
}

type tileRect struct {
	x0, y0, x1, y1 int
}

type tileResult struct {
	rect       tileRect
	px         pixelSpan
	computed   int
	dirty      bool
	completed  bool
	unresolved []indexedOrbitState
}

// RefineBuffer computes all non-exact pixels in buf using Mariani-Silver
// rectangle subdivision distributed across available CPU cores.
//
// Optimization strategy (Mariani-Silver):
// Because the Mandelbrot set is simply connected (it contains no holes), any
// axis-aligned rectangle whose entire perimeter consists of convergent (in-set)
// pixels is guaranteed to have an entirely convergent interior. When such a
// border is detected, the interior is flood-filled with SmoothConverged in O(W*H)
// memory writes without running the iteration loop on interior pixels.
// Non-uniform rectangles are split in half along their longer axis and solved
// recursively down to a 4x4 base case.
//
// Already-exact pixels (e.g. reused from a pan) are skipped in O(1). Progress
// is periodically flushed via flush, and work aborts early when isCancelled
// returns true. Returns (completed, computedPixels).
func RefineBuffer(buf *FrameBuffer, flush func(), isCancelled func() bool) (bool, int) {
	return RefineBufferParallel(buf, runtime.NumCPU(), flush, isCancelled)
}

// evalTopBorderParallelAndFillIfUniform evaluates the full-buffer perimeter of
// buf across up to workers goroutines. If every perimeter pixel is in the set,
// it flood-fills the strict interior and returns borderUniform.
func evalTopBorderParallelAndFillIfUniform(
	ev pixelEvaluator,
	buf *FrameBuffer,
	full pixelSpan,
	workers int,
	computed *int, dirty *bool, maybeFlush func(bool), isCancelled func() bool,
	onUnresolved func(globalIdx int, st orbitState),
) borderResult {
	w, h := buf.W, buf.H
	allInSet := true
	fillVal := SmoothConverged
	var pending []int

	checkPixel := func(x, y int) {
		idx := y*w + x
		if full.states[idx] != PixelExact {
			pending = append(pending, idx)
			return
		}
		v := full.vals[idx]
		if v >= 0 {
			allInSet = false
		} else if v == SmoothUnresolved {
			fillVal = SmoothUnresolved
		}
	}
	for x := range w {
		checkPixel(x, 0)
		if h > 1 {
			checkPixel(x, h-1)
		}
	}
	for y := 1; y < h-1; y++ {
		checkPixel(0, y)
		if w > 1 {
			checkPixel(w-1, y)
		}
	}

	if len(pending) > 0 {
		type borderChunk struct {
			indices    []int
			vals       []float32
			dists      []float32
			unresolved []indexedOrbitState
			completed  bool
		}
		numChunks := (len(pending) + borderChunkSize - 1) / borderChunkSize
		nWorkers := min(workers, numChunks)

		var nextChunk atomic.Int64
		doneCh := make(chan borderChunk, numChunks)

		var wg sync.WaitGroup
		for range nWorkers {
			wg.Go(func() {
				for {
					cIdx := int(nextChunk.Add(1) - 1)
					if cIdx >= numChunks {
						return
					}
					start := cIdx * borderChunkSize
					end := min(start+borderChunkSize, len(pending))
					subIdx := pending[start:end]
					outV := make([]float32, len(subIdx))
					outD := make([]float32, len(subIdx))
					var localUnres []indexedOrbitState
					ok := true
					for i, idx := range subIdx {
						if isCancelled != nil && isCancelled() {
							ok = false
							subIdx = subIdx[:i]
							outV = outV[:i]
							outD = outD[:i]
							break
						}
						v, d, st, evalOK := ev.evalAt(idx%w, idx/w, isCancelled)
						if !evalOK {
							ok = false
							subIdx = subIdx[:i]
							outV = outV[:i]
							outD = outD[:i]
							break
						}
						outV[i], outD[i] = v, d
						if st != nil && onUnresolved != nil {
							localUnres = append(localUnres, indexedOrbitState{idx: idx, st: *st})
						}
					}
					doneCh <- borderChunk{indices: subIdx, vals: outV, dists: outD, unresolved: localUnres, completed: ok}
				}
			})
		}

		go func() {
			wg.Wait()
			close(doneCh)
		}()

		allCompleted := true
		for chunk := range doneCh {
			if !chunk.completed {
				allCompleted = false
			}
			for i, idx := range chunk.indices {
				v := chunk.vals[i]
				full.set(idx, v, chunk.dists[i])
				*computed++
				*dirty = true
				if v >= 0 {
					allInSet = false
				} else if v == SmoothUnresolved {
					fillVal = SmoothUnresolved
				}
			}
			if onUnresolved != nil {
				for _, u := range chunk.unresolved {
					onUnresolved(u.idx, u.st)
				}
			}
			if allCompleted && maybeFlush != nil && (isCancelled == nil || !isCancelled()) {
				maybeFlush(false)
			}
		}
		if !allCompleted {
			return borderCancelled
		}
	}

	if !allInSet {
		return borderMixed
	}
	for y := 1; y < h-1; y++ {
		row := y * w
		for x := 1; x < w-1; x++ {
			idx := row + x
			if full.states[idx] != PixelExact {
				full.set(idx, fillVal, 0)
				*dirty = true
			}
		}
	}
	return borderUniform
}

// RefineBufferParallel refines buf using up to workers goroutines.
func RefineBufferParallel(buf *FrameBuffer, workers int, flush func(), isCancelled func() bool) (bool, int) {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return true, 0
	}
	ev, ok := newPixelEvaluator(buf, isCancelled)
	if !ok {
		return false, 0
	}
	return refineBufferWithEvaluator(buf, ev, workers, flush, isCancelled)
}

// CoarsePreview evaluates an aligned 2x2-strided subset of buf's exact subpixels
// (every (2x, 2y)) using parallel Mariani-Silver subdivision across up to
// workers goroutines, writing them into buf as PixelExact and splatting
// non-exact neighbors as PixelApprox. Because the preview samples sit on exact
// full-resolution pixel centers, the subsequent RefineBuffer pass reuses all
// 25% of the preview work with zero duplication. Stale SmoothUnresolved
// approximations are replaced when a boosted preview resolves them.
func CoarsePreview(buf *FrameBuffer, workers int, isCancelled func() bool) (bool, int) {
	if buf == nil || buf.W < 2 || buf.H < 2 {
		return true, 0
	}
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	cw := (buf.W + 1) / 2
	ch := (buf.H + 1) / 2
	coarse := NewFrameBufferWithIter(cw, ch, buf.VP, buf.MaxIter)

	// Seed already-exact pixels (e.g. from pan reuse or cache) so we skip them.
	for cy := range ch {
		srcRow := (cy * 2) * buf.W
		dstRow := cy * cw
		for cx := range cw {
			srcIdx := srcRow + cx*2
			if buf.States[srcIdx] == PixelExact {
				coarse.Vals[dstRow+cx] = buf.Vals[srcIdx]
				coarse.Dists[dstRow+cx] = buf.Dists[srcIdx]
				coarse.States[dstRow+cx] = PixelExact
			}
		}
	}

	ev, ok := newPixelEvaluator(buf, isCancelled)
	if !ok {
		return false, 0
	}
	ev.step = 2
	completed, computed := refineBufferWithEvaluator(coarse, ev, workers, nil, isCancelled)
	if !completed {
		return false, computed
	}

	// Copy coarse samples into buf as PixelExact and splat non-exact 2x2 neighbors as PixelApprox.
	for cy := range ch {
		y0 := cy * 2
		cRow := cy * cw
		for cx := range cw {
			cIdx := cRow + cx
			if coarse.States[cIdx] != PixelExact {
				continue
			}
			v := coarse.Vals[cIdx]
			d := coarse.Dists[cIdx]
			x0 := cx * 2
			idx00 := y0*buf.W + x0
			buf.Vals[idx00] = v
			buf.Dists[idx00] = d
			buf.States[idx00] = PixelExact

			for dy := range 2 {
				y := y0 + dy
				if y >= buf.H {
					continue
				}
				row := y * buf.W
				for dx := range 2 {
					if dx == 0 && dy == 0 {
						continue
					}
					x := x0 + dx
					if x >= buf.W {
						continue
					}
					nIdx := row + x
					if buf.States[nIdx] == PixelEmpty || (buf.States[nIdx] == PixelApprox && buf.Vals[nIdx] == SmoothUnresolved && v != SmoothUnresolved) {
						buf.Vals[nIdx] = v
						buf.Dists[nIdx] = d
						buf.States[nIdx] = PixelApprox
					}
				}
			}
		}
	}
	return true, computed
}

func refineBufferWithEvaluator(buf *FrameBuffer, ev pixelEvaluator, workers int, flush func(), isCancelled func() bool) (bool, int) {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return true, 0
	}
	workers = max(workers, 1)

	computed := 0
	dirty := false
	lastFlush := time.Now()

	maybeFlush := func(force bool) {
		if !dirty || flush == nil {
			return
		}
		if force || time.Since(lastFlush) >= ProgressiveFlushInterval {
			flush()
			dirty = false
			lastFlush = time.Now()
		}
	}

	full := pixelSpan{vals: buf.Vals, dists: buf.Dists, states: buf.States}

	// Collect unresolved perturbation states into a fresh map so tile workers
	// can read ev.saved concurrently with zero locks or races. Only committed
	// on completion.
	var nextUnresolved map[int]orbitState
	var recordUnresolved func(idx int, st orbitState)
	if ev.ref != nil && ev.step == 1 {
		recordUnresolved = func(idx int, st orbitState) {
			if nextUnresolved == nil {
				nextUnresolved = make(map[int]orbitState)
			}
			nextUnresolved[idx] = st
		}
	}
	commitUnresolved := func() {
		if ev.ref != nil && ev.step == 1 {
			buf.unresolved = nextUnresolved
			buf.unresolvedRef = ev.ref
		}
	}

	// Small buffers or single-core: run directly on the calling goroutine.
	if workers == 1 || buf.W <= minSubRectSize || buf.H <= minSubRectSize {
		completed := refineSubRect(ev, 0, 0, buf.W, full, 0, 0, buf.W, buf.H, &computed, &dirty, func(force bool) {
			if dirty {
				buf.MarkFullDirty()
			}
			maybeFlush(force)
		}, isCancelled, recordUnresolved)
		if completed {
			commitUnresolved()
			if dirty {
				buf.MarkFullDirty()
			}
			maybeFlush(true)
		}
		return completed, computed
	}

	if isCancelled != nil && isCancelled() {
		return false, 0
	}

	// Fast top-level perimeter check (parallelized across workers): if the entire
	// viewport is inside a black region, fill the interior immediately without
	// spawning tile workers.
	switch evalTopBorderParallelAndFillIfUniform(ev, buf, full, workers, &computed, &dirty, func(force bool) {
		if dirty {
			buf.MarkDirtyRect(0, 0, buf.W, 1)
			buf.MarkDirtyRect(0, buf.H-1, buf.W, buf.H)
			buf.MarkDirtyRect(0, 0, 1, buf.H)
			buf.MarkDirtyRect(buf.W-1, 0, buf.W, buf.H)
		}
		maybeFlush(force)
	}, isCancelled, recordUnresolved) {
	case borderUniform:
		commitUnresolved()
		buf.MarkFullDirty()
		maybeFlush(true)
		return true, computed
	case borderCancelled:
		return false, computed
	}
	if dirty {
		buf.MarkDirtyRect(0, 0, buf.W, 1)
		buf.MarkDirtyRect(0, buf.H-1, buf.W, buf.H)
		buf.MarkDirtyRect(0, 0, 1, buf.H)
		buf.MarkDirtyRect(buf.W-1, 0, buf.W, buf.H)
	}

	tiles := partitionInteriorTiles(buf)
	if len(tiles) == 0 {
		commitUnresolved()
		maybeFlush(true)
		return true, computed
	}
	if len(tiles) == 1 {
		t := tiles[0]
		completed := refineSubRect(ev, 0, 0, buf.W, full, t.x0, t.y0, t.x1, t.y1, &computed, &dirty, func(force bool) {
			if dirty {
				buf.MarkDirtyRect(t.x0, t.y0, t.x1, t.y1)
			}
			maybeFlush(force)
		}, isCancelled, recordUnresolved)
		if completed {
			commitUnresolved()
			if dirty {
				buf.MarkDirtyRect(t.x0, t.y0, t.x1, t.y1)
			}
			maybeFlush(true)
		}
		return completed, computed
	}

	// Snapshot per-tile initial state so workers operate on isolated buffers (zero data races).
	type tileTask struct {
		rect tileRect
		px   pixelSpan
	}
	tasks := make([]tileTask, len(tiles))
	for i, r := range tiles {
		tw, th := r.x1-r.x0, r.y1-r.y0
		local := pixelSpan{
			vals:   make([]float32, tw*th),
			dists:  make([]float32, tw*th),
			states: make([]PixelState, tw*th),
		}
		local.copyRectFrom(tw, 0, 0, full, buf.W, r.x0, r.y0, tw, th)
		tasks[i] = tileTask{rect: r, px: local}
	}

	workers = min(workers, len(tasks))

	var nextIdx atomic.Int64
	doneCh := make(chan tileResult, len(tasks))

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				idx := int(nextIdx.Add(1) - 1)
				if idx >= len(tasks) {
					return
				}
				task := tasks[idx]
				tw := task.rect.x1 - task.rect.x0
				th := task.rect.y1 - task.rect.y0
				localComputed := 0
				localDirty := false
				var localUnres []indexedOrbitState
				var tileOnUnres func(globalIdx int, st orbitState)
				if recordUnresolved != nil {
					tileOnUnres = func(globalIdx int, st orbitState) {
						localUnres = append(localUnres, indexedOrbitState{idx: globalIdx, st: st})
					}
				}
				ok := refineSubRect(ev, task.rect.x0, task.rect.y0, tw,
					task.px, 0, 0, tw, th, &localComputed, &localDirty, nil, isCancelled, tileOnUnres)
				doneCh <- tileResult{
					rect:       task.rect,
					px:         task.px,
					computed:   localComputed,
					dirty:      localDirty,
					completed:  ok,
					unresolved: localUnres,
				}
			}
		})
	}

	go func() {
		wg.Wait()
		close(doneCh)
	}()

	allCompleted := true
	for res := range doneCh {
		if !res.completed {
			allCompleted = false
		}
		computed += res.computed
		r := res.rect
		tw, th := r.x1-r.x0, r.y1-r.y0
		full.copyRectFrom(buf.W, r.x0, r.y0, res.px, tw, 0, 0, tw, th)
		if recordUnresolved != nil {
			for _, u := range res.unresolved {
				recordUnresolved(u.idx, u.st)
			}
		}
		if res.dirty || res.computed > 0 {
			buf.MarkDirtyRect(r.x0, r.y0, r.x1, r.y1)
			dirty = true
		}
		if allCompleted && (isCancelled == nil || !isCancelled()) {
			maybeFlush(false)
		}
	}

	if allCompleted && (isCancelled == nil || !isCancelled()) {
		commitUnresolved()
		maybeFlush(true)
	}
	return allCompleted, computed
}

// refineSubRect performs recursive Mariani-Silver subdivision on px (stride
// columns wide), whose local (0, 0) sits at subpixel (baseX, baseY) of the
// full rendering described by ev.
func refineSubRect(
	ev pixelEvaluator,
	baseX, baseY, stride int,
	px pixelSpan,
	x0, y0, x1, y1 int,
	computed *int, dirty *bool, maybeFlush func(bool), isCancelled func() bool,
	onUnresolved func(globalIdx int, st orbitState),
) bool {
	if isCancelled != nil && isCancelled() {
		return false
	}
	w := x1 - x0
	h := y1 - y0
	if w <= 0 || h <= 0 {
		return true
	}

	// Small rectangles: compute remaining non-exact pixels directly.
	if w <= minSubRectSize || h <= minSubRectSize {
		for y := y0; y < y1; y++ {
			row := y * stride
			for x := x0; x < x1; x++ {
				if px.states[row+x] != PixelExact {
					if isCancelled != nil && isCancelled() {
						return false
					}
					v, d, st, ok := ev.evalAt(baseX+x, baseY+y, isCancelled)
					if !ok {
						return false
					}
					px.set(row+x, v, d)
					if st != nil && onUnresolved != nil {
						onUnresolved((baseY+y)*ev.w+(baseX+x), *st)
					}
					*computed++
					*dirty = true
				}
			}
		}
		if maybeFlush != nil {
			maybeFlush(false)
		}
		return true
	}

	// Evaluate the rectangle perimeter; if every border pixel is in the set,
	// flood-fill the interior without iterating.
	switch evalBorderAndFillIfUniform(ev, baseX, baseY, stride, px, x0, y0, x1, y1, computed, dirty, maybeFlush, isCancelled, onUnresolved) {
	case borderUniform:
		return true
	case borderCancelled:
		return false
	}

	// Not uniformly convergent: split the strict interior along the longer axis and recurse.
	ix0, iy0, ix1, iy1 := x0+1, y0+1, x1-1, y1-1
	recurse := func(ax0, ay0, ax1, ay1 int) bool {
		return refineSubRect(ev, baseX, baseY, stride, px, ax0, ay0, ax1, ay1, computed, dirty, maybeFlush, isCancelled, onUnresolved)
	}
	if ix1-ix0 >= iy1-iy0 {
		mid := ix0 + (ix1-ix0)/2
		return recurse(ix0, iy0, mid, iy1) && recurse(mid, iy0, ix1, iy1)
	}
	mid := iy0 + (iy1-iy0)/2
	return recurse(ix0, iy0, ix1, mid) && recurse(ix0, mid, ix1, iy1)
}

// isEdgePixel identifies subpixels that benefit from Quincunx anti-aliasing. A
// pixel is flagged if its distance estimate puts it within EdgeDistPx of the set
// boundary, or if any 4-connected neighbor crosses the set boundary (converged
// <-> escaped).
func isEdgePixel(buf *FrameBuffer, x, y int) bool {
	idx := y*buf.W + x
	v := buf.Vals[idx]
	if v >= 0 && buf.Dists[idx] < EdgeDistPx {
		return true
	}
	inSet := v < 0
	if x > 0 && (buf.Vals[idx-1] < 0) != inSet {
		return true
	}
	if x+1 < buf.W && (buf.Vals[idx+1] < 0) != inSet {
		return true
	}
	if y > 0 && (buf.Vals[idx-buf.W] < 0) != inSet {
		return true
	}
	if y+1 < buf.H && (buf.Vals[idx+buf.W] < 0) != inSet {
		return true
	}
	return false
}

// SupersampleEdges performs adaptive Quincunx anti-aliasing on high-contrast/
// boundary pixels using multiple CPU cores so rough "snow" at the fractal edges
// blends smoothly in truecolor. Each edge pixel blends its already-computed
// center sample (weight 1/2) with its 4 integer-grid corners (weight 1/8 each).
// Because adjacent edge pixels share corners, dense spiral/filament regions
// evaluate ~1-1.5 new points per edge pixel instead of 4. Already-computed
// corners (e.g. from pan reuse or cache) are skipped.
func SupersampleEdges(buf *FrameBuffer, workers int, flush func(), isCancelled func() bool) (bool, int) {
	if buf == nil || buf.W <= 0 || buf.H <= 0 || buf.SSDone {
		return true, 0
	}
	workers = max(workers, 1)

	w, h := buf.W, buf.H
	cw, ch := w+1, h+1
	hasSS := len(buf.HasSS) == w*h
	hasCorners := len(buf.CornerStates) == cw*ch

	var edgePixels []int
	var corners []int
	var needEdge []bool
	var cornerQueued []bool

	for y := range h {
		row := y * w
		for x := range w {
			idx := row + x
			if buf.States[idx] != PixelExact || (hasSS && buf.HasSS[idx]) {
				continue
			}
			if !isEdgePixel(buf, x, y) {
				continue
			}
			edgePixels = append(edgePixels, idx)
			if needEdge == nil {
				needEdge = make([]bool, w*h)
				cornerQueued = make([]bool, cw*ch)
			}
			needEdge[idx] = true

			r0 := y*cw + x
			r1 := r0 + cw
			for _, cIdx := range [4]int{r0, r0 + 1, r1, r1 + 1} {
				if (!hasCorners || buf.CornerStates[cIdx] != PixelExact) && !cornerQueued[cIdx] {
					cornerQueued[cIdx] = true
					corners = append(corners, cIdx)
				}
			}
		}
	}

	if len(edgePixels) == 0 {
		buf.SSDone = true
		return true, 0
	}
	buf.EnsureSS()

	// Mark any edge pixels whose 4 corners are already exact (e.g. from pan reuse).
	dirty := false
	for _, idx := range edgePixels {
		if !buf.HasSS[idx] && buf.HasAllCornersExact(idx%w, idx/w) {
			buf.HasSS[idx] = true
			buf.MarkDirtyPixel(idx%w, idx/w)
			dirty = true
		}
	}
	if len(corners) == 0 {
		buf.SSDone = true
		if dirty && flush != nil && (isCancelled == nil || !isCancelled()) {
			flush()
		}
		return true, 0
	}

	// Evaluate unique corners from the viewport center outward in complex-plane
	// coordinates so progressive AA stays circular for non-square subpixels.
	cxMid := float64(w) * 0.5
	cyMid := float64(h) * 0.5
	sx, sy := subpixelScales(buf)
	cornerDist2 := func(cIdx int) float64 {
		dx := (float64(cIdx%cw) - cxMid) * sx
		dy := (float64(cIdx/cw) - cyMid) * sy
		return dx*dx + dy*dy
	}
	slices.SortFunc(corners, func(a, b int) int {
		return cmp.Compare(cornerDist2(a), cornerDist2(b))
	})

	type cornerChunk struct {
		indices   []int
		vals      []float32
		dists     []float32
		completed bool
	}

	numChunks := (len(corners) + ssChunkSize - 1) / ssChunkSize
	workers = min(workers, numChunks)

	ev, ok := newPixelEvaluator(buf, isCancelled)
	if !ok {
		return false, 0
	}

	var nextChunk atomic.Int64
	doneCh := make(chan cornerChunk, numChunks)

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				cIdx := int(nextChunk.Add(1) - 1)
				if cIdx >= numChunks {
					return
				}
				start := cIdx * ssChunkSize
				end := min(start+ssChunkSize, len(corners))
				subIdx := corners[start:end]
				outV := make([]float32, len(subIdx))
				outD := make([]float32, len(subIdx))
				ok := true
				for i, idx := range subIdx {
					if isCancelled != nil && isCancelled() {
						ok = false
						subIdx = subIdx[:i]
						outV = outV[:i]
						outD = outD[:i]
						break
					}
					cx := float64(idx % cw)
					cy := float64(idx / cw)
					v, d, evalOK := ev.atFrac(cx, cy, isCancelled)
					if !evalOK {
						ok = false
						subIdx = subIdx[:i]
						outV = outV[:i]
						outD = outD[:i]
						break
					}
					outV[i], outD[i] = v, d
				}
				doneCh <- cornerChunk{indices: subIdx, vals: outV, dists: outD, completed: ok}
			}
		})
	}

	go func() {
		wg.Wait()
		close(doneCh)
	}()

	allCompleted := true
	totalCorners := 0
	lastFlush := time.Now()

	for chunk := range doneCh {
		if !chunk.completed {
			allCompleted = false
		}
		for i, cIdx := range chunk.indices {
			buf.CornerVals[cIdx] = chunk.vals[i]
			buf.CornerDists[cIdx] = chunk.dists[i]
			buf.CornerStates[cIdx] = PixelExact
			totalCorners++

			cx := cIdx % cw
			cy := cIdx / cw
			for dy := -1; dy <= 0; dy++ {
				py := cy + dy
				if py < 0 || py >= h {
					continue
				}
				pRow := py * w
				for dx := -1; dx <= 0; dx++ {
					px := cx + dx
					if px < 0 || px >= w {
						continue
					}
					pIdx := pRow + px
					if needEdge[pIdx] && !buf.HasSS[pIdx] && buf.HasAllCornersExact(px, py) {
						buf.HasSS[pIdx] = true
						buf.MarkDirtyPixel(px, py)
						dirty = true
					}
				}
			}
		}
		if dirty && flush != nil && (isCancelled == nil || !isCancelled()) && time.Since(lastFlush) >= ProgressiveFlushInterval {
			flush()
			dirty = false
			lastFlush = time.Now()
		}
	}

	if allCompleted {
		for _, idx := range edgePixels {
			if !buf.HasSS[idx] && buf.HasAllCornersExact(idx%w, idx/w) {
				buf.HasSS[idx] = true
				buf.MarkDirtyPixel(idx%w, idx/w)
				dirty = true
			}
		}
		buf.SSDone = true
	}
	if dirty && flush != nil && (isCancelled == nil || !isCancelled()) {
		flush()
	}
	return allCompleted, totalCorners
}
