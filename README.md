# frac`tty`

An interactive Mandelbrot set explorer for your teletype terminal.
Or more likely pseudo-TTY.

## Gallery

| | |
| :---: | :---: |
| <img src="img/help.png" width="420" alt="Help overlay in Ocean palette" /><br>**Help Overlay** (`Ocean`) | <img src="img/seahorse.png" width="420" alt="Seahorse Valley in Aurora palette" /><br>**Seahorse Valley** (`--bookmark seahorse`) |
| <img src="img/elephant.png" width="420" alt="Elephant Valley in Sunset palette" /><br>**Elephant Valley** (`--bookmark elephant`) | <img src="img/spiral.png" width="420" alt="Triple Spiral Valley" /><br>**Triple Spiral** (`--bookmark triple-spiral`) |
| <img src="img/minibrot.png" width="420" alt="Period-3 Minibrot in Emerald palette" /><br>**Antenna Minibrot** (`--bookmark minibrot`) | <img src="img/deep.png" width="420" alt="High-resolution deep zoom in Ocean palette" /><br>**High-Res Deep Zoom** (`Ocean`, small font) |

## Usage

Press `?` in the app for the full list of controls.

| Action | Keyboard | Mouse |
| --- | --- | --- |
| Pan | Arrows (`Shift`: faster) | Left drag |
| Zoom in / out | `+` / `-` | Wheel at pointer, left / right click |
| Box zoom | | Right drag, or `Alt`/`Ctrl`+left drag |
| Palette / density | `c` / `C`, `,` / `.` | |
| Edge shading | `e` | |
| Iterations | `i` / `I` (2x / half) | |
| Cell aspect | `[` / `]` | |
| Coords HUD | `h` (pin / hide) | |
| Reset / quit | `r` / `q` | |

