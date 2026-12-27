//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/term"
	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
	"golang.org/x/sys/unix"           //nolint:depguard // the test reads the pty's mode (arch.ports.24)

	ptyopen "github.com/birdtable/go-console/pty"
)

// lateRead asks a Secret at a terminal that never answers the settle's query, and writes writes (a pause between
// each) once the question is open, which is after the settle ended at its bound: what a terminal that answers late,
// or a person, sends then. It is what the question read.
func lateRead(t *testing.T, writes ...string) string {
	t.Helper()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	slave := pty.Slave()
	s := New(Out(slave), Err(slave), PasswordPty(ptyopen.Open))
	s.in = slave
	go func() {
		var seen []byte
		buf := make([]byte, 64)
		for !bytes.Contains(seen, []byte("code: ")) { // the prompt is written when the question is open
			n, err := pty.Read(buf)
			if err != nil {
				return
			}
			seen = append(seen, buf[:n]...)
		}
		for _, w := range writes {
			_, _ = pty.Write([]byte(w))
			time.Sleep(50 * time.Millisecond)
		}
	}()
	got, err := s.Secret("code: ", 64)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A terminal's reply that comes after the settle ended with no answer, however it sits among what was typed and
// however the reads split it, is not part of the line, and every other byte of it is kept, a lone ESC too.
//
// What it costs when this fails: a password or a code read with a reply to a terminal query in it, 18 or 31 bytes
// for 7 typed, on a runner or a link that is slow to answer.
func TestAReplyAfterTheSettleEndedIsNotPartOfTheLine(t *testing.T) {
	t.Parallel()
	const don, da1 = "\x1b[?4242;0$y", "\x1b[?62;1;6;22c"
	for name, c := range map[string]struct {
		writes []string
		want   string
	}{
		"before the typed bytes":  {[]string{don + da1, "hunter2\n"}, "hunter2"},
		"between the typed bytes": {[]string{"hun", don, "ter", da1, "2\n"}, "hunter2"},
		"after the typed bytes":   {[]string{"hunter2", don + da1, "\n"}, "hunter2"},
		"split across reads":      {[]string{"hunter2" + don[:5], don[5:] + da1[:4], da1[4:] + "\n"}, "hunter2"},
		"a lone ESC and a CSI":    {[]string{"a\x1bb\x1b[1;2Hc\n"}, "a\x1bb\x1b[1;2Hc"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := lateRead(t, c.writes...); got != c.want {
				t.Errorf("the line read is %q, want %q", got, c.want)
			}
		})
	}
}

// lateTerminal is a session at a terminal that never answers the settle's query, and what it has shown so far.
func lateTerminal(t *testing.T) (s *Session, master *xpty.UnixPty, screen func() string) {
	t.Helper()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	s = New(Out(pty.Slave()), Err(pty.Slave()), PasswordPty(ptyopen.Open))
	s.in = pty.Slave()
	var mu sync.Mutex
	var shown []byte
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := pty.Read(buf)
			mu.Lock()
			shown = append(shown, buf[:n]...)
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s, pty, func() string {
		mu.Lock()
		defer mu.Unlock()
		return string(shown)
	}
}

// waitFor is whether what holds within a few seconds.
func waitFor(what func() bool) bool {
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if what() {
			return true
		}
	}
	return what()
}

// A plain answer read through the layer is shown as it is typed, and a password is not: the terminal's own echo is
// off while the layer reads it, so what is shown is the pty's, which a plain line read leaves on and a password's
// turns off.
//
// What it costs when this fails: a person who types an answer to an accessible question at a terminal that was slow
// to answer sees nothing of it, or sees a password.
func TestALineReadThroughTheLayerEchoesAnAnswerAndNotAPassword(t *testing.T) {
	t.Parallel()
	t.Run("a plain answer", func(t *testing.T) {
		t.Parallel()
		s, master, screen := lateTerminal(t)
		in, end := s.lineInput()
		defer end()
		_, _ = master.Write([]byte("visible\n"))
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil || line != "visible\n" {
			t.Fatalf("the line read is %q (%v)", line, err)
		}
		if !waitFor(func() bool { return strings.Contains(screen(), "visible") }) {
			t.Errorf("what was typed was not shown: %q", screen())
		}
	})
	t.Run("a password", func(t *testing.T) {
		t.Parallel()
		s, master, screen := lateTerminal(t)
		in, end := s.lineInput()
		defer end()
		fd := int(in.(fder).Fd())
		go func() { // typed once the read has turned the pty's echo off
			waitFor(func() bool {
				x, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
				return err == nil && x.Lflag&unix.ECHO == 0
			})
			_, _ = master.Write([]byte("hunter2\n"))
		}()
		b, err := term.ReadPassword(uintptr(fd))
		if err != nil || string(b) != "hunter2" {
			t.Fatalf("the password read is %q (%v)", b, err)
		}
		time.Sleep(200 * time.Millisecond)
		if strings.Contains(screen(), "hunter2") {
			t.Errorf("the password was shown: %q", screen())
		}
	})
}

