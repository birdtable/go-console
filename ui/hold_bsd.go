//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import "golang.org/x/sys/unix"

const (
	ioctlGetTermios = unix.TIOCGETA
	ioctlSetTermios = unix.TIOCSETA
)

// fread is FREAD of <sys/fcntl.h>, 1 on every BSD: the flush's "read side", which x/sys does not name.
const fread = 1

// flushInput is TIOCFLUSH with FREAD: the data received and not read.
func flushInput(fd int) { _ = unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread) }
