//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package pty

import (
	"os"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // lib-pseudoconsole (supply.intake.6) denies xpty; it is the module's pty, as uitest holds it, and go-pty is not in the module
)

// Open makes a pty of 80 by 24 and returns its two ends, both the caller's to close. It returns the system's error
// where there is none to give, and errors.ErrUnsupported on Windows, where ui asks for none.
func Open() (master, slave *os.File, err error) {
	p, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		return nil, nil, err //nolint:wrapcheck // the system's own error, which ui words
	}
	return p.Master(), p.Slave(), nil
}