Iterations are tuned automatically (see [Iteration limits](#iteration-limits));
`i` / `I` or `--iter` take manual control until you reset.

### Command-Line Flags

Run `fractty --help` for all options (`--color`, `--palette`, `--center`,
`--zoom`, `--bookmark`, `--iter`). Built-in bookmarks: `seahorse`, `elephant`,
`triple-spiral`, `scepter`, `minibrot`.

```sh
fractty --bookmark seahorse
fractty --center -0.088,0.654 --zoom 250 --palette Sunset
```

## Install & Build

Requires [Go](https://go.dev/).

```sh
# Install directly
go install github.com/rgm3/fractty@latest

# Or run from a local clone
go run .

# Build a binary
go build .

# Run tests
go test ./...
```

## How It Works

### The Mandelbrot set

For every complex number *c*, iterate the quadratic map z ↦ z² + c starting
from z₀ = 0. The **Mandelbrot set** is the set of *c* whose orbit
0, c, c² + c, … stays bounded. Each screen pixel is one value of *c*: the real
part runs left to right and the imaginary part top to bottom.

The set is also a map of **Julia sets** [[1]](#references)[[2]](#references). For a fixed *c*, the filled Julia set
of z² + c is the set of starting points *z* whose orbits stay bounded. By the
Fatou–Julia dichotomy theorem every such Julia set is either connected (one
piece) or totally disconnected "Cantor dust", and Mandelbrot's criterion says
it is connected exactly when the orbit of 0 is bounded. So the black region
is the set of *c* whose Julia sets are connected, and the shapes near any
point of its boundary look a lot like the Julia set for that *c*.

### Escape time and smooth coloring

Once |z| > 2 the orbit is guaranteed to escape to infinity, so a pixel's
*escape time* is how many iterations it takes to leave that disk. Points that
never leave are drawn black. Plain integer escape counts give hard color
bands, so fractty uses the normalized (continuous) iteration count:

```text
ν = n + 1 − log₂(log₂ |zₙ|)
```

Near escape |z| roughly squares each step, so subtracting log₂ log₂ |zₙ|
cancels the jump between neighboring bands. The formula is most accurate when
|zₙ| is well past 2, so fractty uses a bailout radius of 16 instead of 2. That
has the same effect as running "an extra iteration or two" after escape, as
Karl Sims suggests [[2]](#references). Colors come from log₂(ν + 1) so palettes repeat
evenly as escape times grow exponentially with depth.

### Filaments and distance estimation

Smooth coloring fixes banding, but not the "static" seen in dense regions
such as spiral centers. There, the set's filaments are far thinner than a
pixel. A single sample per pixel lands on a filament (slow escape) or beside
it (fast escape) more or less at random, so neighboring pixels get unrelated
colors.

While iterating, fractty also tracks the derivative of the orbit with respect
to *c*, dz ↦ 2·z·dz + 1. After escape this gives an estimate of the
distance from the pixel to the set [[3]](#references):

```text
d ≈ |zₙ| · ln|zₙ| / |dzₙ|
```

Pixels within a quarter pixel of the boundary are darkened (down to 55%
channel brightness on truecolor, or black on 16/256-color terminals), so
filaments are drawn as connected dark lines without dulling deep-zoom colors. On
truecolor terminals the same estimate also selects which pixels get 2x2
supersampling, and each sample is shaded before averaging. Press `e` to compare
with and without shading. Tracking the derivative costs about 10% more time per
pixel.

### Iteration limits

Interior points never escape, so every pixel needs an iteration limit. Points
that escape slowly sit very close to the boundary. If the limit is too low,
they are wrongly painted black and fine filaments disappear. If it is too
high, interior pixels waste time. The closest a pixel grid gets to the
boundary is about one pixel, so the required limit depends on the pixel's
size in the complex plane. That size shrinks when you zoom in *or* when you
add pixels with a smaller font or bigger window.

fractty picks the limit in two stages:

1. **Base limit from effective resolution.** 500 iterations for the full view
   on an 80x24 terminal (under 0.1% of those pixels escape later than that).
   The limit doubles for every 10⁴× decrease in pixel size: about 1,000 at
   10⁴× zoom, 2,000 at 10⁸×, and 4,000 at 10¹²×. A 240x70 terminal gets ~8%
   more than an 80x24 one at the same zoom.
2. **Automatic boost from the rendered frame.** When a frame finishes,
   fractty checks the escape times. Suppose more than 0.3% of pixels escaped
   in the top quarter of the allowed range, or nothing escaped at all while
   some orbits were still undecided. Then the escape-time distribution was cut
   off and nearby pixels are probably misclassified. The limit doubles and the
   frame is refined again, reusing every pixel that already escaped. The
   boost carries over to deeper zooms and is dropped once you zoom out more
   than 10×.

The limit stays between 200 and 50,000. Use `--iter N` or `i` / `I` to fix it
by hand, and `r` to return to automatic mode.

### Rendering shortcuts

* **[Cardioid and period-2 bulb checking](https://mathr.co.uk/blog/2022-11-19_cardioid_and_bulb_checking.html)** [[4]](#references)
  spots the two largest interior regions in O(1) without iterating.
* **[Brent's cycle detection](https://www.geeksforgeeks.org/dsa/brents-cycle-detection-algorithm/)** [[5]](#references)
  stops orbits that have settled into an attracting cycle (any smaller bulb),
  so most interior pixels finish early.
* **[Mariani–Silver subdivision](https://ricomariani.medium.com/the-mariani-silver-algorithm-for-drawing-the-mandelbrot-set-a71e31bc20b6)** [[6]](#references):
  the Mandelbrot set is connected and has no holes, so a rectangle whose whole
  border is black is filled black without computing its inside.
* **[Double-double arithmetic](https://en.wikipedia.org/wiki/Quadruple-precision_floating-point_format#Double-double_arithmetic)** [[7]](#references)
  (~106-bit) takes over below a 10⁻¹² view span, where float64 coordinates can
  no longer tell neighboring pixels apart. It allows zooms to about 10²⁸×.
* **Progressive reuse**: pans keep already computed pixels, zooms show an
  upscaled preview right away, and truecolor terminals get 2x2 supersampling
  on edge pixels (by distance estimate or sharp color change).

## FAQ

### Why does the picture refine again after it looks finished?

The frame looked under-iterated, so fractty doubled the iteration limit (the
status line shows `Auto iterations: N`). Only pixels that had not escaped are
recomputed. See [Iteration limits](#iteration-limits).

### Why do deep zooms get slower?

Deep zooms need more iterations per pixel (each nested minibrot multiplies
escape times). Below a 10⁻¹² view span every iteration also uses software
double-double arithmetic, which is several times slower than hardware float64.

## Thanks & Inspiration

* [Benoit Mandelbrot][mb] (20 November 1924 – 14 October 2010)
* [gdamore/tcell][tcell] for the excellent terminal library
* [12-minute Mandelbrot: fractals on a 50 year old IBM 1401 mainframe][ken_shirriff]

[tcell]: https://github.com/gdamore/tcell
[mb]: https://en.wikipedia.org/wiki/Benoit_Mandelbrot
[ken_shirriff]: http://www.righto.com/2015/03/12-minute-mandelbrot-fractals-on-50.html

## AI Usage Disclosure

Parts of this repository—including interactive mouse/viewport fixes, rendering optimizations, double-double precision, color palettes, CLI flags, and unit tests—were developed with the assistance of Google Gemini (via Antigravity). All generated code was reviewed, tested, and verified by the maintainer.

## References

1. J. Belk, *"Julia Sets and the Mandelbrot Set,"* course notes for
   [Dynamical Systems](https://e.math.cornell.edu/people/belk/dynamicalsystems/),
   Bard College.
   [PDF](https://e.math.cornell.edu/people/belk/dynamicalsystems/NotesJuliaMandelbrot.pdf)
   (see also companion notes on
   [Complex Dynamics](https://e.math.cornell.edu/people/belk/dynamicalsystems/NotesComplexDynamics.pdf)).
2. K. Sims, *"Understanding Julia and Mandelbrot Sets,"* 2011–2013.
   <https://www.karlsims.com/julia.html>
3. I. Quilez, *"Distance to Fractals."*
   <https://iquilezles.org/articles/distancefractals/>
4. C. Heiland-Allen, *"Cardioid and bulb checking,"* mathr.co.uk, Nov. 19, 2022.
   <https://mathr.co.uk/blog/2022-11-19_cardioid_and_bulb_checking.html>
5. R. P. Brent, *"An improved Monte Carlo factorization algorithm,"*
   *BIT Numerical Mathematics*, vol. 20, no. 2, pp. 176–184, 1980.
   Overview: GeeksforGeeks, *"Brent's Cycle Detection Algorithm,"*
   <https://www.geeksforgeeks.org/dsa/brents-cycle-detection-algorithm/>
6. R. Mariani, *"The Mariani-Silver Algorithm for Drawing the Mandelbrot Set,"*
   Medium.
   <https://ricomariani.medium.com/the-mariani-silver-algorithm-for-drawing-the-mandelbrot-set-a71e31bc20b6>
7. T. J. Dekker, *"A floating-point technique for extending the available
   precision,"* *Numerische Mathematik*, vol. 18, no. 3, pp. 224–242, 1971.
   Overview: Wikipedia, *"Quadruple-precision floating-point format §
   Double-double arithmetic,"*
   <https://en.wikipedia.org/wiki/Quadruple-precision_floating-point_format#Double-double_arithmetic>
8. Wikipedia, *"Plotting algorithms for the Mandelbrot set,"*
   <https://en.wikipedia.org/wiki/Plotting_algorithms_for_the_Mandelbrot_set>;
   *"Mandelbrot set,"* <https://en.wikipedia.org/wiki/Mandelbrot_set>;
   *"Julia set,"* <https://en.wikipedia.org/wiki/Julia_set>.


