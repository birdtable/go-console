//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"bytes"
	"fmt"
	"io"
	"sync"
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

// staleRead asks a Secret at a terminal whose input already holds queued when the question opens: the answer to a DA1
// query nobody read, with or without a key behind it. The terminal answers the query settleReplies sends two ticks past
// the grace after it is asked, and hunter2 is typed until the question returns. The delay is off the grace, not on it: a
// settle that did not flush the stale answer first would start its grace at it and end at the grace, so an own answer
// that came at the grace's end would be a race, and one past it is read into the secret every time.
func staleRead(t *testing.T, queued string) string {
	t.Helper()
	return answeredRead(t, queued, func(w io.Writer) {
		time.Sleep((settleGraceTurns + 2) * settleTick)
		_, _ = w.Write([]byte("\x1b[?4242;0$y\x1b[?62;4c")) // the answer to the settle's own query
	})
}

// answeredRead asks a Secret at a terminal whose input holds queued when the question opens, and has answer write what
// the terminal sends once it has seen the settle's query. hunter2 is typed until the question returns.
func answeredRead(t *testing.T, queued string, answer func(io.Writer), opts ...SessionOption) string {
	t.Helper()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	// The timeline, printed when the test fails: when the settle's query was seen, each byte string the terminal's side
	// wrote, and when the question returned. It shows where a slow run waited.
	var mu sync.Mutex
	var events []string
	begin := time.Now()
	note := func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, fmt.Sprintf("%7.1fms  %s", float64(time.Since(begin).Microseconds())/1000, fmt.Sprintf(format, args...)))
	}
	t.Cleanup(func() {
		if t.Failed() {
			mu.Lock()
			defer mu.Unlock()
			for _, e := range events {
				t.Log(e)
			}
		}
	})
	slave := pty.Slave()
	s := New(append([]SessionOption{Out(slave), Err(slave)}, opts...)...)
	s.in = slave
	if _, err := pty.Write([]byte(queued)); err != nil {
		t.Fatal(err)
	}
	note("the question opens, %q already in the input", queued)
	query := settleQuery
	if s.term.echoesMode {
		query = settleBareQuery
	}
	answered := make(chan struct{})
	go func() {
		var seen []byte
		buf := make([]byte, 64)
		for !bytes.Contains(seen, []byte(query)) {
			n, err := pty.Read(buf)
			if err != nil {
				return
			}
			seen = append(seen, buf[:n]...)
		}
		if string(seen) != query && s.term.echoesMode {
			t.Errorf("the terminal was sent %q, want %q alone", seen, query)
		}
		note("the terminal saw the query %q", seen)
		answer(pty)
		note("the terminal's answer is written (and the settle's own, as the test gives them)")
		close(answered)
	}()
	type result struct {
		got string
		err error
	}
	done := make(chan result, 1)
	go func() {
		got, err := s.Secret("code: ", 64)
		done <- result{got, err}
	}()
	<-answered
	for deadline := time.After(20 * time.Second); ; {
		select {
		case r := <-done:
			note("the question returned %q", r.got)
			if r.err != nil {
				t.Fatal(r.err)
			}
			return r.got
		case <-time.After(250 * time.Millisecond):
			note("hunter2 typed")
			if _, err := pty.Write([]byte("hunter2\n")); err != nil {
				t.Fatal(err)
			}
		case <-deadline:
			t.Fatal("the question did not return")
		}
	}
}

// The answer to a DA1 query nobody read, with a key behind it, is in the input when a Secret opens. The settle's
// first read ends at that answer, and the answer to its own query, which comes after the flush, is read into the
// secret, unless the input is flushed before the query is written.
//
// What it costs when this fails: a sign-in code with ESC [ ? 6 2 ; 4 c in front of it.
func TestAStaleAnswerWithAKeyBehindItIsNotReadIntoASecret(t *testing.T) {
	t.Parallel()
	if got := staleRead(t, "\x1b[?62;4cx"); got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
}

// The same answer with nothing behind it: it is in the input before the query is written, so it is no answer to
// the query, and is dropped with the rest.
//
// What it costs when this fails: a sign-in code with ESC [ ? 6 2 ; 4 c in front of it.
func TestAStaleAnswerAloneIsNotReadIntoASecret(t *testing.T) {
	t.Parallel()
	if got := staleRead(t, "\x1b[?62;4c"); got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
}

// A read the system interrupts is no input and no answer: the loop reads on, and gives up where nothing comes.
//
// What it costs when this fails: a panic, slice bounds out of range [:-1], where a question should open.
func TestAnInterruptedReadIsNotInput(t *testing.T) {
	t.Parallel()
	reads := 0
	tickedLoop(func(b []byte) (int, error) {
		reads++
		if reads == 1 {
			return -1, unix.EINTR
		}
		return copy(b, "\x1b[?4242;0$y\x1b[?62;4c"), nil
	}, settleDone)
	if reads != 2 {
		t.Errorf("read %d times, want the interrupted one and the answer", reads)
	}
	reads = 0
	tickedLoop(func([]byte) (int, error) {
		reads++
		return -1, unix.EINTR
	}, func([]byte) settleVerdict { return settleOn })
	if reads != settleReads {
		t.Errorf("an interrupt that never ends was read %d times, want %d", reads, settleReads)
	}
}

