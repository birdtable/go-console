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
	for _, path := range strings.Fields(string(out)) {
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
