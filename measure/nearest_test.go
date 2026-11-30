package measure

import (
	"slices"
	"testing"
)

// What it costs when this fails: a command line that refuses a mistyped key or
// name says "did you mean" with the wrong name, or with none, and the person
// who typed laed for lead is left to find the word alone.
func TestNearestPicksTheFewestEditsAndCountsASwapAsOne(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name  string
		got   string
		known []string
		want  string
		edits int
	}{
		{"a swap is one edit", "laed", []string{"lead", "load"}, "lead", 1},
		{"a substitution is one edit", "lxad", []string{"load", "lead"}, "lead", 1},
		{"equal is no edit", "lead", []string{"load", "lead"}, "lead", 0},
		{"two edits", "lxxd", []string{"lead"}, "lead", 2},
		{"runes, not bytes", "café", []string{"cafe", "cafes"}, "cafe", 1},
		{"a name that is far is still returned, the threshold is the caller's", "zzzzzz", []string{"lead"}, "lead", 6},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			name, edits := Nearest(r.got, r.known)
			if name != r.want || edits != r.edits {
				t.Errorf("Nearest(%q, %q) = %q, %d; want %q, %d", r.got, r.known, name, edits, r.want, r.edits)
			}
		})
	}
}

// What it costs when this fails: a program that types the start of a name gets
// no suggestion, or a different one on each run.
func TestNearestCountsAKnownNameThatStartsWithGotAsOneEditAndBreaksATieAlphabetically(t *testing.T) {
	t.Parallel()
	known := []string{"status", "start"}
	for _, order := range [][]string{known, {"start", "status"}} {
		if name, edits := Nearest("sta", order); name != "start" || edits != 1 {
			t.Errorf("Nearest(sta, %q) = %q, %d; want start, 1", order, name, edits)
		}
	}
	// Two runes are too short to count as a start: "st" is two edits from "sta".
	if name, edits := Nearest("st", []string{"status"}); name != "status" || edits != 4 {
		t.Errorf("Nearest(st, [status]) = %q, %d; want status, 4", name, edits)
	}
	// The rule counts runes, not bytes: two runes of three bytes each are not three.
	if _, edits := Nearest("éé", []string{"ééééé"}); edits != 3 {
		t.Errorf("a two-rune start counted as one edit: %d", edits)
	}
	if _, edits := Nearest("ééé", []string{"ééééé"}); edits != 1 {
		t.Errorf("a three-rune start did not count as one edit: %d", edits)
	}
}

// What it costs when this fails: a caller with no known names, a config with
// no keys yet, gets a name out of nothing, or a crash.
func TestNearestOfNoKnownNamesIsNoneAndMinusOne(t *testing.T) {
	t.Parallel()
	for _, known := range [][]string{nil, {}} {
		if name, edits := Nearest("x", known); name != "" || edits != -1 {
			t.Errorf("Nearest(x, %q) = %q, %d; want empty, -1", known, name, edits)
		}
	}
}

// What it costs when this fails: a caller that sorts known for a menu finds
// its slice reordered under it.
func TestNearestLeavesKnownAsItWas(t *testing.T) {
	t.Parallel()
	known := []string{"status", "start", "abort"}
	before := slices.Clone(known)
	Nearest("sta", known)
	if !slices.Equal(known, before) {
		t.Errorf("known is %q, was %q", known, before)
	}
}
