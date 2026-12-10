package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/birdtable/go-console/ui"
)

// longMenu is the bare run with PTYPROG=longmenu: a Pick of 28 choices, each a label and a blurb, which is
// more than a list shows at once, so it scrolls and counts the rows out of view. PTYPROG_BLURB is the blurb.
// With PTYPROG_GAP set, a blank line ends each group of four rows, as a menu of command groups has it, and the
// last row is a "quit" with none.
func longMenu(run *ui.Session) ([]string, bool) {
	blurb := os.Getenv("PTYPROG_BLURB")
	gaps := os.Getenv("PTYPROG_GAP") != ""
	cs := make([]ui.Choice, 28)
	for i := range cs {
		cs[i] = ui.Choice{Label: fmt.Sprintf("name%02d", i), Blurb: blurb, Value: fmt.Sprintf("--v%d", i), Gap: gaps && i%4 == 3 && i < len(cs)-2}
	}
	if os.Getenv("PTYPROG_TWICE") != "" {
		// a short first menu, answered, and then the long one: skein asks "What would you like to do?" and
		// then "Which agent?" in one run
		if _, ok := run.Pick("First?", []ui.Choice{{Label: "more", Blurb: "the rest", Value: "--more"}, {Label: "quit", Value: "--quit"}}, "--first"); !ok {
			return nil, false
		}
	}
	v, ok := run.Pick("Which?", cs, "--pick")
	return strings.Fields(v), ok
}
