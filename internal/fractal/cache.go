// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package fractal

import (
	"cmp"
	"math"
	"slices"
)

const (
	// DefaultFrameCacheBytes is the default memory budget for FrameCache (32 MiB).
	// Entries store base subpixel data (9 bytes/subpixel) plus optional Quincunx
	// corner AA grids (~10 bytes/subpixel). Under memory pressure, AA data is
	// stripped from older entries before base buffers are evicted, keeping ~20
	// full-AA or ~40 base-only screens even on large 270x80 quad terminals.
	DefaultFrameCacheBytes = 32 << 20

	// basePixelBytes is the per-subpixel footprint of a base-only FrameBuffer:
	// Vals (float32, 4B) + Dists (float32, 4B) + States (PixelState, 1B).
	basePixelBytes = 9

	// cornerPixelBytes is the per-corner footprint of the Quincunx AA grid:
	// CornerVals (4B) + CornerDists (4B) + CornerStates (1B).
	cornerPixelBytes = 9

	// hasSSPixelBytes is the per-subpixel footprint of HasSS ([]bool, 1B).
	hasSSPixelBytes = 1

	// maxReprojectSources caps how many cached frames are composited during
	// multi-source reprojection (live extra buffers are always included) so
	// preview latency stays sub-millisecond while stitching wider pan strips.
	maxReprojectSources = 6
)

type cacheEntry struct {
	buf            *FrameBuffer
	baseBytes      int
	ssBytes        int
	exactCount     int
	exactCornerCnt int
}

// FrameCache is a byte-budgeted LRU cache of FrameBuffers (base pixels plus
// optional Quincunx AA corner grids). It enables instant hits on glyph-mode
// switching, zoom-out backtracking, bookmark revisits, and pan scrubbing, as
// well as multi-source reprojection (e.g. filling outer borders from wider
// cached views when zooming out).
//
// Design choices:
//   - Flat LRU slice rather than map+list: at 32 MiB (~20-40 screens), linear
//     exact lookup is sub-microsecond and ReprojectInto must scan overlapping
//     viewports regardless.
//   - Two-stage eviction: AA corner grids (~10 B/px) are stripped from older
//     entries before base buffers (9 B/px) are evicted, keeping zoom-out border
//     coverage and backtracking hits alive while recent pan neighbors retain AA.
type FrameCache struct {
	maxBytes  int
	usedBytes int
	entries   []cacheEntry // oldest (LRU) at index 0, newest (MRU) at end
}

// NewFrameCache creates a FrameCache bounded to maxBytes.
// If maxBytes <= 0, DefaultFrameCacheBytes is used.
func NewFrameCache(maxBytes int) *FrameCache {
	if maxBytes <= 0 {
		maxBytes = DefaultFrameCacheBytes
	}
	return &FrameCache{maxBytes: maxBytes}
}

// Len returns the number of cached frames.
func (c *FrameCache) Len() int {
	if c == nil {
		return 0
	}
	return len(c.entries)
}

// Bytes returns the total subpixel memory currently held by the cache.
func (c *FrameCache) Bytes() int {
	if c == nil {
		return 0
	}
	return c.usedBytes
}

