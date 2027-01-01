// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

// Run configures the initialized tcell/v3 Screen and runs the interactive UI
// presenter loop (sole owner of the Screen) alongside a background fractal
// compute worker until the user quits.
func Run(s tcell.Screen, opts config.Options) {
	s.SetTitle("fractty")
	s.SetStyle(tcell.StyleDefault)
	s.EnableMouse()
	s.EnableFocus()
	s.EnablePaste()
	s.Clear()

	quit := make(chan struct{})
	var quitOnce sync.Once
	signalQuit := func() {
		quitOnce.Do(func() { close(quit) })
	}

	computeWake := make(chan struct{}, 1)
	wakeCompute := func() {
		select {
		case computeWake <- struct{}{}:
		default:
		}
	}

	frameReady := make(chan struct{}, 1)
	notifyUI := func() {
		select {
		case frameReady <- struct{}{}:
		default:
		}
	}

	statusTick := make(chan struct{}, 1)
	notifyStatus := func() {
		select {
		case statusTick <- struct{}{}:
		default:
		}
	}

	app := NewState()
	detected := palette.DetectCaps(s.Colors())
	caps := palette.ParseColorMode(opts.ColorMode, detected)
	app.SetCaps(caps)
	app.SetMaxCaps(detected)
	w, h := s.Size()
	if opts.FromLastKeyframe {
		if kf, err := LoadLastKeyframe(DefaultKeyframeFile); err == nil {
			app.ApplyKeyframe(w, h, kf, opts)
		} else {
			if opts.PaletteIndex < 0 {
				opts.PaletteIndex = palette.RandomIndexForMode(caps.ColorMode)
			}
			app.ApplyStartupOptions(w, h, opts)
		}
	} else {
		if opts.PaletteIndex < 0 {
			opts.PaletteIndex = palette.RandomIndexForMode(caps.ColorMode)
		}
		app.ApplyStartupOptions(w, h, opts)
	}

	statusClr := newStatusTimer(notifyStatus)
	defer statusClr.Stop()

	frames := &frameExchange{}
	worker := &computeWorker{
		app:       app,
		frames:    frames,
		wake:      computeWake,
		quit:      quit,
		notifyUI:  notifyUI,
		statusClr: statusClr,
		cache:     fractal.NewFrameCache(fractal.DefaultFrameCacheBytes),
	}

	presenter := &uiPresenter{
		s:            s,
		app:          app,
		frames:       frames,
		wakeCompute:  wakeCompute,
		statusClr:    statusClr,
		frameReady:   frameReady,
		statusTick:   statusTick,
		quit:         quit,
		signalQuit:   signalQuit,
		paceInterval: framePaceInterval,
		now:          time.Now,
	}

	var wg sync.WaitGroup
	wg.Go(worker.run)

	wakeCompute()
	presenter.run()
	signalQuit()
	wg.Wait()
}

const (
	halfResMinDim        = 16
	halfResIterThreshold = 1000
	halfResLargePixels   = 20000
	halfResLargeIter     = 500
	halfResHugePixels    = 100000

	animColorProbeW           = 24
	animColorProbeH           = 16
	animColorProbeTimeout     = 100 * time.Millisecond
	animColorProbeDeepTimeout = 250 * time.Millisecond

	activityDelay   = 500 * time.Millisecond
	spinnerInterval = 100 * time.Millisecond

	// framePaceInterval caps terminal screen flushes during rapid drags,
	// key-repeat floods, and progressive refinement (~60 Hz). Idle interactions
	// still present immediately with zero added latency.
	framePaceInterval = 16 * time.Millisecond
	maxEventDrain     = 64
)

// statusTimer coalesces transient status-clear redraws into a single timer so
// rapid mouse drags and key repeats never accumulate timer goroutines.
type statusTimer struct {
	mu    sync.Mutex
	timer *time.Timer
	fire  func()
}

func newStatusTimer(fire func()) *statusTimer {
	return &statusTimer{fire: fire}
}

func (t *statusTimer) Schedule(d time.Duration) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if d <= 0 {
		d = statusClearGrace
	}
	if t.timer == nil {
		t.timer = time.AfterFunc(d, t.fire)
		return
	}
	t.timer.Reset(d)
}

func (t *statusTimer) Stop() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.timer != nil {
		t.timer.Stop()
	}
}

func renderWorkers(w, h int) int {
	n := runtime.NumCPU()
	if w*h >= halfResHugePixels && n > 2 {
		return n - 1
	}
	return max(n, 1)
}

func presentOverlayFast(s tcell.Screen, layer *fractalLayer, overlay OverlayState) {
	if layer != nil && layer.blit(s) {
		layer.lastSel = overlay.Selection
		drawOverlays(s, overlay, layer.wideRamp, true)
		s.Show()
		return
	}
	PresentOverlays(s, overlay)
}

func isSelectionOnlyChange(prev, cur ChromeState) bool {
	return prev.Overlay == cur.Overlay &&
		prev.BookmarkIdx == cur.BookmarkIdx &&
		prev.Status == cur.Status &&
		prev.HUD == cur.HUD &&
		prev.Rotating == cur.Rotating &&
		prev.Selection != cur.Selection &&
		cur.Overlay == OverlayNone
}

