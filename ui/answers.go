package ui

// A terminal's answer to bubbletea's startup query, kept from typing into a form.
//
// bubbletea asks the terminal at startup whether it has synchronised output (DECRQM, CSI ? 2026 $ p) and the
// terminal answers CSI ? 2026 ; <value> $ y (DECRPM). On Windows the console host answers it itself, into the
// program's input, one key record a character, and ultraviolet's Windows reader parses what it has read so
// far: when the rest comes more than its 50 ms escape timeout later, the start goes as an escape or an unknown
// sequence and the rest as typed keys. A menu's filter then holds 26;0$y, matches no choice, and Enter picks
// nothing. Every bubbletea program ui runs is given startupAnswers as its filter, which drops such an answer
// whole, split, or split across reads, in the startup window alone, and lets every other message through.

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// answerWindow is how long after a program starts an answer is looked for. The query is written as the program
// starts and a terminal answers it at once; one second holds the answer on a loaded machine, where ultraviolet's
// 50 ms was too short, and ends before anybody has read the screen to type at it. The window also ends at the
// first key that is not part of an answer, so a person who types sooner is never held up past that key.
const answerWindow = time.Second

// A startupAnswers is one program's filter. It holds the keys of an answer still being read, since an escape or
// alt+[ alone could be a person's, and sends them on, in order, if what follows is not an answer.
type startupAnswers struct {
	now   func() time.Time
	after func(time.Duration) tea.Cmd // the command that gives answersDeadline after the duration
	until time.Time                   // the end of the window
	open  bool                        // the window has not ended
	seq   string                      // the answer read so far
	held  []tea.Msg                   // the keys of seq, sent on if seq turns out not to be an answer
	due   bool                        // an answersDeadline is coming
	queue []tea.Msg                   // what is to be sent on, in order, one for each answersDrain
}

// answersDeadline ends the window when an answer's keys are held and nothing more comes.
type answersDeadline struct{}

// answersDrain sends on the first message of the queue.
type answersDrain struct{}

func newStartupAnswers(now func() time.Time, after func(time.Duration) tea.Cmd) *startupAnswers {
	return &startupAnswers{now: now, after: after, until: now().Add(answerWindow), open: true}
}

// withStartupAnswers is the option that gives a program a startupAnswers of its own, its window started by now
// when the program is made. An EnvMsg that holds added is passed on as env, and any other as it came.
func withStartupAnswers(now func() time.Time, added, env []string) tea.ProgramOption {
	return func(p *tea.Program) {
		a := newStartupAnswers(now, func(d time.Duration) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return answersDeadline{} })
		})
		tea.WithFilter(func(m tea.Model, msg tea.Msg) tea.Msg {
			if got, ok := msg.(tea.EnvMsg); ok && slices.Equal(got, added) {
				msg = tea.EnvMsg(env)
			}
			return a.filter(m, msg)
		})(p)
	}
}

func (a *startupAnswers) filter(_ tea.Model, msg tea.Msg) tea.Msg {
	switch msg.(type) {
	case answersDrain:
		if len(a.queue) == 0 {
			return nil
		}
		m := a.queue[0]
		a.queue = a.queue[1:]
		return m
	case answersDeadline:
		a.due = false
		a.open = false // a release before it ended the window already, and left nothing held
		return a.release(nil)
	}
	if len(a.queue) > 0 { // what came after a release goes after it
		return a.enqueue(msg)
	}
	if !a.open {
		return msg
	}
	if a.now().After(a.until) {
		a.open = false
		return a.release(msg)
	}
	piece, key := answerPiece(msg)
	if piece == "" {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.PasteMsg: // a person's: the window ends
			a.open = false
			return a.release(msg)
		}
		return msg
	}
	prefix, whole := answerState(a.seq + piece)
	switch {
	case whole:
		a.seq, a.held = "", nil
		return nil
	case prefix:
		a.seq += piece
		if !key { // an unknown sequence types nothing
			return nil
		}
		a.held = append(a.held, msg)
		if a.due {
			return nil
		}
		a.due = true
		return tea.BatchMsg{a.after(a.until.Sub(a.now()))}
	}
	if key || a.seq != "" { // not an answer: the window ends, and what was held goes first
		a.open = false
		return a.release(msg)
	}
	return msg
}

// release sends on the held keys and then msg, if it is not nil, in that order.
func (a *startupAnswers) release(msg tea.Msg) tea.Msg {
	held := a.held
	a.seq, a.held = "", nil
	if len(held) == 0 {
		return msg
	}
	if msg != nil {
		held = append(held, msg)
	}
	a.queue = held
	return a.drains(len(held))
}

func (a *startupAnswers) enqueue(msg tea.Msg) tea.Msg {
	a.queue = append(a.queue, msg)
	return a.drains(1)
}

// drains is a batch of n commands that each give answersDrain. Each takes the queue's first message, so the
// order the commands run in does not matter.
func (a *startupAnswers) drains(n int) tea.Msg {
	b := make(tea.BatchMsg, n)
	for i := range b {
		b[i] = func() tea.Msg { return answersDrain{} }
	}
	return b
}

// answerPiece is the text of the answer msg could be part of, and whether msg is a key: an escape, alt+[ (how an
// escape and [ read together as one key), a key of one ASCII character with no modifier, or an unknown sequence.
// It is "" for anything else.
func answerPiece(msg tea.Msg) (string, bool) {
	switch m := msg.(type) {
	case uv.UnknownEvent:
		return string(m), false
	case tea.KeyPressMsg:
		k := m.Key()
		switch {
		case k.Code == tea.KeyEscape && k.Mod == 0 && k.Text == "":
			return "\x1b", true
		case k.Code == '[' && k.Mod == tea.ModAlt && k.Text == "":
			return "\x1b[", true
		case k.Mod == 0 && len(k.Text) == 1 && k.Text[0] > ' ' && k.Text[0] < 0x7f:
			return k.Text, true
		}
	}
	return "", false
}

// answerState is whether s is the start of a DECRPM answer, CSI ? <digits> ; <digits> $ y, and whether it is the
// whole of one.
func answerState(s string) (prefix, whole bool) {
	const head = "\x1b[?"
	if len(s) <= len(head) {
		return s != "" && head[:len(s)] == s, false
	}
	if s[:len(head)] != head {
		return false, false
	}
	const mode, value, dollar, end = 0, 1, 2, 3
	part, digits := mode, 0
	for _, c := range s[len(head):] {
		switch {
		case part <= value && c >= '0' && c <= '9':
			digits++
		case part == mode && c == ';' && digits > 0:
			part, digits = value, 0
		case part == value && c == '$' && digits > 0:
			part = dollar
		case part == dollar && c == 'y':
			part = end
		default:
			return false, false
		}
	}
	return true, part == end
}
