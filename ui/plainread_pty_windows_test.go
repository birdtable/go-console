package ui

// A plain question under Execute at a Windows console, whose read cannot be ended: it is left behind.

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

// Ctrl+C typed at a plain question ends it, not answered and declined, though its read still waits.
func TestCtrlCEndsAPlainQuestion(t *testing.T) {
	t.Parallel()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"confirm", "password", "secret", "own-then-password"} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			cmd := exec.CommandContext(t.Context(), exe)
			cmd.Env = append(os.Environ(), "ACCESSIBLE=1", "PTYPROG=plain", "PTYPROG_FIELD="+field)
			p, err := uitest.StartPty(t.Context(), cmd, 60, 50, false)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
				return strings.Contains(s, "Which way?") && idle >= 200*time.Millisecond
			}); !ok {
				t.Fatalf("the question was not asked, and quiet, in 20 s:\n%s", p.Screen())
			}
			if field == "own-then-password" { // a line taken before the password, in a form with its own output
				if err := p.Send("y\r"); err != nil {
					t.Fatal(err)
				}
				if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
					return strings.Contains(s, "Password?") && idle >= 200*time.Millisecond
				}); !ok {
					t.Fatalf("the password was not asked, and quiet, in 20 s:\n%s", p.Screen())
				}
			}
			if err := p.Send("\x03"); err != nil {
				t.Fatal(err)
			}
			if got := waitPty(t, p, cmd); got != 6 || strings.Contains(p.Screen(), "ANSWERED") {
				t.Errorf("exit %d, want 6 and no ANSWERED:\n%s", got, p.Screen())
			}
		})
	}
}

// The line a left question's read takes afterwards reaches no validator and no variable.
func TestALateLineReachesNoValidator(t *testing.T) {
	t.Parallel()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = append(os.Environ(), "ACCESSIBLE=1", "PTYPROG=plain", "PTYPROG_FIELD=late")
	p, err := uitest.StartPty(t.Context(), cmd, 60, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	for _, step := range []struct{ wait, send string }{{"Which way?", "\x03"}, {"WAITING", "north\r"}} {
		if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
			return strings.Contains(s, step.wait) && idle >= 200*time.Millisecond
		}); !ok {
			t.Fatalf("no %q, and quiet, in 20 s:\n%s", step.wait, p.Screen())
		}
		if err := p.Send(step.send); err != nil {
			t.Fatal(err)
		}
	}
	if got := waitPty(t, p, cmd); got != 6 || strings.Contains(p.Screen(), "VALIDATED") || !strings.Contains(p.Screen(), `LATE typed=""`) {
		t.Errorf("exit %d, want 6, no VALIDATED and nothing typed:\n%s", got, p.Screen())
	}
}
