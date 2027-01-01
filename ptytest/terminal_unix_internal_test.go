//go:build !windows

package ptytest

import (
	"io"
	"os/exec"
	"strings"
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
	var marks [2]string
	for i := range marks {
		term, err := Start(t.Context(), exec.CommandContext(t.Context(), "true"), 80, 24)
		if err != nil {
			t.Fatal(err)
		}
		marks[i] = term.mark
		if err := term.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if marks[0] == marks[1] {
		t.Errorf("two terminals have the same mark: %q", marks[0])
	}
}

// What it costs when this fails: a program that exits before its output is read loses the end of it. The exit is
// seen before the first read here, which a run of a real program cannot be made to do every time.
func TestOutputNotYetReadWhenTheExitIsSeenIsNotLost(t *testing.T) {
	t.Parallel()
	// Short enough for every system to hold with nobody reading.
	term, err := Start(t.Context(), exec.CommandContext(t.Context(), "printf", "%0500d", "0"), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = term.Close() }()
	<-term.reap()
	r := &run{o: Options{MaxOutput: 1 << 20}}
	code, err := r.follow(t.Context(), term)
	if want := strings.Repeat("0", 500); err != nil || code != 0 || string(r.out) != want {
		t.Errorf("follow gave exit %d, %v and %d bytes, want 0, no error and %d", code, err, len(r.out), len(want))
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
