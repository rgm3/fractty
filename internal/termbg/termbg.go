// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

// Package termbg queries the terminal's default foreground and background
// colors using the xterm OSC 10 and OSC 11 control sequences, so edge shading
// can blend toward the user's actual background and UI themes can detect
// dark/light polarity at startup.
//
// The queries are followed by a Primary Device Attributes request (DA1).
// Nearly every terminal answers DA1, and replies arrive in order, so seeing
// the DA1 reply means the terminal has finished answering: detection returns
// promptly on terminals that ignore OSC 10/11 instead of waiting out the full
// timeout, and all replies are consumed before tcell takes over the input
// stream.
package termbg

import (
	"bytes"
	"strconv"
	"time"

	"github.com/rgm3/fractty/internal/palette"
)

// DefaultTimeout bounds how long Detect waits for the terminal to reply.
const DefaultTimeout = 300 * time.Millisecond

// maxReplyBytes caps how many bytes are buffered from the terminal before giving
// up, avoiding unbounded growth if keys are held down during startup.
const maxReplyBytes = 4096

// Colors holds the terminal default foreground and background colors returned
// by OSC 10 and OSC 11 queries.
type Colors struct {
	Fg    palette.RGB
	HasFg bool
	Bg    palette.RGB
	HasBg bool
}

// querySeq asks for the default foreground (OSC 10) and background (OSC 11)
// colors (ST-terminated), followed by DA1 as a reply sentinel.
const querySeq = "\x1b]10;?\x1b\\" + "\x1b]11;?\x1b\\" + "\x1b[c"

// Detect queries the controlling terminal for its background color. It must be
// called before the terminal UI library takes over the terminal. It returns
// false if the terminal is unavailable, does not support the query, or does
// not reply within timeout.
func Detect(timeout time.Duration) (palette.RGB, bool) {
	c, ok := DetectColors(timeout)
	if !ok || !c.HasBg {
		return palette.RGB{}, false
	}
	return c.Bg, true
}

// DetectColors queries the controlling terminal for its default foreground and
// background colors. It must be called before the terminal UI library takes
// over the terminal. It returns false if the terminal is unavailable or
// neither query returned a valid color.
func DetectColors(timeout time.Duration) (Colors, bool) {
	reply, err := query(timeout)
	if err != nil && len(reply) == 0 {
		return Colors{}, false
	}
	c := ParseColorsReply(reply)
	return c, c.HasFg || c.HasBg
}

// ParseColorsReply extracts the OSC 10 foreground and OSC 11 background colors
// from a terminal reply. Surrounding bytes, such as the DA1 reply, are ignored.
func ParseColorsReply(b []byte) Colors {
	var c Colors
	c.Fg, c.HasFg = parseOSCReply(b, []byte("\x1b]10;"))
	c.Bg, c.HasBg = parseOSCReply(b, []byte("\x1b]11;"))
	return c
}

// ParseReply extracts the color from an OSC 11 reply such as
// "\x1b]11;rgb:2828/2828/2828\x1b\\" (BEL or ST terminated, 1-4 hex digits per
// component, "rgb:" or "rgba:" prefix). Surrounding bytes, such as the DA1
// reply, are ignored.
func ParseReply(b []byte) (palette.RGB, bool) {
	return parseOSCReply(b, []byte("\x1b]11;"))
}

func parseOSCReply(b, prefix []byte) (palette.RGB, bool) {
	start := bytes.Index(b, prefix)
	if start < 0 {
		return palette.RGB{}, false
	}
	body := b[start+len(prefix):]
	end := -1
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '\a', 0x9c:
			end = i
		case '\x1b':
			if i+1 < len(body) && body[i+1] == '\\' {
				end = i
			} else {
				return palette.RGB{}, false
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return palette.RGB{}, false
	}
	body = body[:end]

	var spec []byte
	switch {
	case bytes.HasPrefix(body, []byte("rgba:")):
		spec = body[5:]
	case bytes.HasPrefix(body, []byte("rgb:")):
		spec = body[4:]
	default:
		return palette.RGB{}, false
	}
	parts := bytes.Split(spec, []byte("/"))
	if len(parts) < 3 {
		return palette.RGB{}, false
	}
	var comps [3]int32
	for i := range comps {
		c, ok := scaleHex(parts[i])
		if !ok {
			return palette.RGB{}, false
		}
		comps[i] = c
	}
	return palette.RGB{R: comps[0], G: comps[1], B: comps[2]}, true
}

// scaleHex converts a 1-4 digit hex component to 8 bits (e.g. "28" -> 0x28,
// "2828" -> 0x28, "f" -> 0xff).
func scaleHex(h []byte) (int32, bool) {
	if len(h) < 1 || len(h) > 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(string(h), 16, 16)
	if err != nil {
		return 0, false
	}
	maxV := uint64(1)<<(4*len(h)) - 1
	return int32((v*255 + maxV/2) / maxV), true
}

// hasDA1Reply reports whether b contains a complete DA1 reply (ESC [ ? ... c),
// which marks the end of the terminal's answers to querySeq.
func hasDA1Reply(b []byte) bool {
	for {
		i := bytes.Index(b, []byte("\x1b[?"))
		if i < 0 {
			return false
		}
		b = b[i+3:]
		j := 0
		for j < len(b) && (b[j] >= '0' && b[j] <= '9' || b[j] == ';') {
			j++
		}
		if j < len(b) && b[j] == 'c' {
			return true
		}
	}
}
