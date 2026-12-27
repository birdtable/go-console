//go:build darwin || linux

package ui

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall" //nolint:depguard // exec.Cmd takes a syscall.SysProcAttr: the child gets a session and a controlling terminal (arch.ports.24)
	"testing"
	"time"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
	"golang.org/x/sys/unix"           //nolint:depguard // the test reads the processor time of a child and sets a terminal's mode (arch.ports.24)

	ptyopen "github.com/birdtable/go-console/pty"
)

// processor is the processor time this process has used, user and system.
func processor() time.Duration {
	var u unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &u); err != nil {
		return 0
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

// echoOf is the echo of the terminal f: "on", "off", or why it could not be read. The program reads its input's echo
// itself, while it is still there: darwin revokes a controlling terminal as its session leader exits, so a parent's
// reading made then may fail.
func echoOf(f *os.File) string {
	switch m, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios); {
	case err != nil:
		return err.Error()
	case m.Lflag&unix.ECHO != 0:
		return "on"
	}
	return "off"
}

// TestCttyChild is the program the rows below run: not a test of its own. It asks a question, or a password, at its
// controlling terminal, as /dev/tty or as its standard input, and writes what it got to the file in its directory. The
// directory and the mode ("question" or "password", then "tty" or "stdin") come in on the command line, since the test
// binary starts with an empty environment. A SIGUSR1 has it write the processor time it has used so far.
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
	kind, via, _ := strings.Cut(mode, ",")
	via, slave, _ := strings.Cut(via, ":") // "ptyro" comes with the name of the pty to open
	signal.Ignore(unix.SIGHUP)             // nohup: the terminal goes and the program is not told
	ints := make(chan os.Signal, 16)
	signal.Notify(ints, unix.SIGINT) // what Execute does with the first: the program goes on
	usr := make(chan os.Signal, 4)
	signal.Notify(usr, unix.SIGUSR1)
	go func() {
		for k := 0; ; k++ {
			<-usr
			_ = os.WriteFile(fmt.Sprintf("%s/cpu%d.tmp", dir, k), []byte(strconv.FormatInt(int64(processor()), 10)), 0o600)
			_ = os.Rename(fmt.Sprintf("%s/cpu%d.tmp", dir, k), fmt.Sprintf("%s/cpu%d", dir, k))
		}
	}()
	f := os.Stdin
	if via == "ptyro" { // a program with no controlling terminal, its input a terminal opened for reading only
		var err error
		if f, err = os.OpenFile(slave, os.O_RDONLY|unix.O_NOCTTY, 0); err != nil {
			_ = os.WriteFile(dir+"/result", []byte("open: "+err.Error()), 0o600)
			return
		}
	}
	var held []*os.File
	var shownAt *os.File                 // where the question is shown, when that is neither the input nor the controlling terminal
	if strings.HasPrefix(via, "ctlro") { // the controlling terminal is another one: the input is slave, opened for reading only, and the question is shown there
		var err error
		if f, err = os.OpenFile(slave, os.O_RDONLY|unix.O_NOCTTY, 0); err == nil {
			shownAt, err = os.OpenFile(slave, os.O_RDWR|unix.O_NOCTTY, 0)
		}
		if err != nil {
			_ = os.WriteFile(dir+"/result", []byte("open: "+err.Error()), 0o600)
			return
		}
		if via == "ctlrohi" { // and held at a descriptor select cannot hold
			hi, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD, 1100)
			if err != nil || hi < unix.FD_SETSIZE {
				_ = os.WriteFile(dir+"/result", []byte(fmt.Sprintf("open: no descriptor over FD_SETSIZE: %d %v", hi, err)), 0o600)
				return
			}
			_ = f.Close()
			f = os.NewFile(uintptr(hi), slave)
		}
	}
	if strings.HasPrefix(via, "tty") {
		flag := os.O_RDWR
		if via == "ttyro" {
			flag = os.O_RDONLY // what a shell's </dev/tty and exec </dev/tty give
		}
		var err error
		if f, err = os.OpenFile("/dev/tty", flag, 0); err != nil {
			_ = os.WriteFile(dir+"/result", []byte("open: "+err.Error()), 0o600)
			return
		}
		if via == "ttyhi" { // a program that holds a thousand descriptors when it asks: select cannot hold this one
			hi, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD, 1100)
			if err != nil || hi < unix.FD_SETSIZE {
				_ = os.WriteFile(dir+"/result", []byte(fmt.Sprintf("open: no descriptor over FD_SETSIZE: %d %v", hi, err)), 0o600)
				return
			}
			_ = f.Close()
			f = os.NewFile(uintptr(hi), "/dev/tty")
		}
		if via == "ttynofile" { // a program with no descriptor left: nothing can be opened, or piped, from here on
			_ = unix.Setrlimit(unix.RLIMIT_NOFILE, &unix.Rlimit{Cur: 64, Max: 64})
			for {
				g, err := os.Open(os.DevNull)
				if err != nil {
					break
				}
				held = append(held, g)
			}
		}
	}
	out := f
	if via == "ttyro" || via == "ptyro" {
		out = os.Stdout // the question is shown at the terminal; f cannot be written
	}
	if shownAt != nil {
		out = shownAt
	}
	var asked atomic.Int32
	shownOn := queries{out, &asked}
	s := New(houseEndings(), WithMessages(houseMessages()), On(Terminal{Interactive: true, Accessible: true}), Out(shownOn), Err(shownOn), PasswordPty(ptyopen.Open))
	s.in = f
	var got string
	if strings.HasPrefix(kind, "password") { // "passwordset": the terminal answers the settle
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
	for _, g := range held { // the descriptors the program was made to hold are given back, for the files below
		_ = g.Close()
	}
	_ = os.WriteFile(dir+"/echo", []byte(echoOf(f)), 0o600)
	_ = os.WriteFile(dir+"/final.tmp", []byte(strconv.FormatInt(int64(processor()), 10)), 0o600)
	_ = os.Rename(dir+"/final.tmp", dir+"/final")
	_ = os.WriteFile(dir+"/queries", []byte(strconv.Itoa(int(asked.Load()))), 0o600)
	_ = os.WriteFile(dir+"/result", []byte(got), 0o600)
}

