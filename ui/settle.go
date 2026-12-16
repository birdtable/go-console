package ui

// A terminal's reply to a query ui sent, gone before a password is read.
//
// A password asked as a plain line is read by huh from the terminal's descriptor itself, past dropReplies, so
// a reply to a query an earlier program of the run sent (bubbletea's DECRQM at its start) that arrives while
// the question is open is read into the password: 7 bytes typed, 18 read, as the reply is 11. The password is
// never stripped by the shape of what it holds, since a password may hold anything. The reply is kept out
// instead: before the question opens, settleReplies asks the terminal for its primary device attributes
// (DA1, ESC [ c) and reads, and drops, everything up to the answer. A terminal answers its queries in the
// order it was asked them, and every one answers DA1, so the answer to this query is the last one only while no
// earlier DA1 answer is unread: what is in the input before the query is written is flushed, since it cannot
// be its answer, and an earlier answer still on its way when the query is written is not covered.
//
// So that the answer to the settle's own query is told from an earlier one, the query is marked: a private mode only
// the settle asks, then DA1 (settleQuery). The settle ends at the DA1 answer behind the marked answer, and at a DA1
// answer alone settleGraceTurns ticks after it, for a terminal that ignores the mode. Where the
// terminal prints the mode query's trailing p (Terminal.app, GNU screen, which Detect names) the query is DA1 alone,
// and the settle ends as at a terminal that ignores the mode: a DA1 answer starts the grace, a further one restarts it.
// The grace and the bound are read from the settle's own clock (settleClock), not the session's, which a caller sets.
//
// What it drops: everything in the input until that answer, typed-ahead keys with it, and what was typed and
// not read when it ends. A key pressed before a question opens is not part of the answer to it. What it
// drops is never logged and never returned: it is cleared.
//
// What it does not do: a terminal that sends nothing for settleBound is gone on from, since a question
// is not held back for ever, and a reply that comes after that bound can still land in the answer. The bound
// is three seconds, so a terminal that never answers holds the question for three seconds; a loaded macOS runner has been over one second to answer. That case is not covered
// by the guard in hold_pty_test.go, which answers.

import (
	"bytes"
	"fmt"
	"io"
	"time"
)

// settleBound is how long settleReplies waits, with nothing to read, for the answer to its query.
const settleBound = 3 * time.Second

// settleQuery asks for a private mode only the settle asks (4242), then DA1 right behind it. A terminal that knows
// DECRQM answers the mode by number, which no one else's query draws, and then DA1, in the order asked.
// settleBareQuery is DA1 alone, for a terminal that prints the mode query's trailing p (Terminal.app, GNU screen).
const (
	settleQuery     = "\x1b[?4242$p\x1b[c"
	settleBareQuery = "\x1b[c"
)

// settleMark is the start of the answer to the mode the settle asks. settleTick is how long one wait for input is, and
// settleGraceTurns how many ticks a DA1 answer with no marked answer before it is held for: a terminal that ignores
// DECRQM sends the DA1 answer alone. Input that arrives does not spend the grace, and does not extend it.
const (
	settleMark       = "\x1b[?4242;"
	settleTick       = 100 * time.Millisecond
	settleGraceTurns = 3
)

// settleGrace is the deadline of the wait for the settle's own answer after a DA1 answer that may be someone else's.
type settleGrace struct {
	end  time.Time
	seen int
	soon bool
}

// turn is called after each read with what done says of what was read, got, and the time. It is whether the settle
// ends. The grace is a deadline of settleGraceTurns ticks from the DA1 answer, so typing neither spends it nor extends
// it, and the clock runs it on while a marked answer is read. A further DA1 answer inside it is more in flight, and
// restarts the wait for the settle's own.
func (g *settleGrace) turn(v settleVerdict, got []byte, now time.Time) bool {
	if v == settleEnd {
		return true
	}
	if v == settleSoon {
		if n := countDA1(got); !g.soon || n > g.seen {
			g.soon, g.seen, g.end = true, n, now.Add(settleGraceTurns*settleTick)
		}
	}
	return g.soon && !now.Before(g.end)
}

// settleVerdict says what the settle has read: nothing to end on, a DA1 answer that may be its own, or its answer.
type settleVerdict int

const (
	settleOn   settleVerdict = iota // keep reading
	settleSoon                      // a DA1 answer with no marked one behind it: end settleGraceTurns ticks on
	settleEnd                       // the marked answer, then a DA1 answer behind it
)

// settleDone judges what was read. The answer to the settle's own query is the DA1 answer behind the marked one: a DA1
// answer before it is the answer to someone else's query, still on its way when this was written. A marked answer
// with a DA1 answer before it keeps the grace running (a console host that answers DA1 itself and hands the mode
// on), and one with none is the settle's own, the DA1 answer behind it to come.
func settleDone(b []byte) settleVerdict {
	if i := bytes.Index(b, []byte(settleMark)); i >= 0 {
		if j := bytes.IndexByte(b[i:], 'y'); j >= 0 && hasDA1(b[i+j+1:]) {
			return settleEnd
		}
		if hasDA1(b[:i]) {
			return settleSoon
		}
		return settleOn
	}
	if hasDA1(b) {
		return settleSoon
	}
	return settleOn
}

// settleReplies keeps the replies to queries already sent from being read into the answer to the question about
// to open. It does nothing when the input is not a terminal, none of the session's streams is one to write the
// query to, or the terminal is a dumb one, which answers nothing. It is false only when it waited and no answer came.
func (s *Session) settleReplies() bool {
	in := s.inR()
	f, ok := in.(fder)
	if !ok || !isTerminal(in) || envValue(s.term.Env, "TERM") == "dumb" {
		return true
	}
	w := s.termWriter()
	if w == nil {
		return true
	}
	query := settleQuery
	if s.term.echoesMode {
		query = settleBareQuery
	}
	return settleRead(f.Fd(), func() { _, _ = fmt.Fprint(w, query) }, settleDone, s.settleClock) // the terminal is read as asked, once its mode is set
}

// termWriter is the first of the session's output streams that is a terminal, or nil.
func (s *Session) termWriter() io.Writer {
	for _, c := range []io.Writer{s.outW(), s.errW()} {
		if isTerminal(c) {
			return c
		}
	}
	return nil
}

// hasDA1 is whether b holds a DA1 answer, with whatever came before it and after it: a key typed right behind the
// answer is read in the same chunk, and is typed-ahead, which the settle drops, and not a reason to wait on.
func hasDA1(b []byte) bool { return countDA1(b) > 0 }

// countDA1 is how many DA1 answers b holds.
func countDA1(b []byte) (n int) {
	for i, c := range b {
		if c == 'c' && endsWithDA1(b[:i+1]) {
			n++
		}
	}
	return n
}

// endsWithDA1 is whether b ends with a DA1 answer, ESC [ ? digits and semicolons c, whatever came before it.
func endsWithDA1(b []byte) bool {
	if len(b) < 5 || b[len(b)-1] != 'c' {
		return false
	}
	for i := len(b) - 2; i >= 2; i-- {
		switch c := b[i]; {
		case c >= '0' && c <= '9', c == ';':
		case c == '?':
			return b[i-2] == 0x1b && b[i-1] == '['
		default:
			return false
		}
	}
	return false
}
