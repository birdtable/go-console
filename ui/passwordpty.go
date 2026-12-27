package ui

import (
	"errors"
	"os"
)

// PasswordPty gives the session what opens the pty a password asked as a plain line is read through: pty.Open, of
// the package go-console/pty, or a program's own, whose two files are closed when the line is read. On Linux, macOS
// and the BSDs, without it such a question, and Secret at a terminal, return ErrNoPasswordPty. Windows reads a
// password without one, and there waits for Enter after Ctrl+C.
//
// open is called up to twice for one question, and gives a new pty each time. It must not wait: under Execute, Ctrl-C
// cannot end a question whose open does not return. What it gives as master is sent the keys, the password too.
func PasswordPty(open func() (master, slave *os.File, err error)) SessionOption {
	return func(s *Session) { s.openPty = open }
}

// ErrNoPasswordPty is why a password is not asked: no pty to read it through, as the session was given no opener
// (PasswordPty), the one given failed, or the terminal could not be followed through its pty.
var ErrNoPasswordPty = errors.New("no pty to read the password through")
