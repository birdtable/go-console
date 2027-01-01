//go:build !windows

package ptytest_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall" //nolint:depguard // the test asks the system whether a process is there (arch.ports.24)
	"testing"
	"time"

	"github.com/birdtable/go-console/ptytest"
)

// releaseFile is a file a helper that "waits" ends at, made when the test ends.
func releaseFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release")
	t.Cleanup(func() {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Error(err)
		}
	})
	return path
}

// What it costs when this fails: a program draws for another size than the test asked for.
func TestSttyReadsTheSizeAskedFor(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	o := options()
	o.Cols, o.Rows = 97, 31
	res, err := ptytest.Run(ctx, program(ctx, "size", "PATH="+os.Getenv("PATH")), o)
	if err != nil || res.ExitCode != 0 || !strings.Contains(string(res.Output), "31 97") {
		t.Fatalf("stty size gave exit %d, %v and %q, want 31 97", res.ExitCode, err, res.Output)
	}
}

// What it costs when this fails: a program that prints the end mark cuts its own output short.
func TestTheOutputHoldsWhatTheProgramWroteAndNoMarkOfOurs(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	res, err := ptytest.Run(ctx, program(ctx, "mark"), options())
	if want := "before" + oldMark + "after"; err != nil || string(res.Output) != want {
		t.Fatalf("Run gave %q and %v, want %q", res.Output, err, want)
	}
}

// What it costs when this fails: a test leaves what its program started running on the machine.
func TestAChildLeftInTheGroupIsGoneAfterAndTheExitCodeIsTheProgramsOwn(t *testing.T) {
	t.Parallel()
	childIsGone(t, nil)
}

// What it costs when this fails: as above, for a program kept in its caller's session.
func TestAChildIsGoneAfterWhereTheCommandAsksForAGroup(t *testing.T) {
	t.Parallel()
	childIsGone(t, &syscall.SysProcAttr{Setpgid: true})
}

// childIsGone runs a program that leaves a child in its group, started with attr, and sees both the exit code and the
// child's end.
func childIsGone(t *testing.T, attr *syscall.SysProcAttr) {
	t.Helper()
	ctx := within(t, time.Minute)
	cmd := program(ctx, "child", releaseVar+"="+releaseFile(t))
	cmd.SysProcAttr = attr
	res, err := ptytest.Run(ctx, cmd, options())
	if err != nil || res.ExitCode != 3 {
		t.Fatalf("Run gave exit %d and %v, want 3 and no error:\n%s", res.ExitCode, err, res.Output)
	}
	m := regexp.MustCompile(`child (\d+) started`).FindSubmatch(res.Output)
	if m == nil {
		t.Fatalf("no child's pid in %q", res.Output)
	}
	pid, err := strconv.Atoi(string(m[1]))
	if err != nil || pid <= 1 { // as a signal's target, 1 and below name more than one process of ours
		t.Fatalf("the child's pid is %q", m[1])
	}
	// Signal 0 sends nothing. A killed process is gone once its new parent has reaped it.
	for end := time.Now().Add(10 * time.Second); !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the child %d is still running", pid)
		}
	}
}

// What it costs when this fails: a process the program started in a session of its own holds Run for ever, or passes
// unsaid.
func TestAProcessOutsideTheGroupThatHoldsTheTerminalIsErrHeld(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	res, err := ptytest.Run(ctx, program(ctx, "outsider", releaseVar+"="+releaseFile(t)), options())
	if !errors.Is(err, ptytest.ErrHeld) || res.ExitCode != 3 {
		t.Fatalf("Run gave exit %d and %v, want 3 and ErrHeld", res.ExitCode, err)
	}
	if !strings.Contains(string(res.Output), "started") {
		t.Errorf("the output read so far is %q, want it with the error", res.Output)
	}
}

// What it costs when this fails: a typed Ctrl-S stops the terminal's output and Run waits for ever to write its mark.
func TestAStoppedTerminalDoesNotHoldRunForEver(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	res, err := ptytest.Run(ctx, program(ctx, "stopped", "PATH="+os.Getenv("PATH")), options(ptytest.Step{Await: "ready", Send: "\x13x\r"}))
	if !errors.Is(err, ptytest.ErrHeld) {
		t.Fatalf("Run gave %v, want ErrHeld", err)
	}
	if !strings.Contains(string(res.Output), "ready") {
		t.Errorf("the output read so far is %q, want it with the error", res.Output)
	}
}
