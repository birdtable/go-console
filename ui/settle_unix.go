//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // the terminal mode is read and set where the system keeps it; no platform library holds a tty read with a bound (arch.ports.24)
)

// settleReads is how many reads in a row that find none end the wait.
const settleReads = int(settleBound / settleTick)

// settleRead reads the terminal on fd, and drops what it reads, until done says the last of it is the answer
// looked for or settleBound has gone with nothing to read. The terminal is read as it is not a line: no canonical
// mode, no echo, and a read that gives up after a tenth of a second, so the wait is a tick. Its
// mode is put back, and what was typed and not read is flushed.
func settleRead(fd uintptr, ask func(), done func([]byte) settleVerdict, now func() time.Time) {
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
	settleLoop(func(b []byte) (int, error) { return unix.Read(n, b) }, done, now)
}

// settleLoop reads with read until done says the last of it is the answer, settleReads reads in a row find nothing, or
// settleBound has gone from the call, keys coming or not: now is the settle's own clock (settleClock), which a caller cannot set. A read that fails with no byte,
// EINTR included, gives -1, and is no input.
func settleLoop(read func([]byte) (int, error), done func([]byte) settleVerdict, now func() time.Time) {
	var got []byte
	defer func() { clear(got) }()
	chunk := make([]byte, 64)
	var g settleGrace
	end := now().Add(settleBound)
	// The bound is judged after a read, not before it: a process that stood still past it (a slow runner) has the
	// terminal's answer waiting in the input, and leaving without a read would leave it for the question to take.
	for idle := 0; idle < settleReads; {
		k, err := read(chunk)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return
		}
		if k <= 0 {
			idle++
		} else {
			idle = 0
			got = append(got, chunk[:k]...)
		}
		at := now()
		if g.turn(done(got), got, at) || !at.Before(end) {
			return
		}
	}
}
