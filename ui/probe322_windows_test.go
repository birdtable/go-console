//go:build windows

package ui

import (
	"os/exec"
	"syscall"
	"testing"
)

// A probe, not for merge. A Ctrl+Break that reaches the helper after ui.Main's listener has
// stopped meets Windows' default handler, and the process ends with STATUS_CONTROL_C_EXIT, 0xC000013A, 3221225786:
// the code TestStoppedNamesCtrlBreakAndASecondOneChangesNothing read in run 46297461102. Green here is the reproduction.
func TestProbe322ABreakAfterTheListenerStoppedEndsWithControlCExit(t *testing.T) {
	t.Parallel()
	exe := buildHelper(t, "ctxwait")
	var out, errOut syncBuffer
	cmd := exec.CommandContext(t.Context(), exe, "late")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", exe, err)
	}
	waitForLine(t, &out, "READY")
	if err := ctrlBreak(cmd.Process.Pid); err != nil {
		t.Fatalf("the first Ctrl+Break: %v", err)
	}
	waitForLine(t, &out, "LISTENER STOPPED")
	if err := ctrlBreak(cmd.Process.Pid); err != nil {
		t.Fatalf("the Ctrl+Break after the listener stopped: %v", err)
	}
	// No line is written: the helper ends only if the break ends it, or when the test's context does.
	if code := exitCodeOf(cmd.Wait()); code != 3221225786 {
		t.Errorf("a Ctrl+Break after the listener stopped ended the run with code %d, want 3221225786 (0xC000013A); stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}
