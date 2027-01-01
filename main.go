// fractty - Mandelbrot set explorer in your terminal
// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"

	"github.com/gdamore/tcell/v3"
	"golang.org/x/term"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/palette"
	"github.com/rgm3/fractty/internal/termbg"
	"github.com/rgm3/fractty/internal/ui"
)

// Build metadata populated at release time via -ldflags.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	opts, err := config.ParseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, config.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(2)
	}

	if opts.ShowVersion {
		fmt.Printf("fractty %s (commit %s, built %s)\n", version, commit, date)
		return
	}
	if opts.ListPalettes || opts.ListBookmarks {
		if opts.ListPalettes {
			fmt.Println(strings.Join(palette.Names(), "\n"))
		}
		if opts.ListBookmarks {
			for _, b := range config.BuiltinBookmarks {
				fmt.Printf("%-15s %s\n", b.Name, b.Desc)
			}
		}
		return
	}

	var playKeyframes []ui.Keyframe
	if opts.PlayFile != "" {
		var err error
		playKeyframes, err = ui.LoadKeyframes(opts.PlayFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot load %s: %v\n", opts.PlayFile, err)
			os.Exit(1)
		}
		if opts.CastFile != "" {
			cols, rows := ui.DefaultPrintWidth, ui.DefaultPrintHeight
			if opts.HasSize {
				cols, rows = opts.Width, opts.Height
			} else if playKeyframes[0].ScreenW > 0 && playKeyframes[0].ScreenH > 0 {
				cols, rows = playKeyframes[0].ScreenW, playKeyframes[0].ScreenH
			}
			nFrames, dur, err := ui.ExportCast(opts.CastFile, opts, playKeyframes, cols, rows)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "Wrote %s (%d frames, %dx%d, %.1fs)\n", opts.CastFile, nFrames, cols, rows, dur.Seconds())
			return
		}
	} else if opts.FromLastKeyframe {
		if _, err := ui.LoadLastKeyframe(ui.DefaultKeyframeFile); err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot load %s: %v\n", ui.DefaultKeyframeFile, err)
			os.Exit(1)
		}
	}

	stdoutFD := int(os.Stdout.Fd())
	stdoutIsTTY := term.IsTerminal(stdoutFD)
	printMode := opts.Print || !stdoutIsTTY

	if printMode {
		if err := runPrintMode(opts, stdoutFD, stdoutIsTTY); err != nil {
			if isBrokenPipe(err) {
				os.Exit(0)
			}
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Ask the terminal for its default background color (OSC 11) before tcell
	// takes over the terminal, so edge shading blends toward bg and UI
	// overlays/palettes adapt to dark/light polarity. --bg overrides detection.
	if !opts.HasBackground {
		if bg, ok := termbg.Detect(termbg.DefaultTimeout); ok {
			opts.Background = bg
			opts.ColorScheme = palette.SchemeFromRGB(bg)
		}
	}

	s, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
	if err = s.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
	defer func() {
		maybePanic := recover()
		s.Fini()
		if maybePanic != nil {
			panic(maybePanic)
		}
	}()

	if opts.PlayFile != "" {
		ui.RunPlay(s, opts, playKeyframes)
		return
	}
	ui.Run(s, opts)
}

func runPrintMode(opts config.Options, stdoutFD int, stdoutIsTTY bool) error {
	cols, rows := ui.DefaultPrintWidth, ui.DefaultPrintHeight
	if opts.HasSize {
		cols, rows = opts.Width, opts.Height
	} else if stdoutIsTTY {
		if tw, th, err := term.GetSize(stdoutFD); err == nil && tw > 0 && th > 0 {
			cols, rows = tw, th
		}
	}

	detected := detectPrintColorCaps(stdoutIsTTY)
	effMode := palette.ParseColorMode(opts.ColorMode, detected).ColorMode
	if stdoutIsTTY && !opts.HasBackground && effMode != palette.ModeMono {
		if bg, ok := termbg.Detect(termbg.DefaultTimeout); ok {
			opts.Background = bg
			opts.ColorScheme = palette.SchemeFromRGB(bg)
		}
	}
	if stdoutIsTTY && (effMode != palette.ModeMono || opts.AttrMode == palette.AttrOn) {
		if restore := termbg.EnableStdoutVT(os.Stdout); restore != nil {
			defer restore()
		}
	}
	return ui.Print(os.Stdout, opts, cols, rows, detected)
}

func isBrokenPipe(err error) bool {
	if errors.Is(err, syscall.EPIPE) {
		return true
	}
	if runtime.GOOS == "windows" {
		const (
			winErrBrokenPipe = syscall.Errno(109) // ERROR_BROKEN_PIPE
			winErrNoData     = syscall.Errno(232) // ERROR_NO_DATA ("The pipe is being closed.")
		)
		if errors.Is(err, winErrBrokenPipe) || errors.Is(err, winErrNoData) {
			return true
		}
	}
	return false
}

func detectPrintColorCaps(isTTY bool) palette.TerminalCaps {
	if !isTTY || os.Getenv("NO_COLOR") != "" {
		return palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono}
	}
	ct := strings.ToLower(os.Getenv("COLORTERM"))
	termName := strings.ToLower(os.Getenv("TERM"))
	if termName == "dumb" {
		return palette.TerminalCaps{Colors: 1, ColorMode: palette.ModeMono}
	}
	if runtime.GOOS == "windows" ||
		os.Getenv("WT_SESSION") != "" ||
		ct == "truecolor" || ct == "direct" || ct == "24bit" ||
		strings.HasSuffix(termName, "-direct") || strings.HasSuffix(termName, "-truecolor") {
		return palette.TerminalCaps{Colors: 1 << 24, ColorMode: palette.ModeTrueColor}
	}
	if strings.Contains(termName, "256color") || strings.Contains(ct, "256") {
		return palette.TerminalCaps{Colors: 256, ColorMode: palette.Mode256}
	}
	return palette.TerminalCaps{Colors: 16, ColorMode: palette.Mode16}
}