// coalesceMouseEvent drains immediately queued mouse-motion events with the
// same button mask and modifiers so bursty drags collapse to the latest cursor
// position. Any non-matching event is returned as pending to be handled next.
func coalesceMouseEvent(evCh <-chan tcell.Event, first *tcell.EventMouse) (*tcell.EventMouse, tcell.Event) {
	buttons := first.Buttons()
	const wheelMask = tcell.WheelUp | tcell.WheelDown | tcell.WheelLeft | tcell.WheelRight
	if buttons == tcell.ButtonNone || buttons&wheelMask != 0 {
		return first, nil
	}
	mods := first.Modifiers()
	latest := first
	for {
		select {
		case next, ok := <-evCh:
			if !ok || next == nil {
				return latest, nil
			}
			m, isMouse := next.(*tcell.EventMouse)
			if !isMouse || m.Buttons() != buttons || m.Modifiers() != mods {
				return latest, next
			}
			latest = m
		default:
			return latest, nil
		}
	}
}

// frameExchange hands FrameBuffer snapshots from the background compute worker
// to the UI presenter goroutine without concurrent mutation or per-flush heap
// allocations.
type frameExchange struct {
	mu          sync.Mutex
	buf         *fractal.FrameBuffer
	version     uint64
	verAtom     atomic.Uint64
	dirtyW      int
	dirtyH      int
	dirtyBlocks []bool
	fullDirty   bool
}

func (f *frameExchange) Version() uint64 {
	return f.verAtom.Load()
}

// publish copies src into the reusable exchange buffer and bumps the frame
// version. When force is false (intermediate progressive flushes), it uses
// TryLock so compute workers never stall waiting on UI shading. When src tracks
// dirty blocks and only a subset changed, only those blocks are copied and
// merged into f.dirtyBlocks for incremental presenter re-shading.
func (f *frameExchange) publish(src *fractal.FrameBuffer, force bool) bool {
	if src == nil || src.W <= 0 || src.H <= 0 {
		return false
	}
	if force {
		f.mu.Lock()
	} else if !f.mu.TryLock() {
		return false
	}
	defer f.mu.Unlock()

	n := src.W * src.H
	cn := src.CornerCount()
	srcHasSS := len(src.HasSS) == n && len(src.CornerStates) == cn

	fullCopy := f.buf == nil ||
		f.buf.W != src.W || f.buf.H != src.H ||
		f.buf.VP != src.VP || f.buf.MaxIter != src.MaxIter ||
		!src.DirtyTracked || src.DirtyFull

	if f.buf == nil || f.buf.W != src.W || f.buf.H != src.H {
		f.buf = fractal.NewFrameBufferWithIter(src.W, src.H, src.VP, src.MaxIter)
		fullCopy = true
	} else {
		f.buf.VP = src.VP
		f.buf.MaxIter = src.MaxIter
	}

	if srcHasSS && len(f.buf.HasSS) != n {
		f.buf.EnsureSS()
		fullCopy = true
	} else if !srcHasSS && len(f.buf.HasSS) > 0 {
		f.buf.ClearSS()
		fullCopy = true
	}

	dw := (src.W + fractal.DirtyBlockSize - 1) / fractal.DirtyBlockSize
	dh := (src.H + fractal.DirtyBlockSize - 1) / fractal.DirtyBlockSize
	if f.dirtyW != dw || f.dirtyH != dh || len(f.dirtyBlocks) != dw*dh {
		f.dirtyW = dw
		f.dirtyH = dh
		f.dirtyBlocks = make([]bool, dw*dh)
		fullCopy = true
	}

	if fullCopy || src.DirtyW != dw || src.DirtyH != dh || len(src.DirtyBlocks) != dw*dh {
		copy(f.buf.Vals, src.Vals)
		copy(f.buf.Dists, src.Dists)
		copy(f.buf.States, src.States)
		if srcHasSS {
			copy(f.buf.CornerVals, src.CornerVals)
			copy(f.buf.CornerDists, src.CornerDists)
			copy(f.buf.CornerStates, src.CornerStates)
			copy(f.buf.HasSS, src.HasSS)
		}
		f.fullDirty = true
		clear(f.dirtyBlocks)
	} else {
		w, h := src.W, src.H
		cw := w + 1
		anyDirty := false
		for by := range dh {
			row := by * dw
			y0 := by * fractal.DirtyBlockSize
			y1 := min(y0+fractal.DirtyBlockSize, h)
			for bx := range dw {
				if !src.DirtyBlocks[row+bx] {
					continue
				}
				anyDirty = true
				f.dirtyBlocks[row+bx] = true
				x0 := bx * fractal.DirtyBlockSize
				x1 := min(x0+fractal.DirtyBlockSize, w)
				for y := y0; y < y1; y++ {
					off0 := y*w + x0
					off1 := y*w + x1
					copy(f.buf.Vals[off0:off1], src.Vals[off0:off1])
					copy(f.buf.Dists[off0:off1], src.Dists[off0:off1])
					copy(f.buf.States[off0:off1], src.States[off0:off1])
					if srcHasSS {
						copy(f.buf.HasSS[off0:off1], src.HasSS[off0:off1])
					}
				}
				if srcHasSS {
					cy1 := min(y1+1, h+1)
					cx1 := min(x1+1, cw)
					for cy := y0; cy < cy1; cy++ {
						c0 := cy*cw + x0
						c1 := cy*cw + cx1
						copy(f.buf.CornerVals[c0:c1], src.CornerVals[c0:c1])
						copy(f.buf.CornerDists[c0:c1], src.CornerDists[c0:c1])
						copy(f.buf.CornerStates[c0:c1], src.CornerStates[c0:c1])
					}
				}
			}
		}
		if !anyDirty && f.buf.SSDone == src.SSDone {
			return false
		}
	}

	f.buf.SSDone = src.SSDone
	if src.DirtyTracked {
		src.ClearDirty()
	}
	f.version++
	f.verAtom.Store(f.version)
	return true
}

