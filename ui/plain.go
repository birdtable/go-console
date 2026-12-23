package ui

// A plain question at a terminal: its read ends with the run's context, and an end of input is no answer, also one
// after text with no line end. Either way the question is cut: the read leaves huh's form, which would go on at an
// end of input. Input that is no terminal is read as it is.

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/term"
)

// plainInput is what a plain question reads. A line is read through Read. huh and Secret ask Fd only to read a
// password, past Read: there, and only there, a pty stands between, where the system has one.
type plainInput struct {
	ctx   context.Context // the run's, nil outside Execute
	in    io.Reader       // what the password's pty reads
	lines io.Reader
	fd    uintptr
	shown io.Writer

	endPty func() error
	ptyEOF atomic.Bool
	gone   error
	eof    bool // the password's input ended
	stuck  chan struct{}
	once   sync.Once
}

func (s *Session) plainInput(in io.Reader, fd uintptr) *plainInput {
	p := &plainInput{in: in, fd: fd, shown: s.termWriter(), stuck: make(chan struct{})}
	if ctx := s.asking.Load(); ctx != nil {
		p.ctx = *ctx
	}
	if p.shown == nil {
		p.shown = io.Discard
	}
	p.lines = dropReplies(waitReader{p})
	return p
}

func (p *plainInput) done() bool { return p.ctx != nil && p.ctx.Err() != nil }

// cannotEnd says the read about to start cannot be ended from here.
func (p *plainInput) cannotEnd() { p.once.Do(func() { close(p.stuck) }) }

// cutQuestion is what Read panics with to cut the question, and runCut alone recovers.
type cutQuestion struct{}

// Read reads a line, and does not return once the question is cut: huh reads on the goroutine of the form's Run.
func (p *plainInput) Read(b []byte) (int, error) {
	p.cutIfOver()
	n, err := p.lines.Read(b)
	if errors.Is(err, io.EOF) {
		panic(cutQuestion{}) //nolint:forbidigo // the one way out of huh's form, recovered by runCut
	}
	p.cutIfOver() // the line of a question that has ended is dropped
	return n, err //nolint:wrapcheck // io.Reader's callers compare io.EOF by ==
}

// cutIfOver cuts the question once the context has ended, or the input of an earlier password did.
func (p *plainInput) cutIfOver() {
	p.closePty()
	if p.done() || p.eof {
		panic(cutQuestion{}) //nolint:forbidigo // as in Read
	}
}

// Fd is the descriptor a password is read from. It does not return once the question is cut.
func (p *plainInput) Fd() uintptr {
	p.cutIfOver()
	fd, stop, end, ok := passwordPty(p.in, p.shown, &p.ptyEOF)
	if !ok {
		p.cannotEnd()
		return p.fd
	}
	unhook := func() bool { return false }
	if p.ctx != nil {
		unhook = context.AfterFunc(p.ctx, stop)
	}
	p.endPty = func() error { unhook(); return end() }
	return fd
}

func (p *plainInput) closePty() {
	if p.endPty == nil {
		return
	}
	p.gone = errors.Join(p.gone, p.endPty())
	p.endPty = nil
	p.eof = p.eof || p.ptyEOF.Load()
}

// leftBehind is whether a read that could not be ended still waits: it takes the next line, so until it has, no
// further plain question is asked.
func (s *Session) leftBehind() bool {
	over := s.left.Load()
	if over == nil {
		return false
	}
	select {
	case <-*over:
		return false
	default:
		return true
	}
}

// askPlain runs ask, which reads p, and answers huh.ErrUserAborted when the input ended with no line typed or the
// context ended. A read that cannot be ended is left behind, with the terminal's mode put back.
func (s *Session) askPlain(p *plainInput, ask func() error) error {
	left, err := s.awaitPlain(p, func() error { return runCut(ask) })
	if left {
		return huh.ErrUserAborted // p is the left read's from here on
	}
	p.closePty()
	switch {
	case p.gone != nil:
		return p.gone
	case p.done() || p.eof:
		return huh.ErrUserAborted
	}
	return err
}

// awaitPlain runs ask, and leaves it behind (left) when the context ends and its read cannot be ended.
func (s *Session) awaitPlain(p *plainInput, ask func() error) (left bool, _ error) {
	if p.ctx == nil {
		return false, ask()
	}
	mode, merr := term.GetState(p.fd)
	over := make(chan struct{})
	var err error
	var panicked any
	go func() {
		defer close(over)
		defer func() { panicked = recover() }()
		err = ask()
	}()
	select {
	case <-over:
	case <-p.ctx.Done():
		select {
		case <-over:
		case <-p.stuck:
			s.left.Store(&over)
			if merr == nil {
				_ = term.Restore(p.fd, mode) //nolint:errcheck // best effort: the question is over
			}
			return true, nil
		}
	}
	if panicked != nil {
		panic(panicked) //nolint:forbidigo // not ours: handed to the caller's goroutine, which Execute recovers
	}
	return false, err
}

// waitReader reads p's input once a read of it will not block, and ends it when the context does.
type waitReader struct{ p *plainInput }

func (w waitReader) Read(b []byte) (int, error) {
	if w.p.done() {
		return 0, io.EOF // a form's next field takes no line either
	}
	if w.p.ctx != nil {
		ready, endable := waitReadable(w.p.ctx, w.p.fd)
		if !endable {
			w.p.cannotEnd()
		}
		if !ready {
			return 0, io.EOF
		}
	}
	return w.p.in.Read(b) //nolint:wrapcheck // as the source gave it
}