// The answer to a DA1 query someone else asked is written once the settle's query is seen, and the settle's own
// answer comes a tick later. The settle ends at its own answer, the one that names the mode only it asks, and not at
// the one in flight, so its answer is not read into the secret.
//
// What it costs when this fails: a sign-in code with ESC [ ? 4 2 4 2 ; 0 $ y ESC [ ? 6 2 ; 4 c in front of it.
func TestAnAnswerInFlightIsNotTakenForTheSettlesOwn(t *testing.T) {
	t.Parallel()
	got := answeredRead(t, "", func(w io.Writer) {
		_, _ = w.Write([]byte("\x1b[?62;4c")) // an earlier query's answer, in flight
		time.Sleep(settleTick)
		_, _ = w.Write([]byte("\x1b[?4242;0$y\x1b[?62;4c")) // the settle's own
	})
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
}

// A terminal that ignores the mode answers DA1 alone: the settle ends at it once nothing marked comes in settleGrace.
//
// What it costs when this fails: a question held for settleBound, or an answer read into it.
func TestATerminalThatIgnoresTheModeEndsAtItsDeviceAttributes(t *testing.T) {
	t.Parallel()
	took := runningTime()
	got := answeredRead(t, "", func(w io.Writer) { _, _ = w.Write([]byte("\x1b[?62;4c")) })
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
	if d := took(); d > settleBound {
		t.Errorf("the question took %v, want under %v", d, settleBound)
	}
}

// A terminal that prints the trailing p of a mode query (Terminal.app, GNU screen) is asked DA1 alone, as it was
// before the mark, and the settle ends at the DA1 answer at once: no mode query is written to it.
//
// What it costs when this fails: a p on the screen in front of every password prompt.
func TestATerminalThatEchoesTheModeQueryIsAskedDeviceAttributesAlone(t *testing.T) {
	t.Parallel()
	took := runningTime()
	got := answeredRead(t, "", func(w io.Writer) { _, _ = w.Write([]byte("\x1b[?62;4c")) }, On(Terminal{echoesMode: true}))
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
	if d := took(); d > settleBound {
		t.Errorf("the question took %v, want under %v", d, settleBound)
	}
}

// At a terminal that prints the trailing p of a mode query (Terminal.app, GNU screen) an answer in flight is written once
// the settle's DA1 is seen, and the settle's own a tick later. The settle ends the way it does at a terminal that ignores
// the mode: the first DA1 answer starts the grace, and the own answer inside it is read and dropped, not read into the secret.
//
// What it costs when this fails: a sign-in code with ESC [ ? 6 2 ; 4 c in front of it, at macOS's own terminal.
func TestAnAnswerInFlightAtAnEchoingTerminalIsNotTakenForTheSettlesOwn(t *testing.T) {
	t.Parallel()
	got := answeredRead(t, "", func(w io.Writer) {
		_, _ = w.Write([]byte("\x1b[?62;4c")) // an earlier query's answer, in flight
		time.Sleep(settleTick)
		_, _ = w.Write([]byte("\x1b[?62;4c")) // the settle's own, DA1 alone
	}, On(Terminal{echoesMode: true}))
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
}

// A session whose Clock is fixed, as a program's does that makes output that repeats, still ends the settle: the grace and
// the bound are not the session's clock's, which a caller sets. A terminal answers DA1 alone, as one that ignores the mode.
//
// What it costs when this fails: a question that never opens, or one held until the bound, at a terminal a fixed clock was given to.
func TestAFrozenSessionClockDoesNotHoldTheSettle(t *testing.T) {
	t.Parallel()
	fixed := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	took := runningTime()
	got := answeredRead(t, "", func(w io.Writer) { _, _ = w.Write([]byte("\x1b[?62;4c")) }, Clock(func() time.Time { return fixed }))
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
	if d := took(); d > settleBound {
		t.Errorf("the question took %v, want under %v", d, settleBound)
	}
}

// runningTime starts a count of the time this process ran, and returns what ends it and reads it: the time since, less
// every stretch in which a 10 ms tick of its own came more than 50 ms late. A test that says a settle ended before its
// bound is about what the settle waited for, and a runner that did not run the process for seconds is not the settle
// waiting.
func runningTime() func() time.Duration {
	const tick, late = 10 * time.Millisecond, 50 * time.Millisecond
	begin := time.Now()
	var mu sync.Mutex
	var lost time.Duration
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		tk := time.NewTicker(tick)
		defer tk.Stop()
		last := time.Now()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				at := time.Now()
				if gap := at.Sub(last); gap > late {
					mu.Lock()
					lost += gap - tick
					mu.Unlock()
				}
				last = at
			}
		}
	}()
	return func() time.Duration {
		d := time.Since(begin)
		select {
		case <-stop:
		default:
			close(stop)
		}
		<-stopped
		mu.Lock()
		defer mu.Unlock()
		return d - lost
	}
}

// A process that stood still past the bound, between the query and its first read, still reads what the terminal
// answered while it stood: the bound is how long a terminal is silent, and a stall of the process is not silence.
//
// What it costs when this fails: on a slow runner the settle ends with the terminal's answer unread in the input, and it
// is read into the password, 18 bytes or more for the 7 typed.
func TestAStalledSettleReadsTheAnswerWaitingInTheInput(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	calls := 0
	now := func() time.Time { // the first reading is the start, every later one is past the bound: the process stood still
		calls++
		if calls == 1 {
			return start
		}
		return start.Add(settleBound + time.Second)
	}
	reads := 0
	var seen []byte
	settleLoop(func(b []byte) (int, error) {
		reads++
		return copy(b, ownAnswer), nil
	}, func(b []byte) settleVerdict {
		seen = append(seen[:0], b...)
		return settleDone(b)
	}, now)
	if reads == 0 || string(seen) != ownAnswer {
		t.Errorf("read %d times and saw %q, want the answer waiting in the input read", reads, seen)
	}
}
