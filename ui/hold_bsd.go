//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import "golang.org/x/sys/unix" //nolint:depguard // the terminal mode is read and set where the system keeps it; no platform library holds a tty hold (arch.ports.24)

const (
	ioctlGetTermios = unix.TIOCGETA
	ioctlSetTermios = unix.TIOCSETA
)

// fread is FREAD of <sys/fcntl.h>, 1 on every BSD: the flush's "read side", which x/sys does not name.
const fread = 1

// flushInput is TIOCFLUSH with FREAD: the data received and not read. Best effort.
func flushInput(fd int) {
	_ = unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread) //nolint:errcheck // best effort
}

// redirect makes descriptor fd the open file of from.
func redirect(from, fd int) { _ = unix.Dup2(from, fd) } //nolint:errcheck // the terminal is gone either way
