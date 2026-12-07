package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"

	"github.com/birdtable/go-console/uitest"
)

// A root whose commands are in a group of its own reads the same piped and at a pty: one commands heading, with no
// row for ui's own help command, and one blank line on each side of the usage and examples blocks.
func TestHelpReadsTheSamePipedAndAtAPty(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		cols int
	}{{"piped", 0}, {"at a pty", 80}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// COLUMNS gives the pipe the pty's width; without it a pipe's help is laid out at 120.
			got, _ := helpAt(t, c.cols, []string{"TERM=xterm-256color", "PTYPROG=grouped", "COLUMNS=80"}, "--help")
			rows := strings.Split(ansi.Strip(got), "\n")
			for i, r := range rows {
				rows[i] = strings.TrimRight(r, " \r")
			}
			uitest.Golden(t, "help-grouped", strings.Join(rows, "\n"))
		})
	}
}

// A grouped root with cobra's completion command on: completion is listed under the program's own commands
// heading, which is the only one of that title, and ui's help command is not listed.
func TestAGroupedRootHasOneCommandsHeadingWithCompletionInIt(t *testing.T) {
	t.Parallel()
	root := &cobra.Command{Use: "demo", Short: "A demo"}
	root.AddGroup(&cobra.Group{ID: "own", Title: "Commands"})
	root.AddCommand(&cobra.Command{Use: "go", Short: "goes", GroupID: "own", Run: func(*cobra.Command, []string) {}})
	got, err := sharedRun(t, root, runner(), "--help")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got, "COMMANDS"); n != 1 {
		t.Fatalf("%d commands headings, want 1, in\n%s", n, got)
	}
	_, rows, _ := strings.Cut(got, "COMMANDS")
	rows, _, _ = strings.Cut(rows, "FLAGS")
	if !strings.Contains(rows, "completion [command]") || !strings.Contains(rows, "Goes") || strings.Contains(rows, "help [command]") {
		t.Errorf("want completion and go, and no help, under the heading in\n%s", got)
	}
}
