//go:build !windows

package uitest_test

import (
	"errors"
	"syscall"
	"testing"
)

// watch returns whether the process with pid is gone.
func watch(_ *testing.T, pid int) func() bool {
	return func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }
}
