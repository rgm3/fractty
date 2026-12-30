# Dithering & Glyph Geometry

Developer reference for how `fractty` trades off tonal density and spatial
resolution across `16-color`, `256-color`, and `truecolor` terminals.

## Design Goals

- **Pan stability:** Moving the viewport must never cause
  shimmering or crawling patterns. Every pixel's color depends only on its
  world-space subpixel coordinate and local neighborhood—never on scanline
  error state. Error-diffusion algorithms (Floyd–Steinberg, Atkinson) were
  prototyped and removed because shifting the camera by a single column
  cascades new rounding errors across the entire screen.

## Modes & Defaults

| Color mode | Default glyphs | Default dither | Default palette | Why |
| --- | --- | --- | --- | --- |
| `truecolor` (24-bit) | `quad` (`▟`, 2×2) | `none` | random non-grayscale | Full 24-bit gradients need no dithering; 2×2 blocks double horizontal sharpness for filaments and boundaries. |
| `256-color` | `quad` (`▟`, 2×2) | `bayer` | random non-grayscale | Multi-stop auto-quantized ramps + Bayer smooth gradients while quadrants sharpen curves. |
| `16-color` | `half` (`▄`, 1×2) | `bayer` | `ANSI16` | 16-color palettes have coarse transitions; half-blocks avoid harsh quantized quadrant cutoffs while Bayer maximizes tonal density. |
| `mono` | `ascii` (density ramp) | `bayer` | n/a (plain text) | Teletype style output with no ANSI color escapes; Bayer dithers `half`/`quad`/`braille` escape gradients (`none` for a binary silhouette mask). |

Both flags default to `auto` and resolve from the active `palette.ColorMode`:

- `--color auto|mono|16|256|truecolor`
- `--glyphs auto|half|quad|braille|ascii|ascii-fine|"[...]"` (keys `g` / `G`)
  - `ascii`: 16-char airy 7-bit ramp (` .,:-~=+*rneoO%@`) with black `bg`.
  - `ascii-fine`: 55-char isotropic 7-bit ramp (modern sans-serif monospace tuned) with a subtly dimmed `bg` in truecolor for a soft glow.
- `--dither auto|none|bayer|mix` (keys `d` / `D`)
  - `none`: nearest ramp stop (keeps palette stops at dense deep-zoom edges without erasing filaments).
  - `bayer`: 8×8 world-anchored ordered dither (edge-shade dropout is skipped on ramp glyphs so text ramps keep 100% character coverage).
  - `mix`: in-cell glyph-density blend between adjacent ramp stops (available for `ascii`, `ascii-fine`, and custom ramps in 16- and 256-color modes).
- `--attrs auto|on|off` (keys `a` / `A`) — enables universal SGR text attributes (`dim` SGR 2, `bold` SGR 1) to expand tonal depth on ramps (`ascii`, `ascii-fine`, single-width custom ramps ≥3 chars) and monochrome Bayer `half`/`quad`/`braille`, plus mirrored `bg`/`fg` ramp transitions in `mix` mode. `auto` enables attributes interactively and for color `--print`, while keeping `--color mono --print` pure plain text unless `--attrs on` is specified.
- `--invert` (keys `i` / `I`) — flips polarity: reverses both interior and exterior density on ramps (`t = 1 - t`), flips interior polarity and swaps `fg`/`bg` in `mix` mode, or flips interior and edge-blend polarity (preserving escaped palette hues) on block glyphs.

Bracketed custom ramps (e.g., `--glyphs "[ .:*]"`, `--glyphs "[.oO*0]"`)
map normalized `log₂(smooth+1)` across the frame's escape range (falling back to
`maxIter` when too few pixels escape) from sparse/exterior to dense/interior,
with `\]` and `\\` escapes supported inside the brackets. A 2-character ramp
(e.g., `--glyphs "[ *]"`) acts as a binary mask where the first character is
exterior and the second is interior (flipped by `--invert`).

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
- **Edge-shade dithering first (block glyphs only):** On `half`/`quad`/`braille`,
  distance-estimator shading (`EdgeShade`) is thresholded against an uncorrelated
  Bayer threshold toward `color.Default` *before* picking a ramp stop, preserving
  partial coverage along thin filaments. On ramp glyphs (`ascii`, `ascii-fine`,
  `custom`), edge-shade dropout is skipped so dense deep zooms do not drop
  character cells to blanks.

### 2. World-Space Anchoring for Pan Stability (`internal/ui/present.go`)

Naive screen-space ordered dithering pins the 8×8 pattern to the terminal grid,
producing a distracting "shower door" or swimming effect as the fractal moves
underneath it.

