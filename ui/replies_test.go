package ui

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

// A reply is dropped whole however the reads split it, and what is typed around it is kept.
//
// What it costs when this fails: a plain question takes the terminal's reply into its answer.
func TestRepliesAreDroppedFromAPlainQuestion(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ in, want string }{
		"whole":       {"\x1b[?2027;0$yabc\n", "abc\n"},
		"after":       {"abc\x1b[?2026;0$y\n", "abc\n"},
		"two":         {"\x1b[?2026;0$y\x1b[?2027;0$yabc", "abc"},
		"other":       {"\x1b[?1u\x1b[?62;4cabc", "abc"},
		"not a reply": {"a\x1b[Ab\x1b\n", "a\x1b[Ab\x1b\n"},
		"escapes":     {"\x1b\x1b[?2027;0$yx", "\x1bx"},
	} {
		for rname, wrap := range map[string]func(io.Reader) io.Reader{
			"whole": func(r io.Reader) io.Reader { return r },
			"bytes": iotest.OneByteReader,
		} {
			got, err := io.ReadAll(dropReplies(wrap(strings.NewReader(c.in))))
			if err != nil || string(got) != c.want {
				t.Errorf("%s, %s reads: got %q, %v; want %q", name, rname, got, err, c.want)
			}
		}
	}
}
