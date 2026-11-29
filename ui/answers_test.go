package ui

// startupAnswers on its own, with a clock the test moves and the input given as ultraviolet's decoder reads it:
// a read that ends inside an answer is decoded as the Windows reader does once its escape timeout has passed.

import (
	"fmt"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

const (
	answer2026 = "\x1b[?2026;0$y"
	answer2027 = "\x1b[?2027;0$y"
)

type answersClock struct{ t time.Time }

func (c *answersClock) now() time.Time { return c.t }

// newAnswers is a startupAnswers whose deadline comes only when the test gives it answersDeadline.
func newAnswers() (*startupAnswers, *answersClock) {
	c := &answersClock{t: time.Unix(1_000_000, 0)}
	return newStartupAnswers(c.now, func(time.Duration) tea.Cmd { return nil }), c
}

// uvRead is the messages one read of s gives the program: ultraviolet's decoder, and bubbletea's translation of a
// key and of a mode report. What the decoder cannot finish is one unknown sequence, as it is once the reader's
// escape timeout has passed.
func uvRead(s string) []tea.Msg {
	var d uv.EventDecoder
	var msgs []tea.Msg
	for b := []byte(s); len(b) > 0; {
		n, e := d.Decode(b)
		switch e := e.(type) {
		case uv.KeyPressEvent:
			msgs = append(msgs, tea.KeyPressMsg(e))
		case uv.ModeReportEvent:
			msgs = append(msgs, tea.ModeReportMsg(e))
		default:
			msgs = append(msgs, e)
		}
		b = b[n:]
	}
	return msgs
}

// uvReads is each of ss read on its own, in order.
func uvReads(ss ...string) []tea.Msg {
	var msgs []tea.Msg
	for _, s := range ss {
		msgs = append(msgs, uvRead(s)...)
	}
	return msgs
}

// throughAnswers runs msgs through a's filter as bubbletea does: a batch the filter gives is run, and what its commands
// give goes through the filter again, after the messages already waiting. It names what reached the program.
func throughAnswers(a *startupAnswers, msgs ...tea.Msg) []string {
	var got []string
	waiting := slices.Clone(msgs)
	for len(waiting) > 0 {
		m := waiting[0]
		waiting = waiting[1:]
		switch out := a.filter(nil, m).(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range out {
				if c != nil {
					waiting = append(waiting, c())
				}
			}
		default:
			got = append(got, msgName(out))
		}
	}
	return got
}

func msgName(m tea.Msg) string { return fmt.Sprintf("%T %q", m, fmt.Sprint(m)) }

func msgNames(msgs []tea.Msg) []string {
	var n []string
	for _, m := range msgs {
		n = append(n, msgName(m))
	}
	return n
}

// A whole answer reaches the program as the mode report bubbletea reads, and never as a key.
//
// What it costs when this fails: a terminal with synchronised output is not told to use it, or the answer types.
func TestStartupAnswersPassAWholeAnswerAsAModeReport(t *testing.T) {
	t.Parallel()
	a, _ := newAnswers()
	want := msgNames([]tea.Msg{
		uvRead(answer2026)[0],
		uvRead(answer2027)[0],
	})
	if got := throughAnswers(a, uvRead(answer2026+answer2027)...); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// An answer split in two reads at any point is dropped, and the keys a person types after it reach the program.
//
// What it costs when this fails: on Windows, a menu's filter holds 26;0$y, and Enter picks nothing.
func TestStartupAnswersDropAnAnswerSplitAnywhere(t *testing.T) {
	t.Parallel()
	for i := 1; i < len(answer2026); i++ {
		t.Run(fmt.Sprintf("at %d", i), func(t *testing.T) {
			t.Parallel()
			a, _ := newAnswers()
			got := throughAnswers(a, uvReads(answer2026[:i], answer2026[i:], answer2027, "noise")...)
			want := msgNames(append([]tea.Msg{uvRead(answer2027)[0]}, uvRead("noise")...))
			if !slices.Equal(got, want) {
				t.Errorf("%q then %q: got %q, want %q", answer2026[:i], answer2026[i:], got, want)
			}
		})
	}
}

// An answer read a character at a time, and both answers each split, are dropped.
//
// What it costs when this fails: a slower split than the one seen types into the form.
func TestStartupAnswersDropAnAnswerSplitAcrossReads(t *testing.T) {
	t.Parallel()
	var each []string
	for _, c := range answer2026 {
		each = append(each, string(c))
	}
	for _, in := range [][]string{
		each,
		{answer2026[:5], answer2026[5:8], answer2026[8:], answer2027[:3], answer2027[3:]},
	} {
		a, _ := newAnswers()
		if got := throughAnswers(a, uvReads(append(in, "x")...)...); !slices.Equal(got, msgNames(uvRead("x"))) {
			t.Errorf("reads %q then x: got %q, want only x", in, got)
		}
	}
}

// After the window, the same characters are a person's: they reach the program, whether the window ended by
// the clock or at a key that was not part of an answer.
//
// What it costs when this fails: someone who types 26;0$y later loses it.
func TestStartupAnswersPassTheSameCharactersAfterTheWindow(t *testing.T) {
	t.Parallel()
	split := uvReads(answer2026[:5], answer2026[5:])

	a, c := newAnswers()
	c.t = c.t.Add(answerWindow + time.Millisecond)
	if got := throughAnswers(a, split...); !slices.Equal(got, msgNames(split)) {
		t.Errorf("after the window's time: got %q, want %q", got, msgNames(split))
	}

	for _, key := range []tea.Msg{uvRead("n")[0], tea.KeyPressMsg{Code: tea.KeyEnter}, tea.KeyPressMsg{Code: tea.KeyUp}} {
		a, _ = newAnswers()
		in := append([]tea.Msg{key}, split...)
		if got := throughAnswers(a, in...); !slices.Equal(got, msgNames(in)) {
			t.Errorf("after %v: got %q, want %q", key, got, msgNames(in))
		}
	}
}

// In the window, a key that is no answer reaches the program at once, and an escape held as an answer's start
// reaches it, in order, when what follows is not an answer or when the window ends.
//
// What it costs when this fails: a person's key in the first second is lost, held, or put out of order.
func TestStartupAnswersPassOtherKeysInTheWindow(t *testing.T) {
	t.Parallel()
	a, _ := newAnswers()
	if got := throughAnswers(a, uvRead("no")...); !slices.Equal(got, msgNames(uvRead("no"))) {
		t.Errorf("no: got %q, want %q", got, msgNames(uvRead("no")))
	}

	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	altBracket := tea.KeyPressMsg{Code: '[', Mod: tea.ModAlt}
	for _, in := range [][]tea.Msg{
		{esc, uvRead("x")[0], uvRead("y")[0]},
		{altBracket, uvRead("2")[0], uvRead("q")[0]},
		{esc, esc},
	} {
		a, _ := newAnswers()
		if got := throughAnswers(a, in...); !slices.Equal(got, msgNames(in)) {
			t.Errorf("got %q, want %q", got, msgNames(in))
		}
	}

	a, _ = newAnswers()
	if got := throughAnswers(a, esc); len(got) != 0 {
		t.Errorf("an escape alone in the window: got %q, want it held", got)
	}
	if got, want := throughAnswers(a, answersDeadline{}, uvRead("x")[0]), msgNames([]tea.Msg{esc, uvRead("x")[0]}); !slices.Equal(got, want) {
		t.Errorf("at the window's end: got %q, want %q", got, want)
	}
}

// answerState knows a DECRPM answer and each start of one, and nothing else.
//
// What it costs when this fails: an answer is missed, or a person's keys are taken for one.
func TestAnswerState(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		s             string
		prefix, whole bool
	}{
		{"\x1b", true, false},
		{"\x1b[", true, false},
		{"\x1b[?", true, false},
		{"\x1b[?2026", true, false},
		{"\x1b[?2026;", true, false},
		{"\x1b[?2026;0$", true, false},
		{answer2026, true, true},
		{"\x1b[?1;12$y", true, true},
		{answer2026 + "y", false, false},
		{"\x1b[?;0$y", false, false},
		{"\x1b[?2026$y", false, false},
		{"\x1b[?2026;$y", false, false},
		{"\x1b[2026;0$y", false, false},
		{"\x1b[?2026;0y", false, false},
		{"26;0$y", false, false},
		{"", false, false},
	} {
		if p, w := answerState(c.s); p != c.prefix || w != c.whole {
			t.Errorf("answerState(%q) = %v, %v, want %v, %v", c.s, p, w, c.prefix, c.whole)
		}
	}
}