// ctty is one run of TestCttyChild at a pty that is its controlling terminal, and what the rows do to it.
type ctty struct {
	t       *testing.T
	master  *xpty.UnixPty
	ctl     *xpty.UnixPty // the controlling terminal, when it is not the master
	cmd     *exec.Cmd
	dir     string
	samples int
	last    time.Duration // the last processor time sampled
	mu      sync.Mutex
	shown   strings.Builder
	quit    chan struct{}
	drain   chan struct{}
	went    time.Time // when the terminal was taken away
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
	c.went = time.Now()
	_ = c.master.Master().Close()
}

// ctlGoes takes the controlling terminal away, when it is not the one asked at, and leaves the one asked at.
func (c *ctty) ctlGoes() { _ = c.ctl.Master().Close() }

// fileTime reads a processor time the child wrote.
func (c *ctty) fileTime(name string) (time.Duration, bool) {
	b, err := os.ReadFile(c.dir + "/" + name)
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseInt(string(b), 10, 64)
	return time.Duration(n), err == nil
}

// sample is the processor time the child has used so far, as it says when asked.
func (c *ctty) sample() time.Duration {
	name := fmt.Sprintf("cpu%d", c.samples)
	c.samples++
	_ = c.cmd.Process.Signal(unix.SIGUSR1)
	var got time.Duration
	if !waitFor(func() bool { d, ok := c.fileTime(name); got = d; return ok }) {
		c.t.Fatalf("the program gave no processor time")
	}
	c.last = got
	return got
}

// ran is what one run came to.
type ran struct {
	got  string        // what the program read
	asks string        // how many settle queries the program wrote
	took time.Duration // from the answer typed, or from the terminal going, to the program's end
	cpu  time.Duration // the processor the program used from the question shown, to the end of drive (to its end, when the terminal went)
	wall time.Duration // the time that processor was used in
	echo bool          // the terminal asked at has its echo on when the program has ended
}

