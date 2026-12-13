package taskcheck

import (
	"os"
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

// What left the push runs on a pull request: the checks of task ci-checks, the lint of all three systems in go-lib's
// gragas job, and the tests, all in the one call of birdtable/ci's go-lib.yml, on every pull request.
//
// What it costs when this fails: a check that no push runs any more is run by no job either, and nothing is red.
func TestWhatLeftThePushRunsOnAPullRequest(t *testing.T) {
	t.Parallel()
	call := block(read(t, ".github/workflows/test.yml"), "  ci:")
	for _, want := range []string{
		"uses: birdtable/ci/.github/workflows/go-lib.yml@", "select: 'off'", "fetch-depth: 0", "gragas: blocking",
		`lint-goos: '["linux", "darwin", "windows"]'`, `extra-checks: '[{"task":"ci-checks", "paths":["**"]}`,
	} {
		if !strings.Contains(call, want) {
			t.Errorf("the ci job has no %q", want)
		}
	}
	_, cmds, _ := strings.Cut(block(read(t, "Taskfile.yml"), "  ci-checks:"), "    cmds:\n")
	if got := commands(cmds); !slices.Equal(got, []string{"- bash .github/ci/ci-checks.sh"}) {
		t.Errorf("task ci-checks runs %q, want its script alone", got)
	}
	script := commands(read(t, ".github/ci/ci-checks.sh"))
	const task = "go tool -modfile=tools/task.mod task "
	for _, run := range []string{
		task + "fmt", task + "size", task + "secrets", "go tool gate marks", "go tool gate contract",
		task + "apigate", task + "vet-systems",
	} {
		if !slices.ContainsFunc(script, func(l string) bool { return strings.HasPrefix(l, run+` || failed="`) }) {
			t.Errorf("ci-checks.sh does not run %q and go on to the next check when it fails", run)
		}
	}
	if len(script) == 0 || !strings.Contains(script[len(script)-1], "exit 1") {
		t.Error("ci-checks.sh does not end red when a check failed")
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
	for _, want := range []string{"if: ${{ !github.event.repository.private && always() && github.event_name != 'push' }}", "needs: [" + strings.Join(jobs, ", ") + "]", "uses: birdtable/ci/actions/verdict@", "needs: ${{ toJSON(needs) }}"} {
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

// The release tier takes the proof of the tagged tree from test.yml: the release calls go-release-proof for the
// workflow file, and test.yml's verdict uploads the proved tree only when the whole tree's jobs are green, which a draft
// pull request's run, where the shared call tests nothing, never is. A push to main is the run the tree is read from.
//
// What it costs when this fails: a tag is proved by a draft's run, with no test run at its tree, or by no run at all.
func TestTheReleaseTierReadsTheWholeTreeProof(t *testing.T) {
	t.Parallel()
	release := read(t, ".github/workflows/release-tier.yml")
	test := read(t, ".github/workflows/test.yml")
	for _, want := range []string{"/.github/workflows/go-release-proof.yml@", "workflow-paths: '[\".github/workflows/test.yml\"]'"} {
		if !strings.Contains(release, want) {
			t.Errorf("release-tier.yml has no %q", want)
		}
	}
	for _, want := range []string{"  push:\n    branches: [main]\n", "proof: true"} {
		if !strings.Contains(test, want) {
			t.Errorf("test.yml has no %q", want)
		}
	}
}
