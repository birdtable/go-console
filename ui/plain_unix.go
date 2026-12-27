//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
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

// leavesPasswordRead is whether a password read that cannot be ended is left behind.
const leavesPasswordRead = true

// passwordPty is filterTTY for a password: fd is the pty's to read, stop makes the read of fd fail, and eof is set,
// and the read fails, when the end-of-input key came on an empty line. A terminal that is gone fails the read too.
//
// The reader of fd (x/term's) takes a read of nothing for no news, and a read of nothing is all a pty's slave gives
// at its end of input and once its master is closed. So stop puts a pipe's write end over fd, which cannot be read,
// and closes the pty. On darwin that dup2 waits for a read in flight, which the close ends: it runs beside the
// read, and end waits for it before fd is closed.
func passwordPty(in io.Reader, shown io.Writer, open func() (*os.File, *os.File, error), eof *atomic.Bool) (fd uintptr, stop func(), end func() error, _ error) {
	r, w, err := os.Pipe() // made first: at a program's descriptor limit there is none to make later
	if err != nil {
		return 0, nil, nil, noPasswordPty(err)
	}
	_ = r.Close() //nolint:errcheck // only the write end is used
	var fail func()
	made := make(chan struct{})
	lost := func() {
		<-made
		fail()
	}
	slave, quit, closePty, err := filterPty(in, shown, open, func() {
		eof.Store(true)
		lost()
	}, lost)
	f, is := slave.(fder)
	if err != nil || !is {
		_ = w.Close() //nolint:errcheck // nothing to do about a failed close
		return 0, nil, nil, noPasswordPty(err)
	}
	n := int(f.Fd())
	var once sync.Once
	failed := make(chan struct{})
	fail = func() {
		once.Do(func() {
			go func() {
				defer close(failed)
				redirect(int(w.Fd()), n)
			}()
		})
		quit()
	}
	close(made)
	return uintptr(n), fail, func() error {
		once.Do(func() { close(failed) }) // nothing failed it: no dup2 to wait for, and none from here on
		quit()
		<-failed
		_ = w.Close() //nolint:errcheck // nothing to do about a failed close
		return closePty()
	}, nil
}

// endKey reads a terminal's keys and notes an end of input: its key on an empty line, or twice running after text.
// One that comes behind a line in the same read is not noted: it does not undo the answer. One in a read of its own,
// sent before the line has been taken, may still decline.
//
// The count of what is on the line knows no word erase, no erase of a character of several bytes and no
// literal-next. Too high, the person presses the key once more; too low, a line is declined, never answered.
type endKey struct {
	r     io.Reader
	mode  *unix.Termios
	typed int
	ended bool // the key before was the end of input's
	end   func()
}

func (e *endKey) Read(b []byte) (int, error) {
	n, err := e.r.Read(b)
	behindLine := false
	for _, c := range b[:n] {
		switch c {
		case e.mode.Cc[unix.VEOF]:
			if !behindLine && (e.typed == 0 || e.ended) {
				e.end()
			}
		case '\r', '\n':
			e.typed, behindLine = 0, true
		case e.mode.Cc[unix.VKILL]:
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

var errNoOpener = errors.New("the program gave none (ui.PasswordPty(pty.Open), package go-console/pty)")

func noPasswordPty(why error) error { return fmt.Errorf("%w: %w", ErrNoPasswordPty, why) }

// openEnds is the two ends open gives. A pair it did not finish is an error, and what it did open is closed.
func openEnds(open func() (*os.File, *os.File, error)) (master, slave *os.File, err error) {
	if open == nil {
		return nil, nil, errNoOpener
	}
	master, slave, err = open()
	if err == nil && (master == nil || slave == nil) {
		err = errors.New("the opener gave no pty")
	}
	if err == nil && !isTerminal(slave) {
		err = errors.New("the opener gave no terminal") // x/term would fail on it, and huh drops that error
	}
	if err == nil {
		return master, slave, nil
	}
	for _, f := range []*os.File{master, slave} {
		if f != nil {
			_ = f.Close() //nolint:errcheck // nothing to do about a failed close
		}
	}
	return nil, nil, err
}
