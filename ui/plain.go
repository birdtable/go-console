package ui

// A plain question at a terminal: its read ends with the run's context, and an end of input is no answer, also one
// after text with no line end. Either way the question is cut: the read leaves huh's form, which would go on at an
// end of input. Input that is no terminal is read as it is.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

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

	open   func() (*os.File, *os.File, error) // what PasswordPty gave, or nil
	noPty  error                              // why the password was not asked
	prompt func()                             // puts Secret's prompt, once the password can be read
	endPty func() error
	ptyEOF atomic.Bool
	gone   error
	eof    bool // the password's input ended
	stuck  chan struct{}
	once   sync.Once

	// Of a read that may be left behind, between its goroutine and the caller's.
	mu   sync.Mutex
	busy bool // a line was taken in time, and the form is checking it
	left bool // the question is over: no line is taken
	held bool // a password read is up that is not left behind: it is waited for
}

func (s *Session) plainInput(in io.Reader, fd uintptr) *plainInput {
	p := &plainInput{in: in, fd: fd, shown: s.termWriter(), open: s.openPty, stuck: make(chan struct{})}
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

// reading says a line is about to be read, and does not return once the question was left.
func (p *plainInput) reading() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.left {
		panic(cutQuestion{}) //nolint:forbidigo // as in Read
	}
	p.busy = false
}

// took says a line was taken and is the form's to check, and does not return for one that came late.
func (p *plainInput) took() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.left || p.done() {
		panic(cutQuestion{}) //nolint:forbidigo // as in Read
	}
	p.busy = true
}

// leave marks the question left, once no line of it is being checked, so that the caller's validator and variable are
// not touched after. It is false when the read's goroutine ended first.
func (p *plainInput) leave(over <-chan struct{}) bool {
	for {
		p.mu.Lock()
		if !p.busy && !p.held {
			p.left = true
			p.mu.Unlock()
			return true
		}
		p.mu.Unlock()
		select {
		case <-over:
			return false
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// formOut is a plain form's output. huh takes a password's line itself, past Read, and writes a newline before the
// validator sees it: there it is taken, or dropped as late. A write that ends no line is a prompt, and a read follows.
type formOut struct {
	p *plainInput
	w io.Writer
}

func (o formOut) Write(b []byte) (int, error) {
	select {
	case <-o.p.stuck: // only a read that may be left behind is watched
		switch {
		case string(b) == "\n":
			o.p.took()
		case !bytes.HasSuffix(b, []byte("\n")):
			o.p.reading()
		}
	default:
	}
	return o.w.Write(b) //nolint:wrapcheck // as the writer gave it
}

// Read reads a line, and does not return once the question is cut: huh reads on the goroutine of the form's Run.
func (p *plainInput) Read(b []byte) (int, error) {
	p.cutIfOver()
	p.hold(false)
	p.reading()
	n, err := p.lines.Read(b)
	if errors.Is(err, io.EOF) {
		panic(cutQuestion{}) //nolint:forbidigo // the one way out of huh's form, recovered by runCut
	}
	p.cutIfOver() // the line of a question that has ended is dropped
	if bytes.IndexByte(b[:n], '\n') >= 0 {
		p.took()
	}
	return n, err //nolint:wrapcheck // io.Reader's callers compare io.EOF by ==
}

// hold says whether a password read is up that is waited for.
func (p *plainInput) hold(held bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.held = held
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
	fd, stop, end, err := passwordPty(p.in, p.shown, p.open, &p.ptyEOF)
	if err != nil {
		p.noPty = err
		panic(cutQuestion{}) //nolint:forbidigo // as in Read: before any prompt, and huh would drop an error here
	}
	if stop != nil { // before the prompt: a writer that panics still has the pty closed
		unhook := func() bool { return false }
		if p.ctx != nil {
			unhook = context.AfterFunc(p.ctx, stop)
		}
		p.endPty = func() error { unhook(); return end() }
	}
	if p.prompt != nil {
		p.prompt()
	}
	if stop == nil {
		p.hold(!leavesPasswordRead) // before cannotEnd: a read that is waited for is never left behind
		p.cannotEnd()               // either way, a line that comes late is dropped
		p.reading()                 // no line of this field is taken yet, and a form with its own output says so nowhere else
		return p.fd
	}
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
	var left bool
	defer func() { // a panic in ask closes the password's pty too
		if !left { // else p is the left read's
			p.closePty()
		}
	}()
	left, err := s.awaitPlain(p, func() error { return runCut(ask) })
	if left {
		return huh.ErrUserAborted // p is the left read's from here on
	}
	p.closePty()
	switch {
	case p.gone != nil:
		return p.gone
	case p.noPty != nil:
		return p.noPty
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
	var stack []byte
	go func() {
		defer close(over)
		defer func() {
			if panicked = recover(); panicked != nil {
				stack = debug.Stack() // the caller's goroutine panics again, where this one is not named
			}
		}()
		err = ask()
	}()
	select {
	case <-over:
	case <-p.ctx.Done():
		select {
		case <-over:
		case <-p.stuck:
			if !p.leave(over) {
				break
			}
			s.left.Store(&over)
			if merr == nil {
				_ = term.Restore(p.fd, mode) //nolint:errcheck // best effort: the question is over
			}
			return true, nil
		}
	}
	if panicked != nil {
		_, _ = fmt.Fprintf(s.errW(), "a plain question panicked:\n%s\n", stack)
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
