# How frac`tty` Works

This document covers the mathematics, coloring, and rendering techniques behind
[fractty](../README.md).

- [The Mandelbrot set](#the-mandelbrot-set)
- [Escape time and smooth coloring](#escape-time-and-smooth-coloring)
- [Filaments and distance estimation](#filaments-and-distance-estimation)
- [Iteration limits](#iteration-limits)
- [Rendering shortcuts](#rendering-shortcuts)
- [Perturbation theory](#perturbation-theory)
- [References](#references)

## The Mandelbrot set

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

## Escape time and smooth coloring

Once |z| > 2 the orbit is guaranteed to escape to infinity, so a pixel's
*escape time* is how many iterations it takes to leave that disk. Points that
never leave are drawn in the terminal's background color. Plain integer escape
counts give hard color bands, so fractty uses the normalized (continuous)
iteration count:

```text
ν = n + 1 − log₂(log₂ |zₙ|)
```

Near escape |z| roughly squares each step, so subtracting log₂ log₂ |zₙ|
cancels the jump between neighboring bands. The formula is most accurate when
|zₙ| is well past 2, so fractty uses a bailout radius of 16 instead of 2. That
has the same effect as running "an extra iteration or two" after escape, as
Karl Sims suggests [[2]](#references). Colors come from log₂(ν + 1) so palettes repeat
evenly as escape times grow exponentially with depth.

## Filaments and distance estimation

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

Pixels very close to the boundary are shaded toward the terminal's background
color (detected via OSC 11 at startup or set with `--bg` on truecolor), so
filaments are drawn as connected dark lines without dulling deep-zoom colors. On
truecolor terminals the same distance estimate also selects which pixels get
Quincunx anti-aliasing (blending the already-computed pixel center with its 4
shared pixel corners), and each sample is shaded before averaging. Tracking the
derivative adds only modest overhead per iteration.

## Iteration limits

Interior points never escape, so every pixel needs an iteration limit. Points
that escape slowly sit very close to the boundary. If the limit is too low,
they are wrongly painted black and fine filaments disappear. If it is too
high, interior pixels waste time. The closest a pixel grid gets to the
boundary is about one pixel, so the required limit depends on the pixel's
size in the complex plane. That size shrinks when you zoom in *or* when you
add pixels with a smaller font or bigger window.

fractty picks the limit in two stages:

1. **Base limit from effective resolution.** Starts at a modest baseline on an
   80x24 terminal and doubles every few decades of decrease in pixel size
   (around 500 at 1x, 1,000 at 10⁴×, 2,000 at 10⁸×, and 4,000 at 10¹²×). Larger
   windows and smaller fonts automatically receive slightly higher limits.
2. **Automatic boost from the rendered frame.** When a frame finishes,
   fractty checks how pixels terminated. If a notable share escaped near the
   top of the allowed range, or nothing escaped at all while some orbits were
   still undecided, the escape-time distribution was cut off and nearby pixels
   are probably misclassified. The limit doubles and the frame is refined again,
   reusing every pixel that already escaped. The boost carries over to deeper
   zooms and is dropped once you zoom out by more than an order of magnitude.

Automatic limits stay bounded within a safe default range (see `MinMaxIter` and
`MaxMaxIter`). Use `--iter N` or `n` / `N` to fix the limit by hand, and `0`
(or `Home`, or any bookmark) to return to automatic mode.

## Rendering shortcuts

To stay interactive on the CPU, fractty combines several classic shortcuts:

* **[Cardioid and period-2 bulb checking](https://mathr.co.uk/blog/2022-11-19_cardioid_and_bulb_checking.html)** [[4]](#references)
  spots the two largest interior regions in O(1) without iterating.
* **[Brent's cycle detection](https://www.geeksforgeeks.org/dsa/brents-cycle-detection-algorithm/)** [[5]](#references)
  stops orbits that have settled into an attracting cycle (any smaller bulb),
  so most interior pixels finish early.
* **[Mariani–Silver subdivision](https://ricomariani.medium.com/the-mariani-silver-algorithm-for-drawing-the-mandelbrot-set-a71e31bc20b6)** [[6]](#references)
  exploits the fact that the Mandelbrot set is connected and has no holes: any
  rectangle whose whole border is black is filled black without computing its
  inside.
* **[Double-double arithmetic](https://en.wikipedia.org/wiki/Quadruple-precision_floating-point_format#Double-double_arithmetic)** [[7]](#references)
  (~106-bit) takes over below a 10⁻¹² view span, where `float64` coordinates can
  no longer tell neighboring pixels apart. It allows zooms to about 10²⁸×.
* **[Perturbation theory](#perturbation-theory)** [[8]](#references)[[9]](#references)[[10]](#references)
  keeps those deep zooms fast by running double-double math on a single
  reference orbit per frame and tracking nearby pixels as small `float64`
  offsets.
* **Progressive reuse** keeps already computed pixels and cached AA corners on
  pan, shows an upscaled preview right away on zoom, and applies Quincunx
  shared-corner anti-aliasing along boundary pixels on truecolor terminals.

## Perturbation theory

At deep zooms (below a 10⁻¹² view span), running double-double arithmetic from
scratch for every pixel gets expensive quickly. **Perturbation theory**
[[8]](#references)[[9]](#references)[[10]](#references) takes advantage of the
observation that in a deep zoom, every pixel on screen is very close to the
center of the view, so its orbit stays close to the center's orbit for most of
its iterations.

Instead of computing a full high-precision orbit for every pixel, fractty
computes **one** double-double *reference orbit* Zₙ at the viewport center c₀,
then tracks each nearby pixel c = c₀ + Δc only as a tiny offset (delta)
δₙ = zₙ − Zₙ from that reference:

```text
zₙ₊₁ = (Zₙ + δₙ)² + (c₀ + Δc)
     = (Zₙ² + c₀) + 2·Zₙ·δₙ + δₙ² + Δc
     = Zₙ₊₁       + 2·Zₙ·δₙ + δₙ² + Δc
```

Subtracting the reference orbit cancels the large Zₙ² term analytically, leaving
only the small delta:

```text
δₙ₊₁ = 2·Zₙ·δₙ + δₙ² + Δc
```

Because we never subtract two large, nearly equal numbers, standard hardware
`float64` keeps full precision for δₙ even when neighboring pixels differ by
only 10⁻²⁸.

| Method | Cost (W × H pixels, N iterations, K× DD overhead) |
| :--- | :--- |
| Double-double per pixel | O(K · N · W · H) |
| Perturbation (fractty) | O(K · N + N · W · H) |
| Perturbation + series approximation | O(K · N + (N − M) · W · H) |

In practice this yields roughly a **3× speedup** in deep zooms on the CPU,
without arbitrary-precision bigfloats or GPU code.

### Glitches and rebasing

Perturbation can lose accuracy ("glitch") when a pixel's orbit drifts far from
the reference orbit and passes near zero—classically flagged by Pauldelbrot's
heuristic |Zₙ + δₙ| ≪ |Zₙ|. Many renderers detect glitches after a pass and
recompute those pixels against extra reference orbits.

To stay simple and threshold-free, fractty uses **Zhuoran's rebasing**
[[11]](#references) instead: whenever the reconstructed point z = Zₙ + δₙ is
closer to zero than the offset δₙ is (|z| < |δₙ|), or the reference orbit ends,
it resets δₙ = z and restarts from Z₀ = 0. That keeps the error small using just
one read-only reference orbit shared across all CPU workers.

### Series approximation (not used)

Ultra-deep zoomers often layer **series approximation** on top of perturbation
[[8]](#references)[[9]](#references)[[10]](#references), expanding δₙ as a
Taylor polynomial in Δc (δₙ ≈ AₙΔc + BₙΔc² + CₙΔc³ + …) to skip the first M
iterations across the whole frame at once. fractty intentionally stops at
single-reference rebased perturbation: series approximation relies on probe
points and heuristic accuracy thresholds, and within the 10⁻²⁸ double-double
limit the simpler algorithm is already fast enough.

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
8. Wikipedia, *"Plotting algorithms for the Mandelbrot set § Perturbation theory
   and series approximation,"*
   <https://en.wikipedia.org/wiki/Plotting_algorithms_for_the_Mandelbrot_set#Perturbation_theory_and_series_approximation>;
   *"Mandelbrot set,"* <https://en.wikipedia.org/wiki/Mandelbrot_set>;
   *"Julia set,"* <https://en.wikipedia.org/wiki/Julia_set>.
9. P. Thompson, *"Perturbation Theory and the Mandelbrot Set,"* 2022.
   <https://philthompson.me/2022/Perturbation-Theory-and-the-Mandelbrot-set.html>
10. K. I. Martin, *"Superfractalthing Maths"* (`sft_maths.pdf`), 2013
    (archived copy linked from Thompson [[9]](#references)).
11. Zhuoran, *"Another solution to perturbation glitches,"* FractalForums,
    Dec. 2021. Overview: C. Heiland-Allen, *"Deep zoom theory and practice
    (again),"* mathr.co.uk, Feb. 21, 2022.
    <https://mathr.co.uk/blog/2022-02-21_deep_zoom_theory_and_practice_again.html>
