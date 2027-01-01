// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

const (
	playFPS           = 20
	playFrameInterval = time.Second / playFPS
	playHoldBeat      = 1000 * time.Millisecond
	playSettleBeat    = 350 * time.Millisecond
	playBaseTween     = 500 * time.Millisecond
	playPerDecade     = 0
	playMaxTween      = 500 * time.Millisecond
)

type playFrameSpec struct {
	vp         fractal.Viewport
	shading    ShadingState
	maxIter    int
	manualIter bool
	hold       time.Duration
	isKeyframe bool
	keyframeID int // index into resolved keyframes for autoScale sharing
	tweenFrom  int // >= 0 for tween frames interpolating autoScale
	tweenTo    int
	tweenT     float64
}

type playFrame struct {
	spec playFrameSpec
	buf  *fractal.FrameBuffer
}

func resolveKeyframeSpec(kf Keyframe, w, h int, maxMode palette.ColorMode, bg palette.RGB, scheme palette.ColorScheme) (fractal.Viewport, ShadingState, int, bool) {
	aspect := fractal.DefaultCharAspect
	if kf.Aspect >= fractal.MinCharAspect && kf.Aspect <= fractal.MaxCharAspect {
		aspect = kf.Aspect
	}
	re, reErr := fractal.ParseDD(kf.Re)
	im, imErr := fractal.ParseDD(kf.Im)
	var vp fractal.Viewport
	if reErr == nil && imErr == nil && kf.Zoom > 0 {
		vp = fractal.ViewportFromCenterDDZoom(re, im, kf.Zoom, w, h, aspect)
	} else {
		vp = fractal.DefaultViewportForSize(w, h, aspect)
	}
	if kf.AngleDeg != 0 {
		vp = vp.WithAngle(kf.AngleDeg * math.Pi / 180.0)
	}

	cm := maxMode
	if parsed, ok := parseKeyframeColorMode(kf.ColorMode); ok {
		cm = min(parsed, maxMode)
	}
	palIdx := palette.DefaultIndexForMode(cm)
	if kf.Palette != "" {
		if idx, ok := palette.FindIndex(kf.Palette); ok {
			palIdx = idx
		}
	}
	gm := palette.DefaultGlyphForMode(cm)
	customGlyphs := ""
	if parsedGM, custom, ok := parseKeyframeGlyphMode(kf.Glyphs, kf.CustomGlyphs); ok {
		gm = parsedGM
		customGlyphs = custom
	}
	dm := palette.DefaultDitherForMode(cm)
	if parsedDM, isAuto, err := palette.ParseDitherMode(kf.Dither); err == nil && !isAuto {
		dm = parsedDM
	} else if cm == palette.ModeTrueColor && palette.At(palIdx).IsDiscrete() {
		dm = palette.DitherBayer
	}
	glow := palette.GlowAuto
	if parsedGlow, err := palette.ParseGlowMode(kf.Glow); err == nil {
		glow = parsedGlow
	}
	colorScale := palette.DefaultColorScale
	if kf.ColorScale >= palette.MinColorScale && kf.ColorScale <= palette.MaxColorScale {
		colorScale = kf.ColorScale
	}
	autoScale := 1.0
	if kf.AutoColorScale > 0 {
		autoScale = kf.AutoColorScale
	}

	sh := ShadingState{
		PaletteIdx:     palIdx,
		ColorMode:      cm,
		DitherMode:     dm,
		GlyphMode:      gm,
		CustomGlyphs:   customGlyphs,
		UseAttrs:       kf.Attrs,
		GlowMode:       glow,
		Invert:         kf.Invert,
		ColorScale:     colorScale,
		AutoColorScale: autoScale,
		Background:     bg,
		ColorScheme:    scheme,
		ReversePalette: kf.ReversePalette,
	}

	maxIter := fractal.BaseMaxIter(vp, w, h*subpixelsPerRow)
	manual := false
	if kf.ManualIter && kf.MaxIter > 0 {
		maxIter = fractal.ClampManualMaxIter(kf.MaxIter)
		manual = true
	}
	return vp, sh, maxIter, manual
}

