// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"cmp"
	"math"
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
	ssChunkSize              = 64

	// EdgeDistPx flags escaped pixels closer than this many pixels to the set
	// boundary (by distance estimate) for supersampling: a filament passes
	// through or right next to them, so a single sample is unreliable.
	EdgeDistPx = 1.0

	// edgeLogGradThreshold flags neighboring escaped pixels whose log2(smooth+1)
	// values jump by more than this amount (steep palette gradient) for 2x2 SS.
	edgeLogGradThreshold = 0.35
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
}

func newPixelEvaluator(buf *FrameBuffer) pixelEvaluator {
	return pixelEvaluator{
		vp:       buf.VP,
		w:        buf.W,
		h:        buf.H,
		limit:    buf.MaxIter,
		deep:     buf.VP.NeedsDeepPrecisionForSize(buf.W, buf.H),
		invPixel: 1.0 / buf.PixelSize(),
	}
}

// at evaluates the center of subpixel (x, y).
func (e pixelEvaluator) at(x, y int) (float32, float32) {
	return e.atFrac(float64(x)+0.5, float64(y)+0.5)
}

// atFrac evaluates a fractional subpixel coordinate (pixel centers are at +0.5).
func (e pixelEvaluator) atFrac(px, py float64) (float32, float32) {
	re := e.vp.SubpixelFracXToRealDD(px, e.w)
	im := e.vp.SubpixelFracYToImagDD(py, e.h)
	var v float32
	var dist float64
	if e.deep {
		v, dist = EvalDEDD(re, im, e.limit)
	} else {
		v, dist = EvalDE(re.Float64(), im.Float64(), e.limit)
	}
	return v, float32(min(dist*e.invPixel, MaxDistPx))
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
) borderResult {
	allInSet := true
	fillVal := SmoothConverged
	evalBorder := func(x, y int) bool {
		idx := y*stride + x
		if px.states[idx] != PixelExact {
			if isCancelled != nil && isCancelled() {
				return false
			}
			v, d := ev.at(baseX+x, baseY+y)
			px.set(idx, v, d)
			*computed++
			*dirty = true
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
	tileDist2 := func(t tileRect) float64 {
		dx := float64(t.x0+t.x1)*0.5 - cx
		dy := float64(t.y0+t.y1)*0.5 - cy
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
	rect      tileRect
	px        pixelSpan
	computed  int
	dirty     bool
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

	ev := newPixelEvaluator(buf)
	full := pixelSpan{vals: buf.Vals, dists: buf.Dists, states: buf.States}

	// Small buffers or single-core: run directly on the calling goroutine.
	if workers == 1 || buf.W <= minSubRectSize || buf.H <= minSubRectSize {
		completed := refineSubRect(ev, 0, 0, buf.W, full, 0, 0, buf.W, buf.H, &computed, &dirty, maybeFlush, isCancelled)
		maybeFlush(true)
		return completed, computed
	}

	if isCancelled != nil && isCancelled() {
		return false, 0
	}

	// Fast top-level perimeter check: if the entire viewport is inside a black region,
	// fill the interior immediately without spawning tile workers.
	switch evalBorderAndFillIfUniform(ev, 0, 0, buf.W, full, 0, 0, buf.W, buf.H, &computed, &dirty, nil, isCancelled) {
	case borderUniform:
		maybeFlush(true)
		return true, computed
	case borderCancelled:
		maybeFlush(true)
		return false, computed
	}

	tiles := partitionInteriorTiles(buf)
	if len(tiles) == 0 {
		maybeFlush(true)
		return true, computed
	}
	if len(tiles) == 1 {
		t := tiles[0]
		completed := refineSubRect(ev, 0, 0, buf.W, full, t.x0, t.y0, t.x1, t.y1, &computed, &dirty, maybeFlush, isCancelled)
		maybeFlush(true)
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
				ok := refineSubRect(ev, task.rect.x0, task.rect.y0, tw,
					task.px, 0, 0, tw, th, &localComputed, &localDirty, nil, isCancelled)
				doneCh <- tileResult{
					rect:      task.rect,
					px:        task.px,
					computed:  localComputed,
					dirty:     localDirty,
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
		full.copyRectFrom(buf.W, r.x0, r.y0, res.px, tw, 0, 0, tw, th)
		if res.dirty || res.computed > 0 {
			dirty = true
		}
		maybeFlush(false)
	}

	maybeFlush(true)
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
					v, d := ev.at(baseX+x, baseY+y)
					px.set(row+x, v, d)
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
	switch evalBorderAndFillIfUniform(ev, baseX, baseY, stride, px, x0, y0, x1, y1, computed, dirty, maybeFlush, isCancelled) {
	case borderUniform:
		return true
	case borderCancelled:
		return false
	}

	// Not uniformly convergent: split the strict interior along the longer axis and recurse.
	ix0, iy0, ix1, iy1 := x0+1, y0+1, x1-1, y1-1
	recurse := func(ax0, ay0, ax1, ay1 int) bool {
		return refineSubRect(ev, baseX, baseY, stride, px, ax0, ay0, ax1, ay1, computed, dirty, maybeFlush, isCancelled)
	}
	if ix1-ix0 >= iy1-iy0 {
		mid := ix0 + (ix1-ix0)/2
		return recurse(ix0, iy0, mid, iy1) && recurse(mid, iy0, ix1, iy1)
	}
	mid := iy0 + (iy1-iy0)/2
	return recurse(ix0, iy0, ix1, mid) && recurse(ix0, mid, ix1, iy1)
}

// isEdgePixel identifies subpixels that benefit from 2x2 supersampling. A pixel
// is flagged if its distance estimate puts it within EdgeDistPx of the set
// boundary, if any 4-connected neighbor crosses the set boundary (converged <->
// escaped), or if a neighbor jumps by more than 0.35 in log2(smooth+1), which
// corresponds to steep palette gradients where single-point sampling produces
// aliasing ("snow").
func isEdgePixel(buf *FrameBuffer, x, y int) bool {
	idx := y*buf.W + x
	v := buf.Vals[idx]
	var lv float64
	if v >= 0 {
		if buf.Dists[idx] < EdgeDistPx {
			return true
		}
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
			if math.Abs(lv-math.Log2(float64(nv)+1.0)) > edgeLogGradThreshold {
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

	// Supersample edges from the viewport center outward.
	cx := float64(buf.W) * 0.5
	cy := float64(buf.H) * 0.5
	edgeDist2 := func(idx int) float64 {
		dx := float64(idx%buf.W) + 0.5 - cx
		dy := float64(idx/buf.W) + 0.5 - cy
		return dx*dx + dy*dy
	}
	slices.SortFunc(edges, func(a, b int) int {
		return cmp.Compare(edgeDist2(a), edgeDist2(b))
	})

	type ssChunk struct {
		indices   []int
		samples   [][4]float32
		dists     [][4]float32
		completed bool
	}

	numChunks := (len(edges) + ssChunkSize - 1) / ssChunkSize
	workers = min(workers, numChunks)

	ev := newPixelEvaluator(buf)
	fullW := buf.W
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
				start := cIdx * ssChunkSize
				end := min(start+ssChunkSize, len(edges))
				subIdx := edges[start:end]
				out := make([][4]float32, len(subIdx))
				outD := make([][4]float32, len(subIdx))
				ok := true
				for i, idx := range subIdx {
					if isCancelled != nil && isCancelled() {
						ok = false
						subIdx = subIdx[:i]
						out = out[:i]
						outD = outD[:i]
						break
					}
					px := float64(idx % fullW)
					py := float64(idx / fullW)
					for k, off := range offsets {
						out[i][k], outD[i][k] = ev.atFrac(px+off[0], py+off[1])
					}
				}
				doneCh <- ssChunk{indices: subIdx, samples: out, dists: outD, completed: ok}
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
			buf.SSDists[idx] = chunk.dists[i]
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
