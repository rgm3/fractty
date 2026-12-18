// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

// Run configures the initialized tcell/v3 Screen and runs the interactive event
// and progressive rendering loops until the user quits.
func Run(s tcell.Screen, opts config.Options) {
	s.SetTitle("fractty")
	s.SetStyle(tcell.StyleDefault.
		Foreground(color.White).
		Background(color.Black))
	s.EnableMouse()
	s.Clear()

	quit := make(chan struct{})
	var quitOnce sync.Once
	signalQuit := func() {
		quitOnce.Do(func() { close(quit) })
	}

	redraw := make(chan struct{}, 1)
	triggerRedraw := func() {
		select {
		case redraw <- struct{}{}:
		default:
		}
	}

	app := NewState()
	detected := palette.DetectCaps(s.Colors())
	app.SetCaps(palette.ParseColorMode(opts.ColorMode, detected))
	w, h := s.Size()
	app.ApplyStartupOptions(w, h, opts)

	var wg sync.WaitGroup
	wg.Go(func() {
		eventLoop(s, app, triggerRedraw, quit, signalQuit)
	})
	wg.Go(func() {
		renderLoop(s, app, redraw, quit, triggerRedraw)
	})

	triggerRedraw()
	<-quit
	wg.Wait()
}

const (
	halfResMinDim        = 16
	halfResIterThreshold = 1000
	halfResLargePixels   = 20000
	halfResLargeIter     = 500

	animColorProbeW       = 24
	animColorProbeH       = 16
	animColorProbeTimeout = 100 * time.Millisecond
)

func scheduleStatusClear(triggerRedraw func()) {
	time.AfterFunc(statusDisplayDuration+statusClearGrace, triggerRedraw)
}

func eventLoop(s tcell.Screen, app *State, triggerRedraw func(), quit <-chan struct{}, signalQuit func()) {
	evCh := s.EventQ()
	for {
		select {
		case <-quit:
			return
		case ev, ok := <-evCh:
			if !ok || ev == nil {
				signalQuit()
				return
			}
			switch ev := ev.(type) {
			case *tcell.EventKey:
				w, h := s.Size()
				changed, shouldQuit := app.HandleKeyEvent(ev, w, h)
				if shouldQuit {
					signalQuit()
					return
				}
				if changed {
					triggerRedraw()
					if app.OverlaySnapshot().Status != "" {
						scheduleStatusClear(triggerRedraw)
					}
				}
			case *tcell.EventMouse:
				w, h := s.Size()
				if app.HandleMouseEvent(ev, w, h) {
					triggerRedraw()
					if app.OverlaySnapshot().Status != "" {
						scheduleStatusClear(triggerRedraw)
					}
				}
			case *tcell.EventResize:
				s.Sync()
				w, h := ev.Size()
				app.AdjustForResize(w, h)
				triggerRedraw()
			}
		}
	}
}

type renderer struct {
	s             tcell.Screen
	app           *State
	redraw        <-chan struct{}
	quit          <-chan struct{}
	triggerRedraw func()

	curBuf           *fractal.FrameBuffer
	lastOverlay      OverlayState
	animScaleID      uint64
	animToColorScale float64
}

func renderLoop(s tcell.Screen, app *State, redraw <-chan struct{}, quit <-chan struct{}, triggerRedraw func()) {
	r := &renderer{
		s:             s,
		app:           app,
		redraw:        redraw,
		quit:          quit,
		triggerRedraw: triggerRedraw,
		lastOverlay:   OverlayState{PaletteIdx: -1},
	}
	r.run()
}

func (r *renderer) run() {
	for {
		select {
		case <-r.quit:
			return
		case <-r.redraw:
		}

		for {
			select {
			case <-r.quit:
				return
			default:
			}

			w, h := r.s.Size()
			if w <= 0 || h <= 0 {
				break
			}
			snap := r.app.Snapshot()
			subH := h * subpixelsPerRow

			if snap.Animating {
				if !r.renderAnimFrame(snap, w, subH) {
					return
				}
				continue
			}
			if r.renderStaticFrame(snap, w, subH) {
				break
			}
		}
	}
}

