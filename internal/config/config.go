// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

// Package config parses command-line flags, built-in bookmarks, and build metadata.
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/rgm3/fractty/internal/fractal"
	"github.com/rgm3/fractty/internal/palette"
)

// ErrHelp is returned by ParseFlags when --help / -h is requested.
var ErrHelp = flag.ErrHelp

// Bookmark is a named classic location in the Mandelbrot set.
type Bookmark struct {
	Name      string
	Re, Im    float64
	Zoom      float64
	Desc      string
	IsDefault bool // true for bookmark 0 (aspect-fitted full overview)
}

// BuiltinBookmarks lists the curated coordinates available via --bookmark and the
// interactive bookmarks menu (indexed 0..9, with 0 as the full overview).
var BuiltinBookmarks = []Bookmark{
	{Name: "overview", Re: fractal.DefaultCenterRe, Im: fractal.DefaultCenterIm, Zoom: 1.0, Desc: "Full Mandelbrot set", IsDefault: true},
	{Name: "seahorse", Re: -0.7436438870371587, Im: 0.13182590420531197, Zoom: 1e4, Desc: "Seahorse Valley spirals"},
	{Name: "elephant", Re: 0.275, Im: 0.006, Zoom: 500, Desc: "Elephant Valley trunks"},
	{Name: "triple-spiral", Re: -0.088, Im: 0.654, Zoom: 250, Desc: "Triple Spiral Valley"},
	{Name: "seahorse-deep", Re: -1.26911050373, Im: -0.180228435089, Zoom: 3.5e10, Desc: "Deep luminous coils"},
	{Name: "minibrot", Re: -1.768, Im: 0.0, Zoom: 50, Desc: "Period-3 antenna minibrot"},
	{Name: "dendrite", Re: -0.1011, Im: 0.9563, Zoom: 200, Desc: "Misiurewicz dendrite filaments"},
	{Name: "feigenbaum", Re: -1.401155, Im: 0.0, Zoom: 500, Desc: "Period-doubling limit point"},
	{Name: "spiral", Re: -0.761574, Im: -0.0847596, Zoom: 2000, Desc: "Seahorse-edge spiral vortex"},
	{Name: "needle-chasm", Re: -1.768778833, Im: -0.001738996, Zoom: 5e4, Desc: "Needle Chasm filaments"},
}

// FindBookmark performs a case-insensitive lookup of a built-in bookmark.
func FindBookmark(name string) (Bookmark, bool) {
	needle := strings.ToLower(strings.TrimSpace(name))
	for _, b := range BuiltinBookmarks {
		if b.Name == needle {
			return b, true
		}
	}
	return Bookmark{}, false
}

// BookmarkNames returns the list of built-in bookmark names.
func BookmarkNames() []string {
	names := make([]string, len(BuiltinBookmarks))
	for i, b := range BuiltinBookmarks {
		names[i] = b.Name
	}
	return names
}

func isFinite(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0)
}

// ParseCenter parses a "re,im" coordinate string.
func ParseCenter(val string) (float64, float64, error) {
	parts := strings.Split(strings.TrimSpace(val), ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("center must be in re,im format (e.g. -0.088,0.654)")
	}
	re, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || !isFinite(re) {
		return 0, 0, fmt.Errorf("invalid real coordinate %q", parts[0])
	}
	im, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || !isFinite(im) {
		return 0, 0, fmt.Errorf("invalid imaginary coordinate %q", parts[1])
	}
	return re, im, nil
}

// ParseSize parses a "WxH" cell dimension string (e.g. "80x24").
func ParseSize(val string) (int, int, error) {
	trimmed := strings.TrimSpace(strings.ToLower(val))
	parts := strings.Split(trimmed, "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("size must be in WxH format (e.g. 80x24)")
	}
	w, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || w < 1 {
		return 0, 0, fmt.Errorf("invalid width %q (must be a positive integer)", parts[0])
	}
	h, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || h < 1 {
		return 0, 0, fmt.Errorf("invalid height %q (must be a positive integer)", parts[1])
	}
	return w, h, nil
}

// Options holds the validated startup configuration parsed from CLI flags.
type Options struct {
	ColorMode       string
	DitherMode      palette.DitherMode
	HasDitherMode   bool // true when --dither specifies an explicit mode (not "auto")
	GlyphMode       palette.GlyphMode
	CustomGlyphs    string // raw unescaped characters for GlyphCustom (e.g. " .:*")
	HasGlyphMode    bool   // true when --glyphs specifies an explicit mode (not "auto")
	Invert          bool   // --invert: flip ramp/cell polarity (e.g. cardioid as sparse or dense)
	PaletteIndex    int    // -1 means use terminal default
	HasCustomCenter bool
	CenterRe        float64
	CenterIm        float64
	Zoom            float64
	IterOverride    int
	HasCharAspect   bool        // true when --aspect was provided
	CharAspect      float64     // --aspect: character cell width:height ratio
	Background      palette.RGB // --bg: color edges blend toward (zero = black)
	HasBackground   bool        // --bg was given; skips terminal background detection
	Print           bool        // --print: render one frame and exit
	OutputPath      string      // --output: destination file path, or "-" for stdout (implies Print)
	HasSize         bool        // true when --size was provided
	Width           int         // cell width for --print / --output
	Height          int         // cell height for --print / --output
	ShowVersion     bool
}

