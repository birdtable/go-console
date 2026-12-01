package uitest_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

// A test that returns while the program at its pty still runs, and the program's child with it, leaves neither
// behind once its Cleanups have run: both are looked for by pid.
//
// What it costs when this fails: a pty test that fails or returns early leaves its program, or what that started,
// running on the machine after the run.
func TestATestThatReturnsEarlyLeavesNoProcessBehind(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(t.TempDir(), "tool.exe")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", exe, "../ui/testdata/ptyprog").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	gone := map[string]func() bool{}
	outer := t
	t.Run("returns early", func(t *testing.T) {
		t.Parallel()
		cmd := exec.CommandContext(t.Context(), exe)
		cmd.Env = []string{"TERM=xterm-256color", "PTYPROG=tree"}
		p, err := uitest.StartPty(t.Context(), cmd, 60, 10, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		said := regexp.MustCompile(`child (\d+) started`)
		screen, ok := p.WaitFor(20*time.Second, func(s string, _ time.Duration) bool { return said.MatchString(s) })
		if !ok {
			t.Fatalf("the program never said its child's pid:\n%s", screen)
		}
		child, err := strconv.Atoi(said.FindStringSubmatch(screen)[1])
		if err != nil {
			t.Fatal(err)
		}
		for name, pid := range map[string]int{"the program": cmd.Process.Pid, "its child": child} {
			gone[name] = watch(outer, pid)
			if gone[name]() {
				t.Fatalf("%s, pid %d, is not running before the test returns", name, pid)
			}
		}
		// A Cleanup of the outer test runs after this one has returned and run its own, and the last registered runs
		// first, so the look is made before watch's Cleanups let go of the processes.
		outer.Cleanup(func() {
			for name, isGone := range gone {
				if !isGone() {
					outer.Errorf("%s is still running after the test's Cleanups", name)
				}
			}
		})
	})
}

// Every test of this module that starts a program at a pty registers p.Close with t.Cleanup right after.
//
// What it costs when this fails: a new pty test that fails early leaves its program running.
func TestEveryPtyATestStartsIsClosedInCleanup(t *testing.T) {
	t.Parallel()
	start := regexp.MustCompile(`p, err :?= (uitest\.)?(StartPty|startOn)\(`)
	found := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := strings.Split(string(raw), "\n")
		for i, l := range lines {
			if !start.MatchString(l) {
				continue
			}
			found++
			if after := strings.Join(lines[i+1:min(i+5, len(lines))], "\n"); !strings.Contains(after, "t.Cleanup(p.Close)") {
				t.Errorf("%s:%d starts a program at a pty with no t.Cleanup(p.Close) right after", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found < 10 {
		t.Errorf("found %d pty starts in the tests, want the 10 or more there are: the search no longer matches them", found)
	}
}
