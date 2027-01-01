package ptytest_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-console/ptytest"
	"github.com/birdtable/go-testkit"
)

// manyLines is how many lines the helper "lines" writes before it exits.
const manyLines = 20000

// options is a terminal with room for every test's output.
func options(steps ...ptytest.Step) ptytest.Options {
	return ptytest.Options{Cols: 80, Rows: 24, Steps: steps, MaxOutput: 1 << 22}
}

// within is a context that ends a run that should have ended long before.
func within(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	t.Cleanup(cancel)
	return ctx
}

// What it costs when this fails: a test of a program reads the end of its output and it is not there.
func TestAProgramThatWritesMuchAndExitsAtOnceLosesNothing(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	res, err := ptytest.Run(ctx, program(ctx, "lines"), options())
	if err != nil || res.ExitCode != 0 {
		t.Fatalf("Run gave exit %d and %v", res.ExitCode, err)
	}
	got, from := string(res.Output), 0
	for i := range manyLines {
		line := fmt.Sprintf("line %06d", i)
		at := strings.Index(got[from:], line)
		if at < 0 {
			t.Fatalf("%q is missing from the %d bytes of output", line, len(got))
		}
		from += at + len(line)
	}
}

// What it costs when this fails: a program that asks is answered too early, twice or never, and its exit code is lost.
func TestEachStepIsTypedWhenItsAwaitHasComeAndAnExitCodeIsNoError(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	res, err := ptytest.Run(ctx, program(ctx, "ask"), options(
		ptytest.Step{Await: "?", Send: "one\r"},
		ptytest.Step{Await: "?", Send: "two\r"},
	))
	if err != nil || res.ExitCode != 7 {
		t.Fatalf("Run gave exit %d and %v, want 7 and no error:\n%s", res.ExitCode, err, res.Output)
	}
	for _, want := range []string{"got [one]", "got [two]"} {
		if !strings.Contains(string(res.Output), want) {
			t.Errorf("the output has no %q:\n%s", want, res.Output)
		}
	}
}

// What it costs when this fails: a menu nobody answered passes as a result.
func TestAStepWhoseAwaitNeverCameIsAnError(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	res, err := ptytest.Run(ctx, program(ctx, "menu"), options(ptytest.Step{Await: "never", Send: "x"}))
	if !errors.Is(err, ptytest.ErrAwait) {
		t.Fatalf("Run gave %v, want ErrAwait", err)
	}
	if !strings.Contains(string(res.Output), "menu") {
		t.Errorf("the output read so far is %q, want it with the error", res.Output)
	}
}

// What it costs when this fails: a program that hangs holds its test for ever. The command is made without the
// context, so that Run alone ends it.
func TestAProgramThatNeverExitsEndsAtTheDeadline(t *testing.T) {
	t.Parallel()
	res, err := ptytest.Run(within(t, 5*time.Second), program(context.WithoutCancel(t.Context()), "sleep"), options())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run gave %v, want the deadline", err)
	}
	if !strings.Contains(string(res.Output), "up") {
		t.Errorf("the output read so far is %q, want it with the error", res.Output)
	}
}

// What it costs when this fails: a program that writes without end fills the memory of the host.
func TestTheOutputLimitEndsAProgramThatWritesWithoutEnd(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	o := options()
	o.MaxOutput = 1000
	res, err := ptytest.Run(ctx, program(ctx, "flood"), o)
	if !errors.Is(err, ptytest.ErrOutputLimit) {
		t.Fatalf("Run gave %v, want ErrOutputLimit", err)
	}
	if len(res.Output) != o.MaxOutput {
		t.Errorf("the output is %d bytes, want the limit of %d", len(res.Output), o.MaxOutput)
	}
}

// What it costs when this fails: a caller that gave no limit runs without one, or a size is cut to another.
func TestAMissingLimitAndASizeOutOfRangeAreErrors(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*ptytest.Options){
		"no output limit":     func(o *ptytest.Options) { o.MaxOutput = 0 },
		"a negative limit":    func(o *ptytest.Options) { o.MaxOutput = -1 },
		"no columns":          func(o *ptytest.Options) { o.Cols = 0 },
		"no rows":             func(o *ptytest.Options) { o.Rows = 0 },
		"columns over 16 bit": func(o *ptytest.Options) { o.Cols = 1<<16 + 80 },
		"rows over 16 bit":    func(o *ptytest.Options) { o.Rows = 1<<16 + 24 },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := options()
			change(&o)
			cmd := program(t.Context(), "menu")
			if _, err := ptytest.Run(t.Context(), cmd, o); !errors.Is(err, ptytest.ErrStart) {
				t.Errorf("Run gave %v, want ErrStart", err)
			}
			if cmd.Process != nil {
				t.Errorf("the program was started")
			}
		})
	}
}

// What it costs when this fails: a program that is not there reads as one that ran and said nothing.
func TestAProgramThatCannotStartIsErrStart(t *testing.T) {
	t.Parallel()
	res, err := ptytest.Run(t.Context(), exec.CommandContext(t.Context(), "./no-such-program"), options())
	if !errors.Is(err, ptytest.ErrStart) || res.ExitCode != -1 {
		t.Errorf("Run gave exit %d and %v, want -1 and ErrStart", res.ExitCode, err)
	}
}

// What it costs when this fails: a caller that stops reading a program that still writes never gets Close back.
func TestCloseComesBackWhenNobodyReadsTheOutput(t *testing.T) {
	t.Parallel()
	ctx := within(t, 10*time.Minute)
	term, err := ptytest.Start(ctx, program(ctx, "flood"), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := term.Read(make([]byte, 16)); err != nil { // it is writing, and no more of it is read
		t.Fatal(err)
	}
	// Time for the output nobody reads to fill the pipe: with room left in it, a Windows from before build 26100
	// closes at once, and nothing is tried.
	time.Sleep(3 * time.Second)
	closed := make(chan error, 1)
	go func() { closed <- term.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("Close gave %v", err)
		}
	case <-time.After(time.Minute): // far over what Close may take, so that a Close that hangs is named
		t.Fatal("Close has not come back")
	}
}

// What it costs when this fails: a test reads or writes the person's own home, temp folder or settings.
func TestTheTestsRunInAnEnvironmentOfTheirOwn(t *testing.T) {
	t.Parallel()
	testkit.Isolated(t)
}
