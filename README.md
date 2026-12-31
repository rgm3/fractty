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
| Rotate | `r` / `R` (15°) | Middle drag (click: 0°), horiz. scroll |
| Box zoom | | Right drag, or `Alt`/`Ctrl`/`Cmd`+left drag |
| Colors / density | `c` / `C`, `,` / `.` | `Alt`/`Cmd`+wheel (density), `Alt`+middle click (auto) |
| Bookmarks / overview | `b` (menu), `0`–`9` (`0` / `Home` resets) | |
| Iterations | `n` / `N` (2x / half) | |
| Cell aspect | `[` / `]` | |
| Coords HUD | `Space` (pin / hide) | |
| Help / quit | `?` or `h` / `q` | |

Iterations are tuned automatically (see [MATH.md](MATH.md#iteration-limits));
`n` / `N` or `--iter` take manual control until you reset or jump to a bookmark.

### Command-Line Flags

```text
fractty - interactive Mandelbrot set explorer in your terminal

Usage: fractty [options]

Options:
  --color <mode>       Color mode: auto, mono, 16, 256, or truecolor (default "auto")
  --dither <mode>      Dithering for mono/16/256-color: auto, none, bayer (default "auto")
  --glyphs <mode>      Glyphs: auto, half, quad, mosaic, braille, shade, ascii, ascii-fine, ascii-hd,
                       line, "[...]" (ordered set), or "{...}" (unordered set) (default "auto")
  --attrs <mode>       SGR attributes (dim/bold): auto, on, off (default "auto")
  --glow <mode>        Tinted cell backgrounds (ramps/braille): auto, on, off (default "auto")
  --invert             Invert ramp density or set interior/edge polarity
  --palette <name>     Initial color palette (default: random)
                       Ocean, Fire, Twilight, Emerald, Spectrum, Grayscale, Aurora, Sunset, ANSI16,
                       GameBoy, CGA, AmberCRT, GreenCRT, C64, PICO8, Viridis, Inferno, Plasma
  --center <re,im>     Center coordinate (e.g. --center -0.088,0.654)
  --zoom <factor>      Zoom magnification relative to default view (e.g. --zoom 1e4)
  --rotate <deg>       Clockwise rotation in degrees (e.g. --rotate 45)
  --bookmark <name>    Jump to a built-in location
                       overview, seahorse, elephant, triple-spiral, seahorse-deep, minibrot,
                       dendrite, feigenbaum, spiral, needle-chasm
  --iter <n>           Fix max iterations (10..100000) instead of auto-tuning
  --aspect <ratio>     Cell width:height ratio (0.25..1.00, default 0.50; 0.60 for line printers)
  --bg <RRGGBB>        Terminal background for edge blending & dark/light scheme (default: auto-detect; e.g. 282828)
  --print [WxH]        Render one frame and exit, optionally at WxH cells (e.g. 80x23)
  --version            Print version information and exit
  --help, -h           Show this help message and exit

Press '?' or 'h' inside fractty for interactive keyboard and mouse controls.
```

```sh
fractty --bookmark seahorse
fractty --center -0.088,0.654 --zoom 250 --palette Sunset
```

See [EXAMPLES.md](EXAMPLES.md) for retro line-printer recreations, custom
Unicode/emoji character sets, and more command-line examples.

## Install & Build

### Homebrew (macOS & Linux)

```sh
brew install rgm3/tap/fractty
```

### Debian, Ubuntu & WSL2 (APT)

```sh
curl -fsSL https://rgm3.github.io/fractty/pubkey.gpg | sudo gpg --dearmor -o /etc/apt/keyrings/fractty.gpg
echo "deb [signed-by=/etc/apt/keyrings/fractty.gpg] https://rgm3.github.io/fractty stable main" | sudo tee /etc/apt/sources.list.d/fractty.list
sudo apt update
sudo apt install fractty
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

### Why am I getting 256 colors instead of truecolor?

If you are confident your terminal supports 24-bit color, run with
`COLORTERM=truecolor fractty` (or export `COLORTERM=truecolor` in your shell
profile). You can also force it just for fractty with `--color truecolor`.

### Why does the picture refine again after it looks finished?

On truecolor terminals, fractty runs a Quincunx anti-aliasing pass after the
initial preview, which can be noticeably slow in large windows. If a frame
still looks under-iterated, fractty also doubles the iteration limit and
recomputes only the pixels that had not escaped. See
[Iteration limits](MATH.md#iteration-limits).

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
[ken_shirriff]: https://www.righto.com/2015/03/12-minute-mandelbrot-fractals-on-50.html
[fractalset]: https://www.fractalset.com/mandelbrot/gallery

## AI Usage Disclosure

I started this project over 9 years ago, before LLM coding assistance existed. As you can see from the commit history, Google Gemini has helped me add fixes and features much faster than I could have on my own. Parts of this repo (including interactive mouse/viewport fixes, rendering optimizations, double-double precision, color palettes, CLI flags, and unit tests) were developed with our clippy overlords. I reviewed, tested, and verified all generated code, and worked hard to de-slop it to keep it understandable, maintainable, and clean.
