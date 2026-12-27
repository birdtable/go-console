//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package pty

import (
	"errors"
	"os"
)

// Open makes a pty of 80 by 24 and returns its two ends, both the caller's to close. It returns the system's error
// where there is none to give, and errors.ErrUnsupported on Windows, where ui asks for none.
func Open() (master, slave *os.File, err error) { return nil, nil, errors.ErrUnsupported }
