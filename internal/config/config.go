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
	{Name: "seahorse", Re: -0.7436438870371587, Im: 0.13182590420531197, Zoom: 5e4, Desc: "Seahorse Valley spirals"},
	{Name: "elephant", Re: 0.275, Im: 0.006, Zoom: 500, Desc: "Elephant Valley trunks"},
	{Name: "triple-spiral", Re: -0.179962, Im: 0.662901, Zoom: 432, Desc: "Triple Spiral Valley"},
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

// ParseCenter parses a "re,im" coordinate string into double-double values,
// preserving full ~31-digit precision for deep-zoom coordinates.
func ParseCenter(val string) (fractal.DD, fractal.DD, error) {
	parts := strings.Split(strings.TrimSpace(val), ",")
	if len(parts) != 2 {
		return fractal.DD{}, fractal.DD{}, fmt.Errorf("center must be in re,im format (e.g. -0.088,0.654)")
	}
	reStr := strings.TrimSpace(parts[0])
	re, err := fractal.ParseDD(reStr)
	if err != nil {
		return fractal.DD{}, fractal.DD{}, fmt.Errorf("invalid real coordinate %q", parts[0])
	}
	imStr := strings.TrimSpace(parts[1])
	im, err := fractal.ParseDD(imStr)
	if err != nil {
		return fractal.DD{}, fractal.DD{}, fmt.Errorf("invalid imaginary coordinate %q", parts[1])
	}
	return re, im, nil
}

// MaxPrintDim bounds each axis of --print WxH to avoid accidental OOM allocations.
const MaxPrintDim = 10000

// ParseSize parses a "WxH" cell dimension string (e.g. "80x23").
func ParseSize(val string) (int, int, error) {
	trimmed := strings.TrimSpace(strings.ToLower(val))
	parts := strings.Split(trimmed, "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("size must be in WxH format (e.g. 80x23)")
	}
	w, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || w < 1 || w > MaxPrintDim {
		return 0, 0, fmt.Errorf("invalid width %q (must be 1..%d)", parts[0], MaxPrintDim)
	}
	h, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || h < 1 || h > MaxPrintDim {
		return 0, 0, fmt.Errorf("invalid height %q (must be 1..%d)", parts[1], MaxPrintDim)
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
	AttrMode        palette.AttrMode
	GlowMode        palette.GlowMode
	Invert          bool // --invert: flip ramp/cell polarity (e.g. cardioid as sparse or dense)
	PaletteIndex    int  // -1 means use terminal default
	HasCustomCenter bool
	CenterRe        fractal.DD
	CenterIm        fractal.DD
	Zoom            float64
	RotateDeg       float64 // --rotate: initial clockwise rotation in degrees
	IterOverride    int
	HasCharAspect   bool                // true when --aspect was provided
	CharAspect      float64             // --aspect: character cell width:height ratio
	Background      palette.RGB         // --bg: color edges blend toward (zero = black)
	HasBackground   bool                // --bg was given; skips terminal background detection
	ColorScheme     palette.ColorScheme // detected dark/light terminal color scheme
	Print           bool                // --print: render one frame and exit
	HasSize         bool                // true when --print specified WxH dimensions
	Width            int                 // cell width for --print
	Height           int                 // cell height for --print
	FromLastKeyframe bool                // --last: resume from last entry in keyframes.jsonl (demo authoring helper)
	PlayFile         string              // --play: precompute and play back a keyframes.jsonl storyboard
	CastFile         string              // --cast: export --play storyboard directly to an asciinema v2 .cast file
	SetFlags         map[string]bool     // CLI flags explicitly provided on the command line
	ShowVersion      bool
	ListPalettes     bool
	ListBookmarks    bool
}

// optionalPrintFlag implements flag.Value as a boolean-capable flag that also
// accepts an optional WxH cell size (e.g. --print or --print=80x23).
type optionalPrintFlag struct {
	set     bool
	hasSize bool
	width   int
	height  int
}

func (f *optionalPrintFlag) String() string   { return "" }
func (f *optionalPrintFlag) IsBoolFlag() bool { return true }
func (f *optionalPrintFlag) Set(s string) error {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "t":
		f.set = true
		return nil
	case "false", "0", "f":
		f.set = false
		return nil
	}
	w, h, err := ParseSize(s)
	if err != nil {
		return fmt.Errorf("invalid --print size: %w", err)
	}
	f.set = true
	f.hasSize = true
	f.width = w
	f.height = h
	return nil
}

