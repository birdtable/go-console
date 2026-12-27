package ui

// The input a password is read from as a line, once the settle has been made.
//
// A reply that comes after the settle ended with no answer is read into the password by huh, which reads the
// descriptor itself, past dropReplies. In that case only, the descriptor huh reads is a pty's: ui reads the
// terminal through dropReplies into the pty the program's PasswordPty opens (filterTTY), and the line is read from the pty's
// other end.

import (
	"cmp"
	"errors"
	"io"
)

// errTerminalGone is what a question ends with when its terminal hung up.
var errTerminalGone = errors.New("the terminal is gone")

// lineInput settles the input and returns what to read a password line from, and what ends it, with an error when
// the terminal went. It is the input itself unless the settle ended with no answer. A terminal that is read is watched
// for a hang-up, whichever it is.
func (s *Session) lineInput() (io.Reader, func() error) {
	in, end := s.inR(), func() error { return nil }
	if !s.settleReplies() {
		in, end = filterTTY(in, cmp.Or(s.termWriter(), io.Discard), s.openPty)
	}
	f, ok := in.(fder)
	if !ok || !isTerminal(in) {
		return in, end
	}
	unwatch := guardGone(int(f.Fd()))
	return in, func() error {
		watched := unwatch()
		return cmp.Or(watched, end())
	}
}
