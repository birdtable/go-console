package ui

import (
	"errors"
	"fmt"
	"os"
)

// PasswordPty gives the session what opens the pty a password asked as a plain line is read through: pty.Open, of
// the package go-console/pty, or a program's own, whose two files are closed when the line is read. On Linux, macOS
// and the BSDs, without it such a question, and Secret at a terminal, return ErrNoPasswordPty. Windows reads a
// password without one, and there waits for Enter after Ctrl+C.
func PasswordPty(open func() (master, slave *os.File, err error)) SessionOption {
	return func(s *Session) { s.openPty = open }
}

// ErrNoPasswordPty is why a password is not asked: no pty to read it through, as the session was given no opener
// (PasswordPty), the one given failed, or the terminal could not be followed through its pty.
var ErrNoPasswordPty = errors.New("no pty to read the password through")

var errNoOpener = errors.New("the program gave none (ui.PasswordPty(pty.Open), package go-console/pty)")

func noPasswordPty(why error) error { return fmt.Errorf("%w: %w", ErrNoPasswordPty, why) }

// openEnds is the two ends open gives. A pair it did not finish is an error, and what it did open is closed.
func openEnds(open func() (*os.File, *os.File, error)) (master, slave *os.File, err error) {
	if open == nil {
		return nil, nil, errNoOpener
	}
	master, slave, err = open()
	if err == nil && (master == nil || slave == nil) {
		err = errors.New("the opener gave no pty")
	}
	if err == nil && !isTerminal(slave) {
		err = errors.New("the opener gave no terminal") // x/term would fail on it, and huh drops that error
	}
	if err == nil {
		return master, slave, nil
	}
	for _, f := range []*os.File{master, slave} {
		if f != nil {
			_ = f.Close() //nolint:errcheck // nothing to do about a failed close
		}
	}
	return nil, nil, err
}
