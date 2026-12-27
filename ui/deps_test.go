package ui

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// A program that links ui does not link the standard testing package.
//
// What it costs when this fails: every program using Follow carries testing,
// which a program's own test that its binary does not link it fails on.
func TestUILinksNoTestingPackage(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go tool lists the dependencies, and this test needs it (install Go, or put it on the PATH): %v", err)
	}
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{.ImportPath}}", ".").Output()
	if err != nil {
		var stderr []byte
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = ee.Stderr
		}
		t.Fatalf("go list: %v\n%s", err, stderr)
	}
	deps := strings.Fields(string(out))
	if len(deps) < 50 {
		t.Fatalf("only %d dependencies listed", len(deps))
	}
	if slices.Contains(deps, "testing") {
		t.Errorf("ui links testing")
	}
}

// ui links no pty module on the system the test runs on, and CI runs it on Linux, macOS and Windows: a program that
// asks for a password hands it one (PasswordPty), from go-console/pty. No other system is listed from here: a runner
// holds the modules of its own system alone.
//
// What it costs when this fails: every program that draws with ui carries a pty module it may never open.
func TestUILinksNoPtyModule(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("go"); err != nil {
		t.Fatalf("the go tool lists the dependencies, and this test needs it (install Go, or put it on the PATH): %v", err)
	}
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{.ImportPath}}", ".").Output()
	if err != nil {
		var stderr []byte
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = ee.Stderr
		}
		t.Fatalf("go list: %v\n%s", err, stderr)
	}
	deps := strings.Fields(string(out))
	if len(deps) < 50 {
		t.Fatalf("only %d dependencies listed", len(deps))
	}
	for _, m := range []string{"github.com/charmbracelet/x/xpty", "github.com/charmbracelet/x/conpty", "github.com/creack/pty"} {
		if slices.Contains(deps, m) {
			t.Errorf("ui links %s", m)
		}
	}
}

// Of the packages that are ours, ui links go-run/exit and go-shell/shell and no other: the look
// reads an ending by exit's words and codes and takes nothing else of go-run, and it takes
// go-shell/shell for HereDialect and the quoting of the commands it shows.
//
// What it costs when this fails: a program that takes the look also links a package of ours it
// never asked for, and the look can no longer be read apart from the rest.
func TestUILinksOfOursOnlyTheExitPackage(t *testing.T) { //nolint:paralleltest // serial: it runs the go tool, as its neighbour does.
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{.ImportPath}}", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var ours []string
	for p := range strings.FieldsSeq(string(out)) {
		if strings.HasPrefix(p, "github.com/birdtable/") && !strings.HasPrefix(p, "github.com/birdtable/go-console/") {
			ours = append(ours, p)
		}
	}
	if want := []string{"github.com/birdtable/go-run/exit", "github.com/birdtable/go-shell/shell"}; !slices.Equal(ours, want) {
		t.Errorf("ui links %v of ours, want %v", ours, want)
	}
}
