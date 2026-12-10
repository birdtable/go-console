//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"fmt"

	"golang.org/x/sys/unix" //nolint:depguard // the terminal mode is read and set where the system keeps it; no platform library holds a tty hold (arch.ports.24)
)

// holdState is the termios the terminal was found in.
type holdState struct {
	fd    int
	found unix.Termios
}

// takeHold clears ECHO in the local flags of the terminal on fd and drops its typed-ahead input.
func takeHold(fd uintptr) (holdState, error) {
	s := holdState{fd: int(fd)}
	t, err := unix.IoctlGetTermios(s.fd, ioctlGetTermios)
	if err != nil {
		return s, fmt.Errorf("ui: read the terminal mode: %w", err)
	}
	s.found = *t
	if err := s.mute(); err != nil {
		return s, err
	}
	s.flush()
	return s, nil
}

// mute turns echo off in the mode the terminal is in now, leaving every other flag as it stands.
func (s holdState) mute() error {
	t, err := unix.IoctlGetTermios(s.fd, ioctlGetTermios)
	if err != nil {
		return fmt.Errorf("ui: read the terminal mode: %w", err)
	}
	t.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(s.fd, ioctlSetTermios, t); err != nil {
		return fmt.Errorf("ui: turn the terminal's echo off: %w", err)
	}
	return nil
}

// restore puts back the mode the terminal was found in. It is best effort: it runs as a run ends,
// where there is nobody to tell.
func (s holdState) restore() {
	found := s.found
	_ = unix.IoctlSetTermios(s.fd, ioctlSetTermios, &found) //nolint:errcheck // best effort, as the run ends
}

// flush drops the input that was typed and not read.
func (s holdState) flush() { flushInput(s.fd) }
