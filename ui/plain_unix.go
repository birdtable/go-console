//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"context"
	"errors"
	"io"
	"os"
	"sync/atomic"

	"golang.org/x/sys/unix" //nolint:depguard // the terminal is read where the system keeps it, as in linein_unix.go (arch.ports.24)
)

// waitReadable waits until a read of fd will not block, or ctx ends (ready false). Where select cannot hold a
// descriptor, or there is none for the wake, the read is one that cannot be ended.
func waitReadable(ctx context.Context, fd uintptr) (ready, endable bool) {
	r, w, err := os.Pipe()
	if err != nil {
		return true, false
	}
	defer func() { _, _ = r.Close(), w.Close() }() //nolint:errcheck // nothing to do about a failed close
	in, wake := int(fd), int(r.Fd())
	if in >= unix.FD_SETSIZE || wake >= unix.FD_SETSIZE {
		return true, false
	}
	unhook := context.AfterFunc(ctx, func() { _, _ = w.Write([]byte{0}) }) //nolint:errcheck // a closed pipe: the wait is over
	defer unhook()
	for {
		var set unix.FdSet
		set.Set(in)
		set.Set(wake)
		_, err := unix.Select(max(in, wake)+1, &set, nil, nil, nil)
		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			return true, false
		default:
			return !set.IsSet(wake), true
		}
	}
}

// passwordPty is filterTTY for a password: fd is the pty's to read, stop ends the reading of the terminal, so that
// the read of fd ends, and eof is set when the end-of-input key came on an empty line.
func passwordPty(in io.Reader, shown io.Writer, eof *atomic.Bool) (fd uintptr, stop func(), end func() error, ok bool) {
	slave, stop, end := filterPty(in, shown, eof)
	f, is := slave.(fder)
	if stop == nil || !is {
		return 0, nil, nil, false
	}
	return f.Fd(), stop, end, true
}

// endKey reads a terminal's keys and notes an end of input: its key on an empty line, or twice after text.
type endKey struct {
	r     io.Reader
	mode  *unix.Termios
	typed int
	ended bool // the key before was the end of input's
	eof   *atomic.Bool
}

func (e *endKey) Read(b []byte) (int, error) {
	n, err := e.r.Read(b)
	for _, c := range b[:n] {
		switch c {
		case e.mode.Cc[unix.VEOF]:
			if e.typed == 0 || e.ended {
				e.eof.Store(true)
			}
		case '\r', '\n', e.mode.Cc[unix.VKILL]:
			e.typed = 0
		case e.mode.Cc[unix.VERASE]:
			e.typed = max(e.typed-1, 0)
		default:
			e.typed++
		}
		e.ended = c == e.mode.Cc[unix.VEOF]
	}
	return n, err //nolint:wrapcheck // as the source gave it
}
