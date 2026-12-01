//go:build unix

package ui

// The line a dry run ends on, pasted into sh.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// The line a dry run ends on, pasted into sh, runs the command applied.
func TestTheClosingLinePastedIntoShRunsTheCommandApplied(t *testing.T) {
	t.Parallel()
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
	t.Cleanup(p.Close)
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
