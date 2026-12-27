//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"context"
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
	"golang.org/x/sys/unix"           //nolint:depguard // the test reads the pty's mode (arch.ports.24)

	ptyopen "github.com/birdtable/go-console/pty"
)

// askAt is a session at a pty of its own, with no opener unless opts give one, and what that terminal has shown.
// Where answers is set the terminal answers the settle's query. hush stops the reading of it, before it is closed.
func askAt(t *testing.T, answers bool, opts ...SessionOption) (s *Session, p *xpty.UnixPty, shown func() string, hush func()) {
	t.Helper()
	pt, err := xpty.NewUnixPty(80, 24) // the goroutines take pt and seen, not the results of these names
	if err != nil {
		t.Fatal(err)
	}
	s = New(append([]SessionOption{houseEndings(), WithMessages(houseMessages()), Out(pt.Slave()), Err(pt.Slave())}, opts...)...)
	s.in = pt.Slave()
	var mu sync.Mutex
	var all strings.Builder
	seen := func() string {
		mu.Lock()
		defer mu.Unlock()
		return all.String()
	}
	quit, drained := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(drained)
		_, _ = io.Copy(&lockedWriter{&mu, &all}, pollReader{int(pt.Master().Fd()), quit})
	}()
	if answers {
		go func() {
			if waitFor(func() bool { return strings.Contains(seen(), settleQuery) }) {
				_, _ = pt.Write([]byte(ownAnswer))
			}
		}()
	}
	hush = sync.OnceFunc(func() {
		close(quit)
		<-drained
	})
	t.Cleanup(func() {
		hush()
		_ = pt.Close()
	})
	return s, pt, seen, hush
}

func plainly() SessionOption { return On(Terminal{Interactive: true, Accessible: true}) }

func askName(s *Session, name *string) Ending {
	return s.Ask(huh.NewForm(huh.NewGroup(huh.NewInput().Title("Name?").Value(name))), "--name")
}

func closedAlready(f *os.File) bool { return errors.Is(f.Close(), os.ErrClosed) }

// A password with no pty to read it through is not asked: ErrNoPasswordPty and why, no prompt, the terminal's mode as
// it was, and whatever a failing opener did open closed.
//
// What it costs when this fails: a password read from the terminal itself, where a reply in flight is part of it, or a
// program that panics on an opener of its own.
func TestAPasswordWithNoPtyIsNotAsked(t *testing.T) {
	t.Parallel()
	broken := errors.New("the opener's own failure")
	for _, o := range []struct {
		name, why string
		open      func(t *testing.T) (open func() (*os.File, *os.File, error), opened func() []*os.File)
	}{
		{name: "no opener", why: "ui.PasswordPty(pty.Open)"},
		{name: "the opener fails", why: broken.Error(), open: gives(func(*os.File, *os.File) (*os.File, *os.File, error) { return nil, nil, broken })},
		{name: "no files", why: "gave no pty", open: gives(func(*os.File, *os.File) (*os.File, *os.File, error) { return nil, nil, nil })},
		{name: "the master alone", why: "gave no pty", open: gives(func(r, _ *os.File) (*os.File, *os.File, error) { return r, nil, nil })},
		{name: "the slave alone", why: "gave no pty", open: gives(func(_, w *os.File) (*os.File, *os.File, error) { return nil, w, nil })},
		{name: "a pipe's two ends", why: "gave no terminal", open: gives(func(r, w *os.File) (*os.File, *os.File, error) { return r, w, nil })},
		{name: "a pair already closed", why: "gave no terminal", open: gives(func(r, w *os.File) (*os.File, *os.File, error) {
			_, _ = r.Close(), w.Close()
			return r, w, nil
		})},
		{name: "files and an error", why: broken.Error(), open: gives(func(r, w *os.File) (*os.File, *os.File, error) { return r, w, broken })},
	} {
		for _, settled := range []bool{false, true} {
			for _, q := range []struct {
				name, prompt string
				ask          func(s *Session) error
			}{{"Secret", "code: ", askCode}, {"a form", "Password?", askPasswordForm}} {
				name := o.name + ", " + q.name
				if settled {
					name += ", settled"
				}
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					opts := []SessionOption{plainly()}
					opened := func() []*os.File { return nil }
					if o.open != nil {
						var open func() (*os.File, *os.File, error)
						open, opened = o.open(t)
						opts = append(opts, PasswordPty(open))
					}
					s, p, shown, _ := askAt(t, settled, opts...)
					before, err := unix.IoctlGetTermios(int(p.Slave().Fd()), ioctlGetTermios)
					if err != nil {
						t.Fatal(err)
					}
					done := make(chan error, 1)
					go func() { done <- q.ask(s) }()
					select {
					case err := <-done:
						// Secret gives the error itself; a form's is in its ending's sentence.
						if err == nil || !strings.Contains(err.Error(), ErrNoPasswordPty.Error()+": ") || !strings.Contains(err.Error(), o.why) ||
							(q.name == "Secret" && !errors.Is(err, ErrNoPasswordPty)) {
							t.Errorf("the question ended with %v, want ErrNoPasswordPty and %q", err, o.why)
						}
					case <-time.After(6 * time.Second):
						t.Fatalf("the password was asked: %q", shown())
					}
					after, err := unix.IoctlGetTermios(int(p.Slave().Fd()), ioctlGetTermios)
					if err != nil || *after != *before {
						t.Errorf("the terminal's mode was changed (%v)", err)
					}
					time.Sleep(100 * time.Millisecond) // for a prompt on its way to show
					if got := shown(); strings.Contains(got, q.prompt) || strings.Contains(got, "\n") {
						t.Errorf("something was shown before the error: %q", got)
					}
					for _, f := range opened() {
						if !closedAlready(f) {
							t.Errorf("%s, which the opener gave, was left open", f.Name())
						}
					}
				})
			}
		}
	}
}

