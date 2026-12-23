//go:build !windows

package ui

// A prompt under Execute with WithoutSignals, at a real terminal, in a program that takes the signals itself.

import (
	"os/exec"
	"strings"
	"syscall" //nolint:depguard // the signals under test are the ones a caller takes on (arch.ports.24)
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

// A caller that ends its context on the signal ends the prompt that is up: not answered, declined, and the
// terminal's mode as before. One that only hears the signal leaves the prompt up, to be answered.
func TestWithoutSignalsAPromptIsTheCallers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, prog, field string
		sig               syscall.Signal
		code              int
		want, never       []string
	}{
		{"cancelled confirm", "cancelled", "confirm", syscall.SIGTERM, 6, []string{"STOPPED terminated", "mode-same:true"}, []string{"ANSWERED"}}, //nolint:forbidigo // the signal under test
		{"cancelled select", "cancelled", "select", syscall.SIGINT, 6, []string{"STOPPED interrupt", "mode-same:true"}, []string{"ANSWERED"}},
		{"heard SIGTERM", "listening", "confirm", syscall.SIGTERM, 0, []string{"ANSWERED", "mode-same:true"}, []string{"STOPPED"}}, //nolint:forbidigo // the signal under test
		{"heard SIGINT", "listening", "select", syscall.SIGINT, 0, []string{"ANSWERED", "mode-same:true"}, []string{"STOPPED"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			exe, err := ptyProgram()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), exe)
			cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=" + tc.prog, "PTYPROG_FIELD=" + tc.field, "PTYPROG_RUN=1"}
			p, err := uitest.StartPty(t.Context(), cmd, 60, 50, false)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(p.Close)
			if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
				return strings.Contains(s, "Which way?") && idle >= 200*time.Millisecond
			}); !ok {
				t.Fatalf("the prompt was not drawn, and quiet, in 20 s:\n%s", p.Screen())
			}
			if err := cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			if tc.prog == "listening" {
				if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
					return strings.Contains(s, "HEARD") && idle >= 200*time.Millisecond
				}); !ok {
					t.Fatalf("the caller did not hear the signal in 20 s:\n%s", p.Screen())
				}
				_ = p.Send("\r")
			}
			code := waitPty(t, p, cmd)
			s := p.Screen()
			if code != tc.code {
				t.Errorf("exit %d, want %d:\n%s", code, tc.code, s)
			}
			for _, w := range tc.want {
				if !strings.Contains(s, w) {
					t.Errorf("no %q on the screen:\n%s", w, s)
				}
			}
			for _, w := range tc.never {
				if strings.Contains(s, w) {
					t.Errorf("%q on the screen:\n%s", w, s)
				}
			}
		})
	}
}
