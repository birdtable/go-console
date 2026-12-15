//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
)

// A reply to an earlier query that is in the input when a password question is about to open, here written
// to it after the query settleReplies sends and before the terminal's answer to that, is gone once settleReplies
// returns, and the password read after it holds what was typed and nothing else. A key typed ahead of the question
// goes with it.
//
// What it costs when this fails: a password with ESC [ ? 2027 ; 0 $ y in front of it, 18 bytes for 7 typed.
func TestASettledTerminalReadsAPasswordWithoutTheReplyInFlight(t *testing.T) {
	t.Parallel()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	slave := pty.Slave()
	s := New(Out(slave), Err(slave))
	s.in = slave
	if _, err := pty.Write([]byte("ahead")); err != nil { // typed before the question
		t.Fatal(err)
	}
	asked := make(chan struct{})
	go func() { // the terminal: it sees the query, and answers the reply in flight and then the query's own
		var seen []byte
		buf := make([]byte, 64)
		for !bytes.Contains(seen, []byte(settleQuery)) {
			n, err := pty.Read(buf)
			if err != nil {
				return
			}
			seen = append(seen, buf[:n]...)
		}
		_, _ = pty.Write([]byte("\x1b[?2027;0$y\x1b[?62;4c"))
		close(asked)
	}()
	settled := make(chan struct{})
	go func() {
		s.settleReplies()
		close(settled)
	}()
	select {
	case <-settled:
	case <-time.After(10 * time.Second):
		t.Fatal("settleReplies did not return")
	}
	select {
	case <-asked:
	default:
		t.Fatal("settleReplies returned before the terminal had been asked")
	}
	if _, err := pty.Write([]byte("hunter2\n")); err != nil {
		t.Fatal(err)
	}
	got, err := term.ReadPassword(slave.Fd())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hunter2" {
		t.Errorf("the password read is %q, want %q", got, "hunter2")
	}
}
