//go:build !windows

package ui

// A prompt at a real terminal, ended by SIGTERM and not by a person.

import (
	"os/exec"
	"strings"
	"syscall" //nolint:depguard // the signal under test is SIGTERM, which go-proc's handle does not send (arch.ports.24)
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

// A prompt that SIGTERM ends was not answered, whatever value it holds: it ends as backed out of, declined.
func TestAPromptEndedBySIGTERMIsNotAnswered(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ field, keys string }{
		{"confirm", "\x1b[D"},
		{"select", "\x1b[B"},
		{"text", "up"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			t.Parallel()
			exe, err := ptyProgram()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), exe)
			cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=signalled", "PTYPROG_FIELD=" + tc.field}
			p, err := uitest.StartPty(t.Context(), cmd, 60, 50, false)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			quiet := func(s string, idle time.Duration) bool {
				return strings.Contains(s, "Which way?") && idle >= 200*time.Millisecond
			}
			if _, ok := p.WaitFor(20*time.Second, quiet); !ok {
				t.Fatalf("the prompt was not drawn, and quiet, in 20 s:\n%s", p.Screen())
			}
			_ = p.Send(tc.keys)
			if _, ok := p.WaitFor(20*time.Second, quiet); !ok {
				t.Fatalf("the prompt was not quiet after the keys in 20 s:\n%s", p.Screen())
			}
			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil { //nolint:forbidigo // the signal under test (go.concurrency.4)
				t.Fatal(err)
			}
			code := waitPty(t, p, cmd)
			if s := p.Screen(); code != 6 || strings.Contains(s, "ANSWERED") {
				t.Errorf("exit %d, want 6 (declined), and no answer:\n%s", code, s)
			}
		})
	}
}
