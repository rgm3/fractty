# Dithering & Glyph Geometry

Developer reference for how `fractty` trades off tonal density and spatial
resolution across `16-color`, `256-color`, and `truecolor` terminals.

## Design Goals

- **Pan stability (hard requirement):** Moving the viewport must never cause
  shimmering or crawling patterns. Every pixel's color depends only on its
  world-space subpixel coordinate and local neighborhood—never on scanline
  error state. Error-diffusion algorithms (Floyd–Steinberg, Atkinson) were
  prototyped and removed because shifting the camera by a single column
  cascades new rounding errors across the entire screen.
- **Orthogonal controls:** Glyph geometry (`--glyphs` / `g`,`G`) and dithering
  (`--dither` / `d`,`D`) are decoupled so spatial resolution and color
  quantization can be configured independently.
- **Minimal surface area:** Only techniques that provide a clear visual or
  structural benefit are shipped.

## Modes & Defaults

| Color mode | Default glyphs | Default dither | Default palette | Why |
| --- | --- | --- | --- | --- |
| `truecolor` (24-bit) | `quad` (2×2) | `none` | random non-grayscale | Full 24-bit gradients need no dithering; 2×2 blocks double horizontal sharpness for filaments and boundaries. |
| `256-color` | `quad` (2×2) | `bayer` (8×8) | random non-grayscale | 15–24 stop ramps + 8×8 Bayer smooth gradients while quadrants sharpen curves. |
| `16-color` | `half` (`▄`, 1×2) | `bayer` (8×8) | `ANSI16` | 16-color palettes have coarse transitions; half-blocks avoid harsh quantized quadrant cutoffs while 8×8 Bayer maximizes tonal density. |

| `mono` | `ascii` (density ramp) | `none` | n/a (plain text) | Copy-pasteable teletype/banner output with zero ANSI color escapes. |

Both flags default to `auto` and resolve from the active `palette.ColorMode`:

- `--color auto|mono|16|256|truecolor`
- `--glyphs auto|half|quad|braille|ascii|ascii-fine|"[...]"` (keys `g` / `G`)
  - `ascii`: classic 10-char ramp (` .:-=+*#%@`) with black `bg`.
  - `ascii-fine`: 70-char Paul Bourke ramp with a subtly dimmed `bg` (20% of `fg`) in truecolor for a soft glow while keeping glyphs dominant.
- `--dither auto|none|bayer` (keys `d` / `D`)
- `--invert` (keys `v` / `V`) — reverses density ramp direction (e.g. cardioid as sparse or dense) or swaps cell `fg`/`bg` polarity.

Bracketed custom ramps (e.g., `--glyphs "[ .:*]"` or `--glyphs "[.oO*\]0+]"`)
map clamped `log₂(smooth+1) / log₂(maxIter+1)` from sparse/exterior to
dense/interior, with `\]` and `\\` escapes supported inside the brackets.

## Algorithms

### 1. 8×8 Ordered Bayer Dithering (`internal/palette/dither.go`)

On indexed terminals (`Mode16` / `Mode256`), each escaped pixel has a continuous
palette position `pos = t * len(ramp)` with integer stop `i = floor(pos)` and
fractional remainder `frac = pos - i`. Without dithering, `pos` floors to stop
`i`, producing flat color bands.

With Bayer dithering, a pixel at world-anchored subpixel `(x, y)` compares
against a tiling 8×8 threshold matrix `bayer8x8[y&7][x&7]`:

- Each entry is normalized as `(rank + 0.5) / 64.0`, placing all 64 thresholds
  strictly inside `(0, 1)`. That keeps every tile unbiased: `frac == 0` never
  rounds up and `frac == 1` never stays down.
- **8×8 vs 4×4:** An 8×8 matrix provides 64 tonal steps (4× more than 4×4) while
  staying compact enough to resolve cleanly at terminal cell counts.
