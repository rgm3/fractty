// SPDX-FileCopyrightText: 2022 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package termbg

import (
	"os"
	"time"

	"golang.org/x/term"
)

func query(timeout time.Duration) ([]byte, error) {
	// One handle drives termios (Fd() switches it to blocking mode); a second,
	// poller-backed handle does the I/O so read deadlines work and no goroutine
	// is left blocked on the tty after a timeout.
	ctl, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer ctl.Close()
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer tty.Close()
	if err := tty.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}

	fd := int(ctl.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer term.Restore(fd, old)

	if _, err := tty.WriteString(querySeq); err != nil {
		return nil, err
	}

	var reply []byte
	buf := make([]byte, 256)
	for !hasDA1Reply(reply) {
		n, err := tty.Read(buf)
		reply = append(reply, buf[:n]...)
		if err != nil {
			return reply, err
		}
	}
	return reply, nil
}