// playTweenDuration returns ~1.0s for normal hops and gently stretches larger
// multi-decade jumps so apparent zoom speed stays comfortable.
func playTweenDuration(from, overview, to fractal.Viewport) time.Duration {
	var decades float64
	if from.SpanY > 0 && to.SpanY > 0 && overview.SpanY > 0 {
		if from.SpanY >= overview.SpanY*0.95 || to.SpanY >= overview.SpanY*0.95 {
			decades = math.Abs(math.Log10(to.SpanY / from.SpanY))
		} else {
			decades = math.Abs(math.Log10(overview.SpanY/from.SpanY)) + math.Abs(math.Log10(overview.SpanY/to.SpanY))
		}
	}
	extra := max(decades-1.0, 0.0)
	d := playBaseTween + time.Duration(extra*float64(playPerDecade))
	return min(max(d, playBaseTween), playMaxTween)
}

func sameVisualStyle(a, b ShadingState) bool {
	return a.ColorMode == b.ColorMode &&
		a.PaletteIdx == b.PaletteIdx &&
		a.ReversePalette == b.ReversePalette &&
		a.DitherMode == b.DitherMode &&
		a.GlyphMode == b.GlyphMode &&
		a.CustomGlyphs == b.CustomGlyphs &&
		a.UseAttrs == b.UseAttrs &&
		a.GlowMode == b.GlowMode &&
		a.Invert == b.Invert
}

func samePositionAndZoom(a, b fractal.Viewport) bool {
	if a.SpanY <= 0 || b.SpanY <= 0 {
		return a.CX == b.CX && a.CY == b.CY && a.SpanY == b.SpanY
	}
	if math.Abs(a.SpanY/b.SpanY-1.0) > 1e-4 {
		return false
	}
	tol := a.SpanY * 1e-4
	dx := math.Abs(fractal.DDSub(a.CX, b.CX).Float64())
	dy := math.Abs(fractal.DDSub(a.CY, b.CY).Float64())
	return dx <= tol && dy <= tol
}

func sameCamera(a, b fractal.Viewport) bool {
	if math.Abs(fractal.NormalizeAngleSigned(a.Angle-b.Angle)) > 1e-4 {
		return false
	}
	return samePositionAndZoom(a, b)
}

// buildPlayPlan expands a sequence of Keyframes into an ordered list of
// tween frames and held keyframes ready for parallel precomputation.
func buildPlayPlan(kfs []Keyframe, w, h int, maxMode palette.ColorMode, bg palette.RGB, scheme palette.ColorScheme) []playFrameSpec {
	if len(kfs) == 0 {
		return nil
	}
	type resolved struct {
		vp         fractal.Viewport
		sh         ShadingState
		maxIter    int
		manualIter bool
		aspect     float64
	}
	res := make([]resolved, len(kfs))
	for i, kf := range kfs {
		vp, sh, it, man := resolveKeyframeSpec(kf, w, h, maxMode, bg, scheme)
		asp := fractal.DefaultCharAspect
		if kf.Aspect >= fractal.MinCharAspect && kf.Aspect <= fractal.MaxCharAspect {
			asp = kf.Aspect
		}
		res[i] = resolved{vp: vp, sh: sh, maxIter: it, manualIter: man, aspect: asp}
	}

	var specs []playFrameSpec
	for i := range res {
		cur := res[i]
		if i > 0 {
			prev := res[i-1]
			if !sameCamera(prev.vp, cur.vp) && !kfs[i].Snap {
				overview := fractal.OverviewViewport(prev.vp, cur.vp, w, h, cur.aspect)
				// Keep rotation continuous through the overview instead of unwinding to 0°.
				midAngle := prev.vp.Angle + fractal.NormalizeAngleSigned(cur.vp.Angle-prev.vp.Angle)*0.5
				overview = overview.WithAngle(midAngle)

				dur := playTweenDuration(prev.vp, overview, cur.vp)
				if kfs[i].TweenMs > 0 {
					dur = time.Duration(kfs[i].TweenMs) * time.Millisecond
				}
				nFrames := max(int(math.Round(dur.Seconds()*playFPS)), 1)
				for f := 1; f < nFrames; f++ {
					t := float64(f) / float64(nFrames)
					vp := fractal.FlightViewport(prev.vp, overview, cur.vp, t)
					// Keep the outgoing glyph/style steady during camera motion;
					// style/glyph transitions happen cleanly on landing.
					sh := prev.sh
					sh.ColorScale = prev.sh.ColorScale + (cur.sh.ColorScale-prev.sh.ColorScale)*t
					specs = append(specs, playFrameSpec{
						vp:        vp,
						shading:   sh,
						maxIter:   fractal.BaseMaxIter(vp, w, h*subpixelsPerRow),
						hold:      playFrameInterval,
						tweenFrom: i - 1,
						tweenTo:   i,
						tweenT:    t,
					})
				}
				// Pause briefly on arrival in the outgoing style so the eye registers
				// the camera has stopped before switching glyphs/palette.
				if !sameVisualStyle(prev.sh, cur.sh) {
					settleSh := prev.sh
					settleSh.ColorScale = cur.sh.ColorScale
					specs = append(specs, playFrameSpec{
						vp:         cur.vp,
						shading:    settleSh,
						maxIter:    cur.maxIter,
						manualIter: cur.manualIter,
						hold:       playSettleBeat,
						tweenFrom:  i - 1,
						tweenTo:    i,
						tweenT:     1.0,
					})
				}
			}
		}
		hold := playHoldBeat
		if kfs[i].HoldMs > 0 {
			hold = time.Duration(kfs[i].HoldMs) * time.Millisecond
		}
		specs = append(specs, playFrameSpec{
			vp:         cur.vp,
			shading:    cur.sh,
			maxIter:    cur.maxIter,
			manualIter: cur.manualIter,
			hold:       hold,
			isKeyframe: true,
			keyframeID: i,
			tweenFrom:  -1,
			tweenTo:    -1,
		})
	}
	return specs
}

