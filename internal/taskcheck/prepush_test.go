package taskcheck

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

// pushed runs hooks/pre-push as git runs it, from a folder of its own in a repository of its own, with hatch, where it
// is not empty, as the program beside it. It gives the exit code, what the run printed and the arguments of each call
// of that program, a line each.
func pushed(t *testing.T, hatch string) (code int, printed string, calls []string) {
	t.Helper()
	repo, hooks := t.TempDir(), t.TempDir()
	files := map[string]string{"pre-push": read(t, "hooks/pre-push")}
	if hatch != "" {
		files["hatch"] = hatch
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(hooks, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := testkit.GitPath(t)
	run := func(args ...string) ([]byte, error) {
		return exec.CommandContext(t.Context(), git, args...).CombinedOutput() //nolint:gosec // the host's git, on this test's own folders
	}
	if out, err := run("init", "--quiet", repo); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	out, err := run("-C", repo, "-c", "core.hooksPath="+filepath.ToSlash(hooks), "hook", "run", "pre-push", "--", "origin", "url")
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(filepath.Join(hooks, "calls"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(log) > 0 {
		calls = strings.Split(strings.TrimSuffix(string(log), "\n"), "\n")
	}
	return code, string(out), calls
}

// standIn is a program in hatch's place that writes down each call and exits armed for `hook armed`, 0 for any other.
func standIn(armed string) string {
	return "#!/bin/sh\necho \"$*\" >>\"$(dirname \"$0\")/calls\"\n[ \"$1 $2\" != \"hook armed\" ] || exit " + armed + "\n"
}

// What it costs when this fails: a push from a clone with no hatch beside the hook is not refused, so it leaves
// unchecked.
func TestAPushWithNoHatchBesideTheHookIsRefused(t *testing.T) {
	t.Parallel()
	code, printed, calls := pushed(t, "")
	if code != 2 || !strings.Contains(printed, "no armed hatch is beside this hook, so the push is not checked: refused") || len(calls) != 0 {
		t.Errorf("the push exits %d with calls %q, want 2, the refusal and no call:\n%s", code, calls, printed)
	}
}

// What it costs when this fails: a push from a clone whose installed hooks or pin differ from main's is checked by
// them.
func TestAPushFromAnUnarmedCloneIsRefused(t *testing.T) {
	t.Parallel()
	code, printed, calls := pushed(t, standIn("1"))
	if code != 2 || !strings.Contains(printed, "this clone is not armed with origin/main's hooks and pin, so the push is not checked: refused") || !slices.Equal(calls, []string{"hook armed"}) {
		t.Errorf("the push exits %d with calls %q, want 2, the refusal and the armed call alone:\n%s", code, calls, printed)
	}
}

// What it costs when this fails: the two refusals above are green because the hook never gets as far as the push
// check, whatever the clone's state.
func TestAPushFromAnArmedCloneReachesTheHookRunner(t *testing.T) {
	t.Parallel()
	code, printed, calls := pushed(t, standIn("0"))
	if code != 0 || len(calls) != 2 || calls[0] != "hook armed" || !strings.HasPrefix(calls[1], "hook pre-push origin url --sources ") {
		t.Errorf("the push exits %d with calls %q, want 0, the armed call and then the hook runner:\n%s", code, calls, printed)
	}
}