// ParseFlags parses command-line arguments (typically os.Args[1:]) into Options.
func ParseFlags(args []string, stderr io.Writer) (Options, error) {
	fs := flag.NewFlagSet("fractty", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var colorVal string
	fs.StringVar(&colorVal, "color", "auto", "Color mode override: auto, mono, 16, 256, or truecolor")
	fs.StringVar(&colorVal, "colors", "auto", "Alias for --color")
	ditherFlag := fs.String("dither", "auto", "Indexed-color dithering mode: auto, none, or bayer")
	glyphsFlag := fs.String("glyphs", "auto", "Glyph mode: auto, half, quad, braille, ascii, ascii-fine, or \"[...]\"")
	invertFlag := fs.Bool("invert", false, "Invert glyph density ramp or cell foreground/background polarity")
	paletteFlag := fs.String("palette", "", "Initial color palette name")
	centerFlag := fs.String("center", "", "Initial center coordinate as re,im")
	zoomFlag := fs.Float64("zoom", 0, "Initial zoom magnification (e.g. 1, 1000, 1e6)")
	bookmarkFlag := fs.String("bookmark", "", "Launch at a built-in bookmark")
	iterFlag := fs.Int("iter", 0, "Fix the iteration limit instead of auto-tuning")
	aspectFlag := fs.Float64("aspect", 0, "Character cell width:height ratio (e.g. 0.50 for terminals, 0.60 for line printers)")
	bgFlag := fs.String("bg", "", "Terminal background color as hex RRGGBB for edge blending (default: auto-detect)")
	printFlag := fs.Bool("print", false, "Render one frame and exit (automatic when stdout is not a TTY or --output is set)")
	outputFlag := fs.String("output", "", "Write rendered frame to file, or - for stdout (implies --print)")
	sizeFlag := fs.String("size", "", "Output size as WxH cells for print/output mode (e.g. 80x24)")
	versionFlag := fs.Bool("version", false, "Print version information and exit")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "fractty - interactive Mandelbrot set explorer in your terminal\n\n")
		fmt.Fprintf(stderr, "Usage: fractty [options]\n\n")
		fmt.Fprintf(stderr, "Options:\n")
		fmt.Fprintf(stderr, "  --color <mode>       Color mode: auto, mono, 16, 256, or truecolor (default \"auto\")\n")
		fmt.Fprintf(stderr, "  --dither <mode>      Dithering for 16/256-color: auto, none, bayer (default \"auto\")\n")
		fmt.Fprintf(stderr, "  --glyphs <mode>      Glyphs: auto, half, quad, braille, ascii, ascii-fine, or \"[...]\" (default \"auto\")\n")
		fmt.Fprintf(stderr, "  --invert             Invert ramp direction or cell foreground/background\n")
		fmt.Fprintf(stderr, "  --palette <name>     Initial palette (%s)\n", strings.Join(palette.Names(), ", "))
		fmt.Fprintf(stderr, "  --center <re,im>     Center coordinate (e.g. --center -0.088,0.654)\n")
		fmt.Fprintf(stderr, "  --zoom <factor>      Zoom magnification relative to default view (e.g. --zoom 1e4)\n")
		fmt.Fprintf(stderr, "  --bookmark <name>    Jump to a built-in location (%s)\n", strings.Join(BookmarkNames(), ", "))
		fmt.Fprintf(stderr, "  --iter <n>           Fix max iterations (%d..%d) instead of auto-tuning\n", fractal.MinManualIter, fractal.MaxMaxIter)
		fmt.Fprintf(stderr, "  --aspect <ratio>     Cell width:height ratio (%.2f..%.2f, default %.2f; 0.60 for line printers)\n", fractal.MinCharAspect, fractal.MaxCharAspect, fractal.DefaultCharAspect)
		fmt.Fprintf(stderr, "  --bg <RRGGBB>        Terminal background for edge blending (default: auto-detect; e.g. --bg 282828)\n")
		fmt.Fprintf(stderr, "  --print              Render one frame and exit (auto-enabled when stdout is redirected)\n")
		fmt.Fprintf(stderr, "  --output <path>      Write rendered frame to file, or - for stdout (implies --print)\n")
		fmt.Fprintf(stderr, "  --size <WxH>         Output size in cells for print/output mode (e.g. 80x24)\n")
		fmt.Fprintf(stderr, "  --version            Print version information and exit\n")
		fmt.Fprintf(stderr, "  --help, -h           Show this help message and exit\n")
		fmt.Fprintf(stderr, "\nPress '?' or 'h' inside fractty for interactive keyboard and mouse controls.\n")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return Options{}, ErrHelp
		}
		return Options{}, err
	}
	if fs.NArg() > 0 {
		return Options{}, fmt.Errorf("unexpected argument %q (fractty accepts only flags; try --help)", fs.Arg(0))
	}

	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})

	opts := Options{
		ColorMode:    colorVal,
		PaletteIndex: -1,
		Zoom:         *zoomFlag,
		IterOverride: *iterFlag,
		ShowVersion:  *versionFlag,
	}

	if opts.ShowVersion {
		return opts, nil
	}

	switch strings.ToLower(strings.TrimSpace(opts.ColorMode)) {
	case "", "auto", "mono", "none", "off", "0", "1", "2", "16", "256", "truecolor", "24bit":
	default:
		return Options{}, fmt.Errorf("unknown --color %q (available: auto, mono, 16, 256, truecolor)", opts.ColorMode)
	}

	ditherMode, ditherAuto, err := palette.ParseDitherMode(*ditherFlag)
	if err != nil {
		return Options{}, err
	}
	opts.DitherMode = ditherMode
	opts.HasDitherMode = !ditherAuto

	glyphMode, customGlyphs, glyphAuto, err := palette.ParseGlyphMode(*glyphsFlag)
	if err != nil {
		return Options{}, err
	}
	opts.GlyphMode = glyphMode
	opts.CustomGlyphs = strings.Join(customGlyphs, "")
	opts.HasGlyphMode = !glyphAuto
	opts.Invert = *invertFlag
	if setFlags["output"] {
		opts.OutputPath = strings.TrimSpace(*outputFlag)
		if opts.OutputPath == "" {
			return Options{}, fmt.Errorf("invalid --output %q (path cannot be empty)", *outputFlag)
		}
	}
	opts.Print = *printFlag || opts.OutputPath != ""

	if setFlags["size"] {
		w, h, err := ParseSize(*sizeFlag)
		if err != nil {
			return Options{}, fmt.Errorf("invalid --size: %w", err)
		}
		opts.HasSize = true
		opts.Width = w
		opts.Height = h
	}

	if setFlags["zoom"] && (!isFinite(opts.Zoom) || opts.Zoom <= 0) {
		return Options{}, fmt.Errorf("invalid --zoom %v (must be a positive number)", *zoomFlag)
	}
	if setFlags["iter"] && (opts.IterOverride < fractal.MinManualIter || opts.IterOverride > fractal.MaxMaxIter) {
		return Options{}, fmt.Errorf("invalid --iter %d (must be %d..%d)", opts.IterOverride, fractal.MinManualIter, fractal.MaxMaxIter)
	}
	if setFlags["aspect"] {
		if !isFinite(*aspectFlag) || *aspectFlag < fractal.MinCharAspect || *aspectFlag > fractal.MaxCharAspect {
			return Options{}, fmt.Errorf("invalid --aspect %v (must be %.2f..%.2f)", *aspectFlag, fractal.MinCharAspect, fractal.MaxCharAspect)
		}
		opts.HasCharAspect = true
		opts.CharAspect = *aspectFlag
	}

	if setFlags["bookmark"] {
		bm, ok := FindBookmark(*bookmarkFlag)
		if !ok {
			return Options{}, fmt.Errorf("unknown bookmark %q (available: %s)", *bookmarkFlag, strings.Join(BookmarkNames(), ", "))
		}
		if !bm.IsDefault {
			opts.CenterRe, opts.CenterIm = bm.Re, bm.Im
			opts.HasCustomCenter = true
			if opts.Zoom <= 0 {
				opts.Zoom = bm.Zoom
			}
		}
	}

	if setFlags["center"] {
		re, im, err := ParseCenter(*centerFlag)
		if err != nil {
			return Options{}, err
		}
		opts.CenterRe, opts.CenterIm = re, im
		opts.HasCustomCenter = true
	}

	if opts.HasCustomCenter && opts.Zoom <= 0 {
		opts.Zoom = 1.0
	}

	if setFlags["palette"] {
		idx, ok := palette.FindIndex(*paletteFlag)
		if !ok {
			return Options{}, fmt.Errorf("unknown palette %q (available: %s)", *paletteFlag, strings.Join(palette.Names(), ", "))
		}
		opts.PaletteIndex = idx
	}

	if setFlags["bg"] {
		bg, err := palette.ParseHexColor(*bgFlag)
		if err != nil {
			return Options{}, fmt.Errorf("invalid --bg: %w", err)
		}
		opts.Background = bg
		opts.HasBackground = true
	}

	return opts, nil
}