func renderPlayFrame(spec playFrameSpec, w, h int, isCancelled func() bool) *fractal.FrameBuffer {
	sx, sy := spec.shading.GlyphMode.SubpixelScale()
	bufW, bufH := max(w*sx, 1), max(h*sy, 1)
	buf := fractal.NewFrameBufferWithIter(bufW, bufH, spec.vp, spec.maxIter)
	ok, _ := fractal.RefineBuffer(buf, nil, isCancelled)
	if !ok {
		return nil
	}
	if !spec.manualIter {
		for range 2 {
			if isCancelled != nil && isCancelled() {
				return nil
			}
			if !buf.IterStats().NeedsMoreIterations() || buf.MaxIter >= fractal.MaxMaxIter {
				break
			}
			nextIter := fractal.ClampMaxIter(buf.MaxIter * 2)
			boosted := fractal.NewFrameBufferWithIter(bufW, bufH, spec.vp, nextIter)
			boosted.ReprojectFrom(buf)
			if ok, _ := fractal.RefineBuffer(boosted, nil, isCancelled); !ok {
				return nil
			}
			buf = boosted
		}
	}
	if spec.isKeyframe && usesQuincunxSS(spec.shading.ColorMode, spec.shading.PaletteIdx, spec.shading.GlyphMode) {
		if ok, _ := fractal.SupersampleEdges(buf, 1, nil, isCancelled); !ok {
			return nil
		}
	}
	return buf
}

