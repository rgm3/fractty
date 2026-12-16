// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

const (
	ProgressiveFlushInterval = 33 * time.Millisecond
	RenderTileSize           = 24
)

type tileRect struct {
	x0, y0, x1, y1 int
}

type tileResult struct {
	rect      tileRect
	vals      []float32
	states    []PixelState
	computed  int
	completed bool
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

// RefineBufferParallel refines buf using up to workers goroutines.
func RefineBufferParallel(buf *FrameBuffer, workers int, flush func(), isCancelled func() bool) (bool, int) {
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

	deep := buf.VP.NeedsDeepPrecision()
	limit := buf.MaxIter

	// Small buffers or single-core: run directly on the calling goroutine.
	if workers == 1 || buf.W <= 4 || buf.H <= 4 {
		completed := refineSubRect(buf.VP, buf.W, buf.H, limit, deep, 0, 0, buf.W,
			buf.Vals, buf.States, 0, 0, buf.W, buf.H, &computed, &dirty, maybeFlush, isCancelled)
		maybeFlush(true)
		return completed, computed
	}

	if isCancelled != nil && isCancelled() {
		return false, 0
	}

	// Fast top-level perimeter check: if the entire viewport is inside a black region,
	// fill the interior immediately without spawning tile workers.
	evalAt := func(x, y int) float32 {
		if deep {
			return EvalDD(buf.VP.SubpixelXToRealDD(x, buf.W), buf.VP.SubpixelYToImagDD(y, buf.H), limit)
		}
		return Eval(buf.VP.SubpixelXToReal(x, buf.W), buf.VP.SubpixelYToImag(y, buf.H), limit)
	}

	allConvergent := true
	evalBorder := func(x, y int) {
		idx := y*buf.W + x
		if buf.States[idx] != PixelExact {
			buf.Vals[idx] = evalAt(x, y)
			buf.States[idx] = PixelExact
			computed++
			dirty = true
		}
		if buf.Vals[idx] >= 0 {
			allConvergent = false
		}
	}
	for x := range buf.W {
		evalBorder(x, 0)
		evalBorder(x, buf.H-1)
	}
	for y := 1; y < buf.H-1; y++ {
		evalBorder(0, y)
		evalBorder(buf.W-1, y)
	}

	if allConvergent {
		for y := 1; y < buf.H-1; y++ {
			row := y * buf.W
			for x := 1; x < buf.W-1; x++ {
				idx := row + x
				if buf.States[idx] != PixelExact {
					buf.Vals[idx] = SmoothConverged
					buf.States[idx] = PixelExact
					dirty = true
				}
			}
		}
		maybeFlush(true)
		return true, computed
	}

	// Partition the strict interior into tiles, skipping tiles that are already 100% exact.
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

	if len(tiles) == 0 {
		maybeFlush(true)
		return true, computed
	}
	if len(tiles) == 1 {
		t := tiles[0]
		completed := refineSubRect(buf.VP, buf.W, buf.H, limit, deep, 0, 0, buf.W,
			buf.Vals, buf.States, t.x0, t.y0, t.x1, t.y1, &computed, &dirty, maybeFlush, isCancelled)
		maybeFlush(true)
		return completed, computed
	}

	// Snapshot per-tile initial state so workers operate on isolated buffers (zero data races).
	type tileTask struct {
		rect   tileRect
		vals   []float32
		states []PixelState
	}
	tasks := make([]tileTask, len(tiles))
	for i, r := range tiles {
		tw, th := r.x1-r.x0, r.y1-r.y0
		lv := make([]float32, tw*th)
		ls := make([]PixelState, tw*th)
		for y := range th {
			srcOff := (r.y0+y)*buf.W + r.x0
			dstOff := y * tw
			copy(lv[dstOff:dstOff+tw], buf.Vals[srcOff:srcOff+tw])
			copy(ls[dstOff:dstOff+tw], buf.States[srcOff:srcOff+tw])
		}
		tasks[i] = tileTask{rect: r, vals: lv, states: ls}
	}

	workers = min(workers, len(tasks))

	vp := buf.VP
	fullW, fullH := buf.W, buf.H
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
				ok := refineSubRect(vp, fullW, fullH, limit, deep, task.rect.x0, task.rect.y0, tw,
					task.vals, task.states, 0, 0, tw, th, &localComputed, &localDirty, nil, isCancelled)
				doneCh <- tileResult{
					rect:      task.rect,
					vals:      task.vals,
					states:    task.states,
					computed:  localComputed,
					completed: ok,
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
		for y := range th {
			dstOff := (r.y0+y)*buf.W + r.x0
			srcOff := y * tw
			copy(buf.Vals[dstOff:dstOff+tw], res.vals[srcOff:srcOff+tw])
			copy(buf.States[dstOff:dstOff+tw], res.states[srcOff:srcOff+tw])
		}
		if res.computed > 0 {
			dirty = true
		}
		maybeFlush(false)
	}

	maybeFlush(true)
	return allCompleted, computed
}

// refineSubRect performs recursive Mariani-Silver subdivision on a local buffer
// backed by stride tw, offset by (baseX, baseY) inside the full (fullW x fullH) viewport.
func refineSubRect(
	vp Viewport, fullW, fullH, limit int, deep bool,
	baseX, baseY, stride int,
	vals []float32, states []PixelState,
	x0, y0, x1, y1 int,
	computed *int, dirty *bool, maybeFlush func(bool), isCancelled func() bool,
) bool {
	if isCancelled != nil && isCancelled() {
		return false
	}
	w := x1 - x0
	h := y1 - y0
	if w <= 0 || h <= 0 {
		return true
	}

	evalAt := func(lx, ly int) float32 {
		gx, gy := baseX+lx, baseY+ly
		if deep {
			return EvalDD(vp.SubpixelXToRealDD(gx, fullW), vp.SubpixelYToImagDD(gy, fullH), limit)
		}
		return Eval(vp.SubpixelXToReal(gx, fullW), vp.SubpixelYToImag(gy, fullH), limit)
	}

	// Small rectangles: compute remaining non-exact pixels directly.
	if w <= 4 || h <= 4 {
		for y := y0; y < y1; y++ {
			row := y * stride
			for x := x0; x < x1; x++ {
				idx := row + x
				if states[idx] == PixelExact {
					continue
				}
				vals[idx] = evalAt(x, y)
				states[idx] = PixelExact
				*computed++
				*dirty = true
			}
		}
		if maybeFlush != nil {
			maybeFlush(false)
		}
		return true
	}

	// Evaluate the rectangle perimeter and check if every border pixel is in the set (black).
	// Because the Mandelbrot set is simply connected (no holes), an all-convergent boundary
	// guarantees the entire interior converges too.
	allConvergent := true
	evalBorder := func(x, y int) {
		idx := y*stride + x
		if states[idx] != PixelExact {
			vals[idx] = evalAt(x, y)
			states[idx] = PixelExact
			*computed++
			*dirty = true
		}
		if vals[idx] >= 0 {
			allConvergent = false
		}
	}
	for x := x0; x < x1; x++ {
		evalBorder(x, y0)
		evalBorder(x, y1-1)
	}
	for y := y0 + 1; y < y1-1; y++ {
		evalBorder(x0, y)
		evalBorder(x1-1, y)
	}
	if maybeFlush != nil {
		maybeFlush(false)
	}

	if allConvergent {
		for y := y0 + 1; y < y1-1; y++ {
			row := y * stride
			for x := x0 + 1; x < x1-1; x++ {
				idx := row + x
				if states[idx] != PixelExact {
					vals[idx] = SmoothConverged
					states[idx] = PixelExact
					*dirty = true
				}
			}
		}
		return true
	}

	// Not uniformly convergent: split the strict interior along the longer axis and recurse.
	ix0, iy0, ix1, iy1 := x0+1, y0+1, x1-1, y1-1
	if ix1-ix0 >= iy1-iy0 {
		mid := ix0 + (ix1-ix0)/2
		if !refineSubRect(vp, fullW, fullH, limit, deep, baseX, baseY, stride, vals, states, ix0, iy0, mid, iy1, computed, dirty, maybeFlush, isCancelled) {
			return false
		}
		return refineSubRect(vp, fullW, fullH, limit, deep, baseX, baseY, stride, vals, states, mid, iy0, ix1, iy1, computed, dirty, maybeFlush, isCancelled)
	}
	mid := iy0 + (iy1-iy0)/2
	if !refineSubRect(vp, fullW, fullH, limit, deep, baseX, baseY, stride, vals, states, ix0, iy0, ix1, mid, computed, dirty, maybeFlush, isCancelled) {
		return false
	}
	return refineSubRect(vp, fullW, fullH, limit, deep, baseX, baseY, stride, vals, states, ix0, mid, ix1, iy1, computed, dirty, maybeFlush, isCancelled)
}

// isEdgePixel identifies high-contrast or set-boundary subpixels that benefit
// from 2x2 supersampling. A pixel is flagged if any 4-connected neighbor crosses
// the set boundary (converged <-> escaped) or jumps by more than 0.35 in
// log2(smooth+1), which corresponds to steep palette gradients where single-point
// sampling produces aliasing ("snow").
func isEdgePixel(buf *FrameBuffer, x, y int) bool {
	idx := y*buf.W + x
	v := buf.Vals[idx]
	var lv float64
	if v >= 0 {
		lv = math.Log2(float64(v) + 1.0)
	}
	dirs := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	for _, d := range dirs {
		nx, ny := x+d[0], y+d[1]
		if nx < 0 || nx >= buf.W || ny < 0 || ny >= buf.H {
			continue
		}
		nv := buf.Vals[ny*buf.W+nx]
		if (v < 0) != (nv < 0) {
			return true
		}
		if v >= 0 && nv >= 0 {
			if math.Abs(lv-math.Log2(float64(nv)+1.0)) > 0.35 {
				return true
			}
		}
	}
	return false
}

// SupersampleEdges performs adaptive 2x2 anti-aliasing on high-contrast/boundary pixels
// using multiple CPU cores so rough "snow" at the fractal edges blends smoothly in truecolor.
// Already-supersampled pixels (e.g. from a pan) are skipped.
func SupersampleEdges(buf *FrameBuffer, workers int, flush func(), isCancelled func() bool) (bool, int) {
	if buf == nil || buf.W <= 0 || buf.H <= 0 || buf.SSDone {
		return true, 0
	}
	workers = max(workers, 1)

	var edges []int
	for y := range buf.H {
		row := y * buf.W
		for x := range buf.W {
			idx := row + x
			if buf.States[idx] != PixelExact || buf.HasSS[idx] {
				continue
			}
			if isEdgePixel(buf, x, y) {
				edges = append(edges, idx)
			}
		}
	}

	if len(edges) == 0 {
		buf.SSDone = true
		return true, 0
	}

	const chunkSize = 64
	type ssChunk struct {
		indices   []int
		samples   [][4]float32
		completed bool
	}

	numChunks := (len(edges) + chunkSize - 1) / chunkSize
	workers = min(workers, numChunks)

	vp := buf.VP
	fullW, fullH := buf.W, buf.H
	limit := buf.MaxIter
	deep := vp.NeedsDeepPrecision()
	offsets := [4][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}}

	var nextChunk atomic.Int64
	doneCh := make(chan ssChunk, numChunks)

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				cIdx := int(nextChunk.Add(1) - 1)
				if cIdx >= numChunks {
					return
				}
				start := cIdx * chunkSize
				end := min(start+chunkSize, len(edges))
				subIdx := edges[start:end]
				out := make([][4]float32, len(subIdx))
				ok := true
				for i, idx := range subIdx {
					if isCancelled != nil && isCancelled() {
						ok = false
						subIdx = subIdx[:i]
						out = out[:i]
						break
					}
					px := float64(idx % fullW)
					py := float64(idx / fullW)
					var s [4]float32
					for k, off := range offsets {
						if deep {
							s[k] = EvalDD(
								vp.SubpixelFracXToRealDD(px+off[0], fullW),
								vp.SubpixelFracYToImagDD(py+off[1], fullH),
								limit,
							)
						} else {
							s[k] = Eval(
								vp.SubpixelFracXToRealDD(px+off[0], fullW).Float64(),
								vp.SubpixelFracYToImagDD(py+off[1], fullH).Float64(),
								limit,
							)
						}
					}
					out[i] = s
				}
				doneCh <- ssChunk{indices: subIdx, samples: out, completed: ok}
			}
		})
	}

	go func() {
		wg.Wait()
		close(doneCh)
	}()

	allCompleted := true
	totalSS := 0
	dirty := false
	lastFlush := time.Now()

	for chunk := range doneCh {
		if !chunk.completed {
			allCompleted = false
		}
		for i, idx := range chunk.indices {
			buf.SSVals[idx] = chunk.samples[i]
			buf.HasSS[idx] = true
			totalSS++
			dirty = true
		}
		if dirty && flush != nil && time.Since(lastFlush) >= ProgressiveFlushInterval {
			flush()
			dirty = false
			lastFlush = time.Now()
		}
	}

	if allCompleted {
		buf.SSDone = true
	}
	if dirty && flush != nil {
		flush()
	}
	return allCompleted, totalSS
}
