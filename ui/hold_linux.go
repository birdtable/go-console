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

// redirect makes descriptor fd the open file of from.
func redirect(from, fd int) { _ = unix.Dup3(from, fd, 0) } //nolint:errcheck // the terminal is gone either way
