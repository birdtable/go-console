//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // lib-pseudoconsole (supply.intake.6) denies xpty to ui files; it is the module's pty, as uitest holds it, and go-pty is not in the module
	"golang.org/x/sys/unix"           //nolint:depguard // the terminal is read where the system keeps it; no platform library holds a tty read with a bound (arch.ports.24)
)

// errTerminalGone is what a question ends with when its terminal hung up.
var errTerminalGone = errors.New("the terminal is gone")

// filterTTY reads the terminal behind in, through dropReplies, into a pty, and returns the pty's slave to read the
// line from: a lone ESC and every byte that is not a whole reply reach it as typed. The terminal is not a line
// meanwhile (quietTTY), its signal keys kept; end stops the reading, puts the terminal's mode back and closes the
// pty. A terminal is gone only when the system says it hung up or a read of it fails: end then returns
// errTerminalGone. When no pty can be made the input is as it was.
func filterTTY(in io.Reader, shown io.Writer, now func() time.Time) (io.Reader, func() error) {
	nothing := func() error { return nil }
	f, ok := in.(fder)
	if !ok {
		return in, nothing
	}
	n := int(f.Fd())
	found, err := unix.IoctlGetTermios(n, ioctlGetTermios)
	if err != nil {
		return in, nothing
	}
	p, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		return in, nothing
	}
	restore, ok := quietTTY(n)
	if !ok {
		_ = p.Close() //nolint:errcheck // nothing to do about a failed close
		return in, nothing
	}
	editLike(int(p.Slave().Fd()), found)
	stop, over, echoed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	var gone atomic.Bool
	go func() {
		defer close(over)
		_, _ = io.Copy(p.Master(), dropReplies(tickReader{n, stop, &gone, now})) //nolint:errcheck // it ends when the line is read, or the pty is gone
		once.Do(func() { close(stop) })
		<-echoed
		_ = p.Master().Close() //nolint:errcheck // nothing to do about a failed close: if the terminal went, the reader of the slave has the end of input
	}()
	go func() { // the terminal's echo is off, so what the pty echoes is what is shown: a password's is off too
		defer close(echoed)
		_, _ = io.Copy(shown, pollReader{int(p.Master().Fd()), stop}) //nolint:errcheck // it ends when stop is closed, or the pty is gone
	}()
	return p.Slave(), func() error {
		once.Do(func() { close(stop) })
		_ = p.Slave().Close() //nolint:errcheck // a write to the pty that waits for room ends with it
		<-over
		<-echoed
		_ = p.Close() //nolint:errcheck // nothing to do about a failed close
		restore()
		if gone.Load() {
			return errTerminalGone
		}
		return nil
	}
}

// pollReader reads fd, waiting a little at a time, until stop is closed and nothing is left to read.
type pollReader struct {
	fd   int
	stop chan struct{}
}

func (r pollReader) Read(b []byte) (int, error) {
	for {
		fds := []unix.PollFd{{Fd: int32(r.fd), Events: unix.POLLIN}} //nolint:gosec // G115: a descriptor fits an int32
		switch k, err := unix.Poll(fds, 50); {
		case err != nil && !errors.Is(err, unix.EINTR):
			return 0, fmt.Errorf("poll the pty: %w", err)
		case k > 0:
			n, err := unix.Read(r.fd, b)
			if n > 0 {
				return n, nil
			}
			if err == nil || !errors.Is(err, unix.EINTR) {
				return 0, io.EOF
			}
		default:
			select {
			case <-r.stop:
				return 0, io.EOF
			default:
			}
		}
	}
}

// editLike gives the pty on fd the keys and the character set the terminal was found with, so a line is edited there
// as the terminal itself edits it.
func editLike(fd int, found *unix.Termios) {
	t, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return
	}
	t.Iflag = t.Iflag&^iutf8 | found.Iflag&iutf8
	for _, k := range []int{unix.VERASE, unix.VKILL, unix.VWERASE, unix.VEOF} {
		t.Cc[k] = found.Cc[k]
	}
	_ = unix.IoctlSetTermios(fd, ioctlSetTermios, t) //nolint:errcheck // the pty's own mode stands if it cannot be set
}

// tickReader reads the terminal on fd, a tick at a time, until stop is closed. A read of nothing is a tick, as ^C, ^Z
// and a flush of the input from outside give one too: the terminal is gone when the system reports a hang-up on it
// or a read fails, and gone says so.
type tickReader struct {
	fd   int
	stop chan struct{}
	gone *atomic.Bool
	now  func() time.Time // the settle's clock
}

func (t tickReader) Read(b []byte) (int, error) {
	instant := 0
	for {
		select {
		case <-t.stop:
			return 0, io.EOF
		default:
		}
		began := t.now()
		n, err := unix.Read(t.fd, b)
		switch {
		case n > 0:
			return n, nil
		case err != nil && !errors.Is(err, unix.EINTR):
			t.gone.Store(true)
			return 0, fmt.Errorf("read the terminal: %w", err)
		case err == nil && hungUp(t.fd):
			t.gone.Store(true)
			return 0, io.ErrUnexpectedEOF
		case err == nil && t.now().Sub(began) < instantRead:
			// A descriptor opened from /dev/tty polls NVAL on darwin, gone or not, so poll cannot say there: a terminal
			// that is gone returns nothing at once, again and again, where a ^C, a ^Z or a flush gives one early read.
			if instant++; instant >= instantReads {
				t.gone.Store(true)
				return 0, io.ErrUnexpectedEOF
			}
		default:
			instant = 0
		}
	}
}

const (
	instantRead  = time.Millisecond // a read of nothing that returns sooner than this was not waiting
	instantReads = 50               // that many in a row are a terminal that is gone
)

// hungUp is whether poll reports the terminal on fd hung up or in error. NVAL is not either: darwin gives it for every
// descriptor opened from /dev/tty, a live terminal included.
func hungUp(fd int) bool {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // G115: a descriptor fits an int32; darwin reports the hang-up only to a poll that asks to read
	k, err := unix.Poll(fds, 0)
	return err == nil && k > 0 && fds[0].Revents&(unix.POLLHUP|unix.POLLERR) != 0
}

// guardGone watches the terminal on fd while a password is read from it by a reader that takes a read of nothing for no
// news (x/term's, which huh's accessible password uses too): when poll reports a hang-up on it, fd is made unreadable, so
// that read fails. The returned function ends the watch, and is errTerminalGone if it came to that.
func guardGone(fd int) func() error {
	stop, over := make(chan struct{}), make(chan struct{})
	var gone bool
	go func() {
		defer close(over)
		tick := time.NewTicker(settleTick / 4)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if hungUp(fd) {
					gone = true
					unreadable(fd)
					return
				}
			}
		}
	}()
	return func() error {
		close(stop)
		<-over
		if gone {
			return errTerminalGone
		}
		return nil
	}
}
