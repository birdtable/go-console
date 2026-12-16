//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // the terminal mode is read and set where the system keeps it; no platform library holds a tty read with a bound (arch.ports.24)
)

// settleTick is how long one read waits for input, and settleReads how many in a row that find none end the wait.
const (
	settleTick  = 100 * time.Millisecond
	settleReads = int(settleBound / settleTick)
)

// settleRead reads the terminal on fd, and drops what it reads, until done says the last of it is the answer
// looked for or settleBound has gone with nothing to read. The terminal is read as it is not a line: no canonical
// mode, no echo, and a read that gives up after a tenth of a second, so the wait is kept without the clock. Its
// mode is put back, and what was typed and not read is flushed.
func settleRead(fd uintptr, ask func(), done func([]byte) settleVerdict) {
	n := int(fd)
	found, err := unix.IoctlGetTermios(n, ioctlGetTermios)
	if err != nil {
		return
	}
	t := *found
	t.Lflag &^= unix.ICANON | unix.ECHO
	t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 0, uint8(settleTick/(100*time.Millisecond))
	if unix.IoctlSetTermios(n, ioctlSetTermios, &t) != nil {
		return
	}
	defer func() {
		_ = unix.IoctlSetTermios(n, ioctlSetTermios, found) //nolint:errcheck // best effort, the question opens next
		flushInput(n)
	}()
	flushInput(n) // what is in the input before the query is written cannot be its answer
	ask()         // with the echo and the line already off, so an answer that comes at once is not shown
	settleLoop(func(b []byte) (int, error) { return unix.Read(n, b) }, done)
}

// settleLoop reads with read until done says the last of it is the answer or settleReads reads in a row find nothing.
// A read that fails with no byte, EINTR included, gives -1, and is no input.
func settleLoop(read func([]byte) (int, error), done func([]byte) settleVerdict) {
	var got []byte
	defer func() { clear(got) }()
	chunk := make([]byte, 64)
	var soon time.Time // when a DA1 answer with no marked one before it was first read
	for idle := 0; idle < settleReads; {
		if !soon.IsZero() && time.Since(soon) >= settleGrace {
			return // keys typed meanwhile do not hold it: the grace is a time, not a quiet
		}
		k, err := read(chunk)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return
		}
		if k <= 0 {
			idle++
			continue
		}
		idle = 0
		got = append(got, chunk[:k]...)
		switch done(got) {
		case settleEnd:
			return
		case settleSoon:
			if soon.IsZero() {
				soon = time.Now() // a DA1 answer that may be someone else's: wait a moment for the marked one
			}
		}
	}
}
