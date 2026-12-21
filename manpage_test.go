// SPDX-FileCopyrightText: 2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"os"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/palette"
)

// TestManPageMatchesCLI checks that fractty.1 lists every flag from --help,
// plus all built-in bookmarks and palettes.
func TestManPageMatchesCLI(t *testing.T) {
	raw, err := os.ReadFile("fractty.1")
	if err != nil {
		t.Fatalf("read fractty.1: %v", err)
	}
	// Normalize roff-escaped hyphens so flags and hyphenated names match plainly.
	man := strings.ReplaceAll(string(raw), `\-`, "-")

	var usage bytes.Buffer
	_, _ = config.ParseFlags([]string{"--help"}, &usage)
	flagRe := regexp.MustCompile(`(?m)^\s+(--[a-z0-9-]+)(?:,\s+(-[a-z0-9]))?`)
	matches := flagRe.FindAllStringSubmatch(usage.String(), -1)
	if len(matches) == 0 {
		t.Fatalf("no flags extracted from --help output:\n%s", usage.String())
	}
	for _, m := range matches {
		for _, flag := range m[1:] {
			if flag != "" && !strings.Contains(man, flag) {
				t.Errorf("fractty.1 is missing CLI flag %q", flag)
			}
		}
	}

	for _, name := range config.BookmarkNames() {
		if !strings.Contains(man, name) {
			t.Errorf("fractty.1 is missing bookmark %q", name)
		}
	}

	for _, name := range palette.Names() {
		if !strings.Contains(man, name) {
			t.Errorf("fractty.1 is missing palette %q", name)
		}
	}
}

func TestIsBrokenPipe(t *testing.T) {
	if !isBrokenPipe(syscall.EPIPE) {
		t.Fatalf("expected syscall.EPIPE to be recognized as broken pipe")
	}
	if runtime.GOOS == "windows" {
		if !isBrokenPipe(syscall.Errno(109)) || !isBrokenPipe(syscall.Errno(232)) {
			t.Fatalf("expected Windows ERROR_BROKEN_PIPE (109) and ERROR_NO_DATA (232) to be recognized")
		}
	}
	if isBrokenPipe(os.ErrPermission) {
		t.Fatalf("unexpected broken pipe match for ErrPermission")
	}
}
