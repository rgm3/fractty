# Dithering & Glyph Geometry

Developer reference for how `fractty` trades off tonal density and spatial
resolution across `mono`, `16-color`, `256-color`, and `truecolor` terminals.

## Design Goals

- **Pan stability:** Moving the viewport must never cause shimmering or crawling
  patterns. Every pixel's color depends only on its world-space subpixel
  coordinate and local neighborhood—never on scanline error state.
  Error-diffusion algorithms (Floyd–Steinberg, Atkinson) were prototyped and
  removed because shifting the camera by a single column cascades new rounding
  errors across the entire screen.

## Modes & Defaults

| Color mode | Default glyphs | Default dither | Default palette | Why |
| --- | --- | --- | --- | --- |
| `truecolor` (24-bit) | `quad` (`▟`, 2×2) | `none` (`bayer` on discrete palettes) | random non-grayscale | Smooth 24-bit gradients need no dithering; 2×2 blocks double horizontal sharpness for filaments and boundaries. |
| `256-color` | `quad` (`▟`, 2×2) | `bayer` | random non-grayscale | Quantized ramps + Bayer smooth gradients while quadrants sharpen curves. |
| `16-color` | `half` (`▄`, 1×2) | `bayer` | `ANSI16` | 16-color palettes have coarse transitions; half-blocks avoid harsh quantized quadrant cutoffs while Bayer maximizes tonal density. |
| `mono` | `ascii` (density ramp) | `bayer` | n/a (plain text) | Teletype-style output with no ANSI color escapes; Bayer dithers `half`/`quad`/`braille` escape gradients (`none` gives a binary silhouette). |

Flags and keys are orthogonal (`--color`, `--glyphs` / `g`/`G`, `--dither` /
`d`/`D`, `--attrs` / `a`/`A`, `--glow` / `f`/`F`, `--invert` / `i`/`I`, and
`v`/`V` to reverse palette order). See `fractty.1` or `--help` for exact CLI
syntax.

## Algorithms

### 1. 8×8 Ordered Bayer Dithering

In indexed modes (`16`/`256`) and on fixed-stop discrete palettes in
`truecolor`, each escaped pixel maps to a continuous position along the active
palette ramp and compares its fractional remainder against a tiling 8×8 Bayer
threshold matrix:

- Entries are centered at `(rank + 0.5) / 64.0`, strictly inside `(0, 1)`, so
  exact stop values stay unbiased across all 64 tonal steps.
- **8×8 vs 4×4:** 8×8 gives 64 tonal steps (4× more than 4×4) while staying
  compact at terminal resolutions.
- **Edge-shade dithering:** On solid block glyphs (`half`, `quad`),
  distance-estimator shading is thresholded against an offset Bayer matrix
  toward the interior/background color before picking a stop, preserving partial
  coverage along thin filaments. Text ramps and Braille skip edge-shade dropout
  so cells keep clean glyph/dot coverage.

### 2. World-Space Anchoring for Pan Stability

Naive screen-space ordered dithering pins the 8×8 pattern to the terminal grid,
producing a distracting "shower door" effect as the fractal moves underneath it.

