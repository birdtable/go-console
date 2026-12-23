package ui

// A plain line question at a terminal: its read ends with the run's context. Input that is no terminal is read as
// it is.

import (
	"context"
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
}

func (s *Session) plainInput(in io.Reader, fd uintptr) *plainInput {
	p := &plainInput{in: in, fd: fd}
	if ctx := s.asking.Load(); ctx != nil {
		p.ctx = *ctx
	}
	p.lines = dropReplies(waitReader{p})
	return p
}

func (p *plainInput) Read(b []byte) (int, error) {
	n, err := p.lines.Read(b)
	if p.cut {
		return 0, io.EOF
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
