package ui

// Execute with WithoutSignals: the commands' context is the caller's to end, and what is up ends with it.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"
)

// underExecute runs fn as the one command of a tree under Execute with WithoutSignals, on s and ctx.
func underExecute(ctx context.Context, t *testing.T, s *Session, fn func(context.Context)) {
	t.Helper()
	root := oneCommand(func(_ *Session, c *cobra.Command) error { fn(c.Context()); return nil })(s) //nolint:contextcheck // the command's context is Execute's
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	if err := Execute(ctx, root, s, testBrand(), WithoutSignals()); err != nil {
		t.Errorf("Execute: %v", err)
	}
}

// Stopped names the signal of a caller that cancelled with a SignalError, and nothing for a plain cancel; a run
// that returned has ended its context.
func TestWithoutSignalsTheContextEndsAsTheCallersAndTheRunDo(t *testing.T) { //nolint:paralleltest // serial: Execute reads the process's streams
	for _, tc := range []struct {
		name  string
		cause error
		named bool
	}{{"a signal the caller took", &SignalError{Signal: os.Interrupt}, true}, {"a plain cancel", nil, false}} {
		ctx, cancel := context.WithCancelCause(t.Context())
		var sig os.Signal
		var named, over bool
		underExecute(ctx, t, New(House()...), func(c context.Context) {
			cancel(tc.cause)
			<-c.Done()
			sig, named = Stopped(c)
		})
		if named != tc.named || (named && sig != os.Interrupt) {
			t.Errorf("%s: Stopped = %v, %v", tc.name, sig, named)
		}
		var kept context.Context
		underExecute(t.Context(), t, New(House()...), func(c context.Context) { kept, over = c, c.Err() != nil })
		if over || kept.Err() == nil {
			t.Errorf("%s: the context was done during the run: %v; after it: %v", tc.name, over, kept.Err())
		}
	}
}

// A view that is up when the commands' context ends is ended, as an interrupt ends it.
func TestWithoutSignalsAViewEndsWithTheContext(t *testing.T) { //nolint:paralleltest // serial: it captures the process's streams
	for _, tc := range []struct {
		name string
		want error
		run  func(*Session, io.Reader) error
	}{
		{"follow", ErrInterrupted, func(s *Session, in io.Reader) error {
			f := s.NewFollow()
			f.opts = []tea.ProgramOption{tea.WithInput(in), tea.WithOutput(&bytes.Buffer{}), tea.WithWindowSize(80, 6)}
			return f.Run()
		}},
		{"live", tea.ErrInterrupted, func(s *Session, in io.Reader) error {
			_, err := s.RunLive(Live{Frame: HouseFrame, Draw: func() []LiveItem { return nil }},
				tea.WithInput(in), tea.WithOutput(&bytes.Buffer{}), tea.WithWindowSize(80, 6))
			return err
		}},
	} {
		in, w := io.Pipe()
		ctx, cancel := context.WithCancel(t.Context())
		var err error
		s := New(append(House(), richTerminal())...)
		underExecute(ctx, t, s, func(context.Context) {
			after := time.AfterFunc(200*time.Millisecond, cancel)
			defer after.Stop()
			err = tc.run(s, in)
		})
		_ = w.Close()
		cancel()
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// Page ends with the commands' context, as an interrupt ends it.
func TestWithoutSignalsAPageEndsWithTheContext(t *testing.T) { //nolint:paralleltest // serial: it captures the process's streams
	in, w := io.Pipe()
	defer func() { _ = w.Close() }()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var err error
	s := New(append(House(), todays(On(Terminal{Unicode: true, Interactive: true, Width: 80, Height: 6})), In(in), Out(&bytes.Buffer{}))...)
	underExecute(ctx, t, s, func(context.Context) {
		after := time.AfterFunc(200*time.Millisecond, cancel)
		defer after.Stop()
		err = s.Page("one\ntwo\n") //nolint:contextcheck // the context is Execute's, held by the session
	})
	if !errors.Is(err, tea.ErrInterrupted) {
		t.Errorf("Page: %v, want %v", err, tea.ErrInterrupted)
	}
}

// A view a caller gave a context of its own, ended by that one's deadline, is not ended as an interrupt ends it.
func TestWithoutSignalsAViewsOwnDeadlineIsNoInterrupt(t *testing.T) { //nolint:paralleltest // serial: it captures the process's streams
	in, w := io.Pipe()
	defer func() { _ = w.Close() }()
	var err error
	s := New(append(House(), richTerminal())...)
	underExecute(t.Context(), t, s, func(context.Context) {
		own, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer stop()
		_, err = s.RunLive(Live{Frame: HouseFrame, Draw: func() []LiveItem { return nil }}, //nolint:contextcheck // as above
			tea.WithContext(own), tea.WithInput(in), tea.WithOutput(&bytes.Buffer{}), tea.WithWindowSize(80, 6)) //nolint:contextcheck // the view's own context is the case
	})
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, tea.ErrInterrupted) {
		t.Errorf("RunLive: %v, want %v and no interrupt", err, context.DeadlineExceeded)
	}
}