// renderAnimFrame renders one frame of a bookmark flight animation.
// Returns false if the quit channel closed while pacing the frame.
func (r *renderer) renderAnimFrame(snap RenderSnapshot, w, subH int) bool {
	if r.animScaleID != snap.AnimID {
		r.animScaleID = snap.AnimID
		if snap.AnimToDefault {
			r.animToColorScale = 1.0
		} else {
			r.animToColorScale = probeAutoColorScale(snap.AnimTo, w, subH, r.quit)
		}
	}

	animDur := snap.AnimDuration
	if animDur <= 0 {
		animDur = bookmarkAnimMinDuration
	}
	elapsed := time.Since(snap.AnimStart)
	t := min(max(elapsed.Seconds()/animDur.Seconds(), 0.0), 1.0)
	if t >= 1.0 {
		r.app.FinishAnimationWithColorScale(snap.AnimID, r.animToColorScale)
		scheduleStatusClear(r.triggerRedraw)
		return true
	}

	frameStart := time.Now()
	frameVP := fractal.FlightViewport(snap.AnimFrom, snap.AnimOverview, snap.AnimTo, t)
	if r.curBuf == nil || r.curBuf.W != w || r.curBuf.H != subH || r.curBuf.VP != frameVP {
		frameIter := fractal.BaseMaxIter(frameVP, w, subH)
		scaleDiv := 2
		if frameIter >= halfResIterThreshold || frameVP.NeedsDeepPrecision() {
			scaleDiv = 3
		}
		coarseW, coarseH := max(w/scaleDiv, 1), max(subH/scaleDiv, 1)
		coarseBuf := fractal.NewFrameBufferWithIter(coarseW, coarseH, frameVP, frameIter)

		frameDeadline := frameStart.Add(bookmarkAnimFrameBudget)
		isFrameCancelled := func() bool {
			select {
			case <-r.quit:
				return true
			default:
				return r.app.Generation() != snap.Generation || time.Now().After(frameDeadline)
			}
		}
		completed, _ := fractal.RefineBuffer(coarseBuf, nil, isFrameCancelled)
		if completed && !isFrameCancelled() {
			if st := coarseBuf.IterStats(); st.Escaped == 0 && st.Unresolved > 0 && frameIter < fractal.MaxMaxIter {
				boosted := fractal.NewFrameBufferWithIter(coarseW, coarseH, frameVP, fractal.ClampMaxIter(frameIter*2))
				if ok, _ := fractal.RefineBuffer(boosted, nil, isFrameCancelled); ok {
					coarseBuf = boosted
				}
			}
		}
		if completed && r.app.Generation() == snap.Generation {
			nextBuf := fractal.NewFrameBufferWithIter(w, subH, frameVP, coarseBuf.MaxIter)
			nextBuf.FillApproxFrom(coarseBuf)
			r.curBuf = nextBuf
			var frameScale float64
			if r.animToColorScale > 0 {
				frameScale = animColorScale(snap.AnimFromColorScale, r.animToColorScale, snap.AnimFrom, snap.AnimOverview, snap.AnimTo, t)
			}
			r.app.AdvanceAnimation(snap.AnimID, frameVP, frameScale)
			curOverlay := r.app.OverlaySnapshot()
			if frameScale > 0 {
				curOverlay.AutoColorScale = frameScale
			}
			PresentBuffer(r.s, r.curBuf, curOverlay)
			r.lastOverlay = curOverlay
		}
	}

	if rem := bookmarkAnimFrameInterval - time.Since(frameStart); rem > 0 {
		timer := time.NewTimer(rem)
		select {
		case <-r.quit:
			timer.Stop()
			return false
		case <-r.redraw:
			timer.Stop()
		case <-timer.C:
		}
	}
	return true
}

