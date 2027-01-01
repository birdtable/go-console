package ptytest

import (
	"fmt"
	"syscall" //nolint:depguard // the exit is seen where the system keeps it; no platform library gives a wait that leaves the child unreaped (arch.ports.24)
)

// pPID is waitid's idtype for the one process its id names.
const pPID = 1

// awaitExit waits until the process pid, a child of this one, has exited, and leaves it unreaped, so that its pid
// stays its own: waitid with WNOWAIT, for which Linux takes no siginfo to fill.
func awaitExit(pid int) error {
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, pPID, uintptr(pid), 0, syscall.WEXITED|syscall.WNOWAIT, 0, 0)
		switch errno {
		case 0:
			return nil
		case syscall.EINTR:
		default:
			return fmt.Errorf("watch for the program's exit: %w", errno)
		}
	}
}
