package ui

// A probe, on a throwaway branch: where a stuck wait's time goes after the kill. In CI on
// Windows it fails on every run by design, so ui-race-windows prints each run's steps; elsewhere it logs them.

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

func TestProbe319StuckWaitSteps(t *testing.T) {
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
	defer p.Close()
	if _, ok := p.WaitFor(ptyPatience, func(s string, _ time.Duration) bool { return strings.Contains(s, "What now?") }); !ok {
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
	p.Probe = mark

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

	const short = 200 * time.Millisecond
	done := make(chan int, 1)
	go func() { done <- p.Wait() }()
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
			mark("Wait returned")
			outcome = "exit"
		case <-time.After(killGrace):
			mark("killGrace timer fired")
			outcome = "grace ran out"
			select {
			case <-done:
				mark("Wait returned, after the grace")
			case <-time.After(60 * time.Second):
				mark("Wait still stuck 60s after the grace")
			}
		}
	}
	close(stop)
	worst := <-lateDone
	mu.Lock()
	defer mu.Unlock()
	report := t.Logf
	if runtime.GOOS == "windows" && os.Getenv("GITHUB_ACTIONS") == "true" {
		report = t.Errorf
	}
	report("PROBE319 outcome=%s total=%v worst-sleep-overshoot=%v\n%s", outcome, time.Since(start), worst, strings.Join(steps, "\n"))
}