// runCtty starts the child in mode and calls drive once the question is shown. A drive that does not take the terminal
// away is followed by a wait with nothing happening, the processor time the program used meanwhile is taken, and the
// answer is typed. When drive took the terminal away the program ends by itself.
func runCtty(t *testing.T, mode, typed string, drive func(c *ctty)) ran {
	t.Helper()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	attr := &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	var ctl *xpty.UnixPty // the controlling terminal, when it is not the one asked at
	if strings.HasSuffix(mode, ",ctlro") || strings.HasSuffix(mode, ",ctlrohi") {
		mode += ":" + pty.SlaveName()
		if ctl, err = xpty.NewUnixPty(80, 24); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = ctl.Close() }()
	}
	if strings.HasSuffix(mode, ",ptyro") { // no controlling terminal: /dev/tty cannot be opened
		attr, mode = &syscall.SysProcAttr{Setsid: true}, mode+":"+pty.SlaveName()
	}
	//nolint:gosec // G702: the program is this test binary
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestCttyChild$", "-test.outputdir="+dir+"|"+mode)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = pty.Slave(), pty.Slave(), pty.Slave()
	if ctl != nil {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = ctl.Slave(), ctl.Slave(), ctl.Slave()
	}
	cmd.SysProcAttr = attr
	c := &ctty{t: t, master: pty, ctl: ctl, cmd: cmd, dir: dir, quit: make(chan struct{}), drain: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	answers, answered := strings.HasPrefix(mode, "passwordset"), false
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
					if answers && !answered && c.saw(settleQuery) {
						answered = true
						_, _ = pty.Write([]byte(ownAnswer))
					}
				}
			}
		}
	}()
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	want := "Name?"
	if strings.HasPrefix(mode, "password") {
		want = "Password?"
	}
	if strings.HasPrefix(mode, "password") && strings.HasSuffix(mode, "nofile") {
		want = "" // no password is asked there
	}
	if !waitFor(func() bool { return c.saw(want) }) {
		_ = cmd.Process.Kill()
		t.Fatalf("the question was not shown: %q", c.shown.String())
	}
	var r ran
	var from time.Duration
	if !strings.HasSuffix(mode, "nofile") { // a program with no descriptor left cannot write the sample
		from = c.sample()
	}
	began := time.Now()
	drive(c)
	select {
	case <-c.quit: // the terminal went
		began = c.went
	default:
		time.Sleep(700 * time.Millisecond) // nothing happens, and a program that spins shows it here
		r.cpu, r.wall = c.sample()-from, time.Since(began)
		began = time.Now()
		c.typeKeys(typed)
	}
	select {
	case <-waited:
	case <-time.After(6 * time.Second):
		_ = cmd.Process.Kill()
		<-waited
		t.Errorf("the program did not end")
	}
	r.took = time.Since(began)
	if m, err := unix.IoctlGetTermios(int(pty.Slave().Fd()), ioctlGetTermios); err == nil {
		r.echo = m.Lflag&unix.ECHO != 0
	}
	select {
	case <-c.quit:
	default:
		close(c.quit)
		<-c.drain
	}
	_ = pty.Close()
	b, _ := os.ReadFile(dir + "/result")
	r.got = string(b)
	n, _ := os.ReadFile(dir + "/queries")
	r.asks = string(n)
	if end, ok := c.fileTime("final"); ok && r.cpu == 0 {
		r.cpu, r.wall = end-c.last, r.took // the terminal went: what it used from the last sample to its end
	}
	return r
}

// stress is what a person, or another program, does to a terminal while a question waits on it.
type stressRow struct {
	name string
	do   func(c *ctty)
}

func stress() []stressRow {
	return []stressRow{
		{"nothing for a while", func(c *ctty) { time.Sleep(1500 * time.Millisecond) }},
		{"^C at 130 ms", func(c *ctty) {
			for range 12 {
				time.Sleep(130 * time.Millisecond)
				c.typeKeys("\x03")
			}
		}},
		{"^Z and continue", func(c *ctty) {
			for range 4 {
				time.Sleep(200 * time.Millisecond)
				c.typeKeys("\x1a")
				time.Sleep(300 * time.Millisecond)
				_ = c.cmd.Process.Signal(unix.SIGCONT)
			}
		}},
		{"100 ^C, a write each", func(c *ctty) {
			for range 100 {
				c.typeKeys("\x03")
			}
		}},
		{"300 ^C in one write", func(c *ctty) { c.typeKeys(strings.Repeat("\x03", 300)) }},
		{"1000 ^C in one write", func(c *ctty) { c.typeKeys(strings.Repeat("\x03", 1000)) }},
		{"300 flushes of the input from outside", func(c *ctty) {
			for range 300 {
				flushInput(int(c.master.Slave().Fd()))
			}
		}},
		{"another program sets min 0 time 0", func(c *ctty) {
			fd := int(c.master.Slave().Fd())
			if m, err := unix.IoctlGetTermios(fd, ioctlGetTermios); err == nil {
				m.Cc[unix.VMIN], m.Cc[unix.VTIME] = 0, 0
				_ = unix.IoctlSetTermios(fd, ioctlSetTermios, m)
			}
		}},
	}
}

