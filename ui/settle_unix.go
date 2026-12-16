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
// mode is put back, and what was typed and not read is flushed. It is whether the terminal answered: false when
// the wait ended with no answer, which may still come.
func settleRead(fd uintptr, ask func(), done func([]byte) settleVerdict, now func() time.Time) bool {
	n := int(fd)
	restore, ok := quietTTY(n)
	if !ok {
		return true
	}
	defer restore()
	flushInput(n) // what is in the input before the query is written cannot be its answer
	ask()         // with the echo and the line already off, so an answer that comes at once is not shown
	return settleLoop(func(b []byte) (int, error) { return unix.Read(n, b) }, done, now)
}

// quietTTY sets the terminal on n to be read as it is not a line: no canonical mode, no echo, and a read that gives
// up after a tick, the signal keys left on. restore puts its mode back and flushes what was typed and not read.
func quietTTY(n int) (restore func(), ok bool) {
	found, err := unix.IoctlGetTermios(n, ioctlGetTermios)
	if err != nil {
		return nil, false
	}
	t := *found
	t.Lflag &^= unix.ICANON | unix.ECHO
	t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 0, uint8(settleTick/(100*time.Millisecond))
	if unix.IoctlSetTermios(n, ioctlSetTermios, &t) != nil {
		return nil, false
	}
	return func() {
		_ = unix.IoctlSetTermios(n, ioctlSetTermios, found) //nolint:errcheck // best effort, the question opens next
		flushInput(n)
	}, true
}

// settleLoop reads with read until done says the last of it is the answer, settleReads reads in a row find nothing, or
// settleBound has gone from the call, keys coming or not: now is the settle's own clock (settleClock), which a caller cannot set. A read that fails with no byte,
// EINTR included, gives -1, and is no input. It is whether done ended it, and not the bound or a failed read.
func settleLoop(read func([]byte) (int, error), done func([]byte) settleVerdict, now func() time.Time) bool {
	var got []byte
	defer func() { clear(got) }()
	chunk := make([]byte, 64)
	var g settleGrace
	end := now().Add(settleBound)
	for idle := 0; idle < settleReads && now().Before(end); {
		k, err := read(chunk)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return false
		}
		if k <= 0 {
			idle++
		} else {
			idle = 0
			got = append(got, chunk[:k]...)
		}
		if g.turn(done(got), got, now()) {
			return true
		}
	}
	return false
}
