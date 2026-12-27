//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // the terminal is read where the system keeps it; no platform library holds a tty read with a bound (arch.ports.24)
)

// filterTTY reads the terminal behind in, through dropReplies, into a pty, and returns the pty's slave to read the
// line from: a lone ESC and every byte that is not a whole reply reach it as typed. The terminal is not a line
// meanwhile (quietTTY), its signal keys kept; end stops the reading, puts the terminal's mode back and closes the
// pty. A terminal is gone when the system says it hung up, a read of it fails, or (where poll cannot say, as at
// /dev/tty on darwin) it is readable, reads nothing and refuses a write with EIO (tickReader): end then returns
// errTerminalGone. How fast reads of nothing come back says nothing. When no pty can be had, as with no PasswordPty, the input is as it was.
func filterTTY(in io.Reader, shown io.Writer, open func() (*os.File, *os.File, error)) (io.Reader, func() error) {
	slave, _, end, _ := filterPty(in, shown, open, nil, nil) //nolint:errcheck // no pty is no fault of a line that is no password
	return slave, end
}

// filterPty is filterTTY with what ends its reading of the terminal (stop, nil when no pty was made, and then why) while the
// line is still being read, and with what is called, when not nil: ended at an end of input typed on an empty line,
// and lost when the terminal is gone, before the pty's master is closed.
func filterPty(in io.Reader, shown io.Writer, open func() (*os.File, *os.File, error), ended, lost func()) (io.Reader, func(), func() error, error) {
	nothing := func() error { return nil }
	f, ok := in.(fder)
	if !ok {
		return in, nil, nothing, errors.New("the input is no file")
	}
	n := int(f.Fd())
	found, err := unix.IoctlGetTermios(n, ioctlGetTermios)
	if err != nil {
		return in, nil, nothing, fmt.Errorf("read the terminal's mode: %w", err)
	}
	probe, closeProbe := writeProbe(n)
	master, slave, err := openEnds(open)
	if err != nil {
		closeProbe()
		return in, nil, nothing, err
	}
	closePty := func() {
		_ = slave.Close()  //nolint:errcheck // it may be closed already
		_ = master.Close() //nolint:errcheck // it may be closed already
	}
	restore, ok := quietTTY(n)
	if !ok {
		closePty()
		closeProbe()
		return in, nil, nothing, errors.New("the terminal's echo could not be turned off")
	}
	editLike(int(slave.Fd()), found, ended != nil) // ended is a password's alone
	stop, over, echoed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	var gone atomic.Bool
	keys := dropReplies(tickReader{n, probe, stop, &gone})
	if ended != nil {
		keys = &endKey{r: keys, mode: found, end: ended}
	}
	go func() {
		defer close(over)
		_, _ = io.Copy(master, keys) //nolint:errcheck // it ends when the line is read, or the pty is gone
		if lost != nil && gone.Load() {
			lost()
		}
		once.Do(func() { close(stop) })
		<-echoed
		_ = master.Close() //nolint:errcheck // nothing to do about a failed close: if the terminal went, the reader of the slave has the end of input
	}()
	go func() { // the terminal's echo is off, so what the pty echoes is what is shown: a password's is off too
		defer close(echoed)
		_, _ = io.Copy(shown, pollReader{int(master.Fd()), stop}) //nolint:errcheck // it ends when stop is closed, or the pty is gone
	}()
	quit := func() { once.Do(func() { close(stop) }) }
	return slave, quit, func() error {
		quit()
		_ = slave.Close() //nolint:errcheck // a write to the pty that waits for room ends with it
		<-over
		<-echoed
		closePty()
		restore()
		closeProbe()
		if gone.Load() {
			return errTerminalGone
		}
		return nil
	}, nil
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
// as the terminal itself edits it. hide turns the pty's echo off, for a password: no key is shown before x/term has
// set its own mode, nor between two reads.
func editLike(fd int, found *unix.Termios, hide bool) {
	t, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return
	}
	t.Iflag = t.Iflag&^iutf8 | found.Iflag&iutf8
	for _, k := range []int{unix.VERASE, unix.VKILL, unix.VWERASE, unix.VEOF} {
		t.Cc[k] = found.Cc[k]
	}
	if hide {
		t.Lflag &^= unix.ECHO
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
// writing, which is why probe is another descriptor of the same terminal.
type tickReader struct {
	fd    int
	probe int // where the write of no bytes goes: fd's own terminal, opened for writing (writeProbe), or fd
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
	if writeRefused(t.fd, t.probe) {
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
func goneAt(fd, probe int) bool { return hungUp(fd) || writeRefused(fd, probe) }

// writeRefused is whether the write of no bytes to probe is refused with EIO. The input, fd, as its own probe was opened to
// wait, and Linux has any write wait behind a writer that a stopped terminal holds: it is written only where poll does
// not say the write would wait.
func writeRefused(fd, probe int) bool {
	if probe == fd {
		room := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}} //nolint:gosec // G115: a descriptor fits an int32
		if k, err := unix.Poll(room, 0); err == nil && k == 0 {
			return false
		}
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

// guardGone watches the terminal on fd while a reader that takes a read of nothing for no news (x/term's, which huh's
// accessible password uses) reads a password from it: when the terminal is gone, fd is made unreadable, so that read
// fails. Gone is what tickReader says: poll reports a hang-up, or the write of no bytes is refused with EIO, to
// fd's own terminal (writeProbe); no second read, which would take the password's keys. The returned function ends the
// watch, puts back fd and its mode if it was made unreadable, and is errTerminalGone if the terminal went.
func guardGone(fd int) func() error {
	stop, over := make(chan struct{}), make(chan struct{})
	probe, closeProbe := writeProbe(fd)
	saved, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0) // a second descriptor of the input, to put back by
	if err != nil {
		saved = -1
	}
	mode, _ := unix.IoctlGetTermios(fd, ioctlGetTermios) //nolint:errcheck // nil: no mode to put back
	var gone bool
	go func() { defer close(over); gone = watchGone(fd, probe, stop) }()
	return func() error {
		close(stop)
		<-over
		defer closeProbe()
		replaced := gone
		gone = gone || goneAt(fd, probe) // Linux fails the read of a gone pty at once, before a tick has seen the hang-up
		putBack(fd, saved, mode, replaced)
		if gone {
			return errTerminalGone
		}
		return nil
	}
}

// watchGone is whether the terminal went before stop was closed; fd is made unreadable when it did.
func watchGone(fd, probe int, stop <-chan struct{}) bool {
	tick := time.NewTicker(settleTick / 4)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return false
		case <-tick.C:
			if goneAt(fd, probe) {
				unreadable(fd)
				return true
			}
		}
	}
}

// putBack gives fd its terminal and mode back if it was made unreadable, and lets saved, its second descriptor, go.
// Not done: where no second descriptor could be taken (a program at its descriptor limit) fd stays as unreadable left
// it, no terminal. The one it was is gone, and nothing can be read from it.
func putBack(fd, saved int, mode *unix.Termios, replaced bool) {
	if saved < 0 {
		return
	}
	if replaced {
		redirect(saved, fd)
		if mode != nil {
			_ = unix.IoctlSetTermios(fd, ioctlSetTermios, mode) //nolint:errcheck // best effort: the reader's own restore went to the pipe
		}
	}
	_ = unix.Close(saved) //nolint:errcheck // nothing to do about a failed close
}

// unreadable makes fd one that cannot be read: a pipe's write end, over it, or where none can be made, closed. A read of
// it fails, where one of a terminal that went returns nothing and a reader that takes nothing for no news waits on.
// Closed, fd's number is free until putBack: a file opened meanwhile takes it, and putBack, where it holds a second
// descriptor, puts the terminal over that file.
func unreadable(fd int) {
	r, w, err := os.Pipe() // close-on-exec, so a program started meanwhile gets neither end
	if err != nil {
		_ = unix.Close(fd) //nolint:errcheck // a read of a closed one fails too
		return
	}
	redirect(int(w.Fd()), fd)
	_ = r.Close() //nolint:errcheck // nothing to do about a failed close
	_ = w.Close() //nolint:errcheck // nothing to do about a failed close
}

// writeProbe is the descriptor the write of no bytes goes to, and what closes it: the input's own terminal, opened by
// name (ttyPath) for writing only and without waiting, so the write is refused with EIO once the terminal is gone and
// never waits on a stopped one. /dev/tty may be another terminal, and a read-only one refuses with EBADF either way.
// Where the name cannot be had or opened (after su the node is another user's), the input is its own probe, told gone by
// poll's hang-up, a failed read, and the write where it would not wait (writeRefused).
func writeProbe(fd int) (int, func()) {
	p, err := unix.Open(ttyPath(fd), unix.O_WRONLY|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fd, func() {}
	}
	return p, func() { _ = unix.Close(p) } //nolint:errcheck // nothing to do about a failed close
}

// ttyPath is the name of the terminal on fd, from the node /dev and /dev/pts hold for it (sameNode), or "".
func ttyPath(fd int) string {
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFCHR {
		return ""
	}
	for _, dir := range []string{"/dev/pts", "/dev"} {
		names, _ := os.ReadDir(dir) //nolint:errcheck // a directory that cannot be read names nothing
		for _, e := range names {
			var c unix.Stat_t
			p := dir + "/" + e.Name()
			if unix.Lstat(p, &c) == nil && sameNode(&c, &st) {
				return p
			}
		}
	}
	return ""
}

// sameNode is whether c is a node of the device st was opened as, in the same file system: another devpts instance
// numbers its terminals from 0 too, so the device number alone can name another terminal.
func sameNode(c, st *unix.Stat_t) bool {
	return c.Mode&unix.S_IFMT == unix.S_IFCHR && c.Rdev == st.Rdev && c.Dev == st.Dev
}

// terminalGone is whether in is a terminal that hung up before now: Linux refuses its mode with EIO, so isTerminal says no.
func terminalGone(in any) bool {
	if f, ok := in.(fder); ok {
		_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios)
		return errors.Is(err, unix.EIO)
	}
	return false
}
