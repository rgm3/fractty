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
  * Reset view: `r`, `0`, or `Home`.
  * Quit: `q`, `Ctrl+C`, or `Esc` (when no overlay is open).
* **Mouse**:
  * Left-click a tile to center on it and zoom in one level (2x); right-click to zoom out one level at the cursor.
  * Left click-and-drag to pan smoothly.
  * `Alt`/`Ctrl` + Left click-and-drag, or Right click-and-drag, to draw a box and zoom into that region.
  * Scroll wheel to zoom in/out anchored at the pointer (`Alt`/`Ctrl` + scroll for faster zoom); `Shift` + scroll or horizontal scroll to pan left/right.

## Gallery

![m1](img/mandelb1.png?raw=true "m1")
![m2](img/mandelb2.png?raw=true "m2")
![m3](img/mandelb3.png?raw=true "m3")
![m4](img/mandelb4.png?raw=true "m4")

## FAQ

### It looks kind of low-resolution and crappy

* Thanks!  That's not a question though.  The resolution is limited  
to the number of columns on the terminal and twice the number of
rows.  Vertical resolution is doubled by using the half-block
character "▄" (U+2584), so an old-school 80 column, 24 row terminal
window is effectively a measely 80x48 pixels.  You can increase
the resolution by shrinking the font in the terminal window.

### Why is it slow weird and broken

* I only barely know what I'm doing!
