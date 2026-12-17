// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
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
						time.AfterFunc(statusDisplayDuration+50*time.Millisecond, triggerRedraw)
					}
				}
			case *tcell.EventMouse:
				w, h := s.Size()
				if app.HandleMouseEvent(ev, w, h) {
					triggerRedraw()
					if app.OverlaySnapshot().Status != "" {
						time.AfterFunc(statusDisplayDuration+50*time.Millisecond, triggerRedraw)
					}
				}
			case *tcell.EventResize:
				s.Sync()
				w, h := s.Size()
				app.AdjustForResize(w, h)
				triggerRedraw()
			}
		}
	}
}

func renderLoop(s tcell.Screen, app *State, redraw <-chan struct{}, quit <-chan struct{}, triggerRedraw func()) {
	var curBuf *fractal.FrameBuffer
	var lastOverlay OverlayState
	lastOverlay.PaletteIdx = -1

	for {
		select {
		case <-quit:
			return
		case <-redraw:
		}

		for {
			select {
			case <-quit:
				return
			default:
			}

			w, h := s.Size()
			if w <= 0 || h <= 0 {
				break
			}
			snap := app.Snapshot()
			subH := h * 2

			presented := false
			// Reuse or reproject from the previous buffer.
			if curBuf == nil || curBuf.W != w || curBuf.H != subH || curBuf.VP != snap.VP || curBuf.MaxIter != snap.MaxIter {
				nextBuf := fractal.NewFrameBufferWithIter(w, subH, snap.VP, snap.MaxIter)
				if curBuf != nil && nextBuf.ReprojectFrom(curBuf) > 0 {
					// Immediately show shifted/upscaled preview before refining.
					PresentBuffer(s, nextBuf, snap.Overlay)
					lastOverlay = snap.Overlay
					presented = true
				}
				curBuf = nextBuf
			}

			if !presented && snap.Overlay != lastOverlay {
				// Toggling help, updating status, dragging a box, or tweaking palette/density
				// re-presents the cached buffer with zero pixel recalculation.
				PresentBuffer(s, curBuf, snap.Overlay)
				lastOverlay = snap.Overlay
			}

			isCancelled := func() bool {
				select {
				case <-quit:
					return true
				default:
					return app.Generation() != snap.Generation
				}
			}
			presentNow := func() {
				curOverlay := app.OverlaySnapshot()
				PresentBuffer(s, curBuf, curOverlay)
				lastOverlay = curOverlay
			}

			completed, _ := fractal.RefineBuffer(curBuf, presentNow, isCancelled)
			// Auto iterations: if the finished frame looks under-iterated, raise the
			// limit and loop to refine again before spending time on supersampling.
			if completed && !isCancelled() && app.AutoTuneIterations(snap.Generation, curBuf.IterStats()) {
				time.AfterFunc(statusDisplayDuration+50*time.Millisecond, triggerRedraw)
				continue
			}
			if completed && snap.Overlay.ColorMode == palette.ModeTrueColor && !curBuf.SSDone && !isCancelled() {
				completed, _ = fractal.SupersampleEdges(curBuf, runtime.NumCPU(), presentNow, isCancelled)
			}

			curOverlay := app.OverlaySnapshot()
			if completed && app.Generation() == snap.Generation && curOverlay == lastOverlay {
				break
			}
		}
	}
}
