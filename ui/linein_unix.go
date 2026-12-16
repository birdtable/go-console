//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"io"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // lib-pseudoconsole (supply.intake.6) denies xpty to ui files; it is the module's pty, as uitest holds it, and go-pty is not in the module
	"golang.org/x/sys/unix"           //nolint:depguard // the terminal is read where the system keeps it; no platform library holds a tty read with a bound (arch.ports.24)
)

// filterTTY reads the terminal behind in, through dropReplies, into a pty, and returns the pty's slave to read the
// line from: a lone ESC and every byte that is not a whole reply reach it as typed. The terminal is not a line
// meanwhile (quietTTY), its signal keys kept; end stops the reading, puts the terminal's mode back and closes the
// pty. When no pty can be made the input is as it was.
func filterTTY(in io.Reader, shown io.Writer) (io.Reader, func()) {
	f, ok := in.(fder)
	if !ok {
		return in, func() {}
	}
	n := int(f.Fd())
	p, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		return in, func() {}
	}
	restore, ok := quietTTY(n)
	if !ok {
		_ = p.Close() //nolint:errcheck // nothing to do about a failed close
		return in, func() {}
	}
	stop, over, echoed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		_, _ = io.Copy(p.Master(), dropReplies(tickReader{n, stop})) //nolint:errcheck // it ends when the line is read, or the pty is gone
	}()
	go func() { // the terminal's echo is off, so what the pty echoes is what is shown: a password's is off too
		defer close(echoed)
		_, _ = io.Copy(shown, p.Master()) //nolint:errcheck // it ends when the pty is closed
	}()
	return p.Slave(), func() {
		close(stop)
		_ = p.Close() //nolint:errcheck // nothing to do about a failed close: a write to the pty ends with it
		<-over
		<-echoed
		restore()
	}
}

// tickReader reads the terminal on fd, a tick at a time, until stop is closed.
type tickReader struct {
	fd   int
	stop chan struct{}
}

func (t tickReader) Read(b []byte) (int, error) {
	for {
		select {
		case <-t.stop:
			return 0, io.EOF
		default:
		}
		if n, err := unix.Read(t.fd, b); n > 0 || (err != nil && !errors.Is(err, unix.EINTR)) {
			return max(n, 0), err
		}
	}
}
