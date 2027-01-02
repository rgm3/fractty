// SPDX-FileCopyrightText: 2022-2026 Roland G. McIntosh
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package termbg

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procReadConsoleInputW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

const keyEvent = 0x0001

// inputRecord mirrors INPUT_RECORD with the KEY_EVENT_RECORD union member.
type inputRecord struct {
	eventType       uint16
	_               uint16
	keyDown         int32
	repeatCount     uint16
	virtualKeyCode  uint16
	virtualScanCode uint16
	unicodeChar     uint16
	controlKeyState uint32
}

func readConsoleInput(h windows.Handle, recs []inputRecord) (int, error) {
	var n uint32
	r, _, err := procReadConsoleInputW.Call(uintptr(h), uintptr(unsafe.Pointer(&recs[0])), uintptr(len(recs)), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return 0, err
	}
	return int(n), nil
}

func openConsole(name string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
}

func query(timeout time.Duration) ([]byte, error) {
	in, err := openConsole("CONIN$")
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(in) }()
	out, err := openConsole("CONOUT$")
	if err != nil {
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(out) }()

	var inMode, outMode uint32
	if err := windows.GetConsoleMode(in, &inMode); err != nil {
		return nil, err
	}
	if err := windows.GetConsoleMode(out, &outMode); err != nil {
		return nil, err
	}
	// Raw VT input (no line buffering or echo) so the reply arrives as key events
	// and is not printed; VT output so the query is interpreted, not displayed.
	if err := windows.SetConsoleMode(in, windows.ENABLE_VIRTUAL_TERMINAL_INPUT); err != nil {
		return nil, err
	}
	defer func() { _ = windows.SetConsoleMode(in, inMode) }()
	if err := windows.SetConsoleMode(out, outMode|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING); err != nil {
		return nil, err
	}
	defer func() { _ = windows.SetConsoleMode(out, outMode) }()

	var written uint32
	if err := windows.WriteFile(out, []byte(querySeq), &written, nil); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	var reply []byte
	recs := make([]inputRecord, 64)
	for !hasDA1Reply(reply) && len(reply) < maxReplyBytes {
		rem := time.Until(deadline)
		if rem <= 0 {
			return reply, windows.WAIT_TIMEOUT
		}
		ev, err := windows.WaitForSingleObject(in, uint32(rem.Milliseconds())+1)
		if err != nil {
			return reply, err
		}
		if ev != windows.WAIT_OBJECT_0 {
			return reply, windows.WAIT_TIMEOUT
		}
		n, err := readConsoleInput(in, recs)
		if err != nil {
			return reply, err
		}
		for _, r := range recs[:n] {
			if len(reply) >= maxReplyBytes {
				break
			}
			if r.eventType == keyEvent && r.keyDown != 0 && r.unicodeChar != 0 && r.unicodeChar < 0x80 {
				for range max(r.repeatCount, 1) {
					if len(reply) >= maxReplyBytes {
						break
					}
					reply = append(reply, byte(r.unicodeChar))
				}
			}
		}
	}
	return reply, nil
}
