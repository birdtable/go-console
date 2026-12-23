//go:build !windows

package ui

// A plain line question under Execute at a real terminal: what ends it, and what it answers then.

import (
	"os/exec"
	"strings"
	"syscall" //nolint:depguard // the signals under test (arch.ports.24)
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

// SIGINT and SIGTERM end a plain confirm, select and text: not answered, declined, and the terminal's mode as before.
func TestASignalEndsAPlainLineQuestion(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, prog, field string
		sig               syscall.Signal
	}{
		{"confirm SIGINT", "plain", "confirm", syscall.SIGINT},
		{"confirm SIGTERM", "plain", "confirm", syscall.SIGTERM}, //nolint:forbidigo // the signal under test
		{"select SIGINT", "plain", "select", syscall.SIGINT},
		{"text SIGINT", "plain", "input", syscall.SIGINT},
		{"a caller's context", "cancelled", "confirm", syscall.SIGTERM}, //nolint:forbidigo // WithoutSignals: the caller takes it and ends its context
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plainQuestion(t, tc.prog, tc.field, 6, func(_ *uitest.Pty, cmd *exec.Cmd) error {
				return cmd.Process.Signal(tc.sig)
			})
		})
	}
}

// Ctrl-D at a plain confirm whose default is yes is no answer: a default nobody chose.
func TestEndOfInputIsNoAnswerToAPlainConfirm(t *testing.T) {
	t.Parallel()
	plainQuestion(t, "plain", "yes", 6, func(p *uitest.Pty, _ *exec.Cmd) error { return p.Send("\x04") })
}

// plainQuestion runs the test program's question of field asked plainly, does end to it once it is up, and holds
// the run to code, with no answer read and the mode as before.
func plainQuestion(t *testing.T, prog, field string, code int, end func(*uitest.Pty, *exec.Cmd) error) {
	t.Helper()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "ACCESSIBLE=1", "PTYPROG=" + prog, "PTYPROG_FIELD=" + field, "PTYPROG_RUN=1"}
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
	if err := end(p, cmd); err != nil {
		t.Fatal(err)
	}
	got := waitPty(t, p, cmd)
	s := p.Screen()
	if got != code || strings.Contains(s, "ANSWERED") || !strings.Contains(s, "mode-same:true") {
		t.Errorf("exit %d, want %d, no ANSWERED and the mode as before:\n%s", got, code, s)
	}
}
