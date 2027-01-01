package ui

// Help on a real terminal: Execute hands fang the real files, so fang finds a
// terminal, paints, and reads the screen's width itself. The tests re-run the
// test binary as the program, with its streams on a pty (or on pipes), because
// fang reads the process's own standard output.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/birdtable/go-console/uitest"
)

// ptyProgram is the path of ui/testdata/ptyprog, built once.
var ptyProgram = sync.OnceValues(func() (string, error) { //nolint:gochecknoglobals // builds the test program once for every pty test, and nothing else reads it
	dir, err := os.MkdirTemp("", "ptyprog-")
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, "tool.exe")
	if out, err := exec.Command("go", "build", "-o", exe, "./testdata/ptyprog").CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build ptyprog: %w: %s", err, out)
	}
	return exe, nil
})

// ptyPatience is the most a pty test waits for the program to exit and its output to be read, the same as it
// waits for a screen: past it the test fails and names the wait, and not the test binary's own timeout.
const ptyPatience = 20 * time.Second

// killGrace is how long waitWithin gives the program it killed to be reaped and its output read.
const killGrace = 5 * time.Second

// waitPty waits for cmd, the program at p, to exit and its output to be read, within ptyPatience, and returns its
// exit code. Past the patience it fails the test with the wait it was in and the screen as it was.
func waitPty(t *testing.T, p *uitest.Pty, cmd *exec.Cmd) int {
	t.Helper()
	code, err := waitWithin(p, cmd, ptyPatience)
	if err != nil {
		t.Fatalf("%v; the screen:\n%s", err, p.Screen())
	}
	return code
}

// waitWithin is p.Wait with a deadline d. Past d it kills cmd and returns -1 and an error that names the wait it
// was in, which errors.Is matches to context.DeadlineExceeded: the exit when the kill ends the wait, and the read of
// the output when the wait goes on after the kill. p.Wait reads the output to its end only once the program has
// exited, so a wait the kill ends was a wait for the exit.
//
// The call returns by d plus killGrace, counted from its start, whatever stalls: the program's exit, the read of its
// output or the kill itself. Both timers are armed at the start and the kill runs on its own goroutine, so none of
// them waits for another.
func waitWithin(p *uitest.Pty, cmd *exec.Cmd, d time.Duration) (int, error) {
	code, err := boundedWait(p.Wait, func() { _ = cmd.Process.Kill() }, d, realTimer)
	if err != nil { // PROBE: where the goroutines of uitest and of what it stands on are, as they stand when the grace has run out
		var b bytes.Buffer
		_ = pprof.Lookup("goroutine").WriteTo(&b, 2)
		var keep []string
		for g := range strings.SplitSeq(b.String(), "\n\n") {
			if strings.Contains(g, "go-console/uitest.") || strings.Contains(g, "go-console/ptytest.") || strings.Contains(g, "x/xpty.") {
				keep = append(keep, g)
			}
		}
		err = fmt.Errorf("%w; PROBE goroutines of uitest at %s:\n%s", err, time.Now().Format("15:04:05.000000"), strings.Join(keep, "\n\n"))
	}
	return code, err
}

// timerFunc arms a timer for d and returns its channel and its stop: boundedWait takes its two timers through it, so a
// test can hand it timers it fires itself and assert on no clock.
type timerFunc func(d time.Duration) (c <-chan time.Time, stop func() bool)

func realTimer(d time.Duration) (<-chan time.Time, func() bool) {
	t := time.NewTimer(d)
	return t.C, t.Stop
}

// boundedWait is waitWithin on any wait and kill. The goroutine of wait is left to end on its own: p.Wait ends once
// the program is dead and the test's Cleanup of p.Close has closed the pty, which ends its read, so a test that returns
// early leaves nothing behind it for longer than that.
func boundedWait(wait func() int, kill func(), d time.Duration, newTimer timerFunc) (int, error) {
	start := time.Now()
	deadlineC, stopDeadline := newTimer(d)
	graceC, stopGrace := newTimer(d + killGrace)
	defer stopDeadline()
	defer stopGrace()
	done := make(chan int, 1)
	go func() { done <- wait() }()
	select {
	case code := <-done:
		return code, nil
	case <-deadlineC:
	}
	deadlineLate := time.Since(start) - d
	killTook := make(chan time.Duration, 1)
	go func() {
		s := time.Now()
		kill()
		killTook <- time.Since(s)
	}()
	select {
	case <-done: // the state is written before p.Close reads it
		return -1, fmt.Errorf("after %v the program at the pty had not exited: %w", d, context.DeadlineExceeded)
	case <-graceC:
		// What the red says of its own time, so a late one tells a blocked kill from a starved process: how long
		// the kill took, and how late each timer fired against its schedule.
		took := "had not returned"
		select {
		case k := <-killTook:
			took = k.String()
		default:
		}
		return -1, fmt.Errorf("after %v the output of the program at the pty was not read to its end (kill took %s; deadline timer fired %v late, grace timer %v late): %w",
			d, took, deadlineLate, time.Since(start)-d-killGrace, context.DeadlineExceeded)
	}
}

