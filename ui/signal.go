package ui

// The signals Execute listens for, and the name a program reads the stop by.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

// A SignalError is the cause Execute cancels its commands' context with when a signal it listens for stops the run: context.Cause(ctx) is one, errors.As and errors.AsType find it, and Signal is the signal that came. It unwraps to
// context.Canceled, so errors.Is(err, context.Canceled) holds for it as it does for a run that returned. Under
// WithoutSignals the caller, who listens, may cancel its own context with one as the cause.
type SignalError struct{ Signal os.Signal }

func (e *SignalError) Error() string { return fmt.Sprintf("%v signal received", e.Signal) }

// Unwrap is context.Canceled.
func (e *SignalError) Unwrap() error { return context.Canceled }

// Stopped says whether a signal Execute listens for has cancelled ctx, the context of a command Execute runs or one
// made from it, and which signal. It is false while the run goes on, and false when ctx ended another way: the run
// returned, the caller cancelled the context it gave Execute, or a deadline passed. A caller that cancels it with
// &SignalError{Signal: sig} as the cause (WithoutSignals) is answered as ui's own listener is: sig, and true.
func Stopped(ctx context.Context) (os.Signal, bool) {
	if e, ok := errors.AsType[*SignalError](context.Cause(ctx)); ok {
		return e.Signal, true
	}
	return nil, false
}

// WithoutSignals leaves os.Interrupt and SIGTERM to the caller: Execute does not listen for them, and neither
// does a prompt or a view it runs. The commands' context ends when the caller's does, or when the run returns.
//
// The caller takes the signals on. If nobody listens, Go's default stands: the signal ends the process at once,
// with no ending, no --json document and no WithFinish, and at a prompt or a view it can leave the terminal in
// raw mode. A caller that wants Stopped to name the signal cancels its context with &SignalError{Signal: sig} as
// the cause (context.WithCancelCause).
//
// The end of the commands' context ends the prompt or the view that is up, and the terminal is put back: a prompt
// answers huh.ErrUserAborted, which Ask turns into the declined ending, a Follow ends with ErrInterrupted, and RunLive
// and Page with bubbletea's ErrInterrupted. A plain question (--accessible, --plain, TERM=dumb) is a line read and
// starts no program, and ends the same way, a password and Secret too, except on Windows. There, after Ctrl+C or the
// context's end, those two return once Enter is pressed: the text is dropped and the answer is huh.ErrUserAborted. Stop
// listening while you ask one (signal.Stop; a NotifyContext's stop ends the context too): a signal then ends the
// process, and at a password can leave the terminal without echo. A line's read on Windows, and a password's where no
// pty can be made elsewhere, cannot be ended: the terminal's mode is put back and the question answers, but the read
// stays behind and takes the next line, which is dropped, and may be shown as it is typed, and until it has, a further
// plain question answers huh.ErrUserAborted. A plain form given an output of its own (huh's WithOutput), in a session
// with none, keeps it, and neither the line left behind nor a Windows password's late one is dropped there: its
// validator and variable may still take it. Once the context has ended, no later plain
// question of the run is read: it answers huh.ErrUserAborted on every system. At a terminal, an end of input, also a
// second one after text typed with no line end, answers a confirm, select, multi-select or text huh.ErrUserAborted on
// every system, and a password or Secret on Linux, macOS and the BSDs where a pty can be made. At a password that was
// refused, a second end of input after typed text asks once more, and then answers huh.ErrUserAborted whatever is
// typed.
//
// Ctrl-C typed at a prompt is a key and no signal, and works as without this Option; at a plain question it is a
// signal, and so the caller's. Main's menu and its offer to
// apply run outside Execute, and handle signals as they do without it.
func WithoutSignals() Option { return func(s *settings) { s.noSignals = true } }

// runContext is the context the tree runs under, and what ends it: notifySignals', or, with WithoutSignals, the
// caller's own, which run's programs are given while it stands (teaBase). An Execute inside another sets its own
// and puts back the outer one's.
func runContext(parent context.Context, run *Session, noSignals bool) (context.Context, func()) {
	if !noSignals {
		outer := run.unsignalled.Swap(nil)
		ctx, stop := notifySignals(parent)
		before := run.asking.Swap(&ctx)
		return ctx, func() {
			stop()
			run.asking.Store(before)
			run.unsignalled.Store(outer)
		}
	}
	ctx, cancel := context.WithCancel(parent)
	outer, before := run.unsignalled.Swap(&ctx), run.asking.Swap(&ctx)
	return ctx, func() {
		cancel()
		run.asking.Store(before)
		run.unsignalled.Store(outer)
	}
}

// notifySignals is the context the tree runs under: os.Interrupt or SIGTERM cancels it with a SignalError, once.
// stop cancels it with no cause of its own, so the cause of a run that returned is context.Canceled, and ends the
// listening. It is what fang v2.0.1's WithNotifySignal did through signal.NotifyContext, with the cause exported:
// the first signal is taken, and a later one before stop is held unread, so it neither ends the process nor
// changes the cause.
func notifySignals(parent context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(parent)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case sig := <-ch:
			cancel(&SignalError{Signal: sig})
		case <-ctx.Done():
		}
	}()
	return ctx, func() {
		cancel(nil)
		signal.Stop(ch)
	}
}
