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

// unreadable makes fd one that cannot be read: a write end, over it. A read of it fails, where a read of a terminal that went returns nothing, and a reader that takes nothing for no news waits on.
func unreadable(fd int) {
	var p [2]int
	if unix.Pipe(p[:]) != nil {
		return
	}
	_ = unix.Dup2(p[1], fd) //nolint:errcheck // the terminal is gone either way
	_ = unix.Close(p[0])    //nolint:errcheck // nothing to do about a failed close
	_ = unix.Close(p[1])    //nolint:errcheck // nothing to do about a failed close
}
