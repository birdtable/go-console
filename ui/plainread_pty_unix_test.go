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

// SIGINT and SIGTERM end a plain password field and Secret too: not answered, declined, and echo as before.
func TestASignalEndsAPlainPasswordQuestion(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"password", "secret"} {
		for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} { //nolint:forbidigo // the signals under test
			t.Run(field+" "+sig.String(), func(t *testing.T) {
				t.Parallel()
				plainQuestion(t, "plain", field, 6, func(_ *uitest.Pty, cmd *exec.Cmd) error { return cmd.Process.Signal(sig) })
			})
		}
	}
}

// Ctrl-D at a plain confirm whose default is yes is no answer: a default nobody chose.
func TestEndOfInputIsNoAnswerToAPlainConfirm(t *testing.T) {
	t.Parallel()
	plainQuestion(t, "plain", "yes", 6, func(p *uitest.Pty, _ *exec.Cmd) error { return p.Send("\x04") })
}

// A form that would go on at an end of input is left by a signal and by Ctrl-D alike: declined, its question shown
// once, no later field asked and no panic of huh's. So is it by a second Ctrl-D after text with no line end.
func TestACutPlainFormAsksNothingMore(t *testing.T) {
	t.Parallel()
	signal := func(sig syscall.Signal) func(*uitest.Pty, *exec.Cmd) error {
		return func(_ *uitest.Pty, cmd *exec.Cmd) error { return cmd.Process.Signal(sig) }
	}
	ctrlD := func(p *uitest.Pty, _ *exec.Cmd) error { return p.Send("\x04") }
	twice := func(typed string) func(*uitest.Pty, *exec.Cmd) error {
		return func(p *uitest.Pty, _ *exec.Cmd) error { return p.Send(typed + "\x04\x04") }
	}
	for _, tc := range []struct {
		name, field string
		end         func(*uitest.Pty, *exec.Cmd) error
	}{
		{"a refused select SIGTERM", "refused", signal(syscall.SIGTERM)}, //nolint:forbidigo // the signal under test
		{"a refused multi-select SIGINT", "multi", signal(syscall.SIGINT)},
		{"a select with no Value SIGTERM", "novalue", signal(syscall.SIGTERM)},           //nolint:forbidigo // the signal under test
		{"a password after a confirm SIGTERM", "then-password", signal(syscall.SIGTERM)}, //nolint:forbidigo // the signal under test
		{"a refused select Ctrl-D", "refused", ctrlD},
		{"a select with no Value Ctrl-D", "novalue", ctrlD},
		{"a refused text ended twice after text", "refused-text", twice("ab")},
		{"a refused select ended twice after text", "refused", twice("9")},
		{"a refused multi-select ended twice after text", "multi", twice("9")},
		{"a select with no Value ended twice after text", "novalue", twice("9")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := plainQuestion(t, "plain", tc.field, 6, tc.end)
			if strings.Count(s, "Which way?") != 1 || strings.Contains(s, "Password?") || strings.Contains(s, "panic:") {
				t.Errorf("want the question once, no password asked and no panic:\n%s", s)
			}
		})
	}
}

// Ctrl-D with nothing typed, or twice after text, is no answer to a password field or to Secret either.
func TestEndOfInputIsNoAnswerToAPlainPassword(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"password", "secret"} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			plainQuestion(t, "plain", field, 6, func(p *uitest.Pty, _ *exec.Cmd) error { return p.Send("\x04") })
		})
		t.Run(field+" after text", func(t *testing.T) {
			t.Parallel()
			plainQuestion(t, "plain", field, 6, func(p *uitest.Pty, _ *exec.Cmd) error { return p.Send("ab\x04\x04") })
		})
		t.Run(field+" after a word erased", func(t *testing.T) {
			t.Parallel()
			// The count of what is typed does not follow a word erase: the second Ctrl-D ends it.
			plainQuestion(t, "plain", field, 6, func(p *uitest.Pty, _ *exec.Cmd) error { return p.Send("ab\x17\x04\x04") })
		})
		t.Run(field+" answered with an end of input behind", func(t *testing.T) {
			t.Parallel()
			p, cmd := startPlain(t, "plain", field)
			if err := p.Send("pw\r\x04"); err != nil {
				t.Fatal(err)
			}
			if got := waitPty(t, p, cmd); got != 0 || !strings.Contains(p.Screen(), `typed="pw"`) {
				t.Errorf("exit %d, want 0 and the line typed:\n%s", got, p.Screen())
			}
		})
	}
}

