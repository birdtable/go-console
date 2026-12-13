package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The README's Packages table has one row for every public package, and no other row.
//
// What it costs when this fails: a person deciding whether to use the module never learns of a package,
// or follows a link to one that is not there.
func TestTheReadmeListsEveryPublicPackage(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, m := range regexp.MustCompile("(?m)^\\| \\[`([^`]+)`\\]\\(https://pkg\\.go\\.dev/").FindAllStringSubmatch(string(readme), -1) {
		listed = append(listed, m[1])
	}
	cmd := exec.CommandContext(t.Context(), "go", "list", "-f", `{{if ne .Name "main"}}{{.ImportPath}}{{end}}`, "./...")
	cmd.Dir = ".."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var public []string
	for path := range strings.FieldsSeq(string(out)) {
		if !strings.Contains(path, "/internal/") {
			public = append(public, strings.TrimPrefix(path, "github.com/birdtable/go-console/"))
		}
	}
	slices.Sort(listed)
	slices.Sort(public)
	if !slices.Equal(listed, public) {
		t.Errorf("the README's Packages table lists %q, and the public packages are %q", listed, public)
	}
}

// The README's quick start is the program in ui/testdata/quickstart, letter for letter, and that program builds and runs:
// it prints a line and a table in plain columns, ends on its closing words and exits 0.
//
// What it costs when this fails: a person who copies the quick start gets a program that does not compile, or that
// prints something other than what the README shows.
func TestTheReadmeQuickStartBuildsAndRuns(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)## Quick start.*?```go\n(.*?)```").FindSubmatch(readme)
	if m == nil {
		t.Fatal("the README has no Go block under Quick start")
	}
	want, err := os.ReadFile(filepath.Join("testdata", "quickstart", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(m[1]) != string(want) {
		t.Fatal("the README's quick start is not ui/testdata/quickstart/main.go: copy the file into the block")
	}
	exe := filepath.Join(t.TempDir(), "app.exe")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", exe, "./testdata/quickstart").CombinedOutput(); err != nil {
		t.Fatalf("go build of the quick start: %v: %s", err, out)
	}
	out, err := exec.CommandContext(t.Context(), exe).CombinedOutput()
	if err != nil {
		t.Fatalf("the quick start exits with an error: %v: %s", err, out)
	}
	for _, line := range []string{"two services", "name    state", "web     running", "worker  stopped", "done       listed 2 services"} {
		if !strings.Contains(string(out), line) {
			t.Errorf("the quick start printed no %q: %s", line, out)
		}
	}
}

// TestTheReadmeNamesEveryDirectRequirement holds the README's Packages section to go.mod: every
// direct requirement is named in it by its module path or its short name, and no module path it links
// as a requirement is missing from go.mod.
func TestTheReadmeNamesEveryDirectRequirement(t *testing.T) {
	t.Parallel()
	mod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(readme), "\n## Packages\n")
	if !ok {
		t.Fatal("the README has no Packages section")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	short := func(path string) string {
		path = strings.TrimSuffix(path, "/v2")
		return path[strings.LastIndex(path, "/")+1:]
	}
	direct := map[string]bool{}
	in := false
	for line := range strings.SplitSeq(string(mod), "\n") {
		switch {
		case line == "require (":
			in = true
		case line == ")":
			in = false
		case in && !strings.Contains(line, "// indirect"):
			if f := strings.Fields(line); len(f) >= 2 {
				direct[f[0]] = true
			}
		}
	}
	if len(direct) == 0 {
		t.Fatal("no direct requirement found in go.mod")
	}
	// A name counts only inside backticks and whole, so "log" is not found in "logger".
	named := map[string]bool{}
	for parts, i := strings.Split(section, "`"), 1; i < len(parts); i += 2 {
		named[short(parts[i])] = true
	}
	for path := range direct {
		if !named[short(path)] {
			t.Errorf("go.mod requires %s and the README's Packages section does not name it (%q)", path, short(path))
		}
	}
	for _, word := range []string{"bubbles", "bubbletea", "huh", "lipgloss", "fang", "cobra", "pflag", "colorprofile", "x/term", "x/ansi", "x/vt", "x/xpty", "go-humanize", "x/sys", "go-run", "go-shell", "go-testkit"} {
		found := false
		for path := range direct {
			if strings.HasSuffix(strings.TrimSuffix(path, "/v2"), word) || strings.Contains(path, word) {
				found = true
			}
		}
		if named[short(word)] && !found {
			t.Errorf("the README's Packages section names %s, which go.mod does not require", word)
		}
	}
}