// probeAutoColorScale evaluates a tiny coarse grid of the flight destination
// so the animation can smoothly glide toward the destination's color density.
func probeAutoColorScale(vp fractal.Viewport, w, subH int, quit <-chan struct{}) float64 {
	probe := fractal.NewFrameBufferWithIter(animColorProbeW, animColorProbeH, vp, fractal.BaseMaxIter(vp, w, subH))
	deadline := time.Now().Add(animColorProbeTimeout)
	isCancelled := func() bool {
		select {
		case <-quit:
			return true
		default:
			return time.Now().After(deadline)
		}
	}
	ok, _ := fractal.RefineBuffer(probe, nil, isCancelled)
	if !ok {
		return 0
	}
	spread, count := probe.LogEscapeSpread()
	if count < 32 || spread <= 0 {
		return 0
	}
	return palette.AutoColorScaleForSpread(vp.SpanX, vp.SpanY, spread)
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
// current viewport. Returns true when the frame is finished and the loop can
// sleep waiting for the next redraw signal.
func (r *renderer) renderStaticFrame(snap RenderSnapshot, w, subH int) bool {
	presented := false
	if r.curBuf == nil || r.curBuf.W != w || r.curBuf.H != subH || r.curBuf.VP != snap.VP || r.curBuf.MaxIter != snap.MaxIter {
		nextBuf := fractal.NewFrameBufferWithIter(w, subH, snap.VP, snap.MaxIter)
		if r.curBuf != nil && nextBuf.ReprojectFrom(r.curBuf) > 0 {
			PresentBuffer(r.s, nextBuf, snap.Overlay)
			r.lastOverlay = snap.Overlay
			presented = true
		}
		r.curBuf = nextBuf
	}

	if !presented && snap.Overlay != r.lastOverlay {
		PresentBuffer(r.s, r.curBuf, snap.Overlay)
		r.lastOverlay = snap.Overlay
	}

	isCancelled := func() bool {
		select {
		case <-r.quit:
			return true
		default:
			return r.app.Generation() != snap.Generation
		}
	}
	presentNow := func() {
		curOverlay := r.app.OverlaySnapshot()
		PresentBuffer(r.s, r.curBuf, curOverlay)
		r.lastOverlay = curOverlay
	}

	if shouldHalfResPreview(r.curBuf) {
		halfW, halfH := max(w/2, 1), max(subH/2, 1)
		halfBuf := fractal.NewFrameBufferWithIter(halfW, halfH, r.curBuf.VP, r.curBuf.MaxIter)
		if ok, _ := fractal.RefineBuffer(halfBuf, nil, isCancelled); ok && !isCancelled() {
			r.app.UpdateAutoColorScale(snap.Generation, halfBuf)
			if r.curBuf.FillApproxFrom(halfBuf) > 0 {
				presentNow()
			}
		}
	}

	completed, _ := fractal.RefineBuffer(r.curBuf, presentNow, isCancelled)
	// Auto iterations: if the finished frame looks under-iterated, raise the
	// limit and loop to refine again before spending time on supersampling.
	if completed && !isCancelled() && r.app.AutoTuneIterations(snap.Generation, r.curBuf.IterStats()) {
		scheduleStatusClear(r.triggerRedraw)
		return false
	}
	if completed && !isCancelled() {
		r.app.UpdateAutoColorScale(snap.Generation, r.curBuf)
	}
	if completed && snap.Overlay.ColorMode == palette.ModeTrueColor && !r.curBuf.SSDone && !isCancelled() {
		completed, _ = fractal.SupersampleEdges(r.curBuf, runtime.NumCPU(), presentNow, isCancelled)
	}

	curOverlay := r.app.OverlaySnapshot()
	if completed && r.app.Generation() == snap.Generation {
		if curOverlay != r.lastOverlay {
			PresentBuffer(r.s, r.curBuf, curOverlay)
			r.lastOverlay = curOverlay
		}
		return true
	}
	return false
}

// shouldHalfResPreview reports whether buf is expensive enough (deep zoom,
// high iteration count, or high-density canvas) and has enough uncomputed
// pixels to warrant a fast half-resolution preview pass before full refinement.
func shouldHalfResPreview(buf *fractal.FrameBuffer) bool {
	if buf == nil || buf.W < halfResMinDim || buf.H < halfResMinDim {
		return false
	}
	expensive := buf.VP.NeedsDeepPrecision() ||
		buf.MaxIter >= halfResIterThreshold ||
		(buf.W*buf.H >= halfResLargePixels && buf.MaxIter >= halfResLargeIter)
	if !expensive {
		return false
	}
	nonExact := 0
	for _, st := range buf.States {
		if st != fractal.PixelExact {
			nonExact++
		}
	}
	return nonExact > len(buf.States)/2
}
