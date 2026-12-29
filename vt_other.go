// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package main

import "os"

func enableStdoutVT(*os.File) func() {
	return nil
}