// A terminal that answered the settle runs as it did: no pty, the input is the one the session had.
//
// What it costs when this fails: a pty and a goroutine on every accessible question, at every terminal.
func TestATerminalThatAnsweredTheSettleIsReadWithNoPty(t *testing.T) {
	t.Parallel()
	s, master, screen := lateTerminal(t)
	go func() {
		waitFor(func() bool { return strings.Contains(screen(), settleQuery) })
		_, _ = master.Write([]byte(ownAnswer))
	}()
	in, end := s.lineInput()
	defer end()
	if in != io.Reader(s.in) {
		t.Errorf("the input read from is %T, not the session's own", in)
	}
}

// A line read through the layer is edited as the terminal itself would edit it: the pty the question reads is given
// the mode the terminal was found in, so the erase key, and what it takes off, are the terminal's.
//
// What it costs when this fails: a person who backspaces over a character, or uses the erase key their terminal has,
// gets a line with a stray byte or a key in it, at the terminals that were slow to answer only.
func TestALineReadThroughTheLayerIsEditedAsTheTerminalEditsIt(t *testing.T) {
	t.Parallel()
	whole := "ax\n" // a system with no flag for it erases a byte, as the terminal does there
	if iutf8 == 0 {
		whole = "a\xc3x\n"
	}
	for _, row := range []struct {
		name  string
		mode  func(*unix.Termios)
		typed string
		want  string
	}{
		{"a multi-byte character erased, utf-8 on", func(x *unix.Termios) { x.Iflag |= iutf8 }, "aé\x7fx\n", whole},
		{"an erase key that is not DEL", func(x *unix.Termios) { x.Cc[unix.VERASE] = 0x08 }, "ab\x08c\n", "ac\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			s, master, _ := lateTerminal(t)
			fd := int(master.Slave().Fd())
			x, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
			if err != nil {
				t.Fatal(err)
			}
			row.mode(x)
			if err := unix.IoctlSetTermios(fd, ioctlSetTermios, x); err != nil {
				t.Fatal(err)
			}
			in, end := s.lineInput()
			defer end()
			_, _ = master.Write([]byte(row.typed))
			line, err := bufio.NewReader(in).ReadString('\n')
			if err != nil || line != row.want {
				t.Errorf("the line read is %q (%v), want %q", line, err, row.want)
			}
		})
	}
}

// A terminal that goes away while a line is waited for ends the read with an error, and takes no more of the
// processor than a wait.
//
// What it costs when this fails: a form whose terminal is gone never returns, and its reader spins a core.
func TestALineReadThroughTheLayerEndsWhenTheTerminalIsGone(t *testing.T) {
	t.Parallel()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	var asked atomic.Int32
	shownOn := queries{pty.Slave(), &asked}
	s := New(Out(shownOn), Err(shownOn), PasswordPty(ptyopen.Open))
	s.in = pty.Slave()
	quit, drained := make(chan struct{}), make(chan struct{})
	go func() { // the terminal's screen, read in a way that can be stopped, so the master can go
		defer close(drained)
		_, _ = io.Copy(io.Discard, pollReader{int(pty.Master().Fd()), quit})
	}()
	in, end := s.lineInput()
	defer end()
	done := make(chan error, 1)
	go func() {
		_, err := bufio.NewReader(in).ReadString('\n')
		done <- err
	}()
	time.Sleep(300 * time.Millisecond)
	close(quit)
	<-drained
	_ = pty.Master().Close()
	select {
	case err := <-done:
		if err == nil {
			t.Error("the read ended with no error")
		}
	case <-time.After(6 * time.Second): // tells a read that never ends, not a slow runner
		t.Error("the read did not end when the terminal went")
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("%d settles, want the one before the read", n)
	}
}

// typeKey types the byte k at the terminal.
func typeKey(k byte) func(*xpty.UnixPty) error {
	return func(m *xpty.UnixPty) error {
		if _, err := m.Write([]byte{k}); err != nil {
			return fmt.Errorf("type %#x: %w", k, err)
		}
		return nil
	}
}