// normalizePrintFlag rewrites "--print WxH" to "--print=WxH" so standard
// flag parsing treats the optional dimension as the flag value.
func normalizePrintFlag(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			out = append(out, args[i:]...)
			break
		}
		if (a == "--print" || a == "-print") && i+1 < len(args) {
			if _, _, err := ParseSize(args[i+1]); err == nil {
				out = append(out, a+"="+args[i+1])
				i++
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

// ParseFlags parses command-line arguments (typically os.Args[1:]) into Options.
func ParseFlags(args []string, stderr io.Writer) (Options, error) {
	fs := flag.NewFlagSet("fractty", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var colorVal string
	fs.StringVar(&colorVal, "color", "auto", "Color mode override: auto, mono, 16, 256, or truecolor")
	fs.StringVar(&colorVal, "colors", "auto", "Alias for --color")
	ditherFlag := fs.String("dither", "auto", "Dithering mode for mono/16/256-color (and discrete palettes): auto, none, or bayer")
	glyphsFlag := fs.String("glyphs", "auto", "Glyph mode: auto, half, quad, mosaic, braille, shade, ascii, ascii-fine, ascii-hd, line, \"[...]\", or \"{...}\"")
	attrsFlag := fs.String("attrs", "auto", "SGR text attributes (dim/bold): auto, on, or off")
	glowFlag := fs.String("glow", "auto", "Subtle tinted cell backgrounds on ramps and Braille: auto, on, or off")
	invertFlag := fs.Bool("invert", false, "Invert ramp density or set interior/edge polarity")
	paletteFlag := fs.String("palette", "", "Initial color palette name")
	centerFlag := fs.String("center", "", "Initial center coordinate as re,im")
	zoomFlag := fs.Float64("zoom", 0, "Initial zoom magnification (e.g. 1, 1000, 1e6)")
	rotateFlag := fs.Float64("rotate", 0, "Initial clockwise rotation in degrees (e.g. 45, -30, 90)")
	bookmarkFlag := fs.String("bookmark", "", "Launch at a built-in bookmark")
	iterFlag := fs.Int("iter", 0, "Fix the iteration limit instead of auto-tuning")
	aspectFlag := fs.Float64("aspect", 0, "Character cell width:height ratio (e.g. 0.50 for terminals, 0.60 for line printers)")
	bgFlag := fs.String("bg", "", "Terminal background color as hex RRGGBB for edge blending and dark/light scheme (default: auto-detect)")
	var printOpt optionalPrintFlag
	fs.Var(&printOpt, "print", "Render one frame and exit, optionally at WxH cells (e.g. --print 80x23)")
	lastFlag := fs.Bool("last", false, "Resume from last keyframe in keyframes.jsonl")
	playFlag := fs.String("play", "", "Precompute and play back a keyframes.jsonl storyboard")
	castFlag := fs.String("cast", "", "Export --play storyboard directly to an asciinema v2 .cast file")
	versionFlag := fs.Bool("version", false, "Print version information and exit")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "fractty - interactive Mandelbrot set explorer in your terminal\n\n")
		fmt.Fprintf(stderr, "Usage: fractty [options]\n\n")
		fmt.Fprintf(stderr, "Options:\n")
		fmt.Fprintf(stderr, "  --color <mode>     auto|mono|16|256|truecolor (default: auto)\n")
		fmt.Fprintf(stderr, "  --dither <mode>    auto|none|bayer dithering for <=256 colors\n")
		fmt.Fprintf(stderr, "  --glyphs <mode>    auto, half, quad, mosaic, braille, shade, ascii,\n")
		fmt.Fprintf(stderr, "                     ascii-fine, ascii-hd, line, \"[...]\", \"{...}\"\n")
		fmt.Fprintf(stderr, "  --attrs <mode>     Dim/bold SGR attributes: auto|on|off\n")
		fmt.Fprintf(stderr, "  --glow <mode>      Tinted cell backgrounds: auto|on|off\n")
		fmt.Fprintf(stderr, "  --invert           Invert ramp density or interior/edge polarity\n")
		fmt.Fprintf(stderr, "  --palette <name>   Initial palette (default: random; \"list\" to show)\n")
		fmt.Fprintf(stderr, "  --center <re,im>   Center coordinate (e.g. -0.088,0.654)\n")
		fmt.Fprintf(stderr, "  --zoom <factor>    Zoom magnification (e.g. 1e4)\n")
		fmt.Fprintf(stderr, "  --rotate <deg>     Clockwise rotation in degrees (e.g. 45)\n")
		fmt.Fprintf(stderr, "  --bookmark <name>  Jump to a built-in location (\"list\" to show)\n")
		fmt.Fprintf(stderr, "  --iter <n>         Fix max iterations (%d..%d)\n", fractal.MinManualIter, fractal.MaxMaxIter)
		fmt.Fprintf(stderr, "  --aspect <ratio>   Cell width:height ratio (%.2f..%.2f; default %.2f)\n", fractal.MinCharAspect, fractal.MaxCharAspect, fractal.DefaultCharAspect)
		fmt.Fprintf(stderr, "  --bg <RRGGBB>      Terminal background color (default: auto-detect)\n")
		fmt.Fprintf(stderr, "  --print [WxH]      Render one frame (e.g. 80x23)\n")
		fmt.Fprintf(stderr, "  --version          Print version information\n")
		fmt.Fprintf(stderr, "  --help, -h         Show this help message\n")
		fmt.Fprintf(stderr, "\nPress '?' or 'h' inside fractty for keyboard and mouse controls.\n")
	}

	if err := fs.Parse(normalizePrintFlag(args)); err != nil {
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
	if setFlags["colors"] {
		setFlags["color"] = true
	}

	opts := Options{
		ColorMode:        colorVal,
		PaletteIndex:     -1,
		Zoom:             *zoomFlag,
		RotateDeg:        *rotateFlag,
		IterOverride:     *iterFlag,
		FromLastKeyframe: *lastFlag,
		PlayFile:         strings.TrimSpace(*playFlag),
		CastFile:         strings.TrimSpace(*castFlag),
		SetFlags:         setFlags,
		ShowVersion:      *versionFlag,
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
	attrMode, err := palette.ParseAttrMode(*attrsFlag)
	if err != nil {
		return Options{}, err
	}
	opts.AttrMode = attrMode
	glowMode, err := palette.ParseGlowMode(*glowFlag)
	if err != nil {
		return Options{}, err
	}
	opts.GlowMode = glowMode
	opts.Invert = *invertFlag
	opts.Print = printOpt.set
	if printOpt.hasSize {
		opts.HasSize = true
		opts.Width = printOpt.width
		opts.Height = printOpt.height
	}

	if setFlags["zoom"] && (!isFinite(opts.Zoom) || opts.Zoom <= 0) {
		return Options{}, fmt.Errorf("invalid --zoom %v (must be a positive number)", *zoomFlag)
	}
	if setFlags["rotate"] && !isFinite(opts.RotateDeg) {
		return Options{}, fmt.Errorf("invalid --rotate %v (must be a finite number of degrees)", *rotateFlag)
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
		if strings.EqualFold(strings.TrimSpace(*bookmarkFlag), "list") {
			opts.ListBookmarks = true
		} else {
			bm, ok := FindBookmark(*bookmarkFlag)
			if !ok {
				return Options{}, fmt.Errorf("unknown bookmark %q (available: %s)", *bookmarkFlag, strings.Join(BookmarkNames(), ", "))
			}
			if !bm.IsDefault {
				opts.CenterRe, opts.CenterIm = fractal.DDFromFloat(bm.Re), fractal.DDFromFloat(bm.Im)
				opts.HasCustomCenter = true
				if opts.Zoom <= 0 {
					opts.Zoom = bm.Zoom
				}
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
		if strings.EqualFold(strings.TrimSpace(*paletteFlag), "list") {
			opts.ListPalettes = true
		} else {
			idx, ok := palette.FindIndex(*paletteFlag)
			if !ok {
				return Options{}, fmt.Errorf("unknown palette %q (available: %s)", *paletteFlag, strings.Join(palette.Names(), ", "))
			}
			opts.PaletteIndex = idx
		}
	}

	if setFlags["bg"] {
		bg, err := palette.ParseHexColor(*bgFlag)
		if err != nil {
			return Options{}, fmt.Errorf("invalid --bg: %w", err)
		}
		opts.Background = bg
		opts.HasBackground = true
		opts.ColorScheme = palette.SchemeFromRGB(bg)
	}

	return opts, nil
}
