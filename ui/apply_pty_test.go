package ui

// The apply flow on a real terminal: the closing line a dry run ends on is the line that applies it, and the offer to
// run that line is made where a person can answer it, and nowhere else. The test binary applyprog runs on a pty.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

var applyProgram = sync.OnceValues(func() (string, error) { //nolint:gochecknoglobals // builds the test program once for every apply test, and nothing else reads it
	dir, err := os.MkdirTemp("", "applyprog-")
	if err != nil {
		return "", err
	}
	exe := filepath.Join(dir, "applyprog")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", exe, "./testdata/applyprog").CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build applyprog: %w: %s", err, out)
	}
	return exe, nil
})

// applyAt runs applyprog with args on a pty 200 columns wide, and returns the command and the pty.
func applyAt(t *testing.T, env []string, args ...string) (*exec.Cmd, *uitest.Pty) {
	t.Helper()
	exe, err := applyProgram()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, args...)
	cmd.Env = append([]string{"TERM=xterm-256color", "LANG=C.UTF-8"}, env...)
	p, err := uitest.StartPty(t.Context(), cmd, 200, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return cmd, p
}

func waitScreen(t *testing.T, p *uitest.Pty, what string) {
	t.Helper()
	if _, ok := p.WaitFor(ptyPatience, func(s string, _ time.Duration) bool { return strings.Contains(s, what) }); !ok {
		t.Fatalf("%q never showed:\n%s", what, p.Screen())
	}
}

func TestAYesToTheOfferRunsTheLineAppliedOnAFreshTree(t *testing.T) {
	t.Parallel()
	cmd, p := applyAt(t, nil, "fix", "--name", "a b")
	waitScreen(t, p, "Apply it now?")
	if s := p.Screen(); !strings.Contains(s, "applied=false") || !strings.Contains(s, "--apply") {
		t.Fatalf("the dry run did not end on the apply line before the offer:\n%s", s)
	}
	_ = p.Send("y")
	waitScreen(t, p, "applied=true")
	if code := waitPty(t, p, cmd); code != 0 {
		t.Fatalf("the applied run ended on %d:\n%s", code, p.Screen())
	}
}

func TestANoToTheOfferEndsTheDryRun(t *testing.T) {
	t.Parallel()
	cmd, p := applyAt(t, nil, "fix", "--name", "x")
	waitScreen(t, p, "Apply it now?")
	_ = p.Send("n")
	if code := waitPty(t, p, cmd); code != 0 || strings.Contains(p.Screen(), "applied=true") {
		t.Fatalf("a no to the offer gave code %d:\n%s", code, p.Screen())
	}
}

func TestYesNeverAnswersTheOffer(t *testing.T) {
	t.Parallel()
	cmd, p := applyAt(t, nil, "fix", "--name", "x", "--yes")
	code := waitPty(t, p, cmd)
	s := p.Screen()
	if code != 0 || strings.Contains(s, "applied=true") || strings.Contains(s, "Apply it now?") || !strings.Contains(s, "applied=false") {
		t.Fatalf("--yes at a terminal gave code %d, and the run was not left dry with no offer:\n%s", code, s)
	}
}

func TestTheOffUnderNoApplyOfferMakesNoOffer(t *testing.T) {
	t.Parallel()
	cmd, p := applyAt(t, []string{"APPLYPROG=nooffer"}, "fix", "--name", "x")
	code := waitPty(t, p, cmd)
	s := p.Screen()
	if code != 0 || strings.Contains(s, "Apply it now?") || !strings.Contains(s, "applyprog fix --name x --apply") {
		t.Fatalf("NoApplyOffer gave code %d, an offer or no closing line:\n%s", code, s)
	}
}

func TestACommandThatDoesNotWriteMakesNoOffer(t *testing.T) {
	t.Parallel()
	cmd, p := applyAt(t, nil, "show")
	code := waitPty(t, p, cmd)
	if s := p.Screen(); code != 0 || strings.Contains(s, "Apply it now?") || strings.Contains(s, "--apply") {
		t.Fatalf("show gave code %d, an offer or an apply line:\n%s", code, s)
	}
}

// The line a dry run ends on, pasted into sh, runs the command applied.
func TestTheClosingLinePastedIntoShRunsTheCommandApplied(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("a POSIX shell's line")
	}
	exe, err := applyProgram()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(exe)
	sh := func(line string) *exec.Cmd {
		c := exec.CommandContext(t.Context(), "sh", "-c", line)
		c.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "APPLYPROG=nooffer", "PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")}
		return c
	}
	cmd := sh(`applyprog fix --name "a b" -- "-x y"`)
	p, err := uitest.StartPty(t.Context(), cmd, 200, 50, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	waitPty(t, p, cmd)
	var line string
	for l := range strings.SplitSeq(p.Screen(), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "applyprog fix") {
			line = l
		}
	}
	if want := `applyprog fix --name 'a b' --apply -- '-x y'`; line != want {
		t.Fatalf("the closing line is %q, want %q:\n%s", line, want, p.Screen())
	}
	out, err := sh(line).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "applied=true") {
		t.Fatalf("the line did not run the command applied (%v):\n%s", err, out)
	}
}
