//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix" //nolint:depguard // an interrupted read is EINTR
)

// The terminal's side of one settle, drawn from a list of what a terminal or a person sends, joined into reads and
// spaced by reads that find nothing, and judged by a model of when the settle must end. It reaches the shapes of
// the settle's reviews: a stale DA1 answer, a second one, keys behind either in one read, another mode's
// reply, an interrupted read, the settle's own answer whole, as DA1 alone (a terminal that ignores the mode) or in the
// other order (DA1, then the marked answer), waits past the grace, and nothing at all after a stale answer.
//
// The model: every DA1 answer read starts the grace, and a further one restarts it, settleGraceTurns ticks from the
// read that gave it; the settle's own answer is read if the read before it ended before that deadline, and the settle
// ends at the deadline or at the marked answer with a DA1 answer behind it, whichever is first.
const (
	shapeStale  = "\x1b[?62;4c"               // another query's answer, in flight
	shapeOther  = "\x1b[?2027;0$y"            // another mode's reply
	shapeMarked = "\x1b[?4242;0$y"            // the answer to the mode only the settle asks
	shapeFull   = shapeMarked + "\x1b[?62;4c" // the settle's own answer, in the order it was asked
	shapeKey    = "k"
	shapeLate   = "z" // a key typed after the settle's own answer
)

// shapeKind is what a terminal sends before the settle's own answer; shapeFinal is the settle's own, or none.
type shapeKind int

const (
	kStale shapeKind = iota
	kKey
	kOther
	kInterrupt // a read the system interrupts: no bytes, an error
	kinds
)

func kindData(k shapeKind) string { return [kinds]string{shapeStale, shapeKey, shapeOther, ""}[k] }

type shapeFinal int

const (
	fFull   shapeFinal = iota // the marked answer and DA1, one write
	fBare                     // DA1 alone: a terminal that ignores the mode, or Terminal.app's bare query
	fMarked                   // the marked answer alone, behind a DA1 answer: a console host that answers DA1 itself
	fNone                     // nothing: the terminal's only answer is the stale one
	finals
)

func finalData(f shapeFinal) string { return [finals]string{shapeFull, shapeStale, shapeMarked, ""}[f] }

// shape is one terminal: items, each a kind, the reads that find nothing before it, and whether it comes in the read
// of the item before it; then the final answer, with the same, then a late key.
type shape struct {
	items       []shapeKind
	waits       []int
	joined      []bool
	final       shapeFinal
	finalWait   int
	finalJoined bool
	lateWait    int
	late        bool
}

type group struct {
	wait  int
	data  string
	err   bool
	stale bool // holds a DA1 answer
	final bool
	late  bool
}

func (s shape) groups() []group {
	var gs []group
	add := func(wait int, joined bool, data string, intr, stale, final, late bool) {
		if joined && len(gs) > 0 && !gs[len(gs)-1].err && !intr {
			g := &gs[len(gs)-1]
			g.data += data
			g.stale = g.stale || stale
			g.final = g.final || final
			return
		}
		gs = append(gs, group{wait, data, intr, stale, final, late})
	}
	for i, k := range s.items {
		add(s.waits[i], s.joined[i], kindData(k), k == kInterrupt, k == kStale, false, false)
	}
	if finalData(s.final) != "" {
		add(s.finalWait, s.finalJoined, finalData(s.final), false, s.final == fBare, true, false)
	}
	if s.late {
		add(s.lateWait, false, shapeLate, false, false, false, true)
	}
	return gs
}

func (s shape) String() string {
	return fmt.Sprintf("items %v waits %v joined %v final %d (wait %d joined %v) late %v/%d", s.items, s.waits, s.joined, s.final, s.finalWait, s.finalJoined, s.late, s.lateWait)
}

// run replays the groups through settleLoop on a clock that moves a tick per read that finds nothing and arrivalCost
// per read that finds input. It gives, per group, the read it was given in, and the time after the loop's last read.
func (s shape) run(gs []group) (given []bool, endAt time.Duration, rest string) {
	var at time.Time
	var pending string
	quiet, next := 0, 0
	given = make([]bool, len(gs))
	settleLoop(func(b []byte) (n int, err error) {
		defer func() {
			if n > 0 {
				at = at.Add(arrivalCost)
			} else {
				at = at.Add(settleTick)
			}
			endAt = at.Sub(time.Time{})
		}()
		if pending != "" {
			n = copy(b, pending)
			pending = pending[n:]
			return n, nil
		}
		if next < len(gs) && quiet >= gs[next].wait {
			g := gs[next]
			given[next] = true
			next++
			quiet = 0
			if g.err {
				return -1, unix.EINTR
			}
			n = copy(b, g.data)
			pending = g.data[n:]
			return n, nil
		}
		quiet++
		return 0, nil
	}, settleDone, func() time.Time { return at })
	return given, endAt, pending
}

// expect says, from the groups alone, whether each must be given, the latest time the loop may end, and whether the
// settle ends at the final answer (so that what follows it is not read). Times are those of an uninterrupted replay.
func (s shape) expect(gs []group) (must []bool, byTime time.Duration, byOwn bool) {
	must = make([]bool, len(gs))
	var t time.Duration
	var deadline time.Duration
	haveDA1 := false
	var lastDA1 time.Duration
	alive := true
	for i, g := range gs {
		start := t // the loop's clock before this group's reads
		t += time.Duration(g.wait) * settleTick
		if g.err {
			t += settleTick
		} else {
			t += arrivalCost
		}
		if haveDA1 && start+time.Duration(g.wait)*settleTick >= deadline {
			alive = false // the grace was over before this read
		}
		if !alive {
			break
		}
		if g.final && strings.HasSuffix(g.data, shapeFull) {
			must[i] = true
			return must, 0, true
		}
		if g.late {
			// a key after a final that ended on the grace: given or not, as the grace says
			must[i] = false
		} else {
			must[i] = true
		}
		if g.stale {
			haveDA1, deadline, lastDA1 = true, t+settleGraceTurns*settleTick, t
		}
	}
	if haveDA1 {
		byTime = lastDA1 + settleGraceTurns*settleTick + 2*settleTick
	}
	return must, byTime, false
}

