# frac`tty`

An interactive Mandelbrot set explorer for your teletype terminal.
Or more likely pseudo-TTY.

## Why

1. Terminals are cool, and we need to teach them new tricks.
2. Fractals are beautiful and I'd like to understand them better.
3. Practice.

## Thanks & Inspiration

* [Benoit Mandelbrot][mb] (20 November 1924 – 14 October 2010)
* [gdamore/tcell][tcell] for the excellent terminal library
* [12-minute Mandelbrot: fractals on a 50 year old IBM 1401 mainframe][ken_shirriff]

[tcell]: https://github.com/gdamore/tcell
[mb]: https://en.wikipedia.org/wiki/Benoit_Mandelbrot
[ken_shirriff]: http://www.righto.com/2015/03/12-minute-mandelbrot-fractals-on-50.html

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

## Usage

* **Help overlay**: Press `?` or `F1` to toggle the in-app controls overlay (`?`, `Esc`, `Backspace`, `Space`, `Enter`, or click to dismiss).
* **Keyboard**:
  * Pan: arrow keys or `wasd` (hold `Shift` for faster panning).
  * Zoom: `z`/`+`/`PgUp` to zoom in, `x`/`-`/`PgDn` to zoom out (`Z`/`X` for 2x fast zoom).
  * Character aspect ratio: `[` / `]` to tweak the terminal cell width:height ratio live (default `0.50`, i.e. 1:2 full cell / square half-blocks).
* **Color palettes**: `c` / `C` to cycle smooth color palettes (defaults to `Aurora` on 256/truecolor terminals, `Ocean` on 16-color; use `--color=16|256|truecolor` to test modes); `,` / `.` to adjust color density live.
* **Iterations**: scales automatically with zoom depth; press `i` / `I` to increase or decrease the iteration cap manually.

### Command-Line Flags & Classic Coordinates

Run `fractty --help` for all options (`--color`, `--palette`, `--center`, `--zoom`, `--bookmark`, `--iter`).

Copy/paste any of these classic Mandelbrot locations to launch directly there:

```sh
# Seahorse Valley spirals
fractty --center -0.7436438870371587,0.13182590420531197 --zoom 1e4
fractty --bookmark seahorse

# Elephant Valley curling trunks
fractty --center 0.275,0.006 --zoom 500
fractty --bookmark elephant

# Triple Spiral Valley
fractty --center -0.088,0.654 --zoom 250 --palette Sunset

# Scepter / Needle
fractty --center -1.368,0.005 --zoom 400

# Period-3 antenna minibrot
fractty --center -1.768,0 --zoom 50
fractty --bookmark minibrot
```
  * Reset view: `r`, `0`, or `Home`.
  * Quit: `q`, `Ctrl+C`, or `Esc` (when no overlay is open).
* **Mouse**:
  * Left-click a tile to center on it and zoom in one level (2x); right-click to zoom out one level at the cursor.
  * Left click-and-drag to pan smoothly.
  * `Alt`/`Ctrl` + Left click-and-drag, or Right click-and-drag, to draw a box and zoom into that region.
  * Scroll wheel to zoom in/out anchored at the pointer (`Alt`/`Ctrl` + scroll for faster zoom); `Shift` + scroll or horizontal scroll to pan left/right.

## Gallery

| | |
| :---: | :---: |
| <img src="img/help.png" width="420" alt="Help overlay in Ocean palette" /><br>**Help Overlay** (`Ocean`) | <img src="img/seahorse.png" width="420" alt="Seahorse Valley in Aurora palette" /><br>**Seahorse Valley** (`--bookmark seahorse`) |
| <img src="img/elephant.png" width="420" alt="Elephant Valley in Sunset palette" /><br>**Elephant Valley** (`--bookmark elephant`) | <img src="img/spiral.png" width="420" alt="Triple Spiral Valley" /><br>**Triple Spiral** (`--bookmark triple-spiral`) |
| <img src="img/minibrot.png" width="420" alt="Period-3 Minibrot in Emerald palette" /><br>**Antenna Minibrot** (`--bookmark minibrot`) | <img src="img/deep.png" width="420" alt="High-resolution deep zoom in Ocean palette" /><br>**High-Res Deep Zoom** (`Ocean`, small font) |

## FAQ

### It looks kind of low-resolution and crappy

* Thanks!  That's not a question though.  The resolution is limited  
to the number of columns on the terminal and twice the number of
rows.  Vertical resolution is doubled by using the half-block
character "▄" (U+2584), so an old-school 80 column, 24 row terminal
window is effectively a measely 80x48 pixels.  You can increase
the resolution by shrinking the font in the terminal window.

## AI Usage Disclosure

Parts of this repository—including interactive mouse/viewport fixes, rendering optimizations, double-double precision, color palettes, CLI flags, and unit tests—were developed with the assistance of Google Gemini (via Antigravity). All generated code was reviewed, tested, and verified by the maintainer.