// uiPresenter is the sole owner of tcell.Screen and fractalLayer. It handles
// input events, drains bursty drags, triggers background compute for view
// changes, and frame-paces screen presentation so large terminals stay snappy.
type uiPresenter struct {
	s           tcell.Screen
	app         *State
	frames      *frameExchange
	wakeCompute func()
	statusClr   *statusTimer
	frameReady  <-chan struct{}
	statusTick  <-chan struct{}
	quit        <-chan struct{}
	signalQuit  func()

	paceInterval time.Duration
	now          func() time.Time

	layer        fractalLayer
	lastFrame    uint64
	lastShading  ShadingState
	lastChrome   ChromeState
	hasPresented bool
	lastPresent  time.Time
	dirty           DirtyFlags
	viewPending     bool
	pasting         bool
	spinnerFrame    int
	activityVisible bool
}

func (u *uiPresenter) run() {
	evCh := u.s.EventQ()
	if u.now == nil {
		u.now = time.Now
	}

	paceTimer := time.NewTimer(time.Hour)
	if !paceTimer.Stop() {
		<-paceTimer.C
	}
	defer paceTimer.Stop()
	paceArmed := false
	armPace := func(d time.Duration) {
		if paceArmed {
			return
		}
		if d < 0 {
			d = 0
		}
		paceTimer.Reset(d)
		paceArmed = true
	}

	activityDelayTimer := time.NewTimer(time.Hour)
	if !activityDelayTimer.Stop() {
		<-activityDelayTimer.C
	}
	defer activityDelayTimer.Stop()
	delayArmed := false

	spinnerTimer := time.NewTimer(time.Hour)
	if !spinnerTimer.Stop() {
		<-spinnerTimer.C
	}
	defer spinnerTimer.Stop()
	spinnerArmed := false

	syncSpinner := func() {
		phase := u.app.Activity()
		if phase == ActivityIdle {
			if delayArmed {
				activityDelayTimer.Stop()
				delayArmed = false
			}
			if spinnerArmed {
				spinnerTimer.Stop()
				spinnerArmed = false
			}
			if u.activityVisible {
				u.activityVisible = false
				u.dirty |= DirtyChrome
			}
			return
		}
		if u.activityVisible {
			if !spinnerArmed {
				spinnerTimer.Reset(spinnerInterval)
				spinnerArmed = true
			}
		} else if !delayArmed {
			activityDelayTimer.Reset(activityDelay)
			delayArmed = true
		}
	}

	var pending tcell.Event
	for {
		fromTimer := false
		if pending != nil {
			ev := pending
			pending = nil
			var quitNow bool
			pending, quitNow = u.processEventBurst(evCh, ev)
			if quitNow {
				u.signalQuit()
				return
			}
		} else {
			select {
			case <-u.quit:
				return
			case ev, ok := <-evCh:
				if !ok || ev == nil {
					u.signalQuit()
					return
				}
				var quitNow bool
				pending, quitNow = u.processEventBurst(evCh, ev)
				if quitNow {
					u.signalQuit()
					return
				}
			case <-u.frameReady:
				u.viewPending = false
				u.dirty |= DirtyShading | DirtyChrome
			case <-u.statusTick:
				u.dirty |= DirtyChrome
			case <-activityDelayTimer.C:
				delayArmed = false
				if u.app.Activity() != ActivityIdle && !u.activityVisible {
					u.activityVisible = true
					u.dirty |= DirtyChrome
				}
			case <-spinnerTimer.C:
				spinnerArmed = false
				if u.activityVisible && u.app.Activity() != ActivityIdle {
					u.spinnerFrame = (u.spinnerFrame + 1) % len(brailleSpinnerFrames)
					u.dirty |= DirtyChrome
				}
			case <-paceTimer.C:
				paceArmed = false
				fromTimer = true
			}
		}

		// Coalesce any frameReady / statusTick signals that arrived alongside
		// input or pacing ticks so they present together in a single s.Show().
		select {
		case <-u.frameReady:
			u.viewPending = false
			u.dirty |= DirtyShading | DirtyChrome
		default:
		}
		select {
		case <-u.statusTick:
			u.dirty |= DirtyChrome
		default:
		}

		syncSpinner()
		if delay, needArm := u.tryPresent(fromTimer); needArm {
			armPace(delay)
		} else if paceArmed {
			paceTimer.Stop()
			paceArmed = false
		}
		syncSpinner()
	}
}

