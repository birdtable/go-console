package ui

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// Each way a menu ends has its own outcome, and Pick answers and prints for it what it did before there
// were outcomes. Each method is asked on a session of its own, over the same input.
//
// What it costs when this fails: a caller prints help over a person who backed out, says nothing where
// the menu failed, or takes a menu that was left for an answer.
func TestPickOutcomeTellsHowTheMenuEnded(t *testing.T) {
	t.Parallel()
	rows := []Choice{{Label: "a", Value: "a"}, {Label: "b", Value: "b"}}
	screen := Terminal{Interactive: true}
	lines := Terminal{Interactive: true, Accessible: true}
	typed := func(keys string) func() io.Reader { return func() io.Reader { return strings.NewReader(keys) } }
	broken := func() io.Reader { return iotest.ErrReader(errors.New("the input broke")) }
	for name, c := range map[string]struct {
		term    Terminal
		choices []Choice
		in      func() io.Reader
		value   string
		outcome PickOutcome
		warns   bool
	}{
		"nobody to ask": {term: Terminal{}, choices: rows, in: typed("1\n"), outcome: PickNotAsked},
		"no choices":    {term: lines, in: typed("1\n"), outcome: PickNotAsked},
		// Down first, so a row's value is under the cursor when the menu is left.
		"backed out":             {term: screen, choices: rows, in: typed("\x1b[B\x03"), outcome: PickBackedOut},
		"failed":                 {term: screen, choices: rows, in: broken, outcome: PickFailed, warns: true},
		"picked":                 {term: lines, choices: rows, in: typed("2\n"), value: "b", outcome: PickAnswered},
		"picked, an empty Value": {term: lines, choices: []Choice{{Label: "none"}}, in: typed("1\n"), outcome: PickAnswered},
	} {
		session := func(out *bytes.Buffer) *Session {
			return New(WithMessages(houseMessages()), On(c.term), In(c.in()), Out(out), Err(out))
		}
		var told, plain bytes.Buffer
		value, outcome := session(&told).PickOutcome("Which?", c.choices, "--which")
		if value != c.value || outcome != c.outcome {
			t.Errorf("%s: PickOutcome answered %q, %d, want %q, %d; it printed %q", name, value, outcome, c.value, c.outcome, told.String())
		}
		got, ok := session(&plain).Pick("Which?", c.choices, "--which")
		if got != c.value || ok != (c.value != "") {
			t.Errorf("%s: Pick answered %q, %v, want %q, %v", name, got, ok, c.value, c.value != "")
		}
		for method, printed := range map[string]string{"PickOutcome": told.String(), "Pick": plain.String()} {
			if warned := strings.Contains(printed, "could not show the menu"); warned != c.warns {
				t.Errorf("%s: %s warned %v, want %v: %q", name, method, warned, c.warns, printed)
			}
			if c.outcome == PickNotAsked && printed != "" {
				t.Errorf("%s: %s printed %q with no menu to show", name, method, printed)
			}
		}
	}
}
