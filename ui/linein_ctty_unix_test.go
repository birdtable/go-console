//go:build darwin || linux

package ui

import (
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall" //nolint:depguard // exec.Cmd takes a syscall.SysProcAttr: the child gets a session and a controlling terminal (arch.ports.24)
	"testing"
	"time"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
	"golang.org/x/sys/unix"           //nolint:depguard // the test reads the processor time of a child (arch.ports.24)
)

// TestCttyChild is the program the rows below run: not a test of its own. It asks a question, or a password, at
// /dev/tty, which is its controlling terminal and answers no query, and writes what it got to the file its mode names.
// The directory and the mode come in on the command line, since the test binary starts with an empty environment.
func TestCttyChild(t *testing.T) { //nolint:paralleltest // it is a program, run by the rows
	dir, mode := "", ""
	for _, a := range os.Args {
		if v, ok := strings.CutPrefix(a, "-test.outputdir="); ok {
			dir, mode, _ = strings.Cut(v, "|")
		}
	}
	if dir == "" {
		return // run by the rows, not on its own
	}
	signal.Ignore(unix.SIGHUP) // nohup: the terminal goes and the program is not told
	ints := make(chan os.Signal, 16)
	signal.Notify(ints, unix.SIGINT) // what Execute does with the first: the program goes on
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		_ = os.WriteFile(dir+"/result", []byte("open: "+err.Error()), 0o600)
		return
	}
	s := New(houseEndings(), WithMessages(houseMessages()), On(Terminal{Interactive: true, Accessible: true}), Out(f), Err(f))
	s.in = f
	var got string
	if mode == "password" {
		pw, err := s.Secret("Password? ", 64)
		got = "password:" + pw
		if err != nil {
			got = "error:" + err.Error()
		}
	} else {
		var name string
		end := s.Ask(huh.NewForm(huh.NewGroup(huh.NewInput().Title("Name?").Value(&name))), "--name")
		got = "name:" + name
		if end != nil {
			got = "error:" + end.What()
		}
	}
	_ = os.WriteFile(dir+"/result", []byte(got), 0o600)
}

// ctty is one run of TestCttyChild at a pty that is its controlling terminal, and what the rows do to it.
type ctty struct {
	t      *testing.T
	master *xpty.UnixPty
	cmd    *exec.Cmd
	mu     sync.Mutex
	shown  strings.Builder
	quit   chan struct{}
	drain  chan struct{}
}

func (c *ctty) saw(what string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Contains(c.shown.String(), what)
}

func (c *ctty) typeKeys(s string) { _, _ = c.master.Write([]byte(s)) }

// goes takes the terminal away, as the master's close does.
func (c *ctty) goes() {
	close(c.quit)
	<-c.drain
	_ = c.master.Master().Close()
}

// runCtty starts the child in mode and calls drive once the question is shown. It returns what the child wrote, how
// long it took after drive returned, and the processor time it spent after drive returned.
func runCtty(t *testing.T, mode string, drive func(c *ctty)) (result string, took, cpu time.Duration) {
	t.Helper()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	//nolint:gosec // G702: the program is this test binary
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCttyChild$", "-test.outputdir="+dir+"|"+mode)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = pty.Slave(), pty.Slave(), pty.Slave()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	c := &ctty{t: t, master: pty, cmd: cmd, quit: make(chan struct{}), drain: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(c.drain)
		fd, b := int32(pty.Master().Fd()), make([]byte, 512)
		for {
			select {
			case <-c.quit:
				return
			default:
			}
			if k, _ := unix.Poll([]unix.PollFd{{Fd: fd, Events: unix.POLLIN}}, 20); k > 0 {
				if n, _ := unix.Read(int(fd), b); n > 0 {
					c.mu.Lock()
					c.shown.Write(b[:n])
					c.mu.Unlock()
				}
			}
		}
	}()
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	want := "Name?"
	if mode == "password" {
		want = "Password?"
	}
	if !waitFor(func() bool { return c.saw(want) }) {
		_ = cmd.Process.Kill()
		t.Fatalf("the question was not shown: %q", c.shown.String())
	}
	var start time.Time
	var before time.Duration
	usage := func() time.Duration {
		if cmd.ProcessState == nil {
			return 0
		}
		return cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	}
	_ = before
	start = time.Now()
	drive(c)
	select {
	case <-waited:
	case <-time.After(6 * time.Second):
		_ = cmd.Process.Kill()
		<-waited
		t.Errorf("the program did not end")
	}
	took = time.Since(start)
	select {
	case <-c.quit:
	default:
		close(c.quit)
		<-c.drain
	}
	_ = pty.Close()
	b, _ := os.ReadFile(dir + "/result")
	return string(b), took, usage()
}

// A question asked at /dev/tty, which is the program's controlling terminal, is read whatever the person does while it
// waits: nothing for a while, ^C (the signal delivered, Execute's cancel being the program going on), ^Z (the program
// stopped, then continued), and the answer typed after it is the one read, a password too.
//
// What it costs when this fails: a script that asks through /dev/tty (a hook, an installer, xargs -o), or a person who
// types ^C or ^Z at a question, has it refused or answered by nobody, or a password never read, at a terminal that is there.
func TestAQuestionAtTheControllingTerminalWaitsOnForTheAnswer(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"question", "password"} {
		want := "name:bob"
		typed := "bob\n"
		if mode == "password" {
			want, typed = "password:hunter2", "hunter2\n"
		}
		rows := map[string]func(c *ctty){
			"nothing for a while": func(c *ctty) { time.Sleep(1500 * time.Millisecond); c.typeKeys(typed) },
			"^C": func(c *ctty) {
				for range 12 {
					time.Sleep(130 * time.Millisecond)
					c.typeKeys("\x03")
				}
				c.typeKeys(typed)
			},
			"^Z and continue": func(c *ctty) {
				for range 4 {
					time.Sleep(200 * time.Millisecond)
					c.typeKeys("\x1a")
					time.Sleep(300 * time.Millisecond)
					_ = c.cmd.Process.Signal(unix.SIGCONT)
				}
				c.typeKeys(typed)
			},
		}
		for name, drive := range rows {
			t.Run(mode+" "+name, func(t *testing.T) {
				t.Parallel()
				if got, _, _ := runCtty(t, mode, drive); got != want {
					t.Errorf("the program read %q, want %q", got, want)
				}
			})
		}
	}
}

// A terminal that goes away at /dev/tty while a question waits, with no hang-up signal sent, ends the question with an
// error at once, and the program does not spin while it waits.
//
// What it costs when this fails: a program run under nohup whose terminal is gone never returns from its question, or
// holds a core.
func TestAQuestionAtTheControllingTerminalThatWentEndsWithAnError(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"question"} { // a password is #370's: x/term spins at a gone terminal
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			got, took, cpu := runCtty(t, mode, func(c *ctty) {
				time.Sleep(300 * time.Millisecond)
				c.goes()
			})
			if !strings.HasPrefix(got, "error:") || !strings.Contains(got, errTerminalGone.Error()) {
				t.Errorf("the program read %q, want the error that names the gone terminal", got)
			}
			if took > 2*time.Second || cpu > took {
				t.Errorf("it took %v and spent %v of processor", took, cpu)
			}
		})
	}
}
