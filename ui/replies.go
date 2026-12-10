package ui

// A terminal's reply to a query ui sent, kept out of what a person types to a plain question.
//
// A program that asks a question as a plain line (accessible mode) reads the input as text. A reply to a
// query the menu sent before it, such as ESC [ ? 2027 ; 0 $ y, can arrive after the question opened, or wait
// in the input from before, and read as text it is part of the answer. The reply is read by its shape, CSI ?
// digits and semicolons, an optional $, and a final letter, and dropped whole, however the reads split it.

import "io"

// replyFilter is r without the replies in it.
type replyFilter struct {
	r    io.Reader
	held []byte // the start of what may be a reply, not yet known to be one
	out  []byte // what is ready to be read
	err  error  // what the source ended with, given once out is read
}

// maxReply is past the length of any reply: a held start longer than this is text.
const maxReply = 32

// fdReplyFilter is a replyFilter over a source that has a file descriptor, which it keeps: huh reads a
// password from the descriptor, and asks for it by this method.
type fdReplyFilter struct {
	*replyFilter
	fd uintptr
}

func (f fdReplyFilter) Fd() uintptr { return f.fd }

func dropReplies(r io.Reader) io.Reader {
	f := &replyFilter{r: r}
	if d, ok := r.(interface{ Fd() uintptr }); ok {
		return fdReplyFilter{f, d.Fd()}
	}
	return f
}

func (f *replyFilter) Read(p []byte) (int, error) {
	buf := make([]byte, 256)
	for len(f.out) == 0 && f.err == nil {
		n, err := f.r.Read(buf)
		for _, c := range buf[:n] {
			f.feed(c)
		}
		if err != nil {
			f.out = append(f.out, f.held...) // what ends the input is not a reply
			f.held, f.err = f.held[:0], err
		}
	}
	if len(f.out) == 0 {
		return 0, f.err //nolint:wrapcheck // io.Reader's contract: callers compare io.EOF by ==, so a wrapped one ends no read loop
	}
	n := copy(p, f.out)
	f.out = f.out[n:]
	return n, nil
}

func (f *replyFilter) feed(c byte) {
	f.held = append(f.held, c)
	prefix, whole := replyState(f.held)
	switch {
	case whole:
		f.held = f.held[:0]
	case prefix && len(f.held) <= maxReply:
	default:
		f.out = append(f.out, f.held[:len(f.held)-1]...)
		f.held = f.held[:0]
		if c == 0x1b { // an escape that broke off one may begin another
			f.held = append(f.held, c)
		} else {
			f.out = append(f.out, c)
		}
	}
}

// replyState is whether s is the start of a reply, ESC [ ? [0-9;]* $? letter, and whether it is the whole of one.
func replyState(s []byte) (prefix, whole bool) {
	const head = "\x1b[?"
	for i, c := range s {
		switch {
		case i < len(head):
			if c != head[i] {
				return false, false
			}
		case c >= '0' && c <= '9', c == ';':
			if s[i-1] == '$' {
				return false, false
			}
		case c == '$':
			if s[i-1] == '$' {
				return false, false
			}
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z':
			return false, i == len(s)-1
		default:
			return false, false
		}
	}
	return true, false
}
