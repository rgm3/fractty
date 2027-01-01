// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package termbg

import (
	"os"

	"golang.org/x/sys/windows"
)

// EnableStdoutVT turns on Virtual Terminal (ANSI escape) processing for f so
// --print mode renders colors and attributes instead of literal escape codes
// in legacy Windows consoles. Interactive mode relies on tcell for this.
// The returned function restores the previous console mode, or nil if no
// change was needed or possible.
func EnableStdoutVT(f *os.File) func() {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return nil
	}
	want := mode | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if want == mode {
		return nil
	}
	if err := windows.SetConsoleMode(h, want); err != nil {
		return nil
	}
	return func() {
		_ = windows.SetConsoleMode(h, mode)
	}
}