func (u *uiPresenter) processEventBurst(evCh <-chan tcell.Event, first tcell.Event) (tcell.Event, bool) {
	var batchDirty DirtyFlags
	var pending tcell.Event
	ev := first

	for range maxEventDrain {
		if m, isMouse := ev.(*tcell.EventMouse); isMouse {
			m, pending = coalesceMouseEvent(evCh, m)
			ev = m
		}
		d, shouldQuit := u.handleEvent(ev)
		if shouldQuit {
			return nil, true
		}
		batchDirty |= d

		if pending != nil {
			ev = pending
			pending = nil
			continue
		}
		select {
		case next, ok := <-evCh:
			if !ok || next == nil {
				return nil, true
			}
			ev = next
		default:
			goto done
		}
	}
	// If we hit maxEventDrain with a remaining event, keep it for the next tick.
	pending = ev

done:
	if batchDirty.Has(DirtyView) {
		u.viewPending = true
		u.wakeCompute()
	}
	u.dirty |= batchDirty
	if batchDirty != DirtyNone && u.app.ChromeSnapshot().Status != "" {
		u.statusClr.Schedule(statusDisplayDuration + statusClearGrace)
	}
	return pending, false
}

func (u *uiPresenter) handleEvent(ev tcell.Event) (DirtyFlags, bool) {
	switch ev := ev.(type) {
	case *tcell.EventPaste:
		u.pasting = ev.Start()
		return DirtyNone, false
	case *tcell.EventKey:
		if u.pasting {
			return DirtyNone, false
		}
		w, h := u.s.Size()
		return u.app.HandleKeyEvent(ev, w, h)
	case *tcell.EventMouse:
		w, h := u.s.Size()
		return u.app.HandleMouseEvent(ev, w, h), false
	case *tcell.EventFocus:
		return u.app.HandleFocusEvent(ev), false
	case *tcell.EventResize:
		u.s.Sync()
		w, h := u.s.Size()
		u.app.AdjustForResize(w, h)
		u.layer.valid = false
		return DirtyView | DirtyShading | DirtyChrome, false
	}
	return DirtyNone, false
}

// shouldDeferForView reports whether the presenter should wait briefly for an
// in-flight DirtyView frame instead of burning the frame-pace budget on a
// coordinate-status-only repaint over the previous viewport's fractal cells.
func (u *uiPresenter) shouldDeferForView(cur ChromeState) bool {
	if !u.viewPending || u.dirty.Has(DirtyShading) || !u.hasPresented {
		return false
	}
	return cur.Overlay == u.lastChrome.Overlay &&
		cur.BookmarkIdx == u.lastChrome.BookmarkIdx &&
		cur.Selection == u.lastChrome.Selection
}

func (u *uiPresenter) tryPresent(fromTimer bool) (time.Duration, bool) {
	if u.dirty == DirtyNone {
		return 0, false
	}
	if !fromTimer && u.paceInterval > 0 {
		if !u.lastPresent.IsZero() {
			if elapsed := u.now().Sub(u.lastPresent); elapsed < u.paceInterval {
				return u.paceInterval - elapsed, true
			}
		}
		if u.shouldDeferForView(u.app.ChromeSnapshot()) {
			return u.paceInterval, true
		}
	}
	if u.present() {
		u.lastPresent = u.now()
	}
	u.dirty = DirtyNone
	return 0, false
}

// present renders only the invalidated tiers (fractal shading vs chrome
// overlays vs O(perimeter) selection delta) and calls s.Show() if anything
// visually changed.
func (u *uiPresenter) present() bool {
	curOverlay := u.app.OverlaySnapshot()
	if u.activityVisible && curOverlay.Activity != ActivityIdle {
		curOverlay.SpinnerFrame = u.spinnerFrame
	} else {
		curOverlay.Activity = ActivityIdle
	}
	frameVer := u.frames.Version()

	// While dragging a box-zoom marquee, defer progressive canvas flushes so
	// the selection outline stays on the O(perimeter) fast path and never stalls
	// behind full-screen shading. The deferred frame paints as soon as the drag
	// ends or is cancelled.
	deferForSelection := curOverlay.Selection.Active &&
		u.hasPresented &&
		u.layer.valid &&
		curOverlay.ShadingState == u.lastShading &&
		curOverlay.Overlay == OverlayNone

	needFractal := !deferForSelection && (!u.layer.valid ||
		frameVer != u.lastFrame ||
		!u.hasPresented ||
		curOverlay.ShadingState != u.lastShading)
	needChrome := !u.hasPresented || curOverlay.ChromeState != u.lastChrome

	if !needFractal && !needChrome {
		return false
	}

	if needFractal {
		u.frames.mu.Lock()
		if u.frames.buf != nil {
			canIncremental := u.layer.valid &&
				u.hasPresented &&
				curOverlay.ShadingState == u.lastShading &&
				!u.frames.fullDirty &&
				len(u.frames.dirtyBlocks) > 0 &&
				(curOverlay.ColorMode == palette.ModeTrueColor || curOverlay.ColorMode == palette.ModeMono) &&
				!curOverlay.GlyphMode.IsRamp()
			var wideRamp int
			if canIncremental {
				wideRamp = renderFractalLayerCellsDirty(u.s, &u.layer, u.frames.buf, curOverlay.ShadingState, u.frames.dirtyBlocks, u.frames.dirtyW, u.frames.dirtyH)
			} else {
				wideRamp = renderFractalLayerCells(u.s, &u.layer, u.frames.buf, curOverlay.ShadingState)
			}
			u.frames.fullDirty = false
			clear(u.frames.dirtyBlocks)
			ver := u.frames.version
			u.frames.mu.Unlock()
			if wideRamp == 0 {
				return false
			}
			// When chrome also changed (e.g. Help/Bookmarks closed, status pill
			// expired, or selection moved) during an incremental dirty-block
			// update, blit the updated fractal layer so old overlay cells outside
			// the dirty blocks are erased without re-shading the full frame.
			// When chrome did not change but a selection marquee is active,
			// restore the marquee border cells before drawOverlays so
			// drawSelectionBox samples the true underlying fractal cells.
			if canIncremental {
				if needChrome {
					u.layer.blit(u.s)
				} else if u.layer.lastSel.Active {
					u.layer.restoreSelectionBorder(u.s, u.layer.lastSel)
				}
			}
			u.layer.lastSel = curOverlay.Selection
			drawOverlays(u.s, curOverlay, wideRamp, true)
			u.s.Show()
			u.lastFrame = ver
			u.lastShading = curOverlay.ShadingState
			u.lastChrome = curOverlay.ChromeState
			u.hasPresented = true
			return true
		}
		u.frames.mu.Unlock()
		if needChrome {
			u.s.Clear()
			PresentOverlays(u.s, curOverlay)
			u.lastChrome = curOverlay.ChromeState
			u.hasPresented = true
			return true
		}
		return false
	}

	if isSelectionOnlyChange(u.lastChrome, curOverlay.ChromeState) {
		if presentSelectionDelta(u.s, &u.layer, curOverlay.ChromeState) {
			u.lastChrome = curOverlay.ChromeState
			return true
		}
	}
	presentOverlayFast(u.s, &u.layer, curOverlay)
	u.lastChrome = curOverlay.ChromeState
	return true
}

