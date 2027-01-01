package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitIn runs git with args in the test's folder.
func gitIn(t *testing.T, args ...string) {
	t.Helper()
	all := append([]string{"-c", "user.name=t", "-c", "user.email=t", "-c", "commit.gpgSign=false", "-c", "tag.gpgSign=false"}, args...)
	if out, err := exec.CommandContext(t.Context(), "git", all...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// tagged makes a repository of one commit holding files in the test's folder, with a bare repository as origin.
// Nothing is tagged yet. The caller moves into an empty folder first, with its own t.Chdir, which is also what tells
// paralleltest that it runs alone.
func tagged(t *testing.T, files map[string]string) {
	t.Helper()
	origin := t.TempDir()
	gitIn(t, "init", "-q", "--bare", origin)
	gitIn(t, "init", "-q")
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, "add", "-A")
	gitIn(t, "commit", "-q", "--allow-empty", "-m", "c")
	gitIn(t, "remote", "add", "origin", origin)
}

// tag makes a lightweight tag at HEAD and pushes it to origin.
func tag(t *testing.T, name string) {
	t.Helper()
	gitIn(t, "tag", name)
	gitIn(t, "push", "-q", "origin", "refs/tags/"+name)
}

// checked runs the check with latest as the last batched version, and holds its exit code and what it says.
func checked(t *testing.T, latest string, code int, says ...string) {
	t.Helper()
	var out, errOut bytes.Buffer
	got := changelogOfTags(t.Context(), func(context.Context) (string, error) { return latest, nil }, &out, &errOut)
	if got != code {
		t.Errorf("exit %d, want %d: %s%s", got, code, out.String(), errOut.String())
	}
	for _, s := range says {
		if !strings.Contains(out.String()+errOut.String(), s) {
			t.Errorf("said %q, want %q in it", out.String()+errOut.String(), s)
		}
	}
}

// batched is a tree batched at v1.2.0, with ptytest's changelog as given.
func batched(ptytest string) map[string]string {
	return map[string]string{
		".changes/v1.2.0.md":   "## v1.2.0 (2027-01-01)\n- a\n",
		"CHANGELOG.md":         "# Changelog\n\n## v1.2.0 (2027-01-01)\n- a\n",
		"ptytest/CHANGELOG.md": ptytest,
	}
}

const ptytestLog = "# Changelog\n\n## ptytest/v0.3.0\n\n### Fixed\n\n- b\n"

// What it costs when this fails: ptytest is tagged with no word in its changelog on what the version holds.
func TestAPtytestTagNeedsTextUnderItsHeading(t *testing.T) {
	t.Chdir(t.TempDir()) // each case moves again; paralleltest reads only a call that stands here
	for _, c := range []struct {
		name, log string
		code      int
	}{
		{"text under a lower heading", ptytestLog, 0},
		{"CRLF", strings.ReplaceAll(ptytestLog, "\n", "\r\n"), 0},
		{"no heading", "# Changelog\n\n## ptytest/v0.2.0\n\n- b\n", 1},
		{"a heading with nothing under it", "## ptytest/v0.3.0\n\n## ptytest/v0.2.0\n\n- b\n", 1},
		{"only a lower heading", "## ptytest/v0.3.0\n\n### Fixed\n\n## ptytest/v0.2.0\n\n- b\n", 1},
		{"the heading of a longer version", "## ptytest/v0.3.01\n\n- b\n", 1},
	} {
		t.Log(c.name)
		t.Chdir(t.TempDir())
		tagged(t, batched(c.log))
		tag(t, "ptytest/v0.3.0")
		checked(t, "v1.2.0", c.code, "## ptytest/v0.3.0")
	}
}

// What it costs when this fails: a ptytest release is red for an entry that waits for the root module's.
func TestARootEntryDoesNotCountAtAPtytestTag(t *testing.T) {
	t.Chdir(t.TempDir())
	files := batched(ptytestLog)
	files[".changes/unreleased/a.yaml"] = "kind: Fixed\n"
	tagged(t, files)
	tag(t, "ptytest/v0.3.0")
	checked(t, "v1.2.0", 0, "ptytest/CHANGELOG.md has")
}

// What it costs when this fails: the root module is tagged over an entry that was not batched.
func TestARootTagIsRedWhileAnEntryWaits(t *testing.T) {
	t.Chdir(t.TempDir())
	files := batched(ptytestLog)
	files[".changes/unreleased/a.yaml"] = "kind: Fixed\n"
	tagged(t, files)
	tag(t, "v1.2.0")
	checked(t, "v1.2.0", 1, "entries wait")
}

// What it costs when this fails: the root module is tagged as a version its changelog was never batched for.
func TestARootTagMustBeTheLastVersionBatched(t *testing.T) {
	t.Chdir(t.TempDir())
	tagged(t, batched(ptytestLog))
	tag(t, "v1.3.0")
	checked(t, "v1.2.0", 1, "the last version batched is v1.2.0, and the tag is v1.3.0")
}

// What it costs when this fails: a batched release is refused, or an annotated tag is not seen at its commit.
func TestAnAnnotatedRootTagIsReadAtItsCommit(t *testing.T) {
	t.Chdir(t.TempDir())
	tagged(t, batched(ptytestLog))
	gitIn(t, "tag", "-a", "-m", "m", "v1.2.0")
	gitIn(t, "push", "-q", "origin", "refs/tags/v1.2.0")
	checked(t, "v1.2.0", 0, "CHANGELOG.md has ## v1.2.0")
}

// What it costs when this fails: of two modules tagged at one commit, one is released unread.
func TestBothTagsAtOneCommitAreBothChecked(t *testing.T) {
	t.Chdir(t.TempDir())
	tagged(t, batched("# Changelog\n"))
	tag(t, "ptytest/v0.3.0")
	tag(t, "v1.2.0")
	checked(t, "v1.2.0", 1, "ptytest/CHANGELOG.md has no heading", "CHANGELOG.md has ## v1.2.0")
}

// What it costs when this fails: the check is green with no module read, on a guess by the tree.
func TestACommitWithNoVersionTagIsRed(t *testing.T) {
	t.Chdir(t.TempDir())
	tagged(t, batched(ptytestLog))
	tag(t, "v1.2.0")
	gitIn(t, "commit", "-q", "--allow-empty", "-m", "d")
	tag(t, "other")
	checked(t, "v1.2.0", 1, "origin has no vX.Y.Z or ptytest/vX.Y.Z tag at this commit")
}

// What it costs when this fails: an origin that does not answer reads as a commit with no tag, and nobody looks at
// the network.
func TestAnOriginThatDoesNotAnswerIsRed(t *testing.T) {
	t.Chdir(t.TempDir())
	tagged(t, batched(ptytestLog))
	gitIn(t, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone"))
	checked(t, "v1.2.0", 1, "origin did not answer for its tags")
}
