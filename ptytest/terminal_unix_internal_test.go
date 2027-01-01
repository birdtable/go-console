//go:build !windows

package ptytest

import (
	"io"
	"os/exec"
	"testing"
)

// What it costs when this fails: closing the terminal of a program that has just exited reads as a failure.
func TestAProgramThatExitedAndIsNotReapedIsClosedWithNoError(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), "true")
	term, err := Start(t.Context(), cmd, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if err := awaitExit(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if cmd.ProcessState != nil {
		t.Fatal("the program is reaped before Close")
	}
	if err := term.Close(); err != nil {
		t.Errorf("Close gave %v", err)
	}
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 0 {
		t.Errorf("after Close the program's state is %v, want an exit of 0", cmd.ProcessState)
	}
}

// What it costs when this fails: a program that learns the mark cuts the output of a later run short.
func TestEachTerminalHasAMarkOfItsOwn(t *testing.T) {
	t.Parallel()
	if a, b := newMark(), newMark(); a == b {
		t.Errorf("two marks are the same: %q", a)
	}
}

// What it costs when this fails: uitest, which reads a running terminal, loses bytes or never comes to the end.
func TestAStartedTerminalReadsToItsEndAfterWait(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), "printf", "hello")
	term, err := Start(t.Context(), cmd, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = term.Close() }()
	if code, err := term.Wait(); err != nil || code != 0 {
		t.Fatalf("Wait gave %d and %v", code, err)
	}
	if got, err := io.ReadAll(term); err != nil || string(got) != "hello" {
		t.Errorf("the output is %q and %v, want hello", got, err)
	}
}
