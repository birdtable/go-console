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
// pty. A terminal is gone when the system says it hung up, a read of it fails, or (where poll cannot say, as at
// /dev/tty on darwin) it is readable, reads nothing and refuses a write with EIO (tickReader): end then returns
// errTerminalGone. How fast reads of nothing come back says nothing. When no pty can be made the input is as it was.
func filterTTY(in io.Reader, shown io.Writer) (io.Reader, func() error) {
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
	probe, closeProbe := writeProbe(n)
	p, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		closeProbe()
		return in, nothing
	}
	restore, ok := quietTTY(n)
	if !ok {
		_ = p.Close() //nolint:errcheck // nothing to do about a failed close
		closeProbe()
		return in, nothing
	}
	editLike(int(p.Slave().Fd()), found)
	stop, over, echoed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	var gone atomic.Bool
	go func() {
		defer close(over)
		_, _ = io.Copy(p.Master(), dropReplies(tickReader{n, probe, stop, &gone})) //nolint:errcheck // it ends when the line is read, or the pty is gone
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
		closeProbe()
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

// tickReader reads the terminal on fd, a tick at a time, until stop is closed. A read of nothing is a tick, and not an
// end: ^C, ^Z, a flush of the input from outside and a mode of min 0 time 0 give one too, at any pace. Where poll cannot
// say (darwin gives NVAL for a descriptor opened from /dev/tty, live or not) the terminal is told gone from live after a
// read of nothing by select (where select can hold the descriptor), then a second read, then a write of no bytes at
// probe: the terminal is gone when the system reports a hang-up, a read fails, or the write is refused with EIO (and
// where select holds the descriptor, it was ready to read and gave nothing again). A key that comes between the first
// read and the select is taken by the second. EBADF from the write says nothing: it is a descriptor not open for
// writing, which is why probe may be another descriptor of the same terminal.
type tickReader struct {
	fd    int
	probe int // where the write of no bytes goes: fd, or a descriptor opened write-only from /dev/tty
	stop  chan struct{}
	gone  *atomic.Bool
}

// pace is how long a read of nothing waits before the next read, on every path that ends with no verdict: a program at a
// live terminal in a mode that returns at once does not spin, and a gone terminal, told by the write, is not waited on.
const pace = 10 * time.Millisecond

func (t tickReader) Read(b []byte) (int, error) {
	for {
		select {
		case <-t.stop:
			return 0, io.EOF
		default:
		}
		n, err := unix.Read(t.fd, b)
		if n == 0 && err == nil {
			n, err = t.afterNothing(b)
		}
		switch {
		case n > 0:
			return n, nil
		case errors.Is(err, io.ErrUnexpectedEOF):
			t.gone.Store(true)
			return 0, err
		case err != nil && !errors.Is(err, unix.EINTR):
			t.gone.Store(true)
			return 0, fmt.Errorf("read the terminal: %w", err)
		}
	}
}

// afterNothing is what to make of a read of nothing: a key that came since (n), the end (io.ErrUnexpectedEOF), a failed
// second read, or nothing yet, after the tick.
func (t tickReader) afterNothing(b []byte) (int, error) {
	if hungUp(t.fd) {
		return 0, io.ErrUnexpectedEOF
	}
	if t.fd < unix.FD_SETSIZE { // select cannot hold a descriptor at or over it
		var set unix.FdSet
		set.Set(t.fd)
		wait := unix.NsecToTimeval(int64(pace))
		if k, err := unix.Select(t.fd+1, &set, nil, nil, &wait); err != nil || k == 0 {
			return 0, nil // not readable: the terminal is there, and the select was the tick
		}
		if n, err := unix.Read(t.fd, b); n > 0 || (err != nil && !errors.Is(err, unix.EINTR)) {
			return n, err //nolint:wrapcheck // Read wraps it: a key came, or the read failed
		}
	}
	if _, err := unix.Write(t.probe, nil); errors.Is(err, unix.EIO) {
		return 0, io.ErrUnexpectedEOF
	}
	select { // no verdict: wait the tick, so no path spins
	case <-t.stop:
	case <-time.After(pace):
	}
	return 0, nil
}

// goneAt is whether the terminal on fd is gone as far as a watch that cannot read can tell: poll reports a hang-up, or the
// write of no bytes to probe is refused with EIO.
func goneAt(fd, probe int) bool {
	if hungUp(fd) {
		return true
	}
	_, err := unix.Write(probe, nil)
	return errors.Is(err, unix.EIO)
}

// hungUp is whether poll reports the terminal on fd hung up or in error. NVAL is not either: darwin gives it for every
// descriptor opened from /dev/tty, a live terminal included.
func hungUp(fd int) bool {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // G115: a descriptor fits an int32; darwin reports the hang-up only to a poll that asks to read
	k, err := unix.Poll(fds, 0)
	return err == nil && k > 0 && fds[0].Revents&(unix.POLLHUP|unix.POLLERR) != 0
}

// guardGone watches the terminal on fd while a password is read from it by a reader that takes a read of nothing for no
// news (x/term's, which huh's accessible password uses too): when the terminal is gone, fd is made unreadable, so that
// read fails. Gone is what tickReader says: poll reports a hang-up, or the write of no bytes is refused with EIO, to fd
// or, where fd is read only, to a descriptor opened write-only from /dev/tty (writeProbe; where that cannot be opened,
// fd is its own probe and the hang-up is all there is). No select and no second read: the reader of the password is
// reading fd, and a read here would take its keys; the write alone tells a gone terminal from a live one, at a
// descriptor at or over FD_SETSIZE too. The returned function ends the watch, and is errTerminalGone if it came to that.
func guardGone(fd int) func() error {
	stop, over := make(chan struct{}), make(chan struct{})
	probe, closeProbe := writeProbe(fd)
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
				if goneAt(fd, probe) {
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
		defer closeProbe()
		if !gone && goneAt(fd, probe) { // Linux fails the read of a gone pty at once, before a tick has seen the hang-up
			gone = true
		}
		if gone {
			return errTerminalGone
		}
		return nil
	}
}

// writeProbe is the descriptor the write of no bytes goes to, and what closes it. A terminal opened for reading only
// (</dev/tty) refuses that write with EBADF whether it is there or gone, so a second descriptor is opened from /dev/tty,
// write-only, once; it answers ok while the terminal is there and EIO once it is gone. A descriptor that can be written
// is its own probe. Where /dev/tty cannot be opened (a program with no controlling terminal) the input is its own probe:
// its EBADF says nothing, and the terminal is told gone by the hang-up poll reports and a read that fails, as at any
// terminal that is not /dev/tty.
func writeProbe(fd int) (int, func()) {
	if _, err := unix.Write(fd, nil); !errors.Is(err, unix.EBADF) {
		return fd, func() {}
	}
	p, err := unix.Open("/dev/tty", unix.O_WRONLY|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fd, func() {}
	}
	return p, func() { _ = unix.Close(p) } //nolint:errcheck // nothing to do about a failed close
}