// A question asked at a terminal that is the program's controlling terminal, through /dev/tty and as its standard input,
// is read whatever happens to the terminal while it waits: nothing for a while, ^C (the signal delivered, Execute's
// cancel being the program going on) one at a time and by the hundred in a burst, ^Z (the program stopped, then
// continued), the input flushed from outside over and over, another program setting the terminal to min 0 time 0.
// The answer typed after it is the one read, a password too, and the program does not spin while it waits.
//
// What it costs when this fails: a script that asks through /dev/tty (a hook, an installer, xargs -o), or a person
// who hammers ^C at a question, has it refused or answered by nobody, a password never read, or a core held at a
// terminal that is there.
func TestAQuestionAtTheControllingTerminalWaitsOnForTheAnswer(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"question", "password", "passwordset"} {
		for _, via := range []string{"tty", "stdin"} {
			want, typed := "name:bob", "bob\n"
			if strings.HasPrefix(kind, "password") {
				want, typed = "password:hunter2", "hunter2\n"
			}
			for _, row := range stress() {
				t.Run(kind+" "+via+" "+row.name, func(t *testing.T) {
					t.Parallel()
					r := runCtty(t, kind+","+via, typed, row.do)
					if r.got != want {
						t.Errorf("the program read %q, want %q", r.got, want)
					}
					if r.cpu > r.wall/2 {
						t.Errorf("the program spent %v of processor in %v while the question waited", r.cpu, r.wall)
					}
				})
			}
		}
	}
}

// A terminal that goes away at /dev/tty or at standard input while a question waits, with no hang-up signal sent, ends
// the question with an error, without another settle, and the program does not spin while it waits. No time is bounded
// but the harness's own, which tells a question that never ends: a loaded runner is slow to end a program.
//
// What it costs when this fails: a program run under nohup whose terminal is gone never returns from its question, or
// holds a core.
func TestAQuestionAtTheControllingTerminalThatWentEndsWithAnError(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"question", "password", "passwordset"} {
		for _, via := range []string{"tty", "stdin", "ttyro", "ttyhi", "ptyro"} {
			t.Run(kind+" "+via, func(t *testing.T) {
				t.Parallel()
				r := runCtty(t, kind+","+via, "", func(c *ctty) {
					time.Sleep(300 * time.Millisecond)
					c.sample()
					c.goes()
				})
				if !strings.HasPrefix(r.got, "error:") || !strings.Contains(r.got, errTerminalGone.Error()) {
					t.Errorf("the program read %q, want the error that names the gone terminal", r.got)
				}
				if r.cpu > r.wall/2+50*time.Millisecond {
					t.Errorf("the program spent %v of processor in the %v it took to end", r.cpu, r.wall)
				}
				if r.asks != "1" {
					t.Errorf("the program made %q settles, want the one before the question", r.asks)
				}
			})
		}
	}
}