- **Edge-shade dithering first:** Distance-estimator shading (`EdgeShade`) is
  rescaled from `[EdgeShadeFloor, 1]` to `[0, 1]` and thresholded against the
  same matrix toward `color.Black` *before* picking a ramp stop. Sub-pixel
  filaments fade smoothly into the interior color instead of snapping abruptly
  or shifting hue.

### 2. World-Space Anchoring for Pan Stability (`internal/ui/present.go`)

Naive screen-space ordered dithering pins the 8×8 pattern to the terminal grid,
producing a distracting "shower door" or swimming effect as the fractal moves
underneath it.

Our stabilization technique is adapted from **Lucas Pope**, creator of
***Return of the Obra Dinn***, in his TIGSource devlog post
["Fullscreen, Round 3"](https://forums.tigsource.com/index.php?topic=40832.msg1363742#msg1363742)
(Reply #786, Nov 23, 2017). A huge shout-out to *Return of the Obra Dinn* and
Lucas Pope's write-up: the core insight is to keep the dither pattern **1:1 with
output pixels** (avoiding resampling moiré) while offsetting the pattern index
by camera motion so dots appear pinned to scene geometry.

In 3D, Pope approximated this with `DitherOffset = ScreenSize * CameraRotation / CameraFov`
(and spherical mapping for analog mode) because different depths move at
different rates. On `fractty`'s flat 2D complex plane there is no depth
parallax, so the offset is **exact** for translation:

```go
ox := vp.SubpixelXToRealDD(0, w).Float64() / dx
oy := vp.SubpixelYToImagDD(0, h).Float64() / dy
```

`worldBayerOffset` wraps those offsets with `& 7` (guarding against `int64`
overflow at `|ox|, |oy| >= 1e15` during extreme deep zooms). Zooming still
changes scale, so the pattern re-anchors cleanly at each zoom level; panning at
a fixed zoom is completely static.

### 3. 2×2 Quadrant Block Fitting (`QuadrantBlockCell`)

Standard lower half-blocks (`▄`, `U+2584`) pack 1×2 subpixels per terminal cell.
Quadrant mode doubles the framebuffer width to `2*w × 2*h` and maps each 2×2
block of subpixels (`UL, UR, LL, LR`) to one Unicode quadrant glyph
(`U+2596`–`U+259F`, plus `▀▄▌▐█ `).

Because a terminal cell can only hold **two** colors (`bg` and `fg`), four
arbitrary subpixel colors must be reduced to two:

1. **Fast path:** If all four subpixels match, emit `" "` with `bg == fg`.
2. **Endpoint selection:** Evaluate all 6 pairs using squared distance in
   **linear RGB** (`srgbToLin`, IEC 61966-2-1 transfer curve) and pick the
   farthest-apart pair as `(bg, fg)`. Working in linear light avoids gamma-skewed
   assignments and ensures high-contrast boundaries and thin filaments survive.
3. **Bitmask assignment:** Assign each of the four corners to whichever of `fg`
   or `bg` is closer in linear RGB, building a 4-bit mask (`bit0=UL, bit1=UR,
   bit2=LL, bit3=LR`) that indexes `quadrantGlyphs`.

### 4. `Mode16` Palette Density (`internal/palette/palette.go`)

Most built-in `ramp16` tables were expanded from 4–8 stops to 10–11 stops so
16-color terminals use more of their available colors (`Grayscale` remains at 4
because ANSI-16 only has three non-black grays). A dedicated **`ANSI16`**
palette arranges all 15 non-black ANSI colors in a continuous loop while
reserving `color.Black` for the Mandelbrot interior and edge shading, so all 16
colors can appear together on screen.

## Trade-offs & Design Decisions

### Why dithering is a no-op in truecolor
24-bit RGB already provides 16.7M colors alongside continuous smooth escape
interpolation and 2×2 edge supersampling, so there is no quantization banding
left for dithering to hide.

An earlier WIP revision appeared to look harsher with `--dither bayer` in
truecolor because `PresentBuffer` routed `DitherBayer` through
`ColorForSmoothBayer`, which fell back to `ColorForSmoothShaded` and
**accidentally bypassed `ColorForSmoothSS` (2×2 edge supersampling)**.
`pixelColor` now always routes `ModeTrueColor` through `bufferPixelColor`, so
`none` and `bayer` produce identical supersampled output in truecolor.

### Why shade blocks (`░▒▓`) were removed
Shade blocks were evaluated as a third glyph option and dropped:
- They are **not** cheaper than `▄` (same `1×2` framebuffer and terminal cell
  count, plus extra circular-mean and blending math per cell).
- They drop vertical resolution compared to `▄` (and both axes compared to
  quadrants) with no visual benefit once half-blocks or quadrants are available.
- Virtually every terminal that renders `░▒▓` also renders `▄`.

### Quadrant block trade-offs in truecolor
- **Gain:** 2× horizontal resolution—noticeably crisper filaments, spiral arms,
  and diagonal boundaries.
- **CPU / memory cost:** Doubles framebuffer width (`2*w × 2*h`) and edge
  supersampling candidates (mitigated by Mariani–Silver subdivision and pan
  reprojection).
- **2-color-per-cell limit:** Cells spanning 3–4 distinct smooth hues snap the
  middle subpixels to the farthest pair, which can introduce subtle within-cell
  posterization on smooth diagonal gradients (invisible on sharp edges).
- **Font seams & fallback:** Terminals that synthesize block elements directly
  (e.g., Kitty, Ghostty, WezTerm, Alacritty, iTerm2, Windows Terminal's Atlas
  engine) draw quadrant blocks pixel-aligned with zero seams. Terminals that
  rasterize `U+2596`–`U+259F` from a font can show hairline 1px gaps at
  fractional font sizes/DPIs, or fall back to a secondary font if the primary
  font omits quadrant glyphs (causing misaligned cells and extra per-cell lookup
  overhead). Switching to `--glyphs half` (`g`) avoids this on affected setups.

## Key Files

| File | Responsibility |
| --- | --- |
| `internal/palette/dither.go` | `GlyphMode`, `DitherMode`, defaults per `ColorMode`, `bayer8x8`, `srgbToLin`, `ColorForSmoothBayer`, `QuadrantBlockCell` |
| `internal/palette/dither_test.go` | Flag parsing, mode defaults, 8×8 Bayer bounds/wrapping, quadrant fitting tests |
| `internal/palette/palette.go` | Expanded `ramp16` tables, `ANSI16` palette, `Mode16` default/random selection |
| `internal/config/config.go` | `--dither` and `--glyphs` flags (default `auto`), `BuiltinBookmarks[0]` referencing `fractal.DefaultCenterRe`/`Im` |
| `internal/ui/state.go` | Separate `ditherMode` and `glyphMode` fields, bookmark-0 auto-color-scale refinement |
| `internal/ui/input.go` | `d`/`D` (dither) and `g`/`G` (glyphs) key bindings |
| `internal/ui/runner.go` | `2*w × 2*h` framebuffer allocation when `GlyphMode.IsQuadrant()`, destination probing for all bookmarks including overview |
| `internal/ui/present.go` | `worldBayerOffset`, unified `pixelColor` helper preserving truecolor SS, decoupled half/quad rendering |

## Open Items / Future Ideas

- **256-color dark-screen report (unreproduced):** Check if
  `indexedEdgeShadeCutoff` snapping near-boundary pixels to black plus dark
  `ramp256` stops (`17`, `52`, `234`) can black out dense zoomed regions in
  `Mode256` with `--dither none` (needs exact `--center`, `--zoom`, `--palette`).
- **Blue-noise masks:** Pope's devlog also uses a 128×128 blue-noise texture
  for less regular patterns than Bayer. It could be dropped in as another
  pan-stable threshold table anchored by the same `worldBayerOffset` approach
  (see also Surma's [*Ditherpunk*](https://surma.dev/things/ditherpunk/)).
- **ASCII density ramps:** Explicitly deferred.
