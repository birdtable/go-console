//go:build !windows

package uitest_test

import (
	"errors"
	"syscall"
	"testing"
	"time"
)

// watch returns whether the process with pid is gone. Its first look is at once, to see the process running; each
// later one waits up to 10 seconds for it to go, since a killed process is gone when its parent has reaped it, and
// that is not at the kill.
func watch(t *testing.T, pid int) func() bool {
	t.Helper()
	if pid <= 1 { // as a signal's target, 1 and below name more than one process of ours, or one that is not ours
		t.Fatalf("watch: pid %d, want one above 1", pid)
	}
	asked := false
	return func() bool {
		wait := 10 * time.Second
		if !asked {
			wait = 0
		}
		asked = true
		for end := time.Now().Add(wait); ; time.Sleep(10 * time.Millisecond) {
			if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
				return true
			}
			if !time.Now().Before(end) {
				return false
			}
		}
	}
}