func askCode(s *Session) error {
	_, err := s.Secret("code: ", 64)
	return err
}

// gives is an opener that makes a pipe at each call and answers with what pick takes of it, and the ends it gave.
func gives(pick func(r, w *os.File) (*os.File, *os.File, error)) func(*testing.T) (func() (*os.File, *os.File, error), func() []*os.File) {
	return func(t *testing.T) (func() (*os.File, *os.File, error), func() []*os.File) {
		t.Helper()
		var mu sync.Mutex
		var given []*os.File
		open := func() (*os.File, *os.File, error) {
			r, w, err := os.Pipe()
			if err != nil {
				return nil, nil, err //nolint:wrapcheck // as os.Pipe gave it
			}
			master, slave, err := pick(r, w)
			mu.Lock()
			defer mu.Unlock()
			for _, f := range []*os.File{r, w} {
				if f == master || f == slave {
					given = append(given, f)
				} else {
					_ = f.Close()
				}
			}
			return master, slave, err
		}
		return open, func() []*os.File {
			mu.Lock()
			defer mu.Unlock()
			return given
		}
	}
}

// At a terminal that did not answer the settle, one password takes two ptys, one for the replies and one to be read
// through; both are closed with the question.
//
// What it costs when this fails: a program that runs out of descriptors, or of ptys, as it asks.
func TestEveryPtyOpenedForAPasswordIsClosed(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var given []*os.File
	var calls atomic.Int32
	s, p, shown, _ := askAt(t, false, PasswordPty(func() (*os.File, *os.File, error) {
		calls.Add(1)
		master, slave, err := ptyopen.Open()
		mu.Lock()
		defer mu.Unlock()
		given = append(given, master, slave)
		return master, slave, err //nolint:wrapcheck // as pty.Open gave it
	}))
	go func() {
		if waitFor(func() bool { return strings.Contains(shown(), "code: ") }) {
			_, _ = p.Write([]byte("hunter" + "2\n"))
		}
	}()
	if got, err := s.Secret("code: ", 64); err != nil || got != "hunter"+"2" {
		t.Fatalf("read %q, %v", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if n := calls.Load(); n != 2 {
		t.Errorf("the opener was called %d times, want 2", n)
	}
	for _, f := range given {
		if !closedAlready(f) {
			t.Errorf("%s was left open", f.Name())
		}
	}
}

// At a terminal that did not answer the settle, an opener may give the pty for the replies and none to read the
// password through: the question ends, and what the first one changed is put back.
//
// What it costs when this fails: a shell left with no echo, and a pty left open, by an opener of the program's own.
func TestAPasswordWhosePtyForTheReadFailsPutsTheTerminalBack(t *testing.T) {
	t.Parallel()
	broken := errors.New("the opener's own failure")
	for _, q := range []struct {
		name   string
		panics bool
		ask    func(s *Session) error
	}{{"Secret", false, askCode}, {"a form", false, askPasswordForm}, {"Secret, the opener panics", true, askCode}} {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var given []*os.File
			s, p, _, _ := askAt(t, false, plainly(), PasswordPty(func() (*os.File, *os.File, error) {
				mu.Lock()
				defer mu.Unlock()
				if given != nil {
					if q.panics {
						panic(broken)
					}
					return nil, nil, broken
				}
				master, slave, err := ptyopen.Open()
				given = []*os.File{master, slave}
				return master, slave, err //nolint:wrapcheck // as pty.Open gave it
			}))
			before, err := unix.IoctlGetTermios(int(p.Slave().Fd()), ioctlGetTermios)
			if err != nil {
				t.Fatal(err)
			}
			var panicked any
			done := make(chan error, 1)
			go func() {
				var asked error
				defer func() {
					panicked = recover()
					done <- asked
				}()
				asked = q.ask(s)
			}()
			select {
			case err := <-done:
				if q.panics && panicked == nil {
					t.Errorf("the opener's panic was lost: %v", err)
				}
				if !q.panics && (err == nil || !strings.Contains(err.Error(), broken.Error())) {
					t.Errorf("the question ended with %v, want the opener's failure", err)
				}
			case <-time.After(6 * time.Second):
				t.Fatal("the question did not end")
			}
			after, err := unix.IoctlGetTermios(int(p.Slave().Fd()), ioctlGetTermios)
			if err != nil || *after != *before {
				t.Errorf("the terminal's mode was not put back (%v)", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(given) != 2 {
				t.Fatalf("the opener gave %d files, want the first pty's two", len(given))
			}
			for _, f := range given {
				if !closedAlready(f) {
					t.Errorf("%s was left open", f.Name())
				}
			}
		})
	}
}

// Secret whose context has already ended puts no prompt, and no line end for one.
//
// What it costs when this fails: a run that was cancelled leaves blank lines where nothing was asked.
func TestASecretWhoseContextHasEndedShowsNothing(t *testing.T) {
	t.Parallel()
	s, _, shown, _ := askAt(t, true, plainly(), PasswordPty(ptyopen.Open))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.asking.Store(&ctx)
	if _, err := s.Secret("code: ", 64); !errors.Is(err, huh.ErrUserAborted) {
		t.Errorf("Secret ended with %v, want huh.ErrUserAborted", err)
	}
	time.Sleep(100 * time.Millisecond) // for a line on its way to show
	if got := shown(); strings.Contains(got, "code: ") || strings.Contains(got, "\n") {
		t.Errorf("something was shown: %q", got)
	}
}

// A password field drawn in its own face reads its keys itself: it needs no opener.
//
// What it costs when this fails: a program that only draws its forms must give an opener it never uses.
func TestAPasswordInItsOwnFaceNeedsNoPty(t *testing.T) {
	t.Parallel()
	s, p, shown, _ := askAt(t, true, On(Terminal{Interactive: true}))
	var pw string
	done := make(chan Ending, 1)
	go func() {
		done <- s.Ask(huh.NewForm(huh.NewGroup(huh.NewInput().EchoMode(huh.EchoModePassword).Title("Password?").Value(&pw))), "--password")
	}()
	if !waitFor(func() bool { return strings.Contains(shown(), "Password?") }) {
		t.Fatalf("the question was not shown: %q", shown())
	}
	_, _ = p.Write([]byte("hunter" + "2\r"))
	select {
	case end := <-done:
		if end != nil || pw != "hunter"+"2" {
			t.Errorf("the form ended with %v and read %q", end, pw)
		}
	case <-time.After(6 * time.Second):
		t.Fatalf("the form did not end: %q", shown())
	}
}

// With no opener, a reply that comes after the settle ended is still not part of a line that is no password.
//
// What it costs when this fails: a terminal reply ends up inside what a person typed.
func TestALateReplyIsNotPartOfALineWithNoOpener(t *testing.T) {
	t.Parallel()
	const don, da1 = "\x1b[?4242;0$y", "\x1b[?62;1;6;22c"
	s, p, shown, _ := askAt(t, false, plainly())
	go func() {
		if waitFor(func() bool { return strings.Contains(shown(), "Name?") }) {
			_, _ = p.Write([]byte("hun" + don + "ter" + da1 + "\n"))
		}
	}()
	var name string
	if end := askName(s, &name); end != nil || name != "hunter" {
		t.Errorf("the form ended with %v and read %q, want hunter", end, name)
	}
}

// With no opener, a question that is no password, at a terminal that has gone, ends with the gone terminal's error and
// does not spin.
//
// What it costs when this fails: a program with no opener spins when its terminal closes.
func TestAQuestionWithNoOpenerAtATerminalThatWentEndsWithAnError(t *testing.T) { //nolint:paralleltest // it measures the process's processor time, so nothing else runs
	s, p, shown, hush := askAt(t, false, plainly())
	var name string
	done := make(chan Ending, 1)
	go func() { done <- askName(s, &name) }()
	if !waitFor(func() bool { return strings.Contains(shown(), "Name?") }) {
		t.Fatal("the question was not shown")
	}
	time.Sleep(300 * time.Millisecond)
	hush()
	before, start := cpuTime(t), time.Now()
	_ = p.Master().Close()
	select {
	case end := <-done:
		if end == nil || !strings.Contains(end.What(), errTerminalGone.Error()) {
			t.Errorf("the form ended with %v, want one that names the gone terminal", end)
		}
	case <-time.After(6 * time.Second): // tells a form that never ends, not a slow runner
		t.Error("the form did not end when the terminal went")
	}
	time.Sleep(max(0, 300*time.Millisecond-time.Since(start)))
	if wall, spent := time.Since(start), cpuTime(t)-before; spent > wall/2 {
		t.Errorf("the process spent %v of processor in %v of waiting", spent, wall)
	}
}

// promptPanics is an error stream that panics at Secret's prompt, and writes everything else.
type promptPanics struct{ w io.Writer }

func (o promptPanics) Write(b []byte) (int, error) {
	if string(b) == "code: " {
		panic("the caller's writer")
	}
	return o.w.Write(b) //nolint:wrapcheck // as the writer gave it
}

// A panic while the password's pty is up, of a field's validator or of the writer Secret puts its prompt on, reaches
// the caller with the terminal's mode as it was.
//
// What it costs when this fails: a shell left with no echo after a program's own panic.
func TestAPanicAtAPasswordPutsTheTerminalBack(t *testing.T) {
	t.Parallel()
	for _, q := range []struct {
		name, typed string
		ask         func(s *Session)
	}{
		{"a field's validator", "hunter" + "2\n", func(s *Session) {
			var pw string
			s.Ask(huh.NewForm(huh.NewGroup(huh.NewInput().EchoMode(huh.EchoModePassword).Title("Password?").Value(&pw).
				Validate(func(string) error { panic("the caller's validator") }))), "--password")
		}},
		{"Secret's prompt", "", func(s *Session) {
			s.errOut = promptPanics{s.errOut}
			_ = askCode(s)
		}},
	} {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			s, p, shown, _ := askAt(t, true, plainly(), PasswordPty(ptyopen.Open))
			before, err := unix.IoctlGetTermios(int(p.Slave().Fd()), ioctlGetTermios)
			if err != nil {
				t.Fatal(err)
			}
			recovered := make(chan any, 1)
			go func() {
				defer func() { recovered <- recover() }()
				q.ask(s)
			}()
			if q.typed != "" {
				if !waitFor(func() bool { return strings.Contains(shown(), "Password?") }) {
					t.Fatalf("the question was not shown: %q", shown())
				}
				_, _ = p.Write([]byte(q.typed))
			}
			select {
			case r := <-recovered:
				if r == nil {
					t.Fatal("the panic did not reach the caller")
				}
			case <-time.After(6 * time.Second):
				t.Fatal("the question did not end")
			}
			after, err := unix.IoctlGetTermios(int(p.Slave().Fd()), ioctlGetTermios)
			if err != nil || *after != *before {
				t.Errorf("the terminal's mode was not put back (%v)", err)
			}
		})
	}
}

// The pty a password is read through is handed out with its echo off, and a plain line's with its echo on.
//
// What it costs when this fails: a key that comes before x/term has set its mode, or between a refused password and
// the next read, is shown on the screen.
func TestThePasswordsPtyStartsWithItsEchoOff(t *testing.T) {
	t.Parallel()
	for _, q := range []struct {
		name  string
		ended func() // given for a password alone
		echo  bool
	}{{"a password", func() {}, false}, {"a line", nil, true}} {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			_, p, _, _ := askAt(t, false)
			r, _, end, err := filterPty(p.Slave(), io.Discard, ptyopen.Open, q.ended, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := end(); err != nil {
					t.Error(err)
				}
			}()
			f, ok := r.(fder)
			if !ok {
				t.Fatalf("filterPty gave %T, no file", r)
			}
			mode, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios)
			if err != nil {
				t.Fatal(err)
			}
			if got := mode.Lflag&unix.ECHO != 0; got != q.echo {
				t.Errorf("the pty's echo is on: %t, want %t", got, q.echo)
			}
		})
	}
}
