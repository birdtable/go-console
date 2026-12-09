package taskcheck

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit/taskfile"
)

// read is a file of the repository, with the line ends of a Windows checkout made plain.
func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// block is the lines under head in text, up to the first line that is no deeper than head.
func block(text, head string) string {
	_, rest, ok := strings.Cut("\n"+text, "\n"+head+"\n")
	if !ok {
		return ""
	}
	depth := len(head) - len(strings.TrimLeft(head, " "))
	var b strings.Builder
	for l := range strings.SplitSeq(rest, "\n") {
		if l != "" && len(l)-len(strings.TrimLeft(l, " ")) <= depth {
			break
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}

// commands are the lines of text that are neither blank nor a comment, without their indent.
func commands(text string) []string {
	var out []string
	for l := range strings.SplitSeq(text, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// A push runs the leak check and gofmt, by the armed hatch beside the hook, and nothing else.
//
// What it costs when this fails: a push runs tests or a build on the machine again and takes minutes, arms the clone
// in the middle of itself, is checked by a hatch the pushed branch pins, or a branch changes the hook or the pin and
// the push does not refuse it.
func TestThePushTierIsTheLeakTierAlone(t *testing.T) {
	t.Parallel()
	want := []string{
		"- cmd: go tool -modfile=tools/hatch.mod hatch leak --names-list-env GRAGAS_NAMES_FILE",
		"timeout: 5m",
		"- cmd: go tool -modfile=tools/hatch.mod hatch fmt",
		"timeout: 1m",
	}
	_, cmds, _ := strings.Cut(block(read(t, "Taskfile.yml"), "  pre-push:"), "    cmds:\n")
	if got := commands(cmds); !slices.Equal(got, want) {
		t.Errorf("task pre-push runs %q, want %q", got, want)
	}
	hook := []string{
		`set -eu`,
		`d=$(cd "$(dirname "$0")" && pwd)`,
		`h="$d/hatch"`,
		`refuse() {`,
		`echo "pre-push: $1, so the push is not checked: refused. Arm the clone, then push again: go run github.com/birdtable/hatch/cmd/hatch@v0.13.0 hook arm" >&2`,
		`exit 2`,
		`}`,
		`case "${1:-}" in -*) refuse "a remote named as a flag" ;; esac`,
		`case "${2:-}" in -*) refuse "a remote named as a flag" ;; esac`,
		`[ -x "$h" ] || refuse "no armed hatch is beside this hook"`,
		`cd "$(git rev-parse --show-toplevel)"`,
		`env -u GIT_DIR -u GIT_WORK_TREE -u GIT_COMMON_DIR "$h" hook armed >&2 || refuse "this clone is not armed with origin/main's hooks and pin"`,
		`exec "$h" hook pre-push "$@" \`,
		`--sources hooks/pre-push,hooks/pre-push-tier,tools/hatch.mod,tools/hatch.sum \`,
		`--keep HATCH_ALLOW_HOOKS,GRAGAS_NAMES_FILE \`,
		`--timeout 100s \`,
		`-- sh "$d/pre-push-tier"`,
	}
	if got := commands(read(t, "hooks/pre-push")); !slices.Equal(got, hook) {
		t.Errorf("hooks/pre-push runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(hook, "\n"))
	}
	tier := []string{
		`set -eu`,
		`h="$(cd "$(dirname "$0")" && pwd)/hatch"`,
		`"$h" leak --names-list-env GRAGAS_NAMES_FILE`,
		`exec "$h" fmt`,
	}
	if got := commands(read(t, "hooks/pre-push-tier")); !slices.Equal(got, tier) {
		t.Errorf("hooks/pre-push-tier runs\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tier, "\n"))
	}
}

// What left the push runs on a pull request: the checks job's steps, the lint of all three systems in the gragas job,
// and the tests in the test job, under the race detector on Linux.
//
// What it costs when this fails: a check that no push runs any more is run by no job either, and nothing is red.
func TestWhatLeftThePushRunsOnAPullRequest(t *testing.T) {
	t.Parallel()
	workflow := read(t, ".github/workflows/test.yml")
	checks := block(workflow, "  checks:")
	if !strings.Contains(checks, "fetch-depth: 0") {
		t.Error("the checks job does not fetch the history and its tags")
	}
	const task = "go tool -modfile=tools/task.mod task "
	for _, run := range []string{
		task + "fmt", task + "size", task + "secrets", "go tool gate marks", "go tool gate contract",
		task + "apigate", task + "vet-systems",
	} {
		step := "        if: ${{ !cancelled() }}\n        run: " + run + "\n"
		if !strings.Contains(checks, step) {
			t.Errorf("the checks job has no step that runs %q after a failed one", run)
		}
	}
	lint := block(workflow, "  gragas:")
	for _, want := range []string{"for os in linux darwin windows; do", `GOOS=$os "$lint" run`, "the lint's verdict"} {
		if !strings.Contains(lint, want) {
			t.Errorf("the gragas job has no %q", want)
		}
	}
	test := block(workflow, "  test:")
	for _, want := range []string{
		"os: [ubuntu-latest, windows-latest, macos-latest]", "run: go mod tidy -diff", "run: go vet ./...",
		`if [ "$RUNNER_OS" = Linux ]; then`, "race=-race", "go test -json $race -shuffle=on -count=1 ./...",
	} {
		if !strings.Contains(test, want) {
			t.Errorf("the test job has no %q", want)
		}
	}
}

// verdict is the one job of test.yml that main requires, so it needs every other job and runs when one failed.
//
// What it costs when this fails: a job that verdict does not need is red and the pull request still merges.
func TestTheVerdictNeedsEveryJob(t *testing.T) {
	t.Parallel()
	workflow := read(t, ".github/workflows/test.yml")
	var jobs []string
	for l := range strings.SplitSeq(block(workflow, "jobs:"), "\n") {
		name, ok := strings.CutPrefix(l, "  ")
		if ok && !strings.HasPrefix(name, " ") && !strings.HasPrefix(name, "#") && strings.HasSuffix(name, ":") && name != "verdict:" {
			jobs = append(jobs, strings.TrimSuffix(name, ":"))
		}
	}
	verdict := block(workflow, "  verdict:")
	for _, want := range []string{"if: always()", "needs: [" + strings.Join(jobs, ", ") + "]", `all(.[]; .result == "success")`} {
		if len(jobs) == 0 || !strings.Contains(verdict, want) {
			t.Errorf("the verdict job has no %q", want)
		}
	}
}

// Taskfile.yml calls Go: a task's commands run a Go program, or one binary with its arguments,
// and keep their logic, paths and temporary folders in Go. The check is go-testkit's, the one that every library's
// Taskfile is held to; it refuses a shell utility, a pipe, a redirection to a file, a shell loop, a /tmp path and a path
// joined in shell. It runs in the commit tier, as the task taskfile.
//
// What it costs when this fails: go-task runs the shell in Taskfile.yml through its own interpreter, which runs it
// differently on Windows (it cannot append an external program's output with >> there, and its tar takes no -C), and
// no vet, build or lint reads it, so a gate that passes on one system fails on another.
func TestTheTaskfileCallsGo(t *testing.T) {
	t.Parallel()
	taskfile.Check(t, "../..")
}

// A tier's members are the Taskfile's tasks: the tiers name their members in one line each, which the
// go tool gate tier call reads, so a task the line does not name is run by no tier, and a name that is no task fails
// at the run. The members of task api, which is none of the tiers' own, are in release.
//
// What it costs when this fails: a member added to api and not to the tier is run by neither, so a gate stops
// holding what it held and nothing is red.
func TestTheMembersOfATierAreTheTaskfilesTasks(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	tasks := map[string]bool{}
	tiers := map[string][]string{}
	var api []string
	for l := range strings.SplitSeq(string(b), "\n") {
		if name, ok := strings.CutPrefix(l, "  "); ok && strings.HasSuffix(name, ":") && !strings.HasPrefix(name, " ") {
			tasks[strings.TrimSuffix(name, ":")] = true
		}
		if rest, ok := strings.CutPrefix(l, "      - cmd: go tool gate tier "); ok {
			f := strings.Fields(rest)
			tiers[f[0]] = f[1:]
		}
		if rest, ok := strings.CutPrefix(l, "    deps: ["); ok && strings.Contains(rest, "apigate") {
			api = strings.Split(strings.TrimSuffix(rest, "]"), ", ")
		}
	}
	native := map[string]bool{"fmt": true, "size": true, "marks": true, "contract": true, "help-pty": true}
	for tier, members := range tiers {
		have := map[string]bool{}
		for _, m := range members {
			name, _, _ := strings.Cut(m, ":")
			have[name] = true
			if !tasks[name] && !native[name] {
				t.Errorf("%s names %q, which is no task of Taskfile.yml", tier, name)
			}
		}
		if tier == "pre-commit" {
			continue
		}
		for _, a := range api {
			if !have[a] {
				t.Errorf("%s does not run %q, a member of task api", tier, a)
			}
		}
	}
	if len(tiers) != 2 || len(api) != 3 {
		t.Errorf("read %d tiers and %d members of api, want 2 and 3", len(tiers), len(api))
	}
}

// git runs git in dir, with an author of its own, and fails the test on any error.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// scopeCode runs the scope job's diff step, as its script is written in test.yml, in dir for the event, and returns
// the code output it writes.
func scopeCode(t *testing.T, dir, event string, env ...string) string {
	t.Helper()
	_, script, ok := strings.Cut(block(read(t, ".github/workflows/test.yml"), "  scope:"), "        run: |\n")
	if !ok {
		t.Fatal("the scope job has no run script")
	}
	var b strings.Builder
	for l := range strings.SplitSeq(script, "\n") {
		if l != "" && !strings.HasPrefix(l, "          ") {
			break
		}
		b.WriteString(strings.TrimPrefix(l, "          ") + "\n")
	}
	out := filepath.Join(t.TempDir(), "output")
	// -eo pipefail is how Actions starts a bash step, and what a pipe into grep -q has to survive.
	cmd := exec.CommandContext(t.Context(), "bash", "-eo", "pipefail", "-c", b.String())
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "EVENT="+event, "GITHUB_OUTPUT="+out), env...)
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the scope step: %v\n%s", err, o)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(got))
}

// A pull request that changes only the changelog sets code=false, and one that renames a code file into .changes/ does
// not: git diff --name-only prints a rename's new name alone, so --no-renames is what keeps the old one in view.
//
// What it costs when this fails: a pull request that moves code under .changes/ skips every test job, and verdict
// passes it.
func TestScopeRunsTheTestsForARenameOutOfCodeIntoChanges(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		files map[string]string
		move  [2]string
		want  string
	}{
		"a changelog entry added":                     {files: map[string]string{".changes/unreleased/a.yaml": "kind: Added\n"}, want: "code=false"},
		"a mark alone":                                {files: map[string]string{"docs/mark/x.svg": "<svg/>\n"}, want: "code=false"},
		"a go file under docs/mark/":                  {files: map[string]string{"docs/mark/x.go": "package mark\n"}, want: "code=true"},
		"a png at the root":                           {files: map[string]string{"x.png": "png\n"}, want: "code=false"},
		"an svg under testdata/":                      {files: map[string]string{"ui/testdata/x.svg": "<svg/>\n"}, want: "code=true"},
		"an svg beside a code file edited":            {files: map[string]string{"docs/x.svg": "<svg/>\n", "a.go": "package a // edited\n"}, want: "code=true"},
		"a code file renamed into .changes/":          {move: [2]string{"a.go", ".changes/a.go"}, want: "code=true"},
		"a code file edited":                          {files: map[string]string{"a.go": "package a // edited\n"}, want: "code=true"},
		"a changelog entry beside a code file edited": {files: map[string]string{".changes/x.md": "x\n", "a.go": "package a // edited\n"}, want: "code=true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			git(t, dir, "init", "-q", "-b", "main")
			if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n// "+strings.Repeat("a line that git reads as the same file\n// ", 8)+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, dir, "add", "--", "a.go")
			git(t, dir, "commit", "-q", "-m", "main")
			git(t, dir, "checkout", "-q", "-b", "pr")
			if tc.move[0] != "" {
				if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(tc.move[1])), 0o755); err != nil {
					t.Fatal(err)
				}
				git(t, dir, "mv", tc.move[0], tc.move[1])
			}
			for p, body := range tc.files {
				if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
				git(t, dir, "add", "--", p)
			}
			git(t, dir, "commit", "-q", "-m", "pr", "--allow-empty")
			git(t, dir, "checkout", "-q", "main")
			git(t, dir, "merge", "-q", "--no-ff", "-m", "merge", "pr")
			if got := scopeCode(t, dir, "pull_request"); !strings.HasSuffix(got, tc.want) {
				t.Errorf("the pull request's scope output is %q, and wants %q", got, tc.want)
			}
			if got := scopeCode(t, dir, "workflow_dispatch"); !strings.HasSuffix(got, "code=true") {
				t.Errorf("a dispatch's scope output is %q, and wants code=true", got)
			}
		})
	}
}

// A long list of changed files must not fail the scope step: grep -q quits at the first code path, and a printf piped
// into it, still writing, dies of SIGPIPE, which pipefail turns into a failed test and code=false, so every job skips.
//
// What it costs when this fails: a big pull request with code in it runs no test job, and verdict passes it.
func TestScopeSurvivesALongListOfChangedFiles(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	for name, tc := range map[string]struct{ first, want string }{
		"one code file first in a long list":  {first: "a.go\n", want: "code=true"},
		"a long list of changelog paths only": {first: "", want: "code=false"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var list strings.Builder
			list.WriteString(tc.first)
			for i := range 5000 {
				fmt.Fprintf(&list, ".changes/unreleased/entry-%04d.yaml\n", i)
			}
			list.WriteString("CHANGELOG.md\n")
			dir := t.TempDir()
			stand := filepath.Join(bin, strings.ReplaceAll(name, " ", "-"))
			if err := os.MkdirAll(stand, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "list"), []byte(list.String()), 0o644); err != nil {
				t.Fatal(err)
			}
			// The stand-in git answers the one call the step makes, git diff, with the list.
			script := "#!/bin/sh\ncat \"$LIST\"\n"
			if err := os.WriteFile(filepath.Join(stand, "git"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			got := scopeCode(t, dir, "pull_request", "PATH="+stand+string(os.PathListSeparator)+os.Getenv("PATH"), "LIST="+filepath.Join(dir, "list"))
			if !strings.HasSuffix(got, tc.want) {
				t.Errorf("the scope output for %d paths is %q, and wants %q", strings.Count(list.String(), "\n"), got, tc.want)
			}
		})
	}
}

// An awk that errors must not skip the tests: the step reads its exit whole, 1 for no code and anything else for code.
//
// What it costs when this fails: a pull request whose scope check errored runs no test job, and verdict passes it.
func TestScopeRunsTheTestsWhenTheCheckErrors(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ awkExit, want string }{
		"awk finds no code":   {awkExit: "1", want: "code=false"},
		"awk finds code":      {awkExit: "0", want: "code=true"},
		"awk errors with 2":   {awkExit: "2", want: "code=true"},
		"awk errors with 127": {awkExit: "127", want: "code=true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, stand := t.TempDir(), t.TempDir()
			// The stand-in git names a changelog path alone, and the stand-in awk ends as the row says.
			for bin, script := range map[string]string{
				"git": "#!/bin/sh\necho CHANGELOG.md\n",
				"awk": "#!/bin/sh\ncat >/dev/null\nexit " + tc.awkExit + "\n",
			} {
				if err := os.WriteFile(filepath.Join(stand, bin), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			got := scopeCode(t, dir, "pull_request", "PATH="+stand+string(os.PathListSeparator)+os.Getenv("PATH"))
			if !strings.HasSuffix(got, tc.want) {
				t.Errorf("the scope output with awk ending %s is %q, and wants %q", tc.awkExit, got, tc.want)
			}
		})
	}
}

// verdictExit runs the verdict job's script for the needs a run would hand it, and returns whether it ended green.
func verdictExit(t *testing.T, needs string) bool {
	t.Helper()
	_, script, ok := strings.Cut(block(read(t, ".github/workflows/test.yml"), "  verdict:"), "        run: |\n")
	if !ok {
		t.Fatal("the verdict job has no run script")
	}
	var b strings.Builder
	for l := range strings.SplitSeq(script, "\n") {
		if l != "" && !strings.HasPrefix(l, "          ") {
			break
		}
		b.WriteString(strings.TrimPrefix(l, "          ") + "\n")
	}
	cmd := exec.CommandContext(t.Context(), "bash", "-c", b.String())
	cmd.Env = append(os.Environ(), "NEEDS="+needs)
	err := cmd.Run()
	if exit := (&exec.ExitError{}); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return err == nil
}

// verdict is green when every job is, and when scope ran, read a changelog-only pull request and skipped the rest. It is
// red for a failed or cancelled job, for a job skipped when scope did not skip them, and for no jobs at all.
//
// What it costs when this fails: main's rule requires a check that is green on a red run, or red on a run that was fine.
func TestTheVerdictIsRedUnlessEveryJobIsGreen(t *testing.T) {
	t.Parallel()
	job := func(result string) string { return `{"result":"` + result + `","outputs":{}}` }
	scope := func(code string) string { return `{"result":"success","outputs":{"code":"` + code + `"}}` }
	needs := func(scope string, rest ...string) string {
		s := `{"scope":` + scope
		for i, r := range rest {
			s += `,"job` + string(rune('a'+i)) + `":` + job(r)
		}
		return s + "}"
	}
	for name, tc := range map[string]struct {
		needs string
		green bool
	}{
		"every job green":                       {needs(scope("true"), "success", "success", "success"), true},
		"the changelog alone, the rest skipped": {needs(scope("false"), "skipped", "skipped", "skipped"), true},
		"one job failed":                        {needs(scope("true"), "success", "failure", "success"), false},
		"one job cancelled":                     {needs(scope("true"), "success", "cancelled", "success"), false},
		"one job skipped on a code change":      {needs(scope("true"), "success", "skipped", "success"), false},
		"the changelog alone, one job ran red":  {needs(scope("false"), "skipped", "failure", "skipped"), false},
		"scope itself failed":                   {needs(`{"result":"failure","outputs":{}}`, "skipped", "skipped", "skipped"), false},
		"no job at all":                         {"{}", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := verdictExit(t, tc.needs); got != tc.green {
				t.Errorf("verdict green is %v for %s, and wants %v", got, tc.needs, tc.green)
			}
		})
	}
}

// The release tier asks for the jobs, not the verdict: a run of test.yml at the tagged tree must have its tests on
// three systems, checks and gragas each green, since verdict is green for a pull request that changed only the
// changelog, where none of them ran.
//
// What it costs when this fails: a tag is proved by a changelog-only run, with no test run at its tree.
func TestTheReleaseTierAsksForTheJobsAtTheTree(t *testing.T) {
	t.Parallel()
	step := block(read(t, ".github/workflows/release-tier.yml"), "jobs:")
	for _, want := range []string{
		`.name == "test (ubuntu-latest)"`, `.name == "test (macos-latest)"`, `.name == "test (windows-latest)"`,
		`.name == "checks"`, `.name == "gragas"`, `"$green" = 5`, `.head_commit.tree_id == `,
	} {
		if !strings.Contains(step, want) {
			t.Errorf("the release tier's step at the tree has no %q", want)
		}
	}
	if strings.Contains(step, "check_name=verdict") {
		t.Error("the release tier reads the verdict check, which a changelog-only run passes with no test")
	}
}