// A key or a flush that empties the terminal's input while a line is waited for is not a terminal that went: the
// read waits on, and the line typed next is read, a password too, with no error.
//
// What it costs when this fails: a person who types ^C or ^Z at a question the program is still to finish has it
// answered by nobody, or a password that is never read, at a terminal that is there.
func TestALineReadThroughTheLayerWaitsOnWhenTheInputIsFlushed(t *testing.T) {
	t.Parallel()
	for _, event := range []struct {
		name string
		do   func(master *xpty.UnixPty) error
	}{
		{"^C", typeKey(0x03)},
		{"^Z", typeKey(0x1a)},
		{"a flush from outside", func(m *xpty.UnixPty) error { flushInput(int(m.Slave().Fd())); return nil }},
	} {
		for _, secret := range []bool{false, true} {
			name := event.name + " at a question"
			if secret {
				name = event.name + " at a password"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				s, master, _ := lateTerminal(t)
				in, end := s.lineInput()
				defer end()
				type result struct {
					line string
					err  error
				}
				got := make(chan result, 1)
				go func() {
					if secret {
						b, err := term.ReadPassword(in.(fder).Fd())
						got <- result{string(b), err}
						return
					}
					line, err := bufio.NewReader(in).ReadString('\n')
					got <- result{strings.TrimSpace(line), err}
				}()
				for i := range 120 { // events over about two seconds, at no fixed phase of the read's tick
					if err := event.do(master); err != nil {
						t.Fatal(err)
					}
					time.Sleep(time.Duration(9+i%7) * time.Millisecond)
				}
				_, _ = master.Write([]byte("hunter2\n"))
				select {
				case r := <-got:
					if r.err != nil || r.line != "hunter2" {
						t.Errorf("the line read is %q (%v), want hunter2", r.line, r.err)
					}
				case <-time.After(5 * time.Second):
					t.Error("the line typed after the events was not read")
				}
			})
		}
	}
}

// lockedWriter writes to a builder under a lock.
type lockedWriter struct {
	mu *sync.Mutex
	b  *strings.Builder
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p) //nolint:wrapcheck // a builder's write has no error
}

// An accessible form at a terminal that went ends with an error that names the terminal, not as if it were answered.
//
// What it costs when this fails: a program whose terminal is gone goes on with an empty answer to a question.
func TestAnAccessibleFormAtATerminalThatWentEndsWithAnError(t *testing.T) {
	t.Parallel()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	var asked atomic.Int32
	shownOn := queries{pty.Slave(), &asked}
	s := New(houseEndings(), WithMessages(houseMessages()), On(Terminal{Interactive: true, Accessible: true}), Out(shownOn), Err(shownOn), PasswordPty(ptyopen.Open))
	s.in = pty.Slave()
	quit, drained := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var shown strings.Builder
	go func() {
		defer close(drained)
		_, _ = io.Copy(&lockedWriter{&mu, &shown}, pollReader{int(pty.Master().Fd()), quit})
	}()
	var name string
	done := make(chan Ending, 1)
	go func() {
		done <- s.Ask(huh.NewForm(huh.NewGroup(huh.NewInput().Title("Name?").Value(&name))), "--name")
	}()
	if !waitFor(func() bool { // the question is open once the settle has ended and the form shows it
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(shown.String(), "Name?")
	}) {
		t.Fatal("the question was not shown")
	}
	time.Sleep(300 * time.Millisecond)
	close(quit)
	<-drained
	_ = pty.Master().Close()
	select {
	case end := <-done:
		if end == nil || !strings.Contains(end.What(), errTerminalGone.Error()) {
			t.Errorf("the form ended with %v, want one that names the gone terminal", end)
		}
	case <-time.After(6 * time.Second): // tells a form that never ends, not a slow runner
		t.Error("the form did not end when the terminal went")
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("%d settles, want the one before the question", n)
	}
}

// A question that panics (a validator of the caller's, say) leaves the terminal as it found it: the layer ends on a
// panic as it does on a return, and the mode the person's terminal had comes back.
//
// What it costs when this fails: a program that recovers from a panic goes on at a terminal left with no echo and no
// line editing.
func TestAnAccessibleFormThatPanicsPutsTheTerminalBack(t *testing.T) { //nolint:paralleltest // it reads the pty's mode before and after
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	fd := int(pty.Slave().Fd())
	before, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		t.Fatal(err)
	}
	s := New(houseEndings(), WithMessages(houseMessages()), On(Terminal{Interactive: true, Accessible: true}), Out(pty.Slave()), Err(pty.Slave()), PasswordPty(ptyopen.Open))
	s.in = pty.Slave()
	quit, drained := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	var shown strings.Builder
	go func() {
		defer close(drained)
		_, _ = io.Copy(&lockedWriter{&mu, &shown}, pollReader{int(pty.Master().Fd()), quit})
	}()
	var name string
	form := huh.NewForm(huh.NewGroup(huh.NewInput().Title("Name?").Value(&name).Validate(func(string) error { panic("the caller's validator") })))
	recovered := make(chan any, 1)
	go func() {
		defer func() { recovered <- recover() }()
		s.Ask(form, "--name")
	}()
	if !waitFor(func() bool {
		mu.Lock()
		defer mu.Unlock()
		return strings.Contains(shown.String(), "Name?")
	}) {
		t.Fatal("the question was not shown")
	}
	_, _ = pty.Write([]byte("bob\n"))
	select {
	case r := <-recovered:
		if r == nil {
			t.Fatal("the validator's panic did not reach the caller")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the question did not end")
	}
	close(quit)
	<-drained
	after, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		t.Fatal(err)
	}
	if after.Lflag != before.Lflag || after.Cc != before.Cc {
		t.Errorf("the terminal's mode after the panic is %+v, was %+v", after, before)
	}
}
