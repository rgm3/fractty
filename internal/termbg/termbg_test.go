// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

package termbg

import (
	"testing"

	"github.com/rgm3/fractty/internal/palette"
)

func TestParseReply(t *testing.T) {
	cases := []struct {
		in   string
		want palette.RGB
		ok   bool
	}{
		{"\x1b]11;rgb:2828/2828/2828\x1b\\\x1b[?62;22c", palette.RGB{R: 0x28, G: 0x28, B: 0x28}, true},
		{"\x1b]11;rgb:1e1e/1e1e/2e2e\a", palette.RGB{R: 0x1e, G: 0x1e, B: 0x2e}, true},
		{"\x1b]11;rgb:ff/80/00\x1b\\", palette.RGB{R: 0xff, G: 0x80, B: 0x00}, true},
		{"\x1b]11;rgb:f/0/8\a", palette.RGB{R: 0xff, G: 0x00, B: 0x88}, true},
		{"\x1b]11;rgba:0000/0000/0000/ffff\x1b\\", palette.RGB{}, true},
		{"junk\x1b]11;rgb:3030/3030/3030\x1b\\", palette.RGB{R: 0x30, G: 0x30, B: 0x30}, true},
		{"\x1b]11;rgb:3030/3030/3030\x9c", palette.RGB{R: 0x30, G: 0x30, B: 0x30}, true}, // 8-bit C1 ST
		{"\x1b[?1;2c", palette.RGB{}, false},                                             // DA1 only: OSC 11 unsupported
		{"\x1b]11;rgb:2828/2828/2", palette.RGB{}, false},                                // truncated before terminator
		{"\x1b]11;rgb:2828/2828/2828\x1b", palette.RGB{}, false},                         // truncated ESC without backslash
		{"\x1b]11;rgb:zz/00/00\a", palette.RGB{}, false},                                 // bad hex
		{"\x1b]11;#282828\a", palette.RGB{}, false},                                      // unsupported format
		{"", palette.RGB{}, false},
	}
	for _, c := range cases {
		got, ok := ParseReply([]byte(c.in))
		if ok != c.ok || got != c.want {
			t.Fatalf("ParseReply(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParseColorsReply(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want Colors
	}{
		{
			name: "solarized light fg and bg",
			in:   "\x1b]10;rgb:6565/7b7b/8383\x1b\\\x1b]11;rgb:fdfd/f6f6/e3e3\x1b\\\x1b[?62;22c",
			want: Colors{
				Fg:    palette.RGB{R: 0x65, G: 0x7b, B: 0x83},
				HasFg: true,
				Bg:    palette.RGB{R: 0xfd, G: 0xf6, B: 0xe3},
				HasBg: true,
			},
		},
		{
			name: "bg only",
			in:   "\x1b]11;rgb:2828/2828/2828\a\x1b[?1;2c",
			want: Colors{
				Bg:    palette.RGB{R: 0x28, G: 0x28, B: 0x28},
				HasBg: true,
			},
		},
		{
			name: "fg only",
			in:   "\x1b]10;rgb:ee/ee/ee\x1b\\\x1b[?1;2c",
			want: Colors{
				Fg:    palette.RGB{R: 0xee, G: 0xee, B: 0xee},
				HasFg: true,
			},
		},
		{
			name: "neither",
			in:   "\x1b[?1;2c",
			want: Colors{},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ParseColorsReply([]byte(c.in)); got != c.want {
				t.Fatalf("ParseColorsReply(%q) = %+v; want %+v", c.in, got, c.want)
			}
		})
	}
}

func TestHasDA1Reply(t *testing.T) {
	for in, want := range map[string]bool{
		"\x1b[?62;22c":                       true,
		"\x1b]11;rgb:28/28/28\a\x1b[?1;2c":   true,
		"\x1b[?1;2":                          false, // incomplete
		"\x1b]11;rgb:2828/2828/2828\x1b\\":   false,
		"\x1b[?6n\x1b[?64;1;2;6;9;15;18;22c": true,
	} {
		if got := hasDA1Reply([]byte(in)); got != want {
			t.Fatalf("hasDA1Reply(%q) = %v, want %v", in, got, want)
		}
	}
}