func (s shape) check() error {
	gs := s.groups()
	size := 0
	for _, g := range gs {
		size += len(g.data)
	}
	if size > 60 {
		return nil // beyond one chunk the replay's own timing is not the model's
	}
	given, endAt, rest := s.run(gs)
	must, byTime, byOwn := s.expect(gs)
	var bad []string
	for i, g := range gs {
		if must[i] && !given[i] {
			bad = append(bad, fmt.Sprintf("group %d %q not read", i, g.data))
		}
	}
	if rest != "" {
		bad = append(bad, fmt.Sprintf("the tail %q of an arrival not read", rest))
	}
	if byOwn {
		for i, g := range gs {
			if g.late && given[i] {
				bad = append(bad, "the key after the settle's own answer was read and dropped")
			}
		}
	} else if byTime > 0 && endAt > byTime {
		bad = append(bad, fmt.Sprintf("the settle ended at %v, want by %v", endAt, byTime))
	}
	if len(bad) > 0 {
		return errors.New(strings.Join(bad, "; "))
	}
	return nil
}

// shapeWaits is how many different waits the table draws: 0 to 4 reads that find nothing, past the grace of 3.
const shapeWaits = 5

// eachShape calls f with every shape of up to two items before the final answer.
func eachShape(f func(shape)) {
	var items [][]shapeKind
	items = append(items, nil)
	for a := range kinds {
		items = append(items, []shapeKind{a})
		for b := range kinds {
			items = append(items, []shapeKind{a, b})
		}
	}
	for _, it := range items {
		var waitSets [][]int
		var joinSets [][]bool
		switch len(it) {
		case 0:
			waitSets, joinSets = [][]int{{}}, [][]bool{{}}
		case 1:
			for w := range shapeWaits {
				waitSets = append(waitSets, []int{w})
			}
			joinSets = [][]bool{{false}}
		default:
			for w0 := range shapeWaits {
				for w1 := range shapeWaits {
					waitSets = append(waitSets, []int{w0, w1})
				}
			}
			joinSets = [][]bool{{false, false}, {false, true}}
		}
		for _, ws := range waitSets {
			for _, js := range joinSets {
				for fin := range finals {
					for fw := range shapeWaits {
						for _, fj := range []bool{false, true} {
							for _, lw := range []int{0, 1} {
								f(shape{items: it, waits: ws, joined: js, final: shapeFinal(fin), finalWait: fw, finalJoined: fj, late: true, lateWait: lw})
							}
						}
					}
				}
			}
		}
	}
}

// Whatever a terminal sends the settle, drawn from the list, joined into reads and spaced by reads that find nothing,
// the settle reads every byte of every answer that comes in time, ends at the settle's own answer when it is whole, and
// ends by the grace after the last DA1 answer when it is not. A stale DA1 answer, a second one and a key joined to
// either, DA1 alone as the own answer, the own answer in the other order, an interrupted read and a terminal that sends
// nothing after the stale answer are all in the list.
//
// Two faults a review put into the settle fail it, and each is named by the shape that shows it:
//   - the grace not restarted by a further DA1 answer (the `|| n > g.seen` of settleGrace.turn taken out): a second stale
//     answer, then the own answer inside the grace of the second and past the first's (items stale, stale; final full).
//   - settleDone back on endsWithDA1, the suffix check: a stale answer with a key joined behind it is no answer, so the
//     settle runs to the bound for a terminal that sent nothing after it (items stale, key joined; final none or bare).
//
// What it costs when this fails: a sign-in code with a terminal's answer in front of it, or a question held for the
// bound by a terminal that answered, or a key the person typed after the question opened gone.
func TestEveryShapeOfWhatATerminalSendsEndsTheSettleRight(t *testing.T) {
	t.Parallel()
	failed, run := 0, 0
	eachShape(func(s shape) {
		run++
		if err := s.check(); err != nil {
			if failed++; failed <= 5 {
				t.Errorf("%v: %v", s, err)
			}
		}
	})
	if failed > 5 {
		t.Errorf("and %d more of %d shapes", failed-5, run)
	}
	if run < 10000 {
		t.Fatalf("ran %d shapes, want the table's", run)
	}
}

// The shapes' property over longer ones: up to four items from the list, drawn from the fuzz bytes.
func FuzzSettleLoopShapes(f *testing.F) {
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{0, 1, 2, 0, 3, 1, 1, 1, 2, 1, 0, 2})
	f.Add([]byte{0, 0, 4, 3, 2, 1, 1, 0, 1, 3, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		at := func(i int) int {
			if i < len(b) {
				return int(b[i])
			}
			return 0
		}
		n := at(0) % 5
		s := shape{late: true}
		for i := range n {
			s.items = append(s.items, shapeKind(at(1+i)%int(kinds)))
			s.waits = append(s.waits, at(5+i)%shapeWaits)
			s.joined = append(s.joined, i > 0 && at(9+i)%2 == 1)
		}
		s.final = shapeFinal(at(13) % int(finals))
		s.finalWait = at(14) % shapeWaits
		s.finalJoined = at(15)%2 == 1
		s.lateWait = at(16) % 2
		if err := s.check(); err != nil {
			t.Errorf("%v: %v", s, err)
		}
	})
}
