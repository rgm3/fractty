// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"

	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

// TestModeMatrix sweeps the orthogonal presentation axes
// (colorMode × glyphMode × ditherMode × palette(smooth/discrete) × attrs × invert)
// against precomputed FrameBuffers to verify structural, color, attribute,
// invert, incremental-dirty, and print-mode invariants across every combination.
func TestModeMatrix(t *testing.T) {
	const sw, sh = 16, 8
	vp := fractal.DefaultViewportForSize(sw, sh, fractal.DefaultCharAspect)

	// Precompute one refined (and supersampled) FrameBuffer per subpixel scale
	// so the full Cartesian product runs in milliseconds.
	type scaleKey struct{ sx, sy int }
	bufs := make(map[scaleKey]*fractal.FrameBuffer)
	getBuf := func(gm palette.GlyphMode) *fractal.FrameBuffer {
		sx, sy := gm.SubpixelScale()
		k := scaleKey{sx, sy}
		if b, ok := bufs[k]; ok {
			return b
		}
		b := fractal.NewFrameBufferWithIter(sw*sx, sh*sy, vp, 100)
		fractal.RefineBuffer(b, nil, nil)
		if !gm.IsRamp() && gm != palette.GlyphBraille {
			fractal.SupersampleEdges(b, 1, nil, nil)
		}
		b.EnableDirtyTracking()
		bufs[k] = b
		return b
	}

	colorModes := []palette.ColorMode{
		palette.ModeMono,
		palette.Mode16,
		palette.Mode256,
		palette.ModeTrueColor,
	}
	glyphCases := []struct {
		name   string
		mode   palette.GlyphMode
		custom string
	}{
		{"half", palette.GlyphHalf, ""},
		{"quad", palette.GlyphQuad, ""},
		{"mosaic", palette.GlyphMosaic, ""},
		{"braille", palette.GlyphBraille, ""},
		{"shade", palette.GlyphShade, ""},
		{"ascii", palette.GlyphASCII, ""},
		{"ascii-fine", palette.GlyphASCIIFine, ""},
		{"ascii-hd", palette.GlyphASCIIHD, ""},
		{"line", palette.GlyphLine, ""},
		{"custom-1col", palette.GlyphCustom, " .:*@"},
		{"custom-wide", palette.GlyphCustom, "🌑🌒🌓🌔🌕"},
		{"custom-bag", palette.GlyphCustomBag, " .:-=/\\#@"},
	}
	ditherModes := []palette.DitherMode{
		palette.DitherNone,
		palette.DitherBayer,
	}
	palCases := []struct {
		name string
		idx  int
	}{
		{"smooth", palette.IndexByName("Ocean")},
		{"discrete", palette.IndexByName("CGA")},
	}

	for _, cm := range colorModes {
		for _, gc := range glyphCases {
			buf := getBuf(gc.mode)
			for _, pc := range palCases {
				if cm == palette.ModeMono && pc.name == "discrete" {
					continue // palette is unused in mono
				}
				for _, useAttrs := range []bool{false, true} {
					var smoothTrueColorNone [2]*mockScreen
					for _, dm := range ditherModes {
						base := ShadingState{
							PaletteIdx:   pc.idx,
							ColorMode:    cm,
							DitherMode:   dm,
							GlyphMode:    gc.mode,
							CustomGlyphs: gc.custom,
							UseAttrs:     useAttrs,
							ColorScale:   1.0,
							Background:   palette.RGB{R: 24, G: 24, B: 28},
						}
						label := fmt.Sprintf("%s/%s/%s/%s/attrs=%v", cm, gc.name, dm, pc.name, useAttrs)

						t.Run(label, func(t *testing.T) {
							var pair [2]*mockScreen
							isDimBG := cm == palette.ModeTrueColor && (gc.mode == palette.GlyphASCIIFine || (gc.mode == palette.GlyphCustom && gc.name == "custom-wide"))
							for invIdx, inv := range []bool{false, true} {
								shState := base
								shState.Invert = inv

								scr := newMockScreen(sw, sh, 1<<24)
								PresentBuffer(scr, buf, OverlayState{ShadingState: shState})
								pair[invIdx] = scr

								for y := range sh {
									for x := range sw {
										ch, st, _ := scr.Get(x, y)
										if ch == "" {
											t.Fatalf("invert=%v cell (%d,%d) has empty glyph", inv, x, y)
										}
										fg, bg := st.GetForeground(), st.GetBackground()
										if cm == palette.ModeMono {
											if fg != color.Default && fg != color.None {
												t.Fatalf("invert=%v mono cell (%d,%d) leaked fg %v", inv, x, y, fg)
											}
											if bg != color.Default && bg != color.None {
												t.Fatalf("invert=%v mono cell (%d,%d) leaked bg %v", inv, x, y, bg)
											}
										}
										if !useAttrs && (st.HasBold() || st.HasDim()) {
											t.Fatalf("invert=%v cell (%d,%d) has Bold/Dim with UseAttrs=false", inv, x, y)
										}
										// Non-ramp block/quad/braille glyphs must never put color.Default
										// in fg (SGR 39 default text instead of SGR 49 default bg).
										if cm != palette.ModeMono && !gc.mode.IsRamp() && ch != " " && fg == color.Default {
											t.Fatalf("invert=%v cell (%d,%d) glyph %q has color.Default in fg", inv, x, y, ch)
										}
										// Ramp spaces outside dim-bg, indexed/discrete shade blocks, and locked wide-glyph continuations must stay uniform StyleDefault.
										isShadeMix := gc.mode == palette.GlyphShade && (cm == palette.Mode16 || cm == palette.Mode256 || (cm == palette.ModeTrueColor && pc.name == "discrete"))
										if gc.mode.IsRamp() && !isDimBG && !isShadeMix && ch == " " && !scr.locked[y*sw+x] && st != tcell.StyleDefault {
											t.Fatalf("invert=%v ramp space (%d,%d) had style %v, want StyleDefault", inv, x, y, st)
										}
									}
								}

								// Smooth truecolor non-ramp modes ignore DitherMode so Quincunx AA is preserved.
								if cm == palette.ModeTrueColor && pc.name == "smooth" && !gc.mode.IsRamp() {
									if dm == palette.DitherNone {
										smoothTrueColorNone[invIdx] = scr
									} else if ref := smoothTrueColorNone[invIdx]; ref != nil {
										for y := range sh {
											for x := range sw {
												ch1, st1, _ := ref.Get(x, y)
												ch2, st2, _ := scr.Get(x, y)
												if ch1 != ch2 || st1 != st2 {
													t.Fatalf("invert=%v smooth truecolor dither=%v differed from none at (%d,%d)", inv, dm, x, y)
												}
											}
										}
									}
								}

								// Verify incremental dirty-block shading matches full-frame shading bit-for-bit.
								if !gc.mode.IsRamp() && (cm == palette.ModeMono || (cm == palette.ModeTrueColor && !palette.At(pc.idx).IsDiscrete())) {
									scrDirty := newMockScreen(sw, sh, 1<<24)
									var layer fractalLayer
									renderFractalLayerCells(scrDirty, &layer, buf, shState)
									allDirty := make([]bool, buf.DirtyW*buf.DirtyH)
									for i := range allDirty {
										allDirty[i] = true
									}
									renderFractalLayerCellsDirty(scrDirty, &layer, buf, shState, allDirty, buf.DirtyW, buf.DirtyH)
									for y := range sh {
										for x := range sw {
											chF, stF, _ := scr.Get(x, y)
											chD, stD, _ := scrDirty.Get(x, y)
											if chF != chD || stF != stD {
												t.Fatalf("invert=%v dirty/full mismatch at (%d,%d): dirty=(%q,%v) full=(%q,%v)",
													inv, x, y, chD, stD, chF, stF)
											}
										}
									}
								}

								// Verify captureScreen + writeCaptureScreen ANSI invariants.
								cs := newCaptureScreen(sw, sh)
								PresentBuffer(cs, buf, OverlayState{ShadingState: shState})
								var out bytes.Buffer
								if err := writeCaptureScreen(&out, cs, cm, useAttrs); err != nil {
									t.Fatalf("invert=%v writeCaptureScreen: %v", inv, err)
								}
								s := out.String()
								if cm == palette.ModeMono && !useAttrs && strings.Contains(s, "\x1b[") {
									t.Fatalf("invert=%v mono+attrs=false emitted ANSI escapes: %q", inv, s)
								}
								if cm == palette.ModeMono && useAttrs {
									for _, bad := range []string{"38;", "48;", ";39", "[39", ";49", "[49"} {
										if strings.Contains(s, bad) {
											t.Fatalf("invert=%v mono+attrs=true emitted color SGR %q", inv, bad)
										}
									}
								}
							}

							// Invert=false vs Invert=true must produce a visible difference
							// (except GlyphLine, which renders foreground-only contours over
							// transparent background and intentionally leaves polarity unchanged).
							if gc.mode != palette.GlyphLine {
								diffs := 0
								for y := range sh {
									for x := range sw {
										ch0, st0, _ := pair[0].Get(x, y)
										ch1, st1, _ := pair[1].Get(x, y)
										if ch0 != ch1 || st0 != st1 {
											diffs++
										}
									}
								}
								if diffs == 0 {
									t.Fatalf("Invert=true produced identical output to Invert=false")
								}
							}
						})
					}
				}
			}
		}
	}
}
