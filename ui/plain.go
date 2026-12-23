package ui

// A plain line question at a terminal: its read ends with the run's context, and an end of input with no line typed
// is no answer. Either way the question is cut: the read leaves huh's form, which would go on at an end of input.
// Input that is no terminal is read as it is.

import (
	"context"
	"errors"
	"io"
)

// plainInput is what a plain question reads. A line is read through Read. huh asks Fd only to read a password,
// past Read, and that read is not ended.
type plainInput struct {
	ctx   context.Context // the run's, nil outside Execute
	in    io.Reader
	lines io.Reader
	fd    uintptr
	cut   bool // the context ended before a line could be read
	open  bool // what was read last has no line end
}

func (s *Session) plainInput(in io.Reader, fd uintptr) *plainInput {
	p := &plainInput{in: in, fd: fd}
	if ctx := s.asking.Load(); ctx != nil {
		p.ctx = *ctx
	}
	p.lines = dropReplies(waitReader{p})
	return p
}

// cutQuestion is what Read panics with to cut the question, and runCut alone recovers.
type cutQuestion struct{}

// Read reads a line, and does not return once the question is cut: huh reads on the goroutine of the form's Run.
func (p *plainInput) Read(b []byte) (int, error) {
	n, err := p.lines.Read(b)
	switch {
	case p.cut:
		panic(cutQuestion{}) //nolint:forbidigo // the one way out of huh's form, recovered by runCut
	case n > 0:
		p.open = b[n-1] != '\n'
	case errors.Is(err, io.EOF):
		if !p.open {
			panic(cutQuestion{}) //nolint:forbidigo // as above
		}
		p.open = false
	}
	return n, err //nolint:wrapcheck // io.Reader's callers compare io.EOF by ==
}

// Fd is the descriptor a password is read from.
func (p *plainInput) Fd() uintptr { return p.fd }

// waitReader reads p's input once a read of it will not block, and ends it when the context does.
type waitReader struct{ p *plainInput }

func (w waitReader) Read(b []byte) (int, error) {
	if ctx := w.p.ctx; ctx != nil && (ctx.Err() != nil || !waitReadable(ctx, w.p.fd)) {
		w.p.cut = true
		return 0, io.EOF
	}
	return w.p.in.Read(b) //nolint:wrapcheck // as the source gave it
}
