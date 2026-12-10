package ui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/huh/v2"

	"github.com/birdtable/go-console/uitest"
)

func namedChoices(n int) []Choice {
	cs := make([]Choice, n)
	for i := range cs {
		cs[i] = Choice{Label: fmt.Sprintf("name%02d", i), Blurb: "a note", Value: fmt.Sprintf("v%d", i), Gap: i == 4}
	}
	return cs
}

// A list cut to the screen says how many of its choices are out of view, and every one of them is
// reached with the arrow keys and answered. A list that fits says nothing.
//
// What it costs when this fails: a program with 28 names shows 21, and nobody is told the other seven are
// there, so they cannot be picked.
func TestACutPickCountsTheChoicesOutOfView(t *testing.T) {
	t.Parallel()
	for _, st := range []stream{{}, {ascii: true}} { // ascii: no UTF-8, so the border of the field is a "|"
		t.Run(fmt.Sprintf("ascii=%v", st.ascii), func(t *testing.T) {
			t.Parallel()
			cutPickCounts(t, st)
		})
	}
}

func cutPickCounts(t *testing.T, st stream) {
	t.Helper()
	const n = 28
	var got string
	f := huh.NewForm(huh.NewGroup(pickField(st, houseMessages(), "Which?", namedChoices(n), "--k", &got))).WithTheme(theme(st))
	s := uitest.FormScreen(f)

	first := uitest.Run(s, 60, 40).Frame
	shown := strings.Count(first, "name")
	if shown >= n {
		t.Fatalf("all %d choices are in view, so the list was not cut:\n%s", n, first)
	}
	if want := fmt.Sprintf("%d more below", n-shown); !strings.Contains(first, want) {
		t.Errorf("%d of %d choices are in view and the frame lacks %q:\n%s", shown, n, want, first)
	}
	if strings.Contains(first, "more above") {
		t.Errorf("nothing is above the first choice, and the frame says there is:\n%s", first)
	}
	list, _, _ := strings.Cut(first, "\n\n") // the form's own help is under a blank line
	if lines := strings.Count(list, "\n") + 1; lines > maxListHeight {
		t.Errorf("the list takes %d lines with its count, past its cap of %d:\n%s", lines, maxListHeight, list)
	}

	keys := make([]string, n-1)
	for i := range keys {
		keys[i] = "down"
	}
	last := uitest.Run(s, 60, 40, keys...).Frame
	if !strings.Contains(last, "name27") || !strings.Contains(last, "more above") || strings.Contains(last, "more below") {
		t.Errorf("at the last choice the frame should show it, count those above, and none below:\n%s", last)
	}
	uitest.Run(s, 60, 40, "enter")
	if got != "v27" {
		t.Errorf("the 28th choice answered %q, want v27", got)
	}
}

func TestAPickThatFitsHasNoCount(t *testing.T) {
	t.Parallel()
	var got string
	f := huh.NewForm(huh.NewGroup(pickField(stream{}, houseMessages(), "Which?", namedChoices(6), "--k", &got)))
	if frame := uitest.Run(uitest.FormScreen(f), 60, 40).Frame; strings.Contains(frame, "more above") || strings.Contains(frame, "more below") {
		t.Errorf("a list of 6 shows a count of the rows out of view:\n%s", frame)
	}
}

// A filter that leaves fewer choices than the list shows takes the count away, and one that leaves more
// counts those it matches.
func TestTheCountFollowsTheFilter(t *testing.T) {
	t.Parallel()
	for _, st := range []stream{{}, {ascii: true}} { // ascii: the border, and so the filter line, starts with a "|"
		t.Run(fmt.Sprintf("ascii=%v", st.ascii), func(t *testing.T) {
			t.Parallel()
			var got string
			f := huh.NewForm(huh.NewGroup(pickField(st, houseMessages(), "Which?", namedChoices(28), "--k", &got))).WithTheme(theme(st))
			frame := uitest.Run(uitest.FormScreen(f), 60, 40, "n", "a", "m", "e", "2").Frame
			if strings.Contains(frame, "more below") || strings.Contains(frame, "more above") {
				t.Errorf("name2 matches 8 choices, which all show, and the frame counts some out of view:\n%s", frame)
			}
		})
	}
}

// huh matches a filter against the whole key of a row, the escape codes of a painted blurb included, so
// a filter of "m" keeps every row that has a blurb, and the count is of those.
//
// What it costs when this fails: at a terminal, typing a letter that is in a colour code gives a count
// of rows out of view that is wrong, or none while rows are out of view.
func TestTheCountMatchesWhatHuhKeepsOnAPaintingStream(t *testing.T) {
	t.Parallel()
	cs := make([]Choice, 28)
	for i := range cs {
		cs[i] = Choice{Label: fmt.Sprintf("row%02d", i), Blurb: "a note", Value: fmt.Sprintf("v%d", i)}
	}
	var got string
	f := huh.NewForm(huh.NewGroup(pickField(stream{rich: true}, houseMessages(), "Which?", cs, "--k", &got)))
	frame := uitest.Run(uitest.FormScreen(f), 60, 40, "m").Frame
	shown := strings.Count(frame, "row")
	if want := fmt.Sprintf("%d more below", len(cs)-shown); shown == 0 || !strings.Contains(frame, want) {
		t.Errorf("%d rows are in view of 28 that the filter keeps, and the frame lacks %q:\n%s", shown, want, frame)
	}
}
