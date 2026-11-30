package measure

import (
	"strings"
	"unicode/utf8"

	"github.com/hbollon/go-edlib"
)

// prefixRunes is how many runes of what was typed make a known name that starts
// with it count as one edit away: "sta" is a start of "start", "st" is too
// short to say anything.
const prefixRunes = 3

// Nearest returns the name in known with the fewest edits from got, and that
// number of edits, for a "did you mean" line. An edit is one insertion,
// deletion or substitution of a rune, or the swap of two neighbouring runes
// (optimal string alignment), so "laed" is one edit from "lead". A known name
// that starts with got, where got is 3 runes or more, counts as one edit, so a
// word typed short finds the longer word it begins. A name equal to got is 0.
//
// Ties go to the name that sorts first, so the answer does not depend on the
// order of known. An empty known gives "" and -1.
//
// Nearest holds no threshold: whether 3 edits is close enough is the caller's,
// who knows how long its names are.
func Nearest(got string, known []string) (name string, edits int) {
	edits = -1
	for _, k := range known {
		d := distance(got, k)
		if edits < 0 || d < edits || (d == edits && k < name) {
			name, edits = k, d
		}
	}
	return name, edits
}

func distance(got, known string) int {
	d := edlib.OSADamerauLevenshteinDistance(got, known)
	if d > 1 && utf8.RuneCountInString(got) >= prefixRunes && strings.HasPrefix(known, got) {
		return 1
	}
	return d
}
