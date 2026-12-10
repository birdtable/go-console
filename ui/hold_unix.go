//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import "golang.org/x/sys/unix"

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
		return s, err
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
		return err
	}
	t.Lflag &^= unix.ECHO
	return unix.IoctlSetTermios(s.fd, ioctlSetTermios, t)
}

// restore puts back the mode the terminal was found in.
func (s holdState) restore() {
	found := s.found
	_ = unix.IoctlSetTermios(s.fd, ioctlSetTermios, &found)
}

// flush drops the input that was typed and not read.
func (s holdState) flush() { flushInput(s.fd) }
