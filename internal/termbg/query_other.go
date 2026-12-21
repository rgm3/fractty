// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !unix && !windows

package termbg

import (
	"errors"
	"time"
)

func query(time.Duration) ([]byte, error) {
	return nil, errors.New("termbg: unsupported platform")
}