The stabilization technique is adapted from **Lucas Pope**, creator of
***Return of the Obra Dinn***, in his TIGSource devlog post
["Fullscreen, Round 3"](https://forums.tigsource.com/index.php?topic=40832.msg1363742#msg1363742)
(Reply #786, Nov 23, 2017). The core insight is to keep the dither pattern **1:1 with
output pixels** (avoiding resampling moiré) while offsetting the pattern index
by camera motion so dots appear pinned to scene geometry.

In 3D, Pope approximated this with `DitherOffset = ScreenSize * CameraRotation / CameraFov`
(and spherical mapping for analog mode) because different depths move at
different rates. On `fractty`'s flat 2D complex plane there is no depth
parallax, so the offset is exact for translation:

`worldBayerOffset` reduces both `Hi` and `Lo` limbs of the viewport's top-left
subpixel coordinate modulo the exact power-of-two period `8 * step` before
dividing by `step` and wrapping with `& 7`. This preserves pan-stable offsets
across the full double-double zoom range without `int64` overflow. Zooming still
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

### 5. Auto-Generated `Mode256` Ramps (`internal/palette/palette.go`)

All built-in palettes except `ANSI16` generate their `ramp256` table at init
time by densely sampling their truecolor `stopsRGB`/`stopsHSV` curve,
quantizing each sample to the nearest xterm-256 index (`16..231` 6×6×6 cube or
`232..255` 24-step gray ramp) in linear RGB, and deduplicating consecutive
repeats (including the wrap-around duplicate). Every adjacent pair in `ramp256`
is therefore a distinct transition for both `bayer` and `mix` dithering.
`ANSI16` retains its hand-picked 15-stop `ramp256`.

### 6. In-Cell Ramp Mixing (`--dither mix`)

On indexed (`16`- and `256`-color) ramp glyphs (`ascii`, `ascii-fine`, `custom`),
`DitherMix` calls `Palette.PairForSmooth` to bracket the smooth palette position
`pos = t * len(ramp)` with adjacent stops `(bg = ramp[i], fg = ramp[i+1])` and
picks the character from the density ramp according to `frac = pos - i`. When
`--attrs` is active on single-width ramps (≥3 glyphs), `MixRampCell` mirrors the
upper half `frac ∈ [0.5, 1]` by swapping `bg`/`fg` and walking back down the
ramp to `" "`, reaching 100% of the upper stop instead of capping at ~50% glyph
coverage. In-set pixels (`v < 0`) draw a blank space on `color.Default` (or the scheme-contrasting inverted interior color when inverted, and the polarity-matched stop on monotonic opaque-interior palettes like `GameBoy`); when inverted, non-monotonic exterior cells swap `bg`/`fg`.

### 7. Universal SGR Attributes (`--attrs`, `a`/`A`)

Universal ECMA-48 SGR weight attributes (`Dim` SGR 2 and `Bold` SGR 1) expand
tonal depth smoothly without the boxy cell-boundary jumps of `Reverse` (SGR 7):

- **Ramp glyphs (`RampCellRange`):**
  - **Mono / 16-color / 256-color:** `Dim` (`t < 0.25`) → `Normal` → `Bold` (`t ≥ 0.78`).
  - **Truecolor:** `Normal` → `Bold` (`t ≥ 0.78`) (`Dim` is skipped since 24-bit
    RGB and `fineDimBG` already handle dark shading).
  - 2-character binary masks (`"[ *]"`) and wide/emoji custom ramps keep plain
    `AttrNone`.
- **Monochrome Bayer `half`/`quad`/`braille` (`MonoCellTier`):** Each cell's
  mean normalized brightness selects `Dim` / `Normal` / `Bold` while scaling
  dim subpixel fill probabilities to keep brightness smooth across tiers.

## Trade-offs & Design Decisions

### Why dithering is a no-op in truecolor
24-bit RGB already provides 16.7M colors alongside continuous smooth escape
interpolation and Quincunx edge anti-aliasing, so there is no quantization
banding left for dithering to hide.

In truecolor `pixelColor` always routes `ModeTrueColor` through `bufferPixelColor`, so
`none` and `bayer` produce identical supersampled output.

### Quadrant block trade-offs in truecolor
- **Gain:** 2× horizontal resolution. Crisper filaments, spiral arms,
  and diagonal boundaries.
- **CPU / memory cost:** Doubles framebuffer width (`2*w × 2*h`) and edge
  supersampling candidates.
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
| `internal/palette/dither.go` | `GlyphMode`, `DitherMode`, defaults per `ColorMode`, `bayer8x8`, `srgbToLin`, `ColorForSmoothBayerScheme`, `QuadrantBlockCellBG`, `BrailleBlockCellBG` |
| `internal/palette/dither_test.go` | Flag parsing, mode defaults, 8×8 Bayer bounds/wrapping, quadrant fitting tests |
| `internal/palette/palette.go` | Expanded `ramp16` tables, `ANSI16` palette, `Mode16` default/random selection |
| `internal/config/config.go` | `--dither` and `--glyphs` flags (default `auto`) |
| `internal/ui/state.go` | Separate `ditherMode` and `glyphMode` fields, bookmark-0 auto-color-scale refinement |
| `internal/ui/input.go` | `d`/`D` (dither) and `g`/`G` (glyphs) key bindings |
| `internal/ui/runner.go` | `SubpixelScale()` framebuffer sizing, destination probing for all bookmarks including overview |
| `internal/ui/present.go` | `worldBayerOffset`, unified `pixelColor` helper preserving truecolor supersampling, half/quad/braille/ramp rendering |

## Open Items / Future Ideas

- **Blue-noise masks:** Pope's devlog also uses a 128×128 blue-noise texture
  for less regular patterns than Bayer. It could be dropped in as another
  pan-stable threshold table anchored by the same `worldBayerOffset` approach
  (see also Surma's [*Ditherpunk*](https://surma.dev/things/ditherpunk/)).