// fakeTimers hands boundedWait timers that the test fires itself. The first it arms is the deadline's and the second
// the grace's; each arming is reported on armed with its duration. A timer's channel has no buffer, so firing it
// returns only once the call has received it, and a call that has returned instead is seen.
type fakeTimers struct {
	armed chan time.Duration
	chans [2]chan time.Time
	n     int
}

func newFakeTimers() *fakeTimers {
	return &fakeTimers{armed: make(chan time.Duration, 2), chans: [2]chan time.Time{make(chan time.Time), make(chan time.Time)}}
}

func (f *fakeTimers) newTimer(d time.Duration) (<-chan time.Time, func() bool) {
	c := f.chans[f.n]
	f.n++
	f.armed <- d
	return c, func() bool { return true }
}

// fire delivers timer i to the call, or fails the test if the call returned without it.
func (f *fakeTimers) fire(t *testing.T, i int, name string, returned <-chan struct{}) {
	t.Helper()
	select {
	case f.chans[i] <- time.Time{}:
	case <-returned:
		t.Fatalf("boundedWait returned before the %s timer fired", name)
	}
}

// A wait whose kill blocks and whose read never ends returns when its grace timer fires, with the red that names the
// read, the kill and both timers, and the goroutines it started end once they are let go. The timers are fakes the
// test fires, so no assertion is on a clock.
//
// What it costs when this fails: a stuck pty test holds its run for longer than its deadline, as one did for 10.9 s.
func TestAWaitThatNeverEndsReturnsWhenItsGraceTimerFires(t *testing.T) {
	t.Parallel()
	stuck, release, ended, killStarted, killed := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	const short = 100 * time.Millisecond
	ft := newFakeTimers()
	type result struct {
		code int
		err  error
	}
	res, returned := make(chan result, 1), make(chan struct{})
	go func() {
		code, err := boundedWait(func() int { defer close(ended); <-stuck; return 0 },
			func() { close(killStarted); defer close(killed); <-release }, short, ft.newTimer)
		res <- result{code, err}
		close(returned)
	}()
	if got := <-ft.armed; got != short {
		t.Fatalf("the deadline timer was armed with %v, want the deadline %v", got, short)
	}
	if got := <-ft.armed; got != short+killGrace {
		t.Fatalf("the grace timer was armed with %v, want the deadline and the grace %v", got, short+killGrace)
	}
	ft.fire(t, 0, "deadline", returned)
	<-killStarted
	ft.fire(t, 1, "grace", returned)
	r := <-res
	if !errors.Is(r.err, context.DeadlineExceeded) || !strings.Contains(r.err.Error(), "not read to its end") || !strings.Contains(r.err.Error(), "kill took had not returned") || !strings.Contains(r.err.Error(), "deadline timer fired") || r.code != -1 {
		t.Fatalf("a wait of %v that never ends gave %d, %v: want -1 and a red that names the read, the kill and both timers", short, r.code, r.err)
	}
	close(stuck)
	close(release)
	<-ended
	<-killed
}

// A program that never exits, waited on with a short deadline and the production timers, ends with -1 and an error
// that names the wait it was in: ptyprog's menu waits for a key that never comes. Nothing here is asserted in
// seconds: the bound's timing is the fake-timer test's, and the test binary's own timeout is the only bound of this one.
//
// What it costs when this fails: a stuck pty test hangs until the test binary's own timeout, and says only that it
// ran out of time, not what it was waiting for.
func TestAStuckPtyWaitIsANamedRedWithinItsDeadline(t *testing.T) {
	t.Parallel()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=menu"}
	p, err := uitest.StartPty(t.Context(), cmd, 60, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if _, ok := p.WaitFor(ptyPatience, func(s string, _ time.Duration) bool { return strings.Contains(s, "What now?") }); !ok {
		t.Fatalf("the menu never showed:\n%s", p.Screen())
	}
	const short = 200 * time.Millisecond
	code, err := waitWithin(p, cmd, short)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "had not exited") || code != -1 {
		t.Fatalf("a wait of %v on a program waiting for a key gave %d, %v: want -1 and a red that names the wait for the exit", short, code, err)
	}
}

