package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/birdtable/go-console/ui"
)

// longMenu is the bare run with PTYPROG=longmenu: a Pick of 28 choices, each a label and a blurb, which is
// more than a list shows at once, so it scrolls and counts the rows out of view. PTYPROG_BLURB is the blurb.
func longMenu(run *ui.Session) ([]string, bool) {
	blurb := os.Getenv("PTYPROG_BLURB")
	cs := make([]ui.Choice, 28)
	for i := range cs {
		cs[i] = ui.Choice{Label: fmt.Sprintf("name%02d", i), Blurb: blurb, Value: fmt.Sprintf("--v%d", i)}
	}
	v, ok := run.Pick("Which?", cs, "--pick")
	return strings.Fields(v), ok
}
