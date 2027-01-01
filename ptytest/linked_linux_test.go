package ptytest_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// What it costs when this fails: a program that takes this package downloads more than it was told, or charm.land.
func TestTheLinkedModulesAreTheListedOnes(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{with .Module}}{{.Path}}{{end}}", ".")
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOWORK=off")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	got := strings.Fields(string(out))
	slices.Sort(got)
	got = slices.Compact(got)
	raw, err := os.ReadFile("modules.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(string(raw))
	if !slices.Equal(got, want) {
		t.Errorf("the linked modules are %q, want those of modules.txt, %q", got, want)
	}
	if len(want) > 7 {
		t.Errorf("modules.txt names %d modules, want at most 6 beside this one", len(want))
	}
}
