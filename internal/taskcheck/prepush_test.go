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

// pushed runs the file script of hooks/ as git runs a pre-push hook for a push to remote at url, from a folder of its own in
// a repository of its own, with hatch, where it is not empty, as the program beside it. It gives the exit code, what the
// run printed and the arguments of each call of that program, a line each.
func pushed(t *testing.T, script, remote, url, hatch string) (code int, printed string, calls []string) {
	t.Helper()
	repo, hooks := t.TempDir(), t.TempDir()
	files := map[string]string{"pre-push": read(t, "hooks/"+script)}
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
		return exec.CommandContext(t.Context(), git, args...).CombinedOutput()
	}
	if out, err := run("init", "--quiet", repo); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	out, err := run("-C", repo, "-c", "core.hooksPath="+filepath.ToSlash(hooks), "hook", "run", "pre-push", "--", remote, url)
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

// What it costs when this fails: the hook runner's task checks less than what leaves and gofmt, and the push passes.
func TestThePushTierRunsTheLeakCheckAndThenGofmt(t *testing.T) {
	t.Parallel()
	code, printed, calls := pushed(t, "pre-push-tier", "origin", "url", standIn("0"))
	if want := []string{"leak --names-list-env GRAGAS_NAMES_FILE", "fmt"}; code != 0 || !slices.Equal(calls, want) {
		t.Errorf("the tier exits %d with calls %q, want 0 and %q:\n%s", code, calls, want, printed)
	}
}

// What it costs when this fails: a leak check that refuses is followed by a gofmt that passes, and the push leaves.
func TestARefusedLeakCheckEndsThePushTier(t *testing.T) {
	t.Parallel()
	refusing := standIn("0") + "[ \"$1\" != leak ] || exit 1\n"
	code, printed, calls := pushed(t, "pre-push-tier", "origin", "url", refusing)
	if code != 1 || !slices.Equal(calls, []string{"leak --names-list-env GRAGAS_NAMES_FILE"}) {
		t.Errorf("the tier exits %d with calls %q, want 1 and the leak call alone:\n%s", code, calls, printed)
	}
}
