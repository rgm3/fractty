// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package termbg

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func query(timeout time.Duration) ([]byte, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer tty.Close()

	fd := int(tty.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer term.Restore(fd, old)

	if _, err := unix.Write(fd, []byte(querySeq)); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	var reply []byte
	buf := make([]byte, 256)
	pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}

	for !hasDA1Reply(reply) {
		rem := time.Until(deadline)
		if rem <= 0 {
			return reply, os.ErrDeadlineExceeded
		}
		ms := max(int(rem.Milliseconds()), 1)
		n, err := unix.Poll(pfd, ms)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return reply, err
		}
		if n == 0 {
			return reply, os.ErrDeadlineExceeded
		}
		nr, err := unix.Read(fd, buf)
		if nr > 0 {
			reply = append(reply, buf[:nr]...)
		}
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return reply, err
		}
	}
	return reply, nil
}
