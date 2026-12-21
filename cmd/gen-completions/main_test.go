// SPDX-FileCopyrightText: 2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rgm3/fractty/internal/config"
	"github.com/rgm3/fractty/internal/palette"
)

func TestGeneratedCompletionsMatchCLI(t *testing.T) {
	outDir := t.TempDir()
	if err := writeCompletions(outDir); err != nil {
		t.Fatalf("writeCompletions: %v", err)
	}

	var usage bytes.Buffer
	_, _ = config.ParseFlags([]string{"--help"}, &usage)
	flagRe := regexp.MustCompile(`(?m)^\s+(--[a-z0-9-]+)(?:,\s+(-[a-z0-9]))?`)
	matches := flagRe.FindAllStringSubmatch(usage.String(), -1)
	if len(matches) == 0 {
		t.Fatalf("no flags extracted from --help output:\n%s", usage.String())
	}

	scripts := []struct {
		name      string
		file      string
		flagToken func(longFlag, shortFlag string) []string
	}{
		{
			name: "bash",
			file: "fractty.bash",
			flagToken: func(longFlag, shortFlag string) []string {
				out := []string{longFlag}
				if shortFlag != "" {
					out = append(out, shortFlag)
				}
				return out
			},
		},
		{
			name: "zsh",
			file: "_fractty",
			flagToken: func(longFlag, shortFlag string) []string {
				out := []string{longFlag}
				if shortFlag != "" {
					out = append(out, shortFlag)
				}
				return out
			},
		},
		{
			name: "fish",
			file: "fractty.fish",
			flagToken: func(longFlag, shortFlag string) []string {
				out := []string{"-l " + strings.TrimPrefix(longFlag, "--")}
				if shortFlag != "" {
					out = append(out, "-s "+strings.TrimPrefix(shortFlag, "-"))
				}
				return out
			},
		},
	}

	requiredValues := append(
		append([]string{}, config.BookmarkNames()...),
		palette.Names()...,
	)
	requiredValues = append(requiredValues,
		"auto", "mono", "16", "256", "truecolor",
		"none", "bayer",
		"half", "quad", "braille", "ascii", "ascii-fine",
	)

	for _, sc := range scripts {
		raw, err := os.ReadFile(filepath.Join(outDir, sc.file))
		if err != nil {
			t.Fatalf("read %s: %v", sc.file, err)
		}
		content := string(raw)

		if !strings.Contains(content, generatedHeader) {
			t.Errorf("%s is missing generated file header", sc.file)
		}
		if !strings.Contains(content, "fractty.exe") {
			t.Errorf("%s is missing fractty.exe registration", sc.file)
		}

		for _, m := range matches {
			for _, tok := range sc.flagToken(m[1], m[2]) {
				if !strings.Contains(content, tok) {
					t.Errorf("%s (%s) is missing flag token %q", sc.name, sc.file, tok)
				}
			}
		}

		for _, val := range requiredValues {
			if !strings.Contains(content, val) {
				t.Errorf("%s (%s) is missing completion value %q", sc.name, sc.file, val)
			}
		}

		if sc.name == "bash" && strings.Contains(content, "mapfile") {
			t.Errorf("%s (%s) uses mapfile, which is unavailable in macOS Bash 3.2", sc.name, sc.file)
		}
		if sc.name == "bash" && !strings.Contains(content, "compgen -f") {
			t.Errorf("%s (%s) is missing file completion for --output", sc.name, sc.file)
		}
		if sc.name == "zsh" && !strings.Contains(content, "_arguments -s -S : \\") {
			t.Errorf("%s (%s) is missing line continuation after _arguments", sc.name, sc.file)
		}
		if sc.name == "zsh" && !strings.Contains(content, ":path:_files") {
			t.Errorf("%s (%s) is missing _files completion for --output", sc.name, sc.file)
		}
		if sc.name == "fish" && !strings.Contains(content, "-l output -r -F") {
			t.Errorf("%s (%s) is missing -F file completion for --output", sc.name, sc.file)
		}
	}
}
