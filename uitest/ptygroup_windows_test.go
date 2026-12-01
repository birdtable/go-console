package uitest_test

import (
	"testing"

	"golang.org/x/sys/windows"
)

// watch opens the process with pid while it runs, so the pid stays its own, and returns whether it has exited: it
// waits up to 10 s for the process to be signalled, which follows its leaving the job.
func watch(t *testing.T, pid int) func() bool {
	t.Helper()
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)) //nolint:gosec // a pid is a DWORD
	if err != nil {
		t.Fatalf("open pid %d: %v", pid, err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	asked := false
	return func() bool {
		var ms uint32
		if asked {
			ms = 10_000
		}
		asked = true
		state, err := windows.WaitForSingleObject(h, ms)
		return err == nil && state == windows.WAIT_OBJECT_0
	}
}
