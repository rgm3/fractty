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

Press `?` or `h` in the app for the full list of controls.

| Action | Keyboard | Mouse |
| --- | --- | --- |
| Pan | Arrows (`Shift`: faster) | Left drag |
| Zoom in / out | `+` / `-` | Wheel at pointer, left / right click |
| Box zoom | | Right drag, or `Alt`/`Ctrl`+left drag |
| Colors / density | `c` / `C`, `,` / `.` | `Alt`+wheel (density), `Alt`+middle click (auto) |
| Bookmarks / overview | `b` (menu), `0`–`9` (`0` / `Home` resets) | |
| Iterations | `n` / `N` (2x / half) | |
| Cell aspect | `[` / `]` | |
| Coords HUD | `Space` (pin / hide) | |
| Help / quit | `?` or `h` / `q` | |

Iterations are tuned automatically (see [MATH.md](MATH.md#iteration-limits));
`n` / `N` or `--iter` take manual control until you reset or jump to a bookmark.

### Command-Line Flags

Run `fractty --help` for all options (`--color`, `--dither`, `--glyphs`,
`--invert`, `--palette`, `--center`, `--zoom`, `--bookmark`, `--iter`,
`--aspect`, `--bg`, `--print`, `--output`, `--size`). Built-in bookmarks:
`overview`, `seahorse`, `elephant`, `triple-spiral`, `seahorse-deep`,
`minibrot`, `dendrite`, `feigenbaum`, `spiral`, `needle-chasm`.

```sh
fractty --bookmark seahorse
fractty --center -0.088,0.654 --zoom 250 --palette Sunset
```

#### Retro Printouts

Recreate the [1978 Brooks & Matelski picture][brooks_matelski] (the first
published image of the Mandelbrot set) or [Ken Shirriff's IBM 1401
run][ken_shirriff]:

```sh
# 1978 Brooks & Matelski (78x31, centered 31-row asterisk set)
fractty --glyphs "[ *]" --size 78x31 --center -0.875,0 --zoom 1.37 --iter 100 --aspect 0.58 --color mono --print

# 2015 IBM 1401 (132x60 fanfold page, 24 iterations)
fractty --glyphs "[ X]" --size 132x60 --center -0.75,0 --zoom 1.15 --iter 24 --aspect 0.60 --color mono --print
```

```text
                                                             *                
                                                           ****               
                                                          ******              
                                                          ******              
                                                           ****               
                                                 ** *****************         
                                                 *************************    
                                                *************************     
                                              *****************************   
                                            ********************************  
                                   *        ********************************  
                              *********     ********************************  
                              ***********  *********************************  
                             ************* ********************************   
                          * **********************************************    
      ******************************************************************      
                          * **********************************************    
                             ************* ********************************   
                              ***********  *********************************  
                              *********     ********************************  
                                   *        ********************************  
                                            ********************************  
                                              *****************************   
                                                *************************     
                                                 *************************    
                                                 ** *****************         
                                                           ****               
                                                          ******              
                                                          ******              
                                                           ****               
                                                             *                
```

## Install & Build

### Homebrew (macOS & Linux)

```sh
brew install rgm3/tap/fractty
```

### Pre-built Binaries & Packages

Download archives (`.tar.gz` / `.zip`), Linux packages (`.deb` / `.rpm` / `.apk`),
and SHA-256 checksums (signed with Sigstore Cosign) from the
[GitHub Releases](https://github.com/rgm3/fractty/releases) page.

### From Source (Go)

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

See [MATH.md](MATH.md) for the math and rendering details—smooth coloring,
distance estimation, automatic iteration limits, Mariani–Silver subdivision,
Brent's cycle detection, and double-double deep-zoom arithmetic.

## FAQ

### Why does the picture refine again after it looks finished?

The frame looked under-iterated, so fractty doubled the iteration limit (the
status line shows `Auto iterations: N`). Only pixels that had not escaped are
recomputed. See [Iteration limits](MATH.md#iteration-limits).

### Why do deep zooms get slower?

Deep zooms need more iterations per pixel (each nested minibrot multiplies
escape times). Below a 10⁻¹² view span every iteration also uses software
double-double arithmetic, which is several times slower than hardware float64.
See [Rendering shortcuts](MATH.md#rendering-shortcuts).

## Thanks & Inspiration

* [Benoit Mandelbrot][mb] (20 November 1924 – 14 October 2010)
* [gdamore/tcell][tcell] for the excellent terminal library
* [Robert W. Brooks & Peter Matelski][brooks_matelski] (1978 first published picture of the Mandelbrot set)
* [12-minute Mandelbrot: fractals on a 50 year old IBM 1401 mainframe][ken_shirriff]
* [FractalSet Mandelbrot Gallery][fractalset] for deep-zoom bookmark inspiration

[tcell]: https://github.com/gdamore/tcell
[mb]: https://en.wikipedia.org/wiki/Benoit_Mandelbrot
[brooks_matelski]: https://en.wikipedia.org/wiki/Mandelbrot_set#History
[ken_shirriff]: http://www.righto.com/2015/03/12-minute-mandelbrot-fractals-on-50.html
[fractalset]: https://www.fractalset.com/mandelbrot/gallery

## AI Usage Disclosure

Parts of this repository—including interactive mouse/viewport fixes, rendering optimizations, double-double precision, color palettes, CLI flags, and unit tests—were developed with the assistance of Google Gemini (via Antigravity). All generated code was reviewed, tested, and verified by the maintainer.