// precomputePlayFrames renders all planned frames in parallel and computes
// consistent autoColorScale values across keyframes and tweens.
func precomputePlayFrames(specs []playFrameSpec, w, h int, onProgress func(done, total int), isCancelled func() bool) ([]playFrame, bool) {
	total := len(specs)
	frames := make([]playFrame, total)
	for i := range specs {
		frames[i].spec = specs[i]
	}

	var done atomic.Int64
	workers := max(runtime.NumCPU(), 1)
	jobs := make(chan int, total)
	for i := range total {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for idx := range jobs {
				if isCancelled != nil && isCancelled() {
					return
				}
				buf := renderPlayFrame(specs[idx], w, h, isCancelled)
				if buf == nil {
					return
				}
				frames[idx].buf = buf
				cur := int(done.Add(1))
				if onProgress != nil {
					onProgress(cur, total)
				}
			}
		})
	}
	wg.Wait()

	if isCancelled != nil && isCancelled() {
		return nil, false
	}

	// Measure autoColorScale on each held keyframe so tweens interpolate smoothly.
	// When consecutive keyframes share the same center and zoom (e.g. a pure
	// rotation sequence), lock them to a single shared geometric-mean scale so
	// color bands stay glued to the fractal instead of pumping as edges rotate.
	kfScales := make(map[int]float64)
	kfFrameIndices := make([]int, 0, len(frames))
	for i := range frames {
		if frames[i].buf == nil {
			return nil, false
		}
		if frames[i].spec.isKeyframe {
			if sc := autoColorScaleFromBuf(frames[i].buf); sc > 0 {
				frames[i].spec.shading.AutoColorScale = sc
				kfScales[frames[i].spec.keyframeID] = sc
			} else {
				kfScales[frames[i].spec.keyframeID] = frames[i].spec.shading.AutoColorScale
			}
			kfFrameIndices = append(kfFrameIndices, i)
		}
	}
	for start := 0; start < len(kfFrameIndices); {
		end := start + 1
		baseVP := frames[kfFrameIndices[start]].spec.vp
		for end < len(kfFrameIndices) && samePositionAndZoom(baseVP, frames[kfFrameIndices[end]].spec.vp) {
			end++
		}
		if end-start > 1 {
			var logSum float64
			var count int
			for k := start; k < end; k++ {
				sc := frames[kfFrameIndices[k]].spec.shading.AutoColorScale
				if sc > 0 {
					logSum += math.Log(sc)
					count++
				}
			}
			if count > 0 {
				locked := math.Exp(logSum / float64(count))
				for k := start; k < end; k++ {
					fi := kfFrameIndices[k]
					frames[fi].spec.shading.AutoColorScale = locked
					kfScales[frames[fi].spec.keyframeID] = locked
				}
			}
		}
		start = end
	}
	for i := range frames {
		sp := &frames[i].spec
		if sp.tweenFrom >= 0 && sp.tweenTo >= 0 {
			fromSc := kfScales[sp.tweenFrom]
			toSc := kfScales[sp.tweenTo]
			if fromSc > 0 && toSc > 0 {
				sp.shading.AutoColorScale = lerpLogScale(fromSc, toSc, sp.tweenT)
			}
		}
	}
	return frames, true
}

// RunPlay precomputes all keyframes and smooth 20 FPS tween frames from kfs
// and plays them back cleanly on s. Controls: Space (pause/resume), r (replay),
// q / Esc / Ctrl+C (quit).
func RunPlay(s tcell.Screen, opts config.Options, kfs []Keyframe) {
	s.SetTitle("fractty")
	s.SetStyle(tcell.StyleDefault)
	s.Clear()

	detected := palette.DetectCaps(s.Colors())
	w, h := s.Size()
	specs := buildPlayPlan(kfs, w, h, detected.ColorMode, opts.Background, opts.ColorScheme)
	if len(specs) == 0 {
		return
	}

	evCh := s.EventQ()
	cancelled := atomic.Bool{}
	isCancelled := func() bool { return cancelled.Load() }

	type progMsg struct{ done, total int }
	progCh := make(chan progMsg, 1)
	resultCh := make(chan []playFrame, 1)

	go func() {
		frames, ok := precomputePlayFrames(specs, w, h, func(d, tot int) {
			select {
			case progCh <- progMsg{done: d, total: tot}:
			default:
			}
		}, isCancelled)
		if ok {
			resultCh <- frames
		} else {
			resultCh <- nil
		}
	}()

	drawProgress := func(d, tot int) {
		s.Clear()
		ov := OverlayState{
			ShadingState: ShadingState{
				ColorMode:   detected.ColorMode,
				Background:  opts.Background,
				ColorScheme: opts.ColorScheme,
			},
			ChromeState: ChromeState{
				Status: fmt.Sprintf("Precomputing %d/%d frames...", d, tot),
			},
		}
		PresentOverlays(s, ov)
	}
	drawProgress(0, len(specs))

	var frames []playFrame
PrecomputeLoop:
	for {
		select {
		case pm := <-progCh:
			drawProgress(pm.done, pm.total)
		case res := <-resultCh:
			frames = res
			break PrecomputeLoop
		case ev, ok := <-evCh:
			if !ok || ev == nil {
				cancelled.Store(true)
				return
			}
			if kev, isKey := ev.(*tcell.EventKey); isKey && kev.Pressed() {
				if isPlayQuitKey(kev) {
					cancelled.Store(true)
					return
				}
			}
		}
	}
	if len(frames) == 0 {
		return
	}

	var layer fractalLayer
	presentFrame := func(idx int) {
		f := frames[idx]
		renderFractalLayerCells(s, &layer, f.buf, f.spec.shading)
		s.Show()
	}

	idx := 0
	paused := false
	presentFrame(idx)

	timer := time.NewTimer(frames[idx].spec.hold)
	defer timer.Stop()

	resetTimer := func(d time.Duration) {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		if d > 0 {
			timer.Reset(d)
		}
	}

	for {
		select {
		case <-timer.C:
			if paused || idx+1 >= len(frames) {
				continue
			}
			idx++
			presentFrame(idx)
			if idx+1 < len(frames) {
				resetTimer(frames[idx].spec.hold)
			}
		case ev, ok := <-evCh:
			if !ok || ev == nil {
				return
			}
			switch ev := ev.(type) {
			case *tcell.EventKey:
				if !ev.Pressed() {
					continue
				}
				if isPlayQuitKey(ev) {
					return
				}
				if ev.Key() == tcell.KeyRune && ev.Modifiers()&tcell.ModCtrl == 0 {
					switch ev.Str() {
					case " ":
						paused = !paused
						if !paused && idx+1 < len(frames) {
							resetTimer(frames[idx].spec.hold)
						}
					case "r", "R":
						idx = 0
						paused = false
						presentFrame(idx)
						if len(frames) > 1 {
							resetTimer(frames[0].spec.hold)
						}
					}
				}
			case *tcell.EventResize:
				s.Sync()
				layer.valid = false
				presentFrame(idx)
			}
		}
	}
}

func isPlayQuitKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyCtrlC, tcell.KeyEscape:
		return true
	case tcell.KeyRune:
		if ev.Modifiers()&tcell.ModCtrl != 0 && (ev.Str() == "c" || ev.Str() == "C") {
			return true
		}
		if ev.Modifiers()&tcell.ModCtrl == 0 && (ev.Str() == "q" || ev.Str() == "Q") {
			return true
		}
	}
	return false
}

// renderCaptureANSI encodes cs as a VT100/xterm frame string using explicit
// CSI cursor positioning so the last row never scrolls the terminal. When prev
// is non-nil (same dimensions), unchanged rows and long unchanged cell runs are
// skipped to keep asciinema .cast files compact.
func renderCaptureANSI(cs *captureScreen, prev []captureCell, mode palette.ColorMode, useAttrs bool, firstFrame bool) string {
	var raw bytes.Buffer
	bw := bufio.NewWriter(&raw)
	if firstFrame {
		bw.WriteString("\x1b[?25l\x1b[2J")
	}

	useDiff := len(prev) == len(cs.cells) && !firstFrame
	plain := mode == palette.ModeMono && !useAttrs
	emitColors := mode != palette.ModeMono

	var prevFG, prevBG color.Color
	hasFG, hasBG := false, false
	prevBold, prevDim := false, false
	anySGR := false
	curX, curY := -1, -1

	const minSkipRun = 6

	writeCell := func(x, y int, cell captureCell) {
		if x != curX || y != curY {
			bw.WriteString("\x1b[")
			bw.WriteString(strconv.Itoa(y + 1))
			bw.WriteByte(';')
			bw.WriteString(strconv.Itoa(x + 1))
			bw.WriteByte('H')
			curX, curY = x, y
		}
		ch := cell.str
		if ch == "" {
			ch = " "
		}
		if !plain {
			bold := cell.style.HasBold()
			dim := cell.style.HasDim()
			if ch == " " {
				bold = prevBold
				dim = prevDim
			}
			needResetWeight := (prevBold && !bold) || (prevDim && !dim)
			needBold := bold && (!prevBold || needResetWeight)
			needDim := dim && (!prevDim || needResetWeight)

			fg := cell.style.GetForeground()
			bg := cell.style.GetBackground()
			needFG := emitColors && (!hasFG || fg != prevFG)
			needBG := emitColors && (!hasBG || bg != prevBG)

			if needResetWeight || needBold || needDim || needFG || needBG {
				writeSGRDiff(bw, needResetWeight, needBold, needDim, fg, needFG, bg, needBG, mode)
				prevBold, prevDim = bold, dim
				if needFG {
					prevFG = fg
					hasFG = true
				}
				if needBG {
					prevBG = bg
					hasBG = true
				}
				anySGR = true
			}
		}
		bw.WriteString(ch)
		curX = x + max(palette.GlyphWidth(ch), 1)
	}

	for y := range cs.h {
		rowOff := y * cs.w
		if !useDiff {
			for x := range cs.w {
				cell := cs.cells[rowOff+x]
				if cell.skip {
					continue
				}
				writeCell(x, y, cell)
			}
			continue
		}

		// Diff mode: skip unchanged rows entirely and jump over runs of
		// unchanged cells when the cursor-move escape is cheaper than redrawing.
		x := 0
		for x < cs.w {
			if cs.cells[rowOff+x] == prev[rowOff+x] {
				x++
				continue
			}
			runStart := x
			for x < cs.w {
				if cs.cells[rowOff+x] != prev[rowOff+x] {
					x++
					continue
				}
				// Look ahead: only break the run if at least minSkipRun consecutive
				// cells are unchanged (and don't split across a wide-glyph continuation).
				same := 0
				for x+same < cs.w && cs.cells[rowOff+x+same] == prev[rowOff+x+same] {
					same++
				}
				if same >= minSkipRun || x+same >= cs.w {
					break
				}
				x += same
			}
			runEnd := x
			// Back up if runStart landed on a wide-glyph continuation cell.
			for runStart > 0 && cs.cells[rowOff+runStart].skip {
				runStart--
			}
			for cx := runStart; cx < runEnd; cx++ {
				cell := cs.cells[rowOff+cx]
				if cell.skip {
					continue
				}
				writeCell(cx, y, cell)
			}
		}
	}
	if !plain && anySGR {
		bw.WriteString("\x1b[0m")
	}
	bw.Flush()
	return raw.String()
}

