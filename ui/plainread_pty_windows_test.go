package ui

// A plain question under Execute at a Windows console, whose read cannot be ended: it is left behind.

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"charm.land/huh/v2"

	"github.com/birdtable/go-console/uitest"
)

// A password read that is waited for is watched too: the newline huh writes for a line that came late is not taken.
func TestAPasswordWaitedForTakesNoLateLine(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	p := &plainInput{ctx: ctx, shown: io.Discard, stuck: make(chan struct{})}
	p.Fd()
	cancel()
	err := runCut(func() error {
		_, err := formOut{p, io.Discard}.Write([]byte("\n"))
		return err
	})
	if !errors.Is(err, huh.ErrUserAborted) {
		t.Errorf("the late line was taken: %v", err)
	}
}

// After Ctrl+C at a password, the line typed next is dropped: no validator sees it, no variable holds it.
func TestALineTypedAfterAPasswordEndedReachesNothing(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"late-password", "late-then-password", "late-secret"} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			exe, err := ptyProgram()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), exe)
			cmd.Env = append(os.Environ(), "ACCESSIBLE=1", "PTYPROG=plain", "PTYPROG_FIELD="+field, "PTYPROG_RUN=1")
			p, err := uitest.StartPty(t.Context(), cmd, 60, 50, false)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			shows := func(want ...string) {
				t.Helper()
				if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
					for _, w := range want {
						if strings.Contains(s, w) && idle >= 200*time.Millisecond {
							return true
						}
					}
					return false
				}); !ok {
					t.Fatalf("none of %q, and quiet, in 20 s:\n%s", want, p.Screen())
				}
			}
			send := func(keys string) {
				t.Helper()
				if err := p.Send(keys); err != nil {
					t.Fatal(err)
				}
			}
			shows("Which way?")
			if field == "late-then-password" {
				send("y\r")
				shows("Password?")
			}
			send("\x03")
			shows("ENDED", "mode-back:") // the read may have ended with Ctrl+C: no row waits for that
			_ = p.Send("late\r")         // and the program may be gone, so a failed send says nothing
			got := waitPty(t, p, cmd)
			s := p.Screen()
			if got != 6 || strings.Contains(s, "VALIDATED") || strings.Contains(s, "ANSWERED") ||
				!strings.Contains(s, `typed="" mode-back:true`) {
				t.Errorf("exit %d, want 6, no VALIDATED or ANSWERED, nothing typed and the mode back:\n%s", got, s)
			}
		})
	}
}

// Ctrl+C typed at a plain question ends it, not answered and declined, though its read still waits.
func TestCtrlCEndsAPlainQuestion(t *testing.T) {
	t.Parallel()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = append(os.Environ(), "ACCESSIBLE=1", "PTYPROG=plain", "PTYPROG_FIELD=confirm")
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
	if err := p.Send("\x03"); err != nil {
		t.Fatal(err)
	}
	if got := waitPty(t, p, cmd); got != 6 || strings.Contains(p.Screen(), "ANSWERED") {
		t.Errorf("exit %d, want 6 and no ANSWERED:\n%s", got, p.Screen())
	}
}
