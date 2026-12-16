package ui

// The input a password is read from as a line, once the settle has been made.
//
// A reply that comes after the settle ended with no answer is read into the password by huh, which reads the
// descriptor itself, past dropReplies. In that case only, the descriptor huh reads is a pty's: ui reads the
// terminal through dropReplies into the pty (filterTTY), and the line is read from the pty's other end.

import (
	"cmp"
	"errors"
	"io"
)

// errTerminalGone is what a question ends with when its terminal hung up.
var errTerminalGone = errors.New("the terminal is gone")

// lineInput settles the input and returns what to read a password line from, and what ends it. It is the input
// itself unless the settle ended with no answer.
func (s *Session) lineInput() (io.Reader, func() error) {
	in := s.inR()
	if s.settleReplies() {
		return in, func() error { return nil }
	}
	return filterTTY(in, cmp.Or(s.termWriter(), io.Discard))
}