// computeWorker runs Mandelbrot calculations, reprojection, caching,
// auto-tuning, supersampling, and flight animations off the UI thread,
// publishing finished or progressive FrameBuffers via frameExchange.
type computeWorker struct {
	app       *State
	frames    *frameExchange
	wake      <-chan struct{}
	quit      <-chan struct{}
	notifyUI  func()
	statusClr *statusTimer

	curBuf           *fractal.FrameBuffer
	curBufComputed   int
	curBufSSComputed int
	previewBoosted   bool
	cache            *fractal.FrameCache
	animScaleID      uint64
	animToColorScale float64
	lastAnimVP       fractal.Viewport
	lastAnimW        int
	lastAnimH        int
}

// shouldCacheOnSwitch reports whether an outgoing live buffer has earned a
// cache slot. Completed frames are already cached at refine/AA completion;
// cancelled frames are only cached if they accumulated new AA work or a
// meaningful fraction of newly computed base pixels, preventing rapid drag
// motion from flooding the LRU with shrinking pass-through snapshots.
func (c *computeWorker) shouldCacheOnSwitch(buf *fractal.FrameBuffer) bool {
	if buf == nil || buf.W <= 0 || buf.H <= 0 {
		return false
	}
	if c.curBufSSComputed > 0 {
		return true
	}
	minNew := max((buf.W*buf.H)/16, 1)
	return c.curBufComputed >= minNew
}

func (c *computeWorker) publish(buf *fractal.FrameBuffer, force bool) {
	if c.frames.publish(buf, force) {
		c.notifyUI()
	}
}

func (c *computeWorker) cancelledForStatic(gen uint64, scaleKey uint32) func() bool {
	return func() bool {
		select {
		case <-c.quit:
			return true
		default:
			return c.app.Generation() != gen || c.app.SubpixelScaleKey() != scaleKey
		}
	}
}

func (c *computeWorker) cancelledForSS(gen uint64, scaleKey uint32) func() bool {
	return func() bool {
		select {
		case <-c.quit:
			return true
		default:
			return c.app.Generation() != gen ||
				c.app.SubpixelScaleKey() != scaleKey ||
				c.app.ColorMode() != palette.ModeTrueColor
		}
	}
}

func (c *computeWorker) cancelledForUntil(gen uint64, deadline time.Time) func() bool {
	return func() bool {
		select {
		case <-c.quit:
			return true
		default:
			return c.app.Generation() != gen || time.Now().After(deadline)
		}
	}
}

func (c *computeWorker) run() {
	for {
		select {
		case <-c.quit:
			return
		case <-c.wake:
		}

		for {
			select {
			case <-c.quit:
				return
			default:
			}

			snap := c.app.Snapshot()
			if snap.ScrW <= 0 || snap.ScrH <= 0 {
				break
			}
			sx, sy := snap.Overlay.GlyphMode.SubpixelScale()
			bufW, subH := snap.ScrW*sx, snap.ScrH*sy

			if snap.Animating {
				if !c.renderAnimFrame(snap, bufW, subH) {
					return
				}
				continue
			}
			if c.renderStaticFrame(snap, bufW, subH) {
				if c.app.SetActivity(ActivityIdle) {
					c.notifyUI()
				}
				break
			}
		}
	}
}

