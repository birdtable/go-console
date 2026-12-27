//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
	"golang.org/x/sys/unix"           //nolint:depguard // the test reads the process's processor time (arch.ports.24)

	ptyopen "github.com/birdtable/go-console/pty"
)

// queries is a terminal that counts the settle's queries written to it, one for each settle made, whether or not the
// terminal is still there to read it. A settle is the one thing that holds a question for settleBound, so a program's
// count of them says whether it went back to wait at a terminal that went, at any runner's speed.
type queries struct {
	*os.File
	n *atomic.Int32
}

func (q queries) Write(p []byte) (int, error) {
	if s := string(p); s == settleQuery || s == settleBareQuery {
		q.n.Add(1)
	}
	return q.File.Write(p) //nolint:wrapcheck // the file's own error, as the program would see it
}

// cpuTime is the process's own processor time so far.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var u unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

// A password asked at a terminal that went ends with an error, without another settle, and does not spin the processor while it waits:
// at a terminal that never answered the settle (the pty layer reads it) and at one that did (the input is read as it
// is), by Secret and by an accessible password question.
//
// What it costs when this fails: a program whose terminal is gone, with no hang-up signal sent (nohup, or an input that
// is not its controlling terminal), never returns from its password question and holds a core.
func TestAPasswordAtATerminalThatWentEndsWithAnError(t *testing.T) { //nolint:paralleltest // it measures the process's processor time, so nothing else runs
	for _, c := range []struct { //nolint:paralleltest // see above
		name    string
		answers bool
		ask     func(s *Session) error
	}{
		{"Secret", false, askSecret}, {"Secret, settled", true, askSecret},
		{"a form", false, askPasswordForm}, {"a form, settled", true, askPasswordForm},
	} {
		t.Run(c.name, func(t *testing.T) {
			pty, err := xpty.NewUnixPty(80, 24)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = pty.Close() })
			var asked atomic.Int32
			shownOn := queries{pty.Slave(), &asked}
			s := New(houseEndings(), WithMessages(houseMessages()), On(Terminal{Interactive: true, Accessible: true}), Out(shownOn), Err(shownOn), PasswordPty(ptyopen.Open))
			s.in = pty.Slave()
			var mu sync.Mutex
			var shown strings.Builder
			seen := func(what string) bool {
				mu.Lock()
				defer mu.Unlock()
				return strings.Contains(shown.String(), what)
			}
			quit, drained := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(drained)
				_, _ = io.Copy(&lockedWriter{&mu, &shown}, pollReader{int(pty.Master().Fd()), quit})
			}()
			if c.answers {
				go func() {
					if waitFor(func() bool { return seen(settleQuery) }) {
						_, _ = pty.Write([]byte(ownAnswer))
					}
				}()
			}
			done := make(chan error, 1)
			go func() { done <- c.ask(s) }()
			if !waitFor(func() bool { return seen("Password?") }) {
				t.Fatal("the question was not shown")
			}
			time.Sleep(300 * time.Millisecond)
			close(quit)
			<-drained
			before, start := cpuTime(t), time.Now()
			_ = pty.Master().Close()
			select {
			case err := <-done:
				if err == nil || (!errors.Is(err, errTerminalGone) && !strings.Contains(err.Error(), errTerminalGone.Error())) {
					t.Errorf("the question ended with %v, want the gone terminal", err)
				}
			case <-time.After(6 * time.Second): // tells a question that never ends, not a slow runner
				t.Error("the question did not end when the terminal went")
			}
			if n := asked.Load(); n != 1 {
				t.Errorf("%d settles, want the one before the question", n)
			}
			time.Sleep(max(0, 300*time.Millisecond-time.Since(start))) // a reader that goes on after the call shows too
			if wall, spent := time.Since(start), cpuTime(t)-before; spent > wall/2 {
				t.Errorf("the process spent %v of processor in %v of waiting", spent, wall)
			}
		})
	}
}

func askSecret(s *Session) error {
	_, err := s.Secret("Password? ", 64)
	return err
}

func askPasswordForm(s *Session) error {
	var pw string
	end := s.Ask(huh.NewForm(huh.NewGroup(huh.NewInput().EchoMode(huh.EchoModePassword).Title("Password?").Value(&pw))), "--password")
	if end == nil {
		return nil
	}
	return errors.New(end.What())
}

// A password asked at a terminal that went before the call ends with the error that names the gone terminal,
// whether the system still reads the mode of a terminal that hung up (darwin) or refuses it (Linux): never an empty
// password and no error.
//
// What it costs when this fails: a program started under nohup, or a script whose terminal closed, is handed an empty
// password as if it were typed.
func TestAPasswordAtATerminalThatWentBeforeTheCallEndsWithAnError(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		ask  func(s *Session) error
	}{{"Secret", askSecret}, {"a form", askPasswordForm}} {
		t.Run(c.name, func(t *testing.T) {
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
			_ = pty.Master().Close() // the terminal went before the question
			done := make(chan error, 1)
			go func() { done <- c.ask(s) }()
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), errTerminalGone.Error()) {
					t.Errorf("the question ended with %v, want the gone terminal", err)
				}
			case <-time.After(6 * time.Second): // tells a question that never ends, not a slow runner
				t.Error("the question did not end")
			}
			if n := asked.Load(); n > 1 { // none where the system refuses the mode of a gone terminal
				t.Errorf("%d settles at a terminal that was gone, want at most one", n)
			}
		})
	}
}
