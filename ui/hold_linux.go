//go:build linux

package ui

import "golang.org/x/sys/unix" //nolint:depguard // the terminal mode is read and set where the system keeps it; no platform library holds a tty hold (arch.ports.24)

const (
	ioctlGetTermios = unix.TCGETS
	ioctlSetTermios = unix.TCSETS
)

// flushInput is TCIFLUSH: the data received and not read. Best effort.
func flushInput(fd int) {
	_ = unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH) //nolint:errcheck // best effort
}

// unreadable makes fd one that cannot be read: a write end, over it. A read of it fails, where a read of a terminal that went returns nothing, and a reader that takes nothing for no news waits on.
func unreadable(fd int) {
	var p [2]int
	if unix.Pipe(p[:]) != nil {
		return
	}
	_ = unix.Dup3(p[1], fd, 0) //nolint:errcheck // the terminal is gone either way
	_ = unix.Close(p[0])       //nolint:errcheck // nothing to do about a failed close
	_ = unix.Close(p[1])       //nolint:errcheck // nothing to do about a failed close
}