// ExportCast precomputes all frames for kfs at cols x rows and writes an
// asciinema v2 .cast recording directly to path without needing a live TTY.
func ExportCast(path string, opts config.Options, kfs []Keyframe, cols, rows int) (int, time.Duration, error) {
	if cols < 1 {
		cols = DefaultPrintWidth
	}
	if rows < 1 {
		rows = DefaultPrintHeight
	}
	specs := buildPlayPlan(kfs, cols, rows, palette.ModeTrueColor, opts.Background, opts.ColorScheme)
	if len(specs) == 0 {
		return 0, 0, fmt.Errorf("no frames to export")
	}
	frames, ok := precomputePlayFrames(specs, cols, rows, nil, nil)
	if !ok {
		return 0, 0, fmt.Errorf("precomputation failed")
	}

	f, err := os.Create(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()

	bw := bufio.NewWriter(f)
	header := struct {
		Version   int               `json:"version"`
		Width     int               `json:"width"`
		Height    int               `json:"height"`
		Timestamp int64             `json:"timestamp"`
		Title     string            `json:"title"`
		Env       map[string]string `json:"env"`
	}{
		Version:   2,
		Width:     cols,
		Height:    rows,
		Timestamp: time.Now().Unix(),
		Title:     "fractty demo",
		Env: map[string]string{
			"TERM":  "xterm-256color",
			"SHELL": "/bin/sh",
		},
	}
	hdrBytes, err := json.Marshal(header)
	if err != nil {
		return 0, 0, err
	}
	if _, err := bw.Write(append(hdrBytes, '\n')); err != nil {
		return 0, 0, err
	}

	cs := newCaptureScreen(cols, rows)
	prevCells := make([]captureCell, cols*rows)
	var elapsed time.Duration
	for i, fr := range frames {
		clear(cs.cells)
		PresentBuffer(cs, fr.buf, OverlayState{ShadingState: fr.spec.shading})
		var prev []captureCell
		if i > 0 {
			prev = prevCells
		}
		ansi := renderCaptureANSI(cs, prev, fr.spec.shading.ColorMode, fr.spec.shading.UseAttrs, i == 0)
		copy(prevCells, cs.cells)

		if ansi != "" {
			tSec := math.Round(elapsed.Seconds()*10000.0) / 10000.0
			evBytes, err := json.Marshal([]any{tSec, "o", ansi})
			if err != nil {
				return 0, 0, err
			}
			if _, err := bw.Write(append(evBytes, '\n')); err != nil {
				return 0, 0, err
			}
		}
		elapsed += fr.spec.hold
	}

	// Emit a trailing no-op event at total duration so players hold the final beat.
	endSec := math.Round(elapsed.Seconds()*10000.0) / 10000.0
	endBytes, err := json.Marshal([]any{endSec, "o", ""})
	if err != nil {
		return 0, 0, err
	}
	if _, err := bw.Write(append(endBytes, '\n')); err != nil {
		return 0, 0, err
	}

	if err := bw.Flush(); err != nil {
		return 0, 0, err
	}
	return len(frames), elapsed, nil
}
