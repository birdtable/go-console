package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// changelog is the record of the tagged tree being batched: no entry waits in .changes/unreleased, and the last version
// batched has its notes' heading in CHANGELOG.md. That the version is not already a tag is not read here: a release
// tier's checkout holds no tags.
func changelog(ctx context.Context, stdout, stderr io.Writer) int {
	waiting, err := filepath.Glob(filepath.Join(".changes", "unreleased", "*.yaml"))
	if err != nil {
		return fail(stderr, "changelog: "+err.Error())
	}
	if len(waiting) > 0 {
		return fail(stderr, "changelog: entries wait in .changes/unreleased; they are batched in the last pull request: "+strings.Join(waiting, " "))
	}
	out, err := output(ctx, "go", "tool", "-modfile=tools/changie.mod", "changie", "latest")
	if err != nil {
		return fail(stderr, fmt.Sprintf("changelog: changie latest: %v", err))
	}
	version := strings.TrimSpace(out)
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
