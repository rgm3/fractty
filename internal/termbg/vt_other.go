// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package termbg

import "os"

// EnableStdoutVT turns on Virtual Terminal (ANSI escape) processing for f on
// legacy Windows consoles; it is a no-op elsewhere.
func EnableStdoutVT(*os.File) func() {
	return nil
}