The stabilization technique is adapted from **Lucas Pope**, creator of
***Return of the Obra Dinn***, in his TIGSource devlog post
["Fullscreen, Round 3"](https://forums.tigsource.com/index.php?topic=40832.msg1363742#msg1363742)
(Reply #786, Nov 23, 2017): keep the dither pattern 1:1 with output pixels
(avoiding resampling moiré) while offsetting its index by camera motion. On
`fractty`'s flat 2D complex plane there is no depth parallax, so the offset is
exact for translation. Reducing both limbs of the viewport's double-double
origin modulo `8 * step` keeps the offset pan-stable across the full deep-zoom
range without `int64` overflow.

### 3. 2×2 Quadrant Block Fitting

Quadrant mode doubles the framebuffer width (`2w × 2h`) and maps each 2×2 block
of subpixels to a Unicode quadrant glyph (`U+2596`–`U+259F`, plus `▀▄▌▐█ `).
Because a terminal cell only holds two colors (`bg` and `fg`), each cell picks
the farthest-apart pair in **linear RGB** (IEC 61966-2-1 transfer curve) as
endpoints and assigns the remaining corners to whichever endpoint is closer,
keeping `color.Default` in the `bg` slot so terminals never emit default
foreground ink for interior/background regions.

### 4. Braille Stippling (`2×4`)

Braille mode samples a `2w × 4h` subpixel grid into `U+2800`–`U+28FF`. Color
modes Bayer-stipple dots from the frame's normalized escape range and tint each
cell's foreground from its lit dots (with a subtle coverage-weighted background
glow in truecolor). Monochrome mode uses Bayer stippling when `bayer` is active
and a crisp binary escaped-vs-interior silhouette when `none` is active.

### 5. Shade Blocks (`--glyphs shade`)

In indexed modes (`16`/`256`) and on discrete truecolor palettes, `shade`
brackets each cell's palette position with adjacent stops `(bg, fg)` and blends
between them using Unicode shade blocks (` `, `░`, `▒`, `▓` for 0%, 25%, 50%,
and 75% foreground coverage, ordered-dithered across those 4 steps when `bayer`
is active). In monochrome and smooth truecolor modes, `shade` renders as a
5-step ` ░▒▓█` density ramp.

### 6. Shape-Matched Glyph Sets (`--glyphs ascii-hd`, `"{...}"`)

Instead of an ordered 1×1 density ramp (`"[...]"`), `ascii-hd` and custom
braced unordered sets (`"{...}"`) treat the character set as a pool of
candidates with 2×4 subpixel ink-coverage masks (averaged between Cascadia Mono
and Source Code Pro for ASCII, exact analytic masks for Unicode blocks,
sextants, Braille, and geometric symbols, plus a lightweight fallback for other
single-width Unicode characters). Each terminal cell evaluates candidate
`(bg, fg)` color pairs (spatial edge endpoints plus adjacent inter-stop pairs in
indexed/discrete modes) and chooses the `(glyph, bg, fg)` minimizing exact
linear-RGB error across all 8 subpixels—picking directional strokes (`/`, `\`,
`(`, `)`, `_`, `^`) along edges and intermediate-coverage characters (`=`, `:`,
`+`, `#`, `@`) across smooth stop transitions.

### 7. Universal SGR Attributes (`--attrs`)

ECMA-48 `dim` (SGR 2) and `bold` (SGR 1) expand tonal depth on single-width
density ramps and monochrome Bayer `half`/`quad`/`braille` cells without the
boxy cell-boundary jumps of `reverse` (SGR 7).

### 8. Indexed & Discrete Palettes

Most palettes auto-generate their 256-color ramps at init time by quantizing
their truecolor curve to the nearest xterm-256 index in linear RGB and
deduplicating consecutive repeats, with hand-tuned ramps where auto-quantization
would lose character. Discrete retro palettes (`GameBoy`, `CGA`, `AmberCRT`,
`GreenCRT`, `C64`, `PICO8`) keep fixed stops and remain ditherable even in
truecolor; light-mode variants and monotonic endpoint polarity adapt to the
detected terminal background scheme.

## Trade-offs & Design Decisions

### Why smooth truecolor palettes skip dithering
24-bit RGB already provides continuous smooth escape interpolation and Quincunx
edge anti-aliasing, so smooth palettes have no quantization banding to hide.
Fixed-stop discrete palettes opt into dithering in truecolor to preserve their
authentic retro stop count.

### Quadrant block trade-offs
- **Gain:** 2× horizontal resolution for crisper filaments and diagonal curves.
- **Cost:** Doubles framebuffer width and edge-supersampling work; cells
  spanning 3–4 smooth hues snap intermediate subpixels to the farthest pair.
- **Font seams:** Terminals that synthesize block elements directly (Kitty,
  Ghostty, WezTerm, Alacritty, iTerm2, Windows Terminal's Atlas engine) render
  seams cleanly; font-rasterized terminals can show hairline gaps at fractional
  DPIs, in which case `--glyphs half` (`g`) avoids them.

## Key Files

| File | Responsibility |
| --- | --- |
| `internal/palette/dither.go` | Glyph/dither/attr modes, Bayer matrix, linear-RGB helpers, quadrant fitting, monotonic/discrete/mix stop helpers |
| `internal/palette/glyphbag.go` | Precomputed 2×4 ASCII/block coverage masks and linear-RGB shape+color bag solver |
| `internal/palette/palette.go` | Built-in palettes, 16/256-color ramps, truecolor LUTs, Quincunx blending |
| `internal/palette/scheme.go` | Dark/light `ColorScheme` classification from background RGB |
| `internal/ui/present.go` | World-space Bayer anchoring and cell rendering (`half`, `quad`, `braille`, ramps, `mix`) |
| `internal/ui/state.go`, `internal/ui/input.go` | Interactive mode state and key bindings |

## Open Items / Future Ideas

- **Blue-noise masks:** Pope's devlog also uses a 128×128 blue-noise texture
  for less regular patterns than Bayer. It could be dropped in as another
  pan-stable threshold table anchored by the same world-offset approach (see
  also Surma's [*Ditherpunk*](https://surma.dev/things/ditherpunk/)).
