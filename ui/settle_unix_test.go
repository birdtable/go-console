//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
	"golang.org/x/sys/unix"           //nolint:depguard // the test names the error a read is interrupted with (arch.ports.24)
)

// settledRead runs read at a terminal with a reply to an earlier query and "ahead" typed before it, in the input
// when the question opens. The terminal answers the query settleReplies sends with the reply in flight and then
// the answer to it; hunter2 is typed once it has been asked, or after a moment where it never is.
func settledRead(t *testing.T, read func(*Session) (string, error)) string {
	t.Helper()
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
	go func() {
		var seen []byte
		buf := make([]byte, 64)
		for !bytes.Contains(seen, []byte(settleQuery)) {
			n, err := pty.Read(buf)
			if err != nil {
				return
			}
			seen = append(seen, buf[:n]...)
		}
		_, _ = pty.Write([]byte("\x1b[?2027;0$y\x1b[?62;4chunter2\n")) // a key typed right behind the answer, in the same read
		close(asked)
	}()
	type result struct {
		got string
		err error
	}
	done := make(chan result, 1)
	go func() {
		got, err := read(s)
		done <- result{got, err}
	}()
	select {
	case <-asked:
	case <-time.After(time.Second): // a question that never asks the terminal
	}
	// The line is typed again until the question returns: what is typed while the settle still reads, or before its
	// flush, is dropped as it is meant to be, and the question takes the first line that stays. A line left over
	// is never read.
	for deadline := time.After(20 * time.Second); ; {
		select {
		case r := <-done:
			if r.err != nil {
				t.Fatal(r.err)
			}
			return r.got
		case <-time.After(250 * time.Millisecond):
			if _, err := pty.Write([]byte("hunter2\n")); err != nil {
				t.Fatal(err)
			}
		case <-deadline:
			t.Fatal("the question did not return")
		}
	}
}

// A reply to an earlier query that is in the input when a password question is about to open, here written
// to it after the query settleReplies sends and before the terminal's answer to that, is gone once settleReplies
// returns, and the password read after it holds what was typed and nothing else. A key typed ahead of the question
// goes with it.
//
// What it costs when this fails: a password with ESC [ ? 2027 ; 0 $ y in front of it, 18 bytes for 7 typed.
func TestASettledTerminalReadsAPasswordWithoutTheReplyInFlight(t *testing.T) {
	t.Parallel()
	got := settledRead(t, func(s *Session) (string, error) {
		s.settleReplies()
		b, err := term.ReadPassword(s.in.(fder).Fd())
		return string(b), err
	})
	if got != "hunter2" {
		t.Errorf("the password read is %q, want %q", got, "hunter2")
	}
}

// A Secret asked at a terminal is read without a reply to an earlier query in front of it, as a password is.
//
// What it costs when this fails: a sign-in code with ESC [ ? 2027 ; 0 $ y in front of it, or refused as
// over its length.
func TestASecretIsReadWithoutTheReplyInFlight(t *testing.T) {
	t.Parallel()
	got := settledRead(t, func(s *Session) (string, error) { return s.Secret("code: ", 64) })
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
}

// A read the system interrupts is no input and no answer: the loop reads on, and gives up where nothing comes.
//
// What it costs when this fails: a panic, slice bounds out of range [:-1], where a question should open.
func TestAnInterruptedReadIsNotInput(t *testing.T) {
	t.Parallel()
	reads := 0
	settleLoop(func(b []byte) (int, error) {
		reads++
		if reads == 1 {
			return -1, unix.EINTR
		}
		return copy(b, "\x1b[?62;4c"), nil
	}, hasDA1)
	if reads != 2 {
		t.Errorf("read %d times, want the interrupted one and the answer", reads)
	}
	reads = 0
	settleLoop(func([]byte) (int, error) {
		reads++
		return -1, unix.EINTR
	}, func([]byte) bool { return false })
	if reads != settleReads {
		t.Errorf("an interrupt that never ends was read %d times, want %d", reads, settleReads)
	}
}
