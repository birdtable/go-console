//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // lib-pseudoconsole (supply.intake.6) denies xpty to ui files; it is the module's pty, as uitest holds it, and go-pty is not in the module
	"golang.org/x/sys/unix"           //nolint:depguard // the terminal is read where the system keeps it; no platform library holds a tty read with a bound (arch.ports.24)
)

// filterTTY reads the terminal behind in, through dropReplies, into a pty, and returns the pty's slave to read the
// line from: a lone ESC and every byte that is not a whole reply reach it as typed. The terminal is not a line
// meanwhile (quietTTY), its signal keys kept; end stops the reading, puts the terminal's mode back and closes the
// pty. When no pty can be made the input is as it was.
func filterTTY(in io.Reader, shown io.Writer, now func() time.Time) (io.Reader, func()) {
	f, ok := in.(fder)
	if !ok {
		return in, func() {}
	}
	n := int(f.Fd())
	found, err := unix.IoctlGetTermios(n, ioctlGetTermios)
	if err != nil {
		return in, func() {}
	}
	p, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		return in, func() {}
	}
	restore, ok := quietTTY(n)
	if !ok {
		_ = p.Close() //nolint:errcheck // nothing to do about a failed close
		return in, func() {}
	}
	editLike(int(p.Slave().Fd()), found)
	stop, over, echoed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	go func() {
		defer close(over)
		_, _ = io.Copy(p.Master(), dropReplies(tickReader{n, stop, now})) //nolint:errcheck // it ends when the line is read, or the pty is gone
		once.Do(func() { close(stop) })
		<-echoed
		_ = p.Master().Close() //nolint:errcheck // nothing to do about a failed close: if the terminal went, the reader of the slave has the end of input
	}()
	go func() { // the terminal's echo is off, so what the pty echoes is what is shown: a password's is off too
		defer close(echoed)
		_, _ = io.Copy(shown, pollReader{int(p.Master().Fd()), stop}) //nolint:errcheck // it ends when stop is closed, or the pty is gone
	}()
	return p.Slave(), func() {
		once.Do(func() { close(stop) })
		_ = p.Slave().Close() //nolint:errcheck // a write to the pty that waits for room ends with it
		<-over
		<-echoed
		_ = p.Close() //nolint:errcheck // nothing to do about a failed close
		restore()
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

// tickReader reads the terminal on fd, a tick at a time, until stop is closed.
type tickReader struct {
	fd   int
	stop chan struct{}
	now  func() time.Time // the settle's own clock
}

func (t tickReader) Read(b []byte) (int, error) {
	for {
		select {
		case <-t.stop:
			return 0, io.EOF
		default:
		}
		start := t.now()
		n, err := unix.Read(t.fd, b)
		switch {
		case n > 0 || (err != nil && !errors.Is(err, unix.EINTR)):
			return max(n, 0), err
		case n == 0 && err == nil && t.now().Sub(start) < settleTick/4:
			return 0, io.ErrUnexpectedEOF // a wait of a tick that came back at once: the terminal is gone
		}
	}
}
