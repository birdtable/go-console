package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// changelog holds the changelog of the module tagged at HEAD. Which module that is comes from the tags origin has
// at HEAD's commit: a release tier's checkout holds no tags, and it runs after the tag is pushed. A vX.Y.Z tag is
// held by changelogOfRoot, a ptytest/vX.Y.Z tag by changelogOfPtytest, and both are where both are at one commit.
// No such tag, or an origin that does not answer, is red.
func changelog(ctx context.Context, stdout, stderr io.Writer) int {
	return changelogOfTags(ctx, changieLatest, stdout, stderr)
}

// changieLatest is the last version changie has batched.
func changieLatest(ctx context.Context) (string, error) {
	out, err := output(ctx, "go", "tool", "-modfile=tools/changie.mod", "changie", "latest")
	return strings.TrimSpace(out), err
}

// changelogOfTags is changelog, with latest saying what the last batched version is.
func changelogOfTags(ctx context.Context, latest func(context.Context) (string, error), stdout, stderr io.Writer) int {
	head, err := output(ctx, "git", "rev-parse", "HEAD")
	if err != nil {
		return fail(stderr, fmt.Sprintf("changelog: the tag cannot be told: git cannot read HEAD: %v", err))
	}
	list, err := output(ctx, "git", "ls-remote", "--tags", "origin")
	if err != nil {
		return fail(stderr, fmt.Sprintf("changelog: the tag cannot be told: origin did not answer for its tags: %v", err))
	}
	root := regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	ptytest := regexp.MustCompile(`^ptytest/v\d+\.\d+\.\d+$`)
	told, code := false, 0
	for _, tag := range tagsAt(list, strings.TrimSpace(head)) {
		switch {
		case root.MatchString(tag):
			told, code = true, max(code, changelogOfRoot(ctx, tag, latest, stdout, stderr))
		case ptytest.MatchString(tag):
			told, code = true, max(code, changelogOfPtytest(tag, stdout, stderr))
		}
	}
	if !told {
		return fail(stderr, "changelog: the tag cannot be told: origin has no vX.Y.Z or ptytest/vX.Y.Z tag at this commit")
	}
	return code
}

// tagsAt is the names of the tags of list, as git ls-remote --tags writes it, whose commit is head, sorted. An
// annotated tag's commit is its ^{} line, not the line of the tag object.
func tagsAt(list, head string) []string {
	commit := map[string]string{}
	for line := range strings.SplitSeq(list, "\n") {
		sha, ref, _ := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		name, ok := strings.CutPrefix(ref, "refs/tags/")
		if !ok {
			continue
		}
		if tag, peeled := strings.CutSuffix(name, "^{}"); peeled {
			commit[tag] = sha
		} else if _, seen := commit[name]; !seen {
			commit[name] = sha
		}
	}
	var names []string
	for name, sha := range commit {
		if sha == head {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// changelogOfRoot is the record of the tagged tree being batched: no entry waits in .changes/unreleased, the last
// version batched is tag, and CHANGELOG.md has its notes' heading.
func changelogOfRoot(ctx context.Context, tag string, latest func(context.Context) (string, error), stdout, stderr io.Writer) int {
	waiting, err := filepath.Glob(filepath.Join(".changes", "unreleased", "*.yaml"))
	if err != nil {
		return fail(stderr, "changelog: "+err.Error())
	}
	if len(waiting) > 0 {
		return fail(stderr, "changelog: entries wait in .changes/unreleased; they are batched in the last pull request: "+strings.Join(waiting, " "))
	}
	version, err := latest(ctx)
	if err != nil {
		return fail(stderr, fmt.Sprintf("changelog: changie latest: %v", err))
	}
	if version != tag {
		return fail(stderr, "changelog: the last version batched is "+version+", and the tag is "+tag)
	}
	notes, err := os.ReadFile(filepath.Join(".changes", version+".md")) //nolint:gosec // G304: the repository's own .changes, named by changie
	if err != nil {
		return fail(stderr, "changelog: "+err.Error())
	}
	heading, _, _ := strings.Cut(string(notes), "\n")
	heading = strings.TrimRight(heading, "\r")
	log, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		return fail(stderr, "changelog: "+err.Error())
	}
	if heading == "" || !hasLine(string(log), heading) {
		return fail(stderr, "changelog: CHANGELOG.md has no entry for "+version)
	}
	return say(stdout, stderr, "CHANGELOG.md has "+heading)
}

// changelogOfPtytest is ptytest's own changelog holding the version tagged: ptytest/CHANGELOG.md has the heading
// "## <tag>" with text under it. The root module's waiting entries are not ptytest's and do not count.
func changelogOfPtytest(tag string, stdout, stderr io.Writer) int {
	log, err := os.ReadFile(filepath.Join("ptytest", "CHANGELOG.md"))
	if err != nil {
		return fail(stderr, "changelog: "+err.Error())
	}
	heading := "## " + tag
	if !hasSection(string(log), heading) {
		return fail(stderr, "changelog: ptytest/CHANGELOG.md has no heading \""+heading+"\" with text under it")
	}
	return say(stdout, stderr, "ptytest/CHANGELOG.md has "+heading)
}

// hasSection is whether text holds heading as a whole line with a line of text under it, before the next heading of
// its level or above. A lower heading, such as "### Fixed", and a blank line are no text.
func hasSection(text, heading string) bool {
	in := false
	for l := range strings.SplitSeq(text, "\n") {
		l = strings.TrimRight(l, "\r")
		switch {
		case l == heading:
			in = true
		case strings.HasPrefix(l, "# ") || strings.HasPrefix(l, "## "):
			in = false
		case in && strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "#"):
			return true
		}
	}
	return false
}

// hasLine is whether text holds line as a whole line.
func hasLine(text, line string) bool {
	for l := range strings.SplitSeq(text, "\n") {
		if strings.TrimRight(l, "\r") == line {
			return true
		}
	}
	return false
}

// notices is LICENSE and NOTICE, each there and not empty.
func notices(stdout, stderr io.Writer) int {
	for _, name := range []string{"LICENSE", "NOTICE"} {
		st, err := os.Stat(name)
		if err != nil || st.Size() == 0 {
			return fail(stderr, "notices: "+name+" is missing or empty")
		}
	}
	return say(stdout, stderr, "LICENSE and NOTICE are there")
}
