//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package ptytest

import (
	"errors"
	"fmt"
	"syscall" //nolint:depguard // the exit is seen where the system keeps it; no platform library gives a wait that leaves the child unreaped (arch.ports.24)
)

// awaitExit waits until the process pid, a child of this one, has exited, and leaves it unreaped, so that its pid
// stays its own: a kqueue's NOTE_EXIT, which reaps nothing.
func awaitExit(pid int) error {
	kq, err := syscall.Kqueue()
	if err != nil {
		return fmt.Errorf("watch for the program's exit: %w", err)
	}
	if err := errors.Join(exitOf(kq, pid), syscall.Close(kq)); err != nil {
		return fmt.Errorf("watch for the program's exit: %w", err)
	}
	return nil
}

// exitOf waits on the kqueue kq until the process pid has exited.
func exitOf(kq, pid int) error {
	var ev syscall.Kevent_t
	syscall.SetKevent(&ev, pid, syscall.EVFILT_PROC, syscall.EV_ADD|syscall.EV_ONESHOT)
	ev.Fflags = syscall.NOTE_EXIT
	for {
		_, err := syscall.Kevent(kq, []syscall.Kevent_t{ev}, nil, nil)
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.ESRCH): // it has exited already: only a reap removes a child
			return nil
		case err != nil:
			return fmt.Errorf("register the watch: %w", err)
		}
		break
	}
	got := make([]syscall.Kevent_t, 1)
	for {
		n, err := syscall.Kevent(kq, nil, got, nil)
		switch {
		case errors.Is(err, syscall.EINTR):
		case err != nil:
			return fmt.Errorf("read the watch: %w", err)
		case n == 1:
			return nil
		}
	}
}
