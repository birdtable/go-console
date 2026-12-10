package ui

import (
	"errors"
	"io"
	"os"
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

// A start that is no reply by its length is text, and the filter keeps what it was given the source's way: an
// error after held bytes is returned after them, and a source's file descriptor is the filter's.
//
// What it costs when this fails: a long run of digits after ESC [ ? is held without end, a Ctrl-D ends no
// question, or a password question cannot read its answer.
func TestRepliesFilterKeepsLongTextTheErrorAndTheDescriptor(t *testing.T) {
	t.Parallel()
	long := "\x1b[?" + strings.Repeat("1", 40)
	got, err := io.ReadAll(dropReplies(iotest.OneByteReader(strings.NewReader(long))))
	if err != nil || string(got) != long {
		t.Errorf("long start: got %q, %v; want it whole", got, err)
	}
	boom := errors.New("boom")
	f := dropReplies(io.MultiReader(strings.NewReader("a\x1b[?20"), iotest.ErrReader(boom)))
	got, err = io.ReadAll(f)
	if !errors.Is(err, boom) || string(got) != "a\x1b[?20" {
		t.Errorf("error after held bytes: got %q, %v", got, err)
	}
	if _, ok := dropReplies(strings.NewReader("")).(interface{ Fd() uintptr }); ok {
		t.Error("a source with no descriptor was given one")
	}
	if fd, ok := dropReplies(os.Stdin).(interface{ Fd() uintptr }); !ok || fd.Fd() != os.Stdin.Fd() {
		t.Error("a source's descriptor was not kept")
	}
}