// Put stores a copy of buf (including Quincunx AA corners when present and
// within budget) in the cache. Under memory pressure, AA data is stripped from
// least-recently-used entries before whole base frames are evicted.
// Buffers with no exact pixels or whose base footprint exceeds the cache budget
// are ignored.
func (c *FrameCache) Put(buf *FrameBuffer) {
	if c == nil || buf == nil || buf.W <= 0 || buf.H <= 0 {
		return
	}
	n := buf.W * buf.H
	baseSize := n * basePixelBytes
	if baseSize <= 0 || baseSize > c.maxBytes {
		return
	}

	exactCount := 0
	for _, st := range buf.States {
		if st == PixelExact {
			exactCount++
		}
	}
	if exactCount == 0 {
		return
	}

	cn := buf.CornerCount()
	hasSSData := len(buf.CornerStates) == cn && len(buf.HasSS) == n
	exactCornerCnt := 0
	if hasSSData {
		for _, st := range buf.CornerStates {
			if st == PixelExact {
				exactCornerCnt++
			}
		}
	}
	ssSize := 0
	if exactCornerCnt > 0 {
		ssSize = cn*cornerPixelBytes + n*hasSSPixelBytes
		if baseSize+ssSize > c.maxBytes {
			hasSSData = false
			exactCornerCnt = 0
			ssSize = 0
		}
	} else {
		hasSSData = false
	}

	// If this exact (W, H, VP) is already cached, avoid regressing a more complete
	// (or higher-MaxIter or better-AA) snapshot and avoid redundant re-copies.
	// Replacement across MaxIter is intentionally asymmetric: a partial lower-
	// MaxIter frame cannot clobber a complete higher-MaxIter entry, while a
	// completed lower-MaxIter frame (intentional manual downgrade) can.
	if idx := c.findExact(buf.W, buf.H, buf.VP); idx >= 0 {
		old := c.entries[idx]
		switch {
		case buf.MaxIter == old.buf.MaxIter:
			if exactCount < old.exactCount {
				c.touch(idx)
				return
			}
			if exactCount == old.exactCount {
				improvesSS := (buf.SSDone && !old.buf.SSDone && (hasSSData || len(buf.HasSS) == 0)) ||
					exactCornerCnt > old.exactCornerCnt
				if !improvesSS {
					c.touch(idx)
					return
				}
			}
		case buf.MaxIter < old.buf.MaxIter:
			// Only replace a higher-MaxIter entry with a complete frame (e.g.
			// after the user intentionally lowered manual MaxIter and let it finish).
			if exactCount < n {
				return
			}
		default: // buf.MaxIter > old.buf.MaxIter
			if exactCount < old.exactCount && exactCount < n {
				return
			}
		}
		c.usedBytes -= old.baseBytes + old.ssBytes
		c.entries = slices.Delete(c.entries, idx, idx+1)
	}

	snap := NewFrameBufferWithIter(buf.W, buf.H, buf.VP, buf.MaxIter)
	copy(snap.Vals, buf.Vals)
	copy(snap.Dists, buf.Dists)
	copy(snap.States, buf.States)
	if hasSSData {
		snap.EnsureSS()
		copy(snap.CornerVals, buf.CornerVals)
		copy(snap.CornerDists, buf.CornerDists)
		copy(snap.CornerStates, buf.CornerStates)
		copy(snap.HasSS, buf.HasSS)
		snap.SSDone = buf.SSDone
	} else if len(buf.HasSS) == 0 {
		snap.SSDone = buf.SSDone
	}

	c.entries = append(c.entries, cacheEntry{
		buf:            snap,
		baseBytes:      baseSize,
		ssBytes:        ssSize,
		exactCount:     exactCount,
		exactCornerCnt: exactCornerCnt,
	})
	c.usedBytes += baseSize + ssSize

	// Stage 1: strip AA grids from older entries before evicting base frames
	// so zoom-out borders and backtracking hits survive longer while recent
	// pan neighbors keep full AA.
	for i := 0; i < len(c.entries)-1 && c.usedBytes > c.maxBytes; i++ {
		if c.entries[i].ssBytes > 0 {
			c.entries[i].buf.ClearSS()
			c.usedBytes -= c.entries[i].ssBytes
			c.entries[i].ssBytes = 0
			c.entries[i].exactCornerCnt = 0
		}
	}

	// Stage 2: evict oldest entries if still over budget.
	evict := 0
	for c.usedBytes > c.maxBytes && evict < len(c.entries) {
		c.usedBytes -= c.entries[evict].baseBytes + c.entries[evict].ssBytes
		evict++
	}
	if evict > 0 {
		c.entries = slices.Delete(c.entries, 0, evict)
	}
}

