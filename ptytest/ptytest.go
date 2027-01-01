// Package ptytest runs a program at a terminal, a Unix pty or a ConPTY, types at it, and gives the raw bytes it
// wrote and its exit code. It holds no terminal emulator: what a program asks of its terminal, its colours say, is
// answered by nobody.
//
// It is built on x/xpty, and adds typed steps, an output limit, the end of the program's group and a return in
// bounded time. The caller sets the size, the steps, the output limit and, by the context, the deadline.
//
// On Unix the program runs in a session of its own, with no controlling terminal unless the command asks for one.
//
// Nothing is left running of what the program started and the package can reach: its process group, on Windows its
// job. A process that left the program's group or session is out of reach and may run on. Where such a process holds
// the terminal, the call still ends and gives ErrHeld; where it let go of the terminal, nothing tells of it.
package ptytest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// The ends Run tells apart. A deadline or a cancel is the context's own error.
var (
	// ErrStart says that no program was started.
	ErrStart = errors.New("ptytest: the program was not started")
	// ErrOutputLimit says that the program wrote more than Options.MaxOutput.
	ErrOutputLimit = errors.New("ptytest: the program wrote more than the output limit")
	// ErrAwait says that the program ended before the Await of a step came.
	ErrAwait = errors.New("ptytest: the program ended before a step's Await came")
	// ErrHeld says that the terminal did not come to its end: a process out of reach holds it, or its output is
	// stopped.
	ErrHeld = errors.New("ptytest: the terminal is still held or its output is stopped")
)

// A Step types Send once Await has been written.
type Step struct {
	// Await is looked for in the output that came after the Await of the step before. Empty, Send is typed at once.
	Await string
	// Send is typed as it stands: Enter is "\r".
	Send string
}

// Options is what Run needs beside the command. Each number has to be given.
type Options struct {
	Cols, Rows int
	Steps      []Step
	// MaxOutput is the most bytes of output Run keeps, and a program that writes more is ended. It is at least 1.
	MaxOutput int
}

// A Result is what a run gave.
type Result struct {
	// Output is the bytes written at the terminal, as the terminal passes them on: on Unix "\n" comes as "\r\n",
	// typed keys are echoed, and stdout and stderr are one.
	Output []byte
	// ExitCode is the program's, or -1 where a signal ended it or it was not waited for.
	ExitCode int
}

// A run is one Run under way.
type run struct {
	o       Options
	keys    chan string // what is typed, in order, for a goroutine that may wait on the terminal
	out     []byte
	step    int // the first step not met
	from    int // where the output after the last Await starts
	scanned int // how much of out has been searched for the step's Await
}

// steps types every step whose Await has come.
func (r *run) steps() {
	for ; r.step < len(r.o.Steps); r.step++ {
		s := r.o.Steps[r.step]
		if s.Await != "" {
			start := max(r.from, r.scanned-len(s.Await)+1)
			at := bytes.Index(r.out[start:], []byte(s.Await))
			if at < 0 {
				r.scanned = len(r.out)
				return
			}
			r.from = start + at + len(s.Await)
			r.scanned = r.from
		}
		r.keys <- s.Send // it has room for every step
	}
}

// add takes b into the output and says whether it went over the limit.
func (r *run) add(b []byte) bool {
	room := r.o.MaxOutput - len(r.out)
	r.out = append(r.out, b[:min(room, len(b))]...)
	r.steps()
	return len(b) > room
}

// Run starts cmd at a terminal as Start does, types the steps, and waits for the program to end. The end of ctx ends
// the program, and so does the output limit; one that neither ends runs on. Once the program has ended or has been
// ended, Run returns in bounded time.
//
// The errors are ErrStart, ctx's own, ErrOutputLimit, ErrAwait and ErrHeld, told apart with errors.Is. After a start,
// the output read so far comes with the error. An exit code other than 0 is no error.
func Run(ctx context.Context, cmd *exec.Cmd, o Options) (Result, error) {
	if o.MaxOutput < 1 {
		return Result{ExitCode: -1}, fmt.Errorf("%w: Options.MaxOutput is %d, and a limit is at least 1", ErrStart, o.MaxOutput)
	}
	t, err := Start(ctx, cmd, o.Cols, o.Rows)
	if err != nil {
		return Result{ExitCode: -1}, err
	}
	r := &run{o: o, keys: make(chan string, len(o.Steps))}
	defer close(r.keys)
	go func() {
		for k := range r.keys {
			if _, err := io.WriteString(t, k); err != nil {
				return // the terminal is gone, and the run's own end says why
			}
		}
	}()
	code, err := r.follow(ctx, t)
	if cerr := t.Close(); err == nil {
		err = cerr
	}
	return Result{Output: r.out, ExitCode: code}, err
}

// read sends what t gives until its end, and then that end's error on failed. quit lets go of it.
func read(t *Terminal, quit <-chan struct{}) (chunks <-chan []byte, failed <-chan error) {
	out, end := make(chan []byte), make(chan error, 1)
	go func() {
		defer close(out)
		buf := make([]byte, 4096)
		for {
			n, err := t.Read(buf)
			if n > 0 {
				select {
				case out <- bytes.Clone(buf[:n]):
				case <-quit:
					return
				}
			}
			if err != nil {
				end <- err
				return
			}
		}
	}()
	return out, end
}

// follow reads the terminal until the program has ended and its output has been read.
func (r *run) follow(ctx context.Context, t *Terminal) (int, error) {
	quit := make(chan struct{})
	defer close(quit)
	output, failed := read(t, quit)
	r.steps()

	var cause, waitErr error
	var late <-chan time.Time // set once an end is due
	done, exited := ctx.Done(), t.reap()
	code := -1
	// end ends the program for the reason why, which stands if it is the first.
	end := func(why error) {
		if cause == nil {
			cause = why
		}
		t.kill()
		if late == nil {
			late = time.After(closeWait)
		}
	}
	for exited != nil || output != nil {
		select {
		case b, ok := <-output:
			switch {
			case !ok:
				output = nil
			case r.add(b):
				end(ErrOutputLimit)
			}
		case <-exited:
			exited = nil
			code, waitErr = t.exit()
			if cause == nil {
				cause = ctx.Err()
			}
			t.finish()
			late = time.After(closeWait + time.Second) // a second over, so that finish gives up first
		case <-done:
			done = nil
			end(ctx.Err())
		case <-late:
			if cause == nil {
				cause = ErrHeld
			}
			return code, cause
		}
	}
	return code, r.verdict(t, cause, <-failed, waitErr)
}

// verdict is the error of a run whose program ended and whose output came to an end with readErr.
func (r *run) verdict(t *Terminal, cause, readErr, waitErr error) error {
	switch {
	case cause != nil:
		return cause
	case !errors.Is(readErr, io.EOF):
		return fmt.Errorf("%w: %w", ErrHeld, readErr)
	case waitErr != nil:
		return waitErr
	case !t.port.hungUp(closeWait):
		return ErrHeld
	case r.step < len(r.o.Steps):
		return fmt.Errorf("%w: step %d of %d, which awaits %q", ErrAwait, r.step+1, len(r.o.Steps), r.o.Steps[r.step].Await)
	}
	return nil
}
