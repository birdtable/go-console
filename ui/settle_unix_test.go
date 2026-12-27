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

	ptyopen "github.com/birdtable/go-console/pty"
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
	s := New(Out(slave), Err(slave), PasswordPty(ptyopen.Open))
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
// query nobody read, with or without a key behind it. The terminal answers the query settleReplies sends two reads past
// the grace, on the settle's own reads, and hunter2 is typed until the question returns. The delay is off the grace, not
// on it: a settle that did not flush the stale answer first would start its grace at it and end at the grace, so an own
// answer at the grace's end would be on the edge, and one past it is read into the secret every time.
func staleRead(t *testing.T, queued string) string {
	t.Helper()
	return pacedRead(t, queued, map[int]string{settleGraceTurns + 2: ownAnswer})
}

// pacedRead asks a Secret as answeredRead does, at a terminal whose side goes by the settle's reads and not by the wall
// clock: writes[n] is written before the settle's nth read, on the settle's own goroutine, and the settle's clock moves
// half a tick each time it is read, which settleLoop does once at its start and then before and after each read. So a
// tick passes per read however slow the runner is, and what one read is given, the settle has read and judged before the
// next is written. What a settle that ended sooner did not reach is written once the question is shown.
func pacedRead(t *testing.T, queued string, writes map[int]string, opts ...SessionOption) string {
	t.Helper()
	return readSecret(t, queued, nil, writes, opts...)
}

// answeredRead asks a Secret at a terminal whose input holds queued when the question opens, and has answer write what
// the terminal sends once it has seen the settle's query. hunter2 is typed until the question returns.
func answeredRead(t *testing.T, queued string, answer func(io.Writer), opts ...SessionOption) string {
	t.Helper()
	return readSecret(t, queued, answer, nil, opts...)
}

// readSecret is answeredRead, with answer, or pacedRead, with writes.
func readSecret(t *testing.T, queued string, answer func(io.Writer), writes map[int]string, opts ...SessionOption) string {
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
	s := New(append([]SessionOption{Out(slave), Err(slave), PasswordPty(ptyopen.Open)}, opts...)...)
	s.in = slave
	if _, err := pty.Write([]byte(queued)); err != nil {
		t.Fatal(err)
	}
	note("the question opens, %q already in the input", queued)
	query := settleQuery
	if s.term.echoesMode {
		query = settleBareQuery
	}
	var paced sync.Mutex // guards writes: the settle's goroutine takes from it, and past the settle's end the terminal's
	write := func(read int) {
		paced.Lock()
		defer paced.Unlock()
		if b, ok := writes[read]; ok {
			delete(writes, read)
			note("the terminal writes %q for read %d of the settle", b, read)
			_, _ = pty.Write([]byte(b))
		}
	}
	if writes != nil {
		at, calls := time.Time{}, 0
		s.settleNow = func() time.Time {
			if calls++; calls%2 == 0 {
				write(calls / 2)
			}
			at = at.Add(settleTick / 2)
			return at
		}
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
		if writes == nil {
			answer(pty)
		} else {
			for !bytes.Contains(seen, []byte("code: ")) {
				n, err := pty.Read(buf)
				if err != nil {
					return
				}
				seen = append(seen, buf[:n]...)
			}
			for read := range settleReads { // in the order of the reads
				write(read)
			}
		}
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
	got := pacedRead(t, "", map[int]string{
		1: staleAnswer, // an earlier query's answer, in flight
		2: ownAnswer,   // the settle's own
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
	got := answeredRead(t, "", func(w io.Writer) { _, _ = w.Write([]byte("\x1b[?62;4c")) })
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
}

// A terminal that prints the trailing p of a mode query (Terminal.app, GNU screen) is asked DA1 alone, as it was
// before the mark, and the settle ends at the DA1 answer at once: no mode query is written to it.
//
// What it costs when this fails: a p on the screen in front of every password prompt.
func TestATerminalThatEchoesTheModeQueryIsAskedDeviceAttributesAlone(t *testing.T) {
	t.Parallel()
	got := answeredRead(t, "", func(w io.Writer) { _, _ = w.Write([]byte("\x1b[?62;4c")) }, On(Terminal{echoesMode: true}))
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
}

// At a terminal that prints the trailing p of a mode query (Terminal.app, GNU screen) an answer in flight is written once
// the settle's DA1 is seen, and the settle's own a tick later. The settle ends the way it does at a terminal that ignores
// the mode: the first DA1 answer starts the grace, and the own answer inside it is read and dropped, not read into the secret.
//
// What it costs when this fails: a sign-in code with ESC [ ? 6 2 ; 4 c in front of it, at macOS's own terminal.
func TestAnAnswerInFlightAtAnEchoingTerminalIsNotTakenForTheSettlesOwn(t *testing.T) {
	t.Parallel()
	got := pacedRead(t, "", map[int]string{
		1: staleAnswer, // an earlier query's answer, in flight
		2: staleAnswer, // the settle's own, DA1 alone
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
	got := answeredRead(t, "", func(w io.Writer) { _, _ = w.Write([]byte("\x1b[?62;4c")) }, Clock(func() time.Time { return fixed }))
	if got != "hunter2" {
		t.Errorf("the secret read is %q, want %q", got, "hunter2")
	}
	if at := New(Clock(func() time.Time { return fixed })).settleClock(); at.Equal(fixed) {
		t.Errorf("the settle's clock reads the session's fixed time %v", fixed)
	}
}

// settleSpan is how long, on the settle's own clock, settleLoop runs over arrivals: a read that finds nothing takes a
// tick and one that finds input arrivalCost, as a terminal read does. What a slow runner does to the wall clock is
// not in it, so a test of it holds on any machine.
func settleSpan(arrivals []string, done func([]byte) settleVerdict) time.Duration {
	var at time.Time
	start := at
	reads := 0
	settleLoop(func(b []byte) (int, error) {
		if reads < len(arrivals) {
			n := copy(b, arrivals[reads])
			reads++
			at = at.Add(arrivalCost)
			return n, nil
		}
		reads++
		at = at.Add(settleTick)
		return 0, nil
	}, done, func() time.Time { return at })
	return at.Sub(start)
}

// The settle ends at the grace after a DA1 answer that the mode did not come with, and at the settle's own answer at
// once, never past the bound; one that hears nothing ends at the bound, and keys that never stop end at it too.
//
// What it costs when this fails: a question held for settleBound at a terminal that ignores the mode, or a question
// held for ever by a stuck key.
func TestTheSettleEndsAtTheGraceAndNeverPastTheBound(t *testing.T) {
	t.Parallel()
	keys := make([]string, 4*settleReads)
	for i := range keys {
		keys[i] = "k"
	}
	for name, c := range map[string]struct {
		arrivals []string
		want     time.Duration
		slack    time.Duration
	}{
		"a terminal that ignores the mode, DA1 alone": {[]string{staleAnswer}, arrivalCost + settleGraceTurns*settleTick, 0},
		"the settle's own answer":                     {[]string{ownAnswer}, arrivalCost, 0},
		"a terminal that never answers":               {nil, settleBound, 0},
		"keys that never stop":                        {keys, settleBound, arrivalCost},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := settleSpan(c.arrivals, settleDone)
			if got < c.want || got > c.want+c.slack {
				t.Errorf("the settle ran %v on its clock, want %v (to %v at most)", got, c.want, c.want+c.slack)
			}
		})
	}
}
