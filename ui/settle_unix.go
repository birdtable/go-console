//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // the terminal mode is read and set where the system keeps it; no platform library holds a tty read with a bound (arch.ports.24)
)

// settleRead reads the terminal on fd, and drops what it reads, until done says the last of it is the answer
// looked for or bound has gone. The terminal is read as it is not a line: no canonical mode, no echo, and a read
// that gives up after a tenth of a second, so the bound is kept. Its mode is put back, and what was typed
// and not read is flushed.
func settleRead(fd uintptr, bound time.Duration, done func([]byte) bool) {
	n := int(fd)
	found, err := unix.IoctlGetTermios(n, ioctlGetTermios)
	if err != nil {
		return
	}
	t := *found
	t.Lflag &^= unix.ICANON | unix.ECHO
	t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 0, 1
	if unix.IoctlSetTermios(n, ioctlSetTermios, &t) != nil {
		return
	}
	defer func() {
		_ = unix.IoctlSetTermios(n, ioctlSetTermios, found) //nolint:errcheck // best effort, the question opens next
		flushInput(n)
	}()
	var got []byte
	defer func() { clear(got) }()
	chunk := make([]byte, 64)
	for end := time.Now().Add(bound); time.Now().Before(end); {
		k, err := unix.Read(n, chunk)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return
		}
		if k > 0 {
			got = append(got, chunk[:k]...)
			if done(got) {
				return
			}
		}
	}
}