// RestoreExact looks up an exact (W, H, VP) match in the cache and copies its
// pixels (and cached Quincunx AA corners, when present) into dst. Returns
// (populated, exactHit). When dst.MaxIter > cached.MaxIter, already-escaped
// and proven-converged pixels and corners remain PixelExact while unresolved
// pixels become PixelApprox so only they need recomputation.
func (c *FrameCache) RestoreExact(dst *FrameBuffer) (int, bool) {
	if c == nil || dst == nil || dst.W <= 0 || dst.H <= 0 {
		return 0, false
	}
	idx := c.findExact(dst.W, dst.H, dst.VP)
	if idx < 0 {
		return 0, false
	}
	e := c.entries[idx]
	if dst.MaxIter < e.buf.MaxIter {
		return 0, false
	}
	c.touch(idx)

	if dst.MaxIter == e.buf.MaxIter {
		copy(dst.Vals, e.buf.Vals)
		copy(dst.Dists, e.buf.Dists)
		copy(dst.States, e.buf.States)
		if e.ssBytes > 0 && len(e.buf.CornerStates) == dst.CornerCount() {
			dst.EnsureSS()
			copy(dst.CornerVals, e.buf.CornerVals)
			copy(dst.CornerDists, e.buf.CornerDists)
			copy(dst.CornerStates, e.buf.CornerStates)
			copy(dst.HasSS, e.buf.HasSS)
			dst.SSDone = e.buf.SSDone
		} else if e.buf.SSDone && len(e.buf.HasSS) == 0 {
			dst.SSDone = true
		}
		populated := 0
		for _, st := range dst.States {
			if st != PixelEmpty {
				populated++
			}
		}
		return populated, true
	}

	// Higher MaxIter: reuse all escaped and proven-converged exact pixels and corners.
	populated := 0
	for i, st := range e.buf.States {
		if st == PixelEmpty {
			continue
		}
		val := e.buf.Vals[i]
		dst.Vals[i] = val
		dst.Dists[i] = e.buf.Dists[i]
		if st == PixelExact && val != SmoothUnresolved {
			dst.States[i] = PixelExact
		} else {
			dst.States[i] = PixelApprox
		}
		populated++
	}
	if e.ssBytes > 0 && len(e.buf.CornerStates) == dst.CornerCount() {
		copiedCorner := false
		for i, st := range e.buf.CornerStates {
			if st != PixelExact {
				continue
			}
			cv := e.buf.CornerVals[i]
			if cv == SmoothUnresolved {
				continue
			}
			if !copiedCorner {
				dst.EnsureSS()
				copiedCorner = true
			}
			dst.CornerVals[i] = cv
			dst.CornerDists[i] = e.buf.CornerDists[i]
			dst.CornerStates[i] = PixelExact
		}
		if copiedCorner && len(e.buf.HasSS) == dst.W*dst.H {
			for y := range dst.H {
				row := y * dst.W
				for x := range dst.W {
					i := row + x
					if dst.States[i] == PixelExact && e.buf.HasSS[i] && dst.HasAllCornersExact(x, y) {
						dst.HasSS[i] = true
					}
				}
			}
		}
	}
	return populated, true
}

