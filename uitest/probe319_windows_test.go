package uitest

// A probe, on a throwaway branch: where a stuck wait's time goes after the kill, step by step through Wait's
// Windows path (the process reaped, the ConPTY closed, the output read to its end). It fails on every run by
// design, so the repeat job prints each run's steps.

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/xpty"
)

func TestProbe319StuckWaitSteps(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(t.TempDir(), "ptyprog.exe")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", exe, "../ui/testdata/ptyprog").CombinedOutput(); err != nil {
		t.Fatalf("go build ptyprog: %v: %s", err, out)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=menu"}
	p, err := StartPty(t.Context(), cmd, 60, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, ok := p.WaitFor(20*time.Second, func(s string, _ time.Duration) bool { return strings.Contains(s, "What now?") }); !ok {
		t.Fatalf("the menu never showed:\n%s", p.Screen())
	}

	var mu sync.Mutex
	var steps []string
	start := time.Now()
	mark := func(s string) {
		mu.Lock()
		defer mu.Unlock()
		steps = append(steps, fmt.Sprintf("%8.3fs %s", time.Since(start).Seconds(), s))
	}

	// The scheduler's lateness while the wait runs: a 10ms sleep, the most it overshot.
	stop := make(chan struct{})
	lateDone := make(chan time.Duration, 1)
	go func() {
		var worst time.Duration
		for {
			select {
			case <-stop:
				lateDone <- worst
				return
			default:
			}
			s := time.Now()
			time.Sleep(10 * time.Millisecond)
			worst = max(worst, time.Since(s)-10*time.Millisecond)
		}
	}()

	// Wait's Windows path, its steps marked.
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = xpty.WaitProcess(p.ctx, p.cmd)
		mark("WaitProcess returned")
		_ = p.pty.Close()
		mark("pty.Close returned")
		<-p.read
		mark("read ended")
	}()

	const short, grace = 200 * time.Millisecond, 5 * time.Second
	outcome := ""
	select {
	case <-done:
		outcome = "exited before the deadline"
	case <-time.After(short):
		mark("deadline timer fired")
		_ = cmd.Process.Kill()
		mark("Kill returned")
		select {
		case <-done:
			outcome = "exit"
		case <-time.After(grace):
			mark("grace timer fired")
			outcome = "grace ran out"
			select {
			case <-done:
			case <-time.After(60 * time.Second):
				mark("still stuck 60s after the grace")
			}
		}
	}
	close(stop)
	worst := <-lateDone
	mu.Lock()
	defer mu.Unlock()
	t.Errorf("PROBE319 outcome=%s total=%v worst-sleep-overshoot=%v\n%s", outcome, time.Since(start), worst, strings.Join(steps, "\n"))
}