// A panic of a caller's validator is not taken for a cut: it ends the run as any panic does.
func TestAPanicInAPlainQuestionsValidatorStaysAPanic(t *testing.T) {
	t.Parallel()
	p, cmd := startPlain(t, "plain", "panics", uitest.PtyScrollback(500))
	if err := p.Send("north\r"); err != nil {
		t.Fatal(err)
	}
	if got := waitPty(t, p, cmd); got != 1 || !strings.Contains(p.Screen(), "the command stopped on an internal error") {
		t.Errorf("exit %d, want 1 and the internal error:\n%s", got, p.Screen())
	}
	if all := p.Scrollback() + "\n" + p.Screen(); !strings.Contains(all, "theValidatorsPanic") {
		t.Errorf("the validator is not named in any stack:\n%s", all)
	}
}

// A plain form with an output of the caller's own keeps it, where the session has none.
func TestAPlainQuestionKeepsACallersOutput(t *testing.T) {
	t.Parallel()
	p, cmd := startPlain(t, "plain", "own-output")
	if err := p.Send("north\r"); err != nil {
		t.Fatal(err)
	}
	if got := waitPty(t, p, cmd); got != 0 || !strings.Contains(p.Screen(), `OWN=true typed="north"`) {
		t.Errorf("exit %d, want 0, the question at the caller's output and the line typed:\n%s", got, p.Screen())
	}
}

// The question after an ended one reads the terminal afresh: nothing is left reading that would take its line.
func TestAPlainQuestionAfterAnEndedOneReadsItsOwnLine(t *testing.T) {
	t.Parallel()
	p, cmd := startPlain(t, "plain", "twice")
	if err := p.Send("\x04"); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
		_, after, ended := strings.Cut(s, "ABORTED")
		return ended && strings.Contains(after, "Which way?") && idle >= 200*time.Millisecond
	}); !ok {
		t.Fatalf("the second question was not asked, and quiet, in 20 s:\n%s", p.Screen())
	}
	if err := p.Send("north\r"); err != nil {
		t.Fatal(err)
	}
	if got := waitPty(t, p, cmd); got != 0 || !strings.Contains(p.Screen(), `ANSWERED typed="north"`) {
		t.Errorf("exit %d, want 0 and the line typed:\n%s", got, p.Screen())
	}
}

// plainQuestion runs the test program's question of field asked plainly, does end to it once it is up, and holds
// the run to code, with no answer read and the mode as before.
func plainQuestion(t *testing.T, prog, field string, code int, end func(*uitest.Pty, *exec.Cmd) error) string {
	t.Helper()
	p, cmd := startPlain(t, prog, field)
	if err := end(p, cmd); err != nil {
		t.Fatal(err)
	}
	got := waitPty(t, p, cmd)
	s := p.Screen()
	if got != code || strings.Contains(s, "ANSWERED") || !strings.Contains(s, "mode-same:true") {
		t.Errorf("exit %d, want %d, no ANSWERED and the mode as before:\n%s", got, code, s)
	}
	return s
}

// startPlain runs the test program's question of field asked plainly, and returns once it is up and quiet.
func startPlain(t *testing.T, prog, field string, opts ...uitest.PtyOption) (*uitest.Pty, *exec.Cmd) {
	t.Helper()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "ACCESSIBLE=1", "PTYPROG=" + prog, "PTYPROG_FIELD=" + field, "PTYPROG_RUN=1"}
	p, err := uitest.StartPty(t.Context(), cmd, 60, 50, false, opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
		return strings.Contains(s, "Which way?") && idle >= 200*time.Millisecond
	}); !ok {
		t.Fatalf("the question was not asked, and quiet, in 20 s:\n%s", p.Screen())
	}
	return p, cmd
}