// A terminal opened for reading only (prog </dev/tty, exec </dev/tty) or held at a descriptor select cannot hold (1100
// here) is read as the others are: a question waits on for the answer at a terminal that is there, whatever another
// program sets it to (min 0 time 0 included), and does not spin.
//
// What it costs when this fails: a hook or an installer that asks through </dev/tty, or a program that holds a
// thousand descriptors, holds a core at a terminal that is there.
func TestAQuestionAtAReadOnlyOrHighDescriptorWaitsOnForTheAnswer(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"question", "password", "passwordset"} {
		for _, via := range []string{"ttyro", "ttyhi", "ptyro"} {
			for _, row := range stress() {
				switch row.name {
				case "nothing for a while", "another program sets min 0 time 0", "300 flushes of the input from outside":
				default:
					continue
				}
				t.Run(kind+" "+via+" "+row.name, func(t *testing.T) {
					t.Parallel()
					want, typed := "name:bob", "bob\n"
					if strings.HasPrefix(kind, "password") {
						want, typed = "password:hunter2", "hunter2\n"
					}
					r := runCtty(t, kind+","+via, typed, row.do)
					if r.got != want {
						t.Errorf("the program read %q, want %q", r.got, want)
					}
					if r.cpu > r.wall/2 {
						t.Errorf("the program spent %v of processor in %v while the question waited", r.cpu, r.wall)
					}
				})
			}
		}
	}
}

// A question asked at a terminal that is not the program's controlling terminal, opened for reading only (an input
// redirected from it), is read whatever becomes of the controlling terminal: the answer typed at it is the one read, a
// password too, and the terminal is left with its echo on. The terminal that went is not the one asked at. Held at a
// descriptor select cannot hold, with the settle answered or not, it is the same.
//
// What it costs when this fails: a program that reads a password from </dev/pts/N, or a person who closes the terminal
// the program was started at, is told that a terminal that is there is gone, loses what was typed, and is left with a
// terminal that does not show what is typed.
func TestAQuestionAtAnotherTerminalWaitsOnWhenTheControllingTerminalGoes(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"question", "password", "passwordset"} {
		for _, via := range []string{"ctlro", "ctlrohi"} {
			t.Run(kind+" "+via, func(t *testing.T) {
				t.Parallel()
				want, typed := "name:bob", "bob\n"
				if strings.HasPrefix(kind, "password") {
					want, typed = "password:hunter2", "hunter2\n"
				}
				r := runCtty(t, kind+","+via, typed, func(c *ctty) {
					time.Sleep(300 * time.Millisecond)
					c.ctlGoes()
					time.Sleep(800 * time.Millisecond)
				})
				if r.got != want {
					t.Errorf("the program read %q, want %q", r.got, want)
				}
				if !r.echo {
					t.Errorf("the terminal was left with its echo off")
				}
			})
		}
	}
}

// A password asked in a program with no descriptor left to make its pty with is not asked: it ends with
// ErrNoPasswordPty, before any prompt and with the terminal's mode as it was.
//
// What it costs when this fails: a program at its descriptor limit reads the password from the terminal itself, where a
// late reply is part of it, and a terminal that goes holds a core where a read of it returns nothing.
func TestAPasswordWhereNoDescriptorIsLeftIsNotAsked(t *testing.T) {
	t.Parallel()
	var echo string // the program's own reading of its terminal, or why there is none
	r := runCtty(t, "passwordset,ttynofile", "", func(c *ctty) {
		waitFor(func() bool { // the program ends with no key typed
			_, err := os.Stat(c.dir + "/result")
			return err == nil
		})
		b, err := os.ReadFile(c.dir + "/echo")
		if echo = string(b); err != nil {
			echo = err.Error()
		}
		c.goes()
	})
	if !strings.HasPrefix(r.got, "error:"+ErrNoPasswordPty.Error()+": ") {
		t.Errorf("the program read %q, want ErrNoPasswordPty and why", r.got)
	}
	if echo != "on" {
		t.Errorf("the terminal's echo, as the program read it: %q, want \"on\"", echo)
	}
	if r.asks != "1" {
		t.Errorf("the program made %q settles, want the one before the question", r.asks)
	}
}

// A question that is no password, in a program with no descriptor left, still ends when its terminal goes.
//
// What it costs when this fails: a program at its descriptor limit holds a core for good once its terminal closes.
func TestAQuestionWhereNoDescriptorIsLeftEndsWhenItsTerminalGoes(t *testing.T) {
	t.Parallel()
	r := runCtty(t, "question,ttynofile", "", func(c *ctty) {
		time.Sleep(300 * time.Millisecond) // no sample: the program has no descriptor to write one with
		c.goes()
	})
	if !strings.HasPrefix(r.got, "error:") || !strings.Contains(r.got, errTerminalGone.Error()) {
		t.Errorf("the program read %q, want the error that names the gone terminal", r.got)
	}
}
