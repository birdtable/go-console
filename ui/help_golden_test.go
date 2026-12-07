package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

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
			got, _ := helpAt(t, c.cols, []string{"TERM=xterm-256color", "PTYPROG=grouped"}, "--help")
			rows := strings.Split(ansi.Strip(got), "\n")
			for i, r := range rows {
				rows[i] = strings.TrimRight(r, " \r")
			}
			uitest.Golden(t, "help-grouped", strings.Join(rows, "\n"))
		})
	}
}