// ReprojectInto populates dst by compositing overlapping cached frames (plus any
// optional live buffers in extra, such as the previous frame with supersampling
// data) from coarsest pixel size to finest. Same-scale pan neighbors and the
// best coarser covering frame are prioritized so deep-zoom entries cannot crowd
// out exact pan reuse or outer-margin coverage. Returns the number of populated
// (non-empty) pixels in dst if any source contributed, or 0 otherwise.
func (c *FrameCache) ReprojectInto(dst *FrameBuffer, extra ...*FrameBuffer) int {
	if dst == nil || dst.W <= 0 || dst.H <= 0 {
		return 0
	}
	dstPx := dst.PixelSize()
	if dstPx <= 0 {
		return 0
	}

	type candidate struct {
		buf          *FrameBuffer
		pixelSize    float64
		overlapFrac  float64
		completeness float64
		hasSS        bool
		recency      int
		sameScale    bool
	}

	var live []*FrameBuffer
	for _, ex := range extra {
		if ex != nil && ex.W > 0 && ex.H > 0 {
			live = append(live, ex)
		}
	}

	var cached []candidate
	if c != nil {
		for i, e := range c.entries {
			// If an equivalent live buffer (e.g. prevBuf) is provided in extra,
			// skip the cached duplicate unless the cached entry carries SS that
			// the live buffer lacks.
			dup := false
			for _, ex := range live {
				if e.buf.W == ex.W && e.buf.H == ex.H && e.buf.VP == ex.VP && e.buf.MaxIter == ex.MaxIter &&
					(e.ssBytes == 0 || len(ex.CornerStates) == ex.CornerCount()) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			if frac := viewportOverlapFraction(dst.VP, e.buf.VP); frac > 0 {
				px := e.buf.PixelSize()
				n := e.buf.W * e.buf.H
				comp := float64(e.exactCount) / float64(max(n, 1))
				cached = append(cached, candidate{
					buf:          e.buf,
					pixelSize:    px,
					overlapFrac:  frac,
					completeness: comp,
					hasSS:        e.ssBytes > 0,
					recency:      i,
					sameScale:    px > 0 && math.Abs(dstPx/px-1.0) < reprojectScaleTol,
				})
			}
		}
	}

	baseRecency := 0
	if c != nil {
		baseRecency = len(c.entries)
	}
	var liveCands []candidate
	for i, ex := range live {
		if frac := viewportOverlapFraction(dst.VP, ex.VP); frac > 0 {
			px := ex.PixelSize()
			liveCands = append(liveCands, candidate{
				buf:          ex,
				pixelSize:    px,
				overlapFrac:  frac,
				completeness: 1.0,
				hasSS:        len(ex.CornerStates) == ex.CornerCount(),
				recency:      baseRecency + i,
				sameScale:    px > 0 && math.Abs(dstPx/px-1.0) < reprojectScaleTol,
			})
		}
	}
	if len(cached) == 0 && len(liveCands) == 0 {
		return 0
	}

	// Candidate selection caps cached sources at maxReprojectSources so preview
	// reprojection stays sub-millisecond, prioritizing same-scale pan neighbors
	// and reserving one slot for the best coarser covering frame so deep zooms
	// cannot crowd out exact pan reuse or outer-margin coverage. Live extra
	// buffers (e.g. prevBuf) are appended unconditionally after capping, and
	// all sources are composited coarsest-to-finest so sharper frames overwrite
	// coarser approximations without downgrading PixelExact pixels.
	if len(cached) > maxReprojectSources {
		var same, coarser, finer []candidate
		for _, cand := range cached {
			switch {
			case cand.sameScale:
				same = append(same, cand)
			case cand.pixelSize > dstPx:
				coarser = append(coarser, cand)
			default:
				finer = append(finer, cand)
			}
		}

		// Same-scale candidates first: highest effective exact coverage, then AA availability, then recency.
		slices.SortFunc(same, func(a, b candidate) int {
			if d := cmp.Compare(b.overlapFrac*b.completeness, a.overlapFrac*a.completeness); d != 0 {
				return d
			}
			if a.hasSS != b.hasSS {
				if a.hasSS {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.recency, a.recency)
		})
		// Coarser candidates: best coverage first, then sharpest (smallest pixelSize).
		slices.SortFunc(coarser, func(a, b candidate) int {
			if d := cmp.Compare(b.overlapFrac, a.overlapFrac); d != 0 {
				return d
			}
			if d := cmp.Compare(a.pixelSize, b.pixelSize); d != 0 {
				return d
			}
			return cmp.Compare(b.recency, a.recency)
		})

		selected := make([]candidate, 0, maxReprojectSources)
		// Reserve 1 slot for the best coarser covering frame when available so
		// outer margins are filled on zoom-out or pan past cached edges.
		sameLimit := maxReprojectSources
		if len(coarser) > 0 {
			sameLimit = maxReprojectSources - 1
		}
		for i := 0; i < len(same) && len(selected) < sameLimit; i++ {
			selected = append(selected, same[i])
		}
		coarserUsed := 0
		if len(coarser) > 0 && len(selected) < maxReprojectSources {
			selected = append(selected, coarser[0])
			coarserUsed = 1
		}

		// Fill any remaining slots with the closest-scale remaining frames
		// (finer or coarser) by |log(srcPx/dstPx)|, breaking ties by overlap and recency.
		if len(selected) < maxReprojectSources {
			rest := make([]candidate, 0, len(finer)+max(len(coarser)-coarserUsed, 0))
			rest = append(rest, finer...)
			if coarserUsed < len(coarser) {
				rest = append(rest, coarser[coarserUsed:]...)
			}
			slices.SortFunc(rest, func(a, b candidate) int {
				da := math.Abs(math.Log(a.pixelSize / dstPx))
				db := math.Abs(math.Log(b.pixelSize / dstPx))
				if d := cmp.Compare(da, db); d != 0 {
					return d
				}
				if d := cmp.Compare(b.overlapFrac, a.overlapFrac); d != 0 {
					return d
				}
				return cmp.Compare(b.recency, a.recency)
			})
			for i := 0; i < len(rest) && len(selected) < maxReprojectSources; i++ {
				selected = append(selected, rest[i])
			}
		}
		cached = selected
	}

	// Always include overlapping live extra buffers (e.g. prevBuf) so cached
	// neighbors can never crowd out live pixels or AA corners.
	cands := make([]candidate, 0, len(cached)+len(liveCands))
	cands = append(cands, cached...)
	cands = append(cands, liveCands...)

	// Composite coarsest-first (largest pixelSize first); break ties by recency
	// (older first so newer / live prevBuf overwrites older and preserves HasSS).
	slices.SortFunc(cands, func(a, b candidate) int {
		if d := cmp.Compare(b.pixelSize, a.pixelSize); d != 0 {
			return d
		}
		return cmp.Compare(a.recency, b.recency)
	})

	wrote := 0
	for _, cand := range cands {
		wrote += dst.ReprojectFrom(cand.buf)
	}
	if wrote == 0 {
		return 0
	}
	populated := 0
	for _, st := range dst.States {
		if st != PixelEmpty {
			populated++
		}
	}
	return populated
}

// LookupViewport returns the best (highest-resolution, most-recent) cached
// FrameBuffer whose viewport matches vp, regardless of pixel dimensions.
// The returned buffer is owned by the cache and must be treated as read-only.
// Useful for reusing escape-count statistics (e.g. bookmark auto color probes).
func (c *FrameCache) LookupViewport(vp Viewport) *FrameBuffer {
	if c == nil {
		return nil
	}
	var best *FrameBuffer
	bestPixels := 0
	for i := len(c.entries) - 1; i >= 0; i-- {
		e := c.entries[i]
		if e.buf.VP == vp && e.exactCount > bestPixels {
			best = e.buf
			bestPixels = e.exactCount
		}
	}
	return best
}

func (c *FrameCache) findExact(w, h int, vp Viewport) int {
	for i := len(c.entries) - 1; i >= 0; i-- {
		b := c.entries[i].buf
		if b.W == w && b.H == h && b.VP == vp {
			return i
		}
	}
	return -1
}

func (c *FrameCache) touch(idx int) {
	last := len(c.entries) - 1
	if idx < 0 || idx >= last {
		return
	}
	e := c.entries[idx]
	copy(c.entries[idx:], c.entries[idx+1:])
	c.entries[last] = e
}

func viewportBoundingSpans(vp Viewport) (float64, float64) {
	if vp.Angle == 0 {
		return vp.SpanX, vp.SpanY
	}
	sinA, cosA := math.Sincos(vp.Angle)
	ac, as := math.Abs(cosA), math.Abs(sinA)
	return vp.SpanX*ac + vp.SpanY*as, vp.SpanX*as + vp.SpanY*ac
}

func viewportOverlapFraction(dst, src Viewport) float64 {
	if dst.SpanX <= 0 || dst.SpanY <= 0 || src.SpanX <= 0 || src.SpanY <= 0 {
		return 0
	}
	dstW, dstH := viewportBoundingSpans(dst)
	srcW, srcH := viewportBoundingSpans(src)
	dx := math.Abs(DDSub(dst.CX, src.CX).Float64())
	ox := min(dstW, srcW, (dstW+srcW)*0.5-dx)
	if ox <= 0 {
		return 0
	}
	dy := math.Abs(DDSub(dst.CY, src.CY).Float64())
	oy := min(dstH, srcH, (dstH+srcH)*0.5-dy)
	if oy <= 0 {
		return 0
	}
	return (ox * oy) / (dstW * dstH)
}
