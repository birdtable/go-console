package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// maxListHeight is the most lines a menu takes, title, note and the line that
// counts the rows out of view included. A list longer than that scrolls.
const maxListHeight = 24

// listSpare is the blank lines kept under a menu's rows.
const listSpare = 2

// fitting is a menu that sizes itself to the lines its rows take at the width
// it is given. A row's blurb wraps on a narrow screen and takes more than one
// line, and a height counted one line a row scrolled the last rows out of view.
// huh learns the width only when the screen's size arrives, after the field is
// built, so the height is worked out then.
//
// A menu cut to the screen keeps its last line for how many rows are out of view,
// above and below: huh scrolls it with the arrow keys and shows nothing of the rest.
type fitting struct {
	huh.Field
	setHeight func(int)
	cut       bool // the rows do not all fit, so the list scrolls
	rows      []pickRow
	above     string // Messages.PickMoreAbove
	below     string // Messages.PickMoreBelow
	note      func(string) string
}

// pickRow is a choice as the list shows it: its label to find its row by, and
// the text a filter is matched against, as huh matches it: the option's key as it
// is, escape codes of a painted blurb included. A label is plain text.
type pickRow struct{ label, key string }

// fitList is a menu of choices that shows every row up to maxListHeight, and
// scrolls past it, whatever the width, with a line of how many rows are out of
// view. setHeight is the field's own Height. note draws that line.
func fitList(f huh.Field, choices []Choice, opts []huh.Option[string], m Messages, note func(string) string, setHeight func(int)) huh.Field {
	rows := make([]pickRow, len(choices))
	for i, c := range choices {
		rows[i] = pickRow{label: c.Label, key: strings.ToLower(opts[i].Key)}
	}
	fit := &fitting{Field: f, setHeight: setHeight, rows: rows, above: m.PickMoreAbove, below: m.PickMoreBelow, note: note}
	fit.size(pickLines(choices) + 4)
	return fit
}

// size gives the list the height h if that fits under the cap, and the cap less
// the line that counts the hidden rows if it does not.
func (f *fitting) size(h int) {
	f.cut = h > maxListHeight
	if f.cut {
		h = maxListHeight - 1
	}
	f.setHeight(h)
}

// WithWidth gives the field its width and then its height at that width.
func (f *fitting) WithWidth(width int) huh.Field {
	f.Field.WithWidth(width)
	f.setHeight(0)
	f.size(lipgloss.Height(f.Field.View()) + listSpare)
	return f
}

// Update keeps the menu a fitting: huh puts back what Update returns, and the
// field's own would end the fitting at the first key.
func (f *fitting) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	_, cmd := f.Field.Update(msg)
	return f, cmd
}

// View is the field, and under a list that is cut a line that says how many rows
// are out of view. A list that shows every row has none.
func (f *fitting) View() string {
	view := f.Field.View()
	if !f.cut {
		return view
	}
	above, below, prefix, ok := f.hidden(view)
	if !ok || above+below == 0 {
		return view
	}
	var parts []string
	if above > 0 {
		parts = append(parts, fmt.Sprintf(f.above, above))
	}
	if below > 0 {
		parts = append(parts, fmt.Sprintf(f.below, below))
	}
	return view + "\n" + prefix + "  " + f.note(strings.Join(parts, " • "))
}

// hidden is how many of the rows the list matches are above and below those in
// view, and the styled start of a row's line up to its text, to put the count
// under. ok is false when no row is in view to tell by.
//
// huh keeps its scroll to itself, so the rows are read off the frame: a row's line
// is the selector, "> " on the picked row and two spaces on the others, then the
// row's label, and a header line is not indented as far. The rows the filter
// matches are known from the filter shown on the first line.
func (f *fitting) hidden(view string) (above, below int, prefix string, ok bool) {
	lines := strings.Split(view, "\n")
	plain := make([][]rune, len(lines))
	for i, l := range lines {
		plain[i] = []rune(ansi.Strip(l))
	}
	col, at := pickedRow(plain)
	if col < 0 {
		return 0, 0, "", false
	}
	prefix = ansi.Cut(lines[at], 0, col-2)
	var matching []pickRow
	filter := f.filterText(plain)
	for _, r := range f.rows {
		if strings.Contains(r.key, filter) {
			matching = append(matching, r)
		}
	}
	first, last := rowsInView(plain, col, matching)
	if first < 0 {
		return 0, 0, "", false
	}
	return first, len(matching) - 1 - last, prefix, true
}

// pickedRow is the column the rows' text starts at and the line of the picked row,
// which starts with "> " after the border; col is -1 when there is none.
func pickedRow(plain [][]rune) (col, at int) {
	for i, l := range plain {
		for k := 0; k+2 <= len(l) && isBorder(l[:k]); k++ {
			if string(l[k:k+2]) == "> " {
				return k + 2, i
			}
		}
	}
	return -1, -1
}

// rowsInView is the place, among the rows the filter matches, of the first and the
// last row whose line is in view, or -1 when none is. A row's line has the selector
// in the two columns before col, and then the row's label.
func rowsInView(plain [][]rune, col int, matching []pickRow) (first, last int) {
	first, last = -1, -1
	next := 0
	for _, l := range plain {
		if len(l) < col || !isBorder(l[:col-2]) || !isSelector(string(l[col-2:col])) {
			continue
		}
		q := rowOf(string(l[col:]), matching, next)
		if q < 0 {
			continue
		}
		if first < 0 {
			first = q
		}
		last, next = q, q+1
	}
	return first, last
}

// isSelector is whether s is what stands before a row: "> " on the picked one.
func isSelector(s string) bool { return s == "> " || s == "  " }

// rowOf is the place, from next on, of the row whose label starts text and ends at
// a space or the end of it, or -1.
func rowOf(text string, matching []pickRow, next int) int {
	for q := next; q < len(matching); q++ {
		if rest, found := strings.CutPrefix(text, matching[q].label); found && (rest == "" || rest[0] == ' ') {
			return q
		}
	}
	return -1
}

// filterText is what the filter on the field's first line holds, in lower case,
// and nothing when it has none.
func (f *fitting) filterText(plain [][]rune) string {
	if len(plain) == 0 {
		return ""
	}
	s := strings.TrimLeft(string(plain[0]), "┃│▌ ")
	if rest, ok := strings.CutPrefix(s, "/"); ok {
		return strings.ToLower(strings.TrimRight(rest, " "))
	}
	return ""
}

// isBorder is whether r holds only what stands left of a field's text: spaces
// and the bar of its border.
func isBorder(r []rune) bool {
	for _, c := range r {
		if c != ' ' && c != '┃' && c != '│' && c != '▌' {
			return false
		}
	}
	return true
}
