package ui

import (
	"bytes"
	"strings"
	"testing"
)

// symbolKinds is the house's kinds with a mark for done and for failed.
func symbolKinds() EndKinds {
	k := houseEndKinds()
	k.Symbols = map[string]string{"done": "*", "failed": "!!"}
	return k
}

// endingLines is what End prints of e in a session with the house's table and k.
func endingLines(k EndKinds, e Ending, opts ...SessionOption) string {
	var out bytes.Buffer
	_ = New(append([]SessionOption{Out(&out), Err(&out), Endings(houseEnds().Table, k)}, opts...)...).End(e)
	return out.String()
}

func accessibleFlag() SessionOption { return func(s *Session) { s.accessible.Store(true) } }

// A kind with a symbol is drawn `<symbol> <word>` under --accessible and the Terminal's Accessible,
// with --plain too, in a column as much wider as the symbol and its space. A kind with none is as before.
//
// What it costs when this fails: a person who reads with no colour loses the mark that tells endings apart.
func TestAnAccessibleEndingDrawsItsSymbol(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string][]SessionOption{
		"--accessible":         {accessibleFlag()},
		"the Terminal's":       {On(Terminal{Accessible: true})},
		"--plain --accessible": {Plain(), accessibleFlag()},
	} {
		for _, c := range []struct {
			e    closing
			want string
		}{
			{done(), "  * done       ready\n"},
			{failed(), "  !! failed     the step did not work\n"},
			{findings(), "  findings   3 problems in 2 files\n"},
		} {
			if got := endingLines(symbolKinds(), c.e, opts...); !strings.Contains(got, c.want) {
				t.Errorf("%s: printed %q, want the line %q", name, got, c.want)
			}
		}
	}
}

// Under --plain alone, outside accessible mode, and with no symbol named, the bytes are those of a
// program that names none.
//
// What it costs when this fails: a program's plain output changes under it.
func TestAnEndingWithoutAccessibleDrawsNoSymbol(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string][]SessionOption{"a pipe": nil, "--plain": {Plain()}} {
		if got, want := endingLines(symbolKinds(), done(), opts...), endingLines(houseEndKinds(), done(), opts...); got != want {
			t.Errorf("%s: printed %q, want %q", name, got, want)
		}
	}
	if got := endingLines(houseEndKinds(), done(), accessibleFlag()); !strings.Contains(got, "  done       ready\n") {
		t.Errorf("accessible with no symbol named: printed %q", got)
	}
}

// A symbol for a name the table does not hold, an empty one, and one Name would change are refused.
//
// What it costs when this fails: a misspelt name draws nothing and nobody is told, or a symbol writes
// an escape to the screen.
func TestEndingSymbolsAreCheckedAgainstTheTable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ kind, symbol string }{{"nothing", "*"}, {"done", ""}, {"done", "\x1b[2J"}, {"done", "a\nb"}} {
		k := houseEndKinds()
		k.Symbols = map[string]string{c.kind: c.symbol}
		err := New(Endings(houseEnds().Table, k)).endsErr()
		if err == nil || !strings.Contains(err.Error(), "EndKinds.Symbols") {
			t.Errorf("%q: %q: endsErr is %v", c.kind, c.symbol, err)
		}
	}
	if err := New(Endings(houseEnds().Table, symbolKinds())).endsErr(); err != nil {
		t.Errorf("good symbols: %v", err)
	}
}