// helpAt runs the program with args and env on a pty cols wide, or on pipes
// when cols is 0, and returns what it wrote and how long it took. The pty
// answers the queries fang and lipgloss send, as a terminal does: left
// unanswered, each waits out 2 s before the program goes on (measured at
// 4.2 s for one help run; answered, 13 ms), and that wait is theirs, not the
// product's.
func helpAt(t *testing.T, cols int, env []string, args ...string) (string, time.Duration) {
	t.Helper()
	return helpRun(t, cols, env, true, args...)
}

// helpRun is helpAt with the choice of answering the queries. A pty that
// answers none is how TestHelpFitsAPty holds that help still returns.
func helpRun(t *testing.T, cols int, env []string, answer bool, args ...string) (string, time.Duration) {
	t.Helper()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, args...)
	cmd.Env = env // nothing of the tests' own: the program reads only what a case gives it
	start := time.Now()
	var out bytes.Buffer
	if cols == 0 {
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("%v: %s", err, out.String())
		}
		return out.String(), time.Since(start)
	}
	p, err := uitest.StartPty(t.Context(), cmd, cols, 50, !answer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if code := waitPty(t, p, cmd); code != 0 {
		t.Fatalf("exit %d: %s", code, p.Screen())
	}
	return p.Styled(), time.Since(start)
}

// `tool --help` at a terminal holds colour escapes. Plant: wrap the stream
// again in a writer that is no file, and the count is 0 and this is red.
//
// What it costs when this fails: the house help colours never show at a
// terminal, and Windows consoles are never switched to escapes.
func TestHelpAtAPtyHasColour(t *testing.T) {
	t.Parallel()
	got, _ := helpAt(t, 80, []string{"TERM=xterm-256color"}, "--help")
	if n := strings.Count(got, "\x1b["); n == 0 {
		t.Errorf("help at a terminal holds no colour escape: %q", got)
	}
}

// Every other face of help holds no escape byte: a pipe, --no-color, NO_COLOR
// set to anything, and TERM=dumb.
func TestHelpHoldsNoEscapeWhereColourIsNotWanted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		cols int
		env  []string
		args []string
	}{
		{"a pipe", 0, []string{"TERM=xterm-256color"}, []string{"--help"}},
		{"--no-color", 80, []string{"TERM=xterm-256color"}, []string{"--no-color", "--help"}},
		{"NO_COLOR", 80, []string{"TERM=xterm-256color", "NO_COLOR=yes"}, []string{"--help"}},
		{"TERM=dumb", 80, []string{"TERM=dumb"}, []string{"--help"}},
	} {
		got, _ := helpAt(t, c.cols, c.env, c.args...)
		if strings.ContainsRune(got, '\x1b') {
			t.Errorf("%s: help holds an escape byte: %q", c.name, got)
		}
		if !strings.Contains(got, "loud") {
			t.Errorf("%s: help lost its flags: %q", c.name, got)
		}
	}
}

// Help fits the terminal at 80, 60 and 40 columns under a pty that answers the queries as a
// terminal does: every row, the flag and command rows too, as ui draws it at the screen's width
// and not at fang's own. That help still
// returns at a pty that answers nothing is held at the release tier, by TestHelpFitsAPty.
func TestHelpFitsAPtyAtEachWidth(t *testing.T) {
	t.Parallel()
	for _, cols := range []int{80, 60, 40} {
		t.Run(strconv.Itoa(cols), func(t *testing.T) {
			t.Parallel()
			got, _ := helpAt(t, cols, []string{"TERM=xterm-256color"}, "--help")
			for i, l := range strings.Split(got, "\n") {
				if w := ansi.StringWidth(strings.TrimRight(l, "\r ")); w > cols {
					t.Errorf("row %d is %d columns wide on a %d-column screen: %q", i+1, w, cols, l)
				}
			}
		})
	}
}

// A child that exits at once, as no-colour help does, has all its output read by the master.
//
// What it costs when this fails: the pty tests read an empty screen under load and fail on a
// program that is right.
func TestAChildThatExitsAtOnceIsReadWhole(t *testing.T) {
	t.Parallel()
	childExitsAtOnce(t, 5)
}

// childExitsAtOnce runs the exits-at-once child n times and holds each run to its whole output. A
// push runs it 5 times; the release tier runs it 50 (TestAChildThatExitsAtOnceIsReadWholeFifty), a
// stress that took 1.3 s alone and over 4 s at a push under load.
func childExitsAtOnce(t *testing.T, n int) {
	t.Helper()
	for range n {
		got, _ := helpAt(t, 80, []string{"TERM=xterm-256color"}, "--no-color", "--help")
		if !strings.Contains(got, "loud") {
			t.Fatalf("help read as %q", got)
		}
	}
}