// renderAnimFrame computes one frame of a bookmark flight or click-zoom tween.
// Returns false if the quit channel closed while pacing the frame.
func (c *computeWorker) renderAnimFrame(snap RenderSnapshot, w, subH int) bool {
	isDirectTween := snap.AnimDuration <= clickZoomAnimDuration
	if c.animScaleID != snap.AnimID {
		c.animScaleID = snap.AnimID
		c.lastAnimVP = fractal.Viewport{}
		c.lastAnimW, c.lastAnimH = 0, 0
		if c.curBuf != nil && (c.curBuf.IsComplete() || c.shouldCacheOnSwitch(c.curBuf)) {
			c.cache.Put(c.curBuf)
		}
		if isDirectTween {
			// Skip destination probe on short click-zoom tweens so every frame
			// goes toward smooth motion; UpdateAutoColorScale damps on landing.
			c.animToColorScale = 0
		} else if scale := autoColorScaleFromBuf(c.cache.LookupViewport(snap.AnimTo)); scale > 0 {
			c.animToColorScale = scale
		} else {
			probeDeadline := time.Now().Add(animColorProbeTimeout)
			c.animToColorScale = probeAutoColorScale(snap.AnimTo, snap.ScrW, snap.ScrH*subpixelsPerRow, c.cancelledForUntil(snap.Generation, probeDeadline))
		}
	}

	animDur := snap.AnimDuration
	if animDur <= 0 {
		animDur = bookmarkAnimMinDuration
	}
	elapsed := time.Since(snap.AnimStart)
	t := min(max(elapsed.Seconds()/animDur.Seconds(), 0.0), 1.0)
	if t >= 1.0 {
		if c.app.FinishAnimationWithColorScale(snap.AnimID, c.animToColorScale) {
			c.statusClr.Schedule(statusDisplayDuration + statusClearGrace)
			c.notifyUI()
		}
		return true
	}

	frameStart := time.Now()
	frameVP := fractal.FlightViewport(snap.AnimFrom, snap.AnimOverview, snap.AnimTo, t)
	if c.lastAnimW != w || c.lastAnimH != subH || c.lastAnimVP != frameVP {
		frameIter := fractal.BaseMaxIter(frameVP, snap.ScrW, snap.ScrH*subpixelsPerRow)
		if isDirectTween {
			// Direct click/box tweens preserve the active auto-boosted or manual
			// iteration limit so deep minibrots never flash black mid-zoom.
			frameIter = snap.MaxIter
		}

		var nextBuf *fractal.FrameBuffer
		reprojectedOnly := false
		if isDirectTween {
			reproj := fractal.NewFrameBufferWithIter(w, subH, frameVP, frameIter)
			populated := c.cache.ReprojectInto(reproj, c.curBuf)
			if populated == w*subH {
				nextBuf = reproj
				reprojectedOnly = true
			} else if populated > 0 {
				nextBuf = reproj
			}
		}

		if !reprojectedOnly {
			scaleDiv := 2
			if frameIter >= halfResIterThreshold || frameVP.NeedsDeepPrecisionForSize(w, subH) {
				scaleDiv = 3
			}
			coarseW, coarseH := max(w/scaleDiv, 1), max(subH/scaleDiv, 1)
			coarseBuf := fractal.NewFrameBufferWithIter(coarseW, coarseH, frameVP, frameIter)

			deadline := frameStart.Add(bookmarkAnimFrameBudget)
			if animEnd := snap.AnimStart.Add(animDur); animEnd.Before(deadline) {
				deadline = animEnd
			}
			isFrameCancelled := c.cancelledForUntil(snap.Generation, deadline)
			completed, _ := fractal.RefineBuffer(coarseBuf, nil, isFrameCancelled)
			if completed && !isFrameCancelled() {
				for st := coarseBuf.IterStats(); st.Escaped == 0 && st.Unresolved > 0 && coarseBuf.MaxIter < fractal.MaxMaxIter; st = coarseBuf.IterStats() {
					nextIter := fractal.ClampMaxIter(coarseBuf.MaxIter * 2)
					if nextIter <= coarseBuf.MaxIter {
						break
					}
					boosted := fractal.NewFrameBufferWithIter(coarseW, coarseH, frameVP, nextIter)
					boosted.AdoptRefOrbit(coarseBuf)
					if ok, _ := fractal.RefineBuffer(boosted, nil, isFrameCancelled); ok {
						coarseBuf = boosted
					} else {
						break
					}
				}
			}
			if completed && c.app.Generation() == snap.Generation {
				st := coarseBuf.IterStats()
				allUnresolved := st.Escaped == 0 && st.Unresolved > 0
				if !allUnresolved {
					if nextBuf == nil {
						nextBuf = fractal.NewFrameBufferWithIter(w, subH, frameVP, coarseBuf.MaxIter)
						nextBuf.FillApproxFrom(coarseBuf)
					} else {
						nextBuf.FillEmptyApproxFrom(coarseBuf)
					}
					c.curBuf = nextBuf
					c.curBufComputed = 0
					c.curBufSSComputed = 0
				}
			}
		}

		if nextBuf != nil && c.app.Generation() == snap.Generation {
			c.lastAnimVP = frameVP
			c.lastAnimW, c.lastAnimH = w, subH
			var frameScale float64
			if c.animToColorScale > 0 {
				frameScale = animColorScale(snap.AnimFromColorScale, c.animToColorScale, snap.AnimFrom, snap.AnimOverview, snap.AnimTo, t)
			}
			c.app.AdvanceAnimation(snap.AnimID, frameVP, frameScale)
			c.publish(nextBuf, true)
		}
	}

	frameInterval := bookmarkAnimFrameInterval
	if isDirectTween {
		frameInterval = framePaceInterval
	}
	if rem := frameInterval - time.Since(frameStart); rem > 0 {
		timer := time.NewTimer(rem)
		select {
		case <-c.quit:
			timer.Stop()
			return false
		case <-c.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
	return true
}

// autoColorScaleFromBuf computes the target auto color scale from a completed
// buffer's escape-count spread, returning 0 if too few escaped pixels exist.
func autoColorScaleFromBuf(buf *fractal.FrameBuffer) float64 {
	if buf == nil {
		return 0
	}
	spread, count := buf.LogEscapeSpread()
	if count < 32 || spread <= 0 {
		return 0
	}
	return palette.AutoColorScaleForSpread(buf.VP.SpanX, buf.VP.SpanY, spread)
}

// probeAutoColorScale evaluates a tiny coarse grid of the flight destination
// so the animation can smoothly glide toward the destination's color density.
func probeAutoColorScale(vp fractal.Viewport, w, subH int, isCancelled func() bool) float64 {
	probe := fractal.NewFrameBufferWithIter(animColorProbeW, animColorProbeH, vp, fractal.BaseMaxIter(vp, w, subH))
	ok, _ := fractal.RefineBuffer(probe, nil, isCancelled)
	if !ok {
		return 0
	}
	return autoColorScaleFromBuf(probe)
}

// probeAutoColorScaleDeepBuffer evaluates a tiny coarse grid of a cold
// deep-zoom startup viewport (boosting MaxIter when needed within a short
// deadline) so the first published frame starts near its final color density.
func probeAutoColorScaleDeepBuffer(src *fractal.FrameBuffer, isCancelled func() bool) *fractal.FrameBuffer {
	if src == nil || src.W <= 0 || src.H <= 0 {
		return nil
	}
	deadline := time.Now().Add(animColorProbeDeepTimeout)
	probeCancel := func() bool {
		if isCancelled != nil && isCancelled() {
			return true
		}
		return time.Now().After(deadline)
	}
	probe := fractal.NewFrameBufferWithIter(animColorProbeW, animColorProbeH, src.VP, src.MaxIter)
	probe.AdoptRefOrbit(src)
	ok, _ := fractal.RefineBuffer(probe, nil, probeCancel)
	if !ok {
		return nil
	}
	for st := probe.IterStats(); st.Escaped == 0 && st.Unresolved > 0 && probe.MaxIter < fractal.MaxMaxIter; st = probe.IterStats() {
		nextIter := fractal.ClampMaxIter(probe.MaxIter * 2)
		if nextIter <= probe.MaxIter {
			break
		}
		boosted := fractal.NewFrameBufferWithIter(animColorProbeW, animColorProbeH, src.VP, nextIter)
		boosted.AdoptRefOrbit(probe)
		if ok, _ := fractal.RefineBuffer(boosted, nil, probeCancel); ok {
			probe = boosted
		} else {
			break
		}
	}
	if _, count := probe.LogEscapeSpread(); count < 32 {
		return nil
	}
	return probe
}

func lerpLogScale(a, b, t float64) float64 {
	if a <= 0 {
		a = 1.0
	}
	if b <= 0 {
		b = 1.0
	}
	t = min(max(t, 0), 1)
	e := t * t * (3.0 - 2.0*t)
	return a * math.Pow(b/a, e)
}

// animColorScale smoothly interpolates AutoColorScale across a bookmark flight,
// dipping toward 1.0 through the overview when flying between two deep zooms.
func animColorScale(fromScale, toScale float64, from, overview, to fractal.Viewport, t float64) float64 {
	if from.SpanY >= overview.SpanY*0.95 || to.SpanY >= overview.SpanY*0.95 {
		return lerpLogScale(fromScale, toScale, t)
	}
	if t < 0.5 {
		return lerpLogScale(fromScale, 1.0, t*2)
	}
	return lerpLogScale(1.0, toScale, (t-0.5)*2)
}

// renderStaticFrame reprojects, refines, auto-tunes, and supersamples the
// current viewport. Returns true when the frame is finished and the worker can
// sleep waiting for the next wake signal.
func (c *computeWorker) renderStaticFrame(snap RenderSnapshot, w, subH int) bool {
	isPreviewBoost := c.previewBoosted
	c.previewBoosted = false
	if c.curBuf == nil || c.curBuf.W != w || c.curBuf.H != subH || c.curBuf.VP != snap.VP || c.curBuf.MaxIter != snap.MaxIter {
		prevBuf := c.curBuf
		prevCacheable := c.shouldCacheOnSwitch(prevBuf)
		sameVPBoost := isPreviewBoost && prevBuf != nil && prevBuf.W == w && prevBuf.H == subH && prevBuf.VP == snap.VP
		nextBuf := fractal.NewFrameBufferWithIter(w, subH, snap.VP, snap.MaxIter)
		nextBuf.AdoptRefOrbit(prevBuf)
		populated, exactHit := c.cache.RestoreExact(nextBuf)
		// Never let an incomplete or non-AA cache hit discard live pixels or
		// AA corners from prevBuf / overlapping neighbors.
		if !exactHit || !nextBuf.IsComplete() || !nextBuf.SSDone {
			if rep := c.cache.ReprojectInto(nextBuf, prevBuf); rep > populated {
				populated = rep
			}
		}
		// Skip caching prevBuf when replacing an under-iterated coarse preview
		// after an immediate auto-iter boost so partial low-iter previews do
		// not occupy cache slots.
		if prevBuf != nil && prevCacheable && !sameVPBoost {
			c.cache.Put(prevBuf)
		}
		c.curBuf = nextBuf
		c.curBuf.EnableDirtyTracking()
		c.curBufComputed = 0
		c.curBufSSComputed = 0
		if populated > 0 {
			c.publish(nextBuf, true)
		}
		isPreviewBoost = sameVPBoost
	}

	scaleKey := packSubpixelScale(snap.Overlay.GlyphMode)
	isCancelled := c.cancelledForStatic(snap.Generation, scaleKey)
	progressivePublish := func() {
		if !isCancelled() {
			c.publish(c.curBuf, false)
		}
	}

	if c.app.Activity() == ActivityIdle {
		if c.app.SetActivity(ActivityRendering) {
			c.notifyUI()
		}
	}

	workers := renderWorkers(c.curBuf.W, c.curBuf.H)
	if !c.app.HasAutoColorSeed() && shouldHalfResPreview(c.curBuf) && c.curBuf.VP.NeedsDeepPrecisionForSize(c.curBuf.W, c.curBuf.H) {
		if probe := probeAutoColorScaleDeepBuffer(c.curBuf, isCancelled); probe != nil && !isCancelled() {
			c.curBuf.AdoptRefOrbit(probe)
			c.app.UpdateAutoColorScalePreview(snap.Generation, probe)
		}
	}
	if isPreviewBoost || shouldHalfResPreview(c.curBuf) {
		if ok, coarseComputed := fractal.CoarsePreview(c.curBuf, workers, isCancelled); ok && !isCancelled() {
			c.curBuf.MarkFullDirty()
			c.curBufComputed += coarseComputed
			c.app.UpdateAutoColorScalePreview(snap.Generation, c.curBuf)
			c.publish(c.curBuf, true)
			if c.app.AutoTuneIterations(snap.Generation, c.curBuf.IterStats()) {
				c.previewBoosted = true
				c.statusClr.Schedule(statusDisplayDuration + statusClearGrace)
				c.notifyUI()
				return false
			}
		}
	}

	completed, computed := fractal.RefineBufferParallel(c.curBuf, workers, progressivePublish, isCancelled)
	c.curBufComputed += computed
	if completed {
		c.cache.Put(c.curBuf)
	}
	// Auto iterations: if the finished frame looks under-iterated, raise the
	// limit and loop to refine again before spending time on supersampling.
	if completed && !isCancelled() && c.app.AutoTuneIterations(snap.Generation, c.curBuf.IterStats()) {
		c.statusClr.Schedule(statusDisplayDuration + statusClearGrace)
		c.notifyUI()
		return false
	}
	if completed && !isCancelled() {
		scaleChanged := c.app.UpdateAutoColorScale(snap.Generation, c.curBuf)
		if computed > 0 || scaleChanged || c.frames.Version() == 0 {
			if c.frames.publish(c.curBuf, true) || scaleChanged {
				c.notifyUI()
			}
		}
	}
	if completed && !c.curBuf.SSDone && !isCancelled() {
		sh := c.app.ShadingSnapshot()
		if usesQuincunxSS(sh.ColorMode, sh.PaletteIdx, sh.GlyphMode) {
			if c.app.SetActivity(ActivitySmoothing) {
				c.notifyUI()
			}
			isSSCancelled := c.cancelledForSS(snap.Generation, scaleKey)
			ssProgressivePublish := func() {
				if !isSSCancelled() {
					c.publish(c.curBuf, false)
				}
			}
			var ssCount int
			completed, ssCount = fractal.SupersampleEdges(c.curBuf, workers, ssProgressivePublish, isSSCancelled)
			c.curBufSSComputed += ssCount
			if ssCount > 0 || (completed && c.curBuf.SSDone) {
				c.cache.Put(c.curBuf)
			}
			if completed && !isSSCancelled() && (ssCount > 0 || c.curBuf.HasDirty()) {
				c.publish(c.curBuf, true)
			}
		}
	}

	return completed && !isCancelled()
}

// shouldHalfResPreview reports whether buf is expensive enough (deep zoom,
// high iteration count, or high-density canvas) and has enough uncomputed
// pixels to warrant a fast half-resolution preview pass before full refinement.
func shouldHalfResPreview(buf *fractal.FrameBuffer) bool {
	if buf == nil || buf.W < halfResMinDim || buf.H < halfResMinDim {
		return false
	}
	expensive := buf.VP.NeedsDeepPrecisionForSize(buf.W, buf.H) ||
		buf.MaxIter >= halfResIterThreshold ||
		buf.W*buf.H >= halfResHugePixels ||
		(buf.W*buf.H >= halfResLargePixels && buf.MaxIter >= halfResLargeIter)
	if !expensive {
		return false
	}
	// Skip coarse preview when reprojection already covers most of the viewport
	// (e.g. PageUp/wheel zoom in, or zoom out with a wider cached frame), since
	// splatting 2x2 blocks would look chunkier than the reprojected frame.
	// However, if nothing escaped yet and many pixels are unresolved approximations
	// (e.g. after raising MaxIter on a blank frame), run a coarse preview so the
	// screen fills in quickly instead of painting the outer border then tiles.
	empty := 0
	escaped := 0
	unresolvedApprox := 0
	for i, st := range buf.States {
		switch st {
		case fractal.PixelEmpty:
			empty++
		case fractal.PixelApprox:
			if buf.Vals[i] >= 0 {
				escaped++
			} else if buf.Vals[i] == fractal.SmoothUnresolved {
				unresolvedApprox++
			}
		case fractal.PixelExact:
			if buf.Vals[i] >= 0 {
				escaped++
			}
		}
	}
	if empty > len(buf.States)/8 {
		return true
	}
	return escaped == 0 && unresolvedApprox > len(buf.States)/8
}
