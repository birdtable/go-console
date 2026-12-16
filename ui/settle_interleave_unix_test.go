//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// arrivalCost is the time a read that finds input takes, a tenth of the tick a read that finds nothing waits.
const arrivalCost = settleTick / 10

// tickedLoop is settleLoop on a clock that moves a tick with every read that finds nothing, as one that waits its tick
// does, and arrivalCost with every read that finds input.
func tickedLoop(read func([]byte) (int, error), done func([]byte) settleVerdict) {
	var at time.Time
	settleLoop(func(b []byte) (int, error) {
		n, err := read(b)
		if n > 0 {
			at = at.Add(arrivalCost)
		} else {
			at = at.Add(settleTick)
		}
		return n, err
	}, done, func() time.Time { return at })
}

// An arrival is what one read of the terminal gives: the bytes, after wait reads that find nothing. answer says they
// are a terminal's reply to a query, the one in flight or the settle's own; the rest is typed keys.
type arrival struct {
	wait   int
	data   string
	answer bool
}

const (
	staleAnswer = "\x1b[?62;4c"               // the answer to someone else's DA1, still on its way when the query is written
	ownAnswer   = "\x1b[?4242;0$y\x1b[?62;4c" // the answer to the settle's own query, in the order it was asked
	staleKeys   = "k"                         // a key typed while the settle reads
	lateKey     = "z"                         // a key typed after the settle's answer
	cutLimit    = len(staleAnswer) - 1        // a split of the stale answer leaves a byte on each side
	ownCutLimit = len(ownAnswer) - 1          // the same for the settle's own
	graceQuiet  = settleGraceTurns - 1        // the reads that find nothing the grace allows before the own answer is whole
	maxQuiet    = graceQuiet                  // the most reads that find nothing the table puts before an arrival
)

// interleaving is a terminal's side of one settle: a stale DA1 answer that may be cut in two, keys typed while the
// settle reads, then the settle's own answer that may be cut in two, then a key typed after it. Each wait is how many
// reads find nothing before the arrival.
type interleaving struct {
	staleCut, ownCut int // 0 is whole, otherwise the byte the answer is cut at; -1 no stale answer
	staleWait        [2]int
	midKeys          int // keys typed between the stale answer and the settle's own: 0, 1 or 2
	keyWait          int
	ownWait          [2]int
	lateWait         int
}

func (i interleaving) arrivals() []arrival {
	var a []arrival
	add := func(wait int, data string, answer bool) {
		if data != "" {
			a = append(a, arrival{wait, data, answer})
		}
	}
	cut := func(s string, at int) (string, string) {
		if at <= 0 || at >= len(s) {
			return s, ""
		}
		return s[:at], s[at:]
	}
	if i.staleCut >= 0 {
		x, y := cut(staleAnswer, i.staleCut)
		add(i.staleWait[0], x, true)
		add(i.staleWait[1], y, true)
	}
	for k := range i.midKeys {
		w := 0
		if k == 0 {
			w = i.keyWait
		}
		add(w, staleKeys, false)
	}
	x, y := cut(ownAnswer, i.ownCut)
	add(i.ownWait[0], x, true)
	add(i.ownWait[1], y, true)
	add(i.lateWait, lateKey, false)
	return a
}

// quietAfterStale is the reads that find nothing between the stale answer's last byte and the settle's own: what the
// grace has to cover, since the stale answer is the first DA1 answer the settle reads and starts it.
func (i interleaving) quietAfterStale() int {
	n := i.ownWait[0] + i.ownWait[1]
	if i.midKeys > 0 {
		n += i.keyWait
	}
	return n
}

// replay runs settleLoop over a terminal that gives the arrivals, one per read that finds one, in order. It is what
// is left unread when the loop returns: how many arrivals were not given, and the bytes of the last one given that
// the loop's chunk did not hold.
func replay(as []arrival) (given int, rest string, reads int) {
	var pending string
	quiet := 0
	tickedLoop(func(b []byte) (int, error) {
		reads++
		if pending != "" {
			n := copy(b, pending)
			pending = pending[n:]
			return n, nil
		}
		if given < len(as) && quiet >= as[given].wait {
			a := as[given]
			given++
			quiet = 0
			n := copy(b, a.data)
			pending = a.data[n:]
			return n, nil
		}
		quiet++
		return 0, nil
	}, settleDone)
	return given, pending, reads
}

// check is what must hold of any interleaving whose settle's own answer comes within the grace of the stale one: no
// byte of any answer is left unread, and the key typed after the settle's own answer is not read.
func (i interleaving) check() error {
	as := i.arrivals()
	given, rest, _ := replay(as) // no arrival is over the loop's 64-byte chunk, so rest is empty
	var left []string
	if rest != "" {
		left = append(left, fmt.Sprintf("the tail %q of an arrival", rest))
	}
	for _, a := range as[given:] {
		if a.answer {
			left = append(left, fmt.Sprintf("the answer %q", a.data))
		}
	}
	if given >= len(as) {
		left = append(left, "the key typed after the answer, read and dropped")
	}
	if len(left) > 0 {
		return fmt.Errorf("left unread: %s", strings.Join(left, "; "))
	}
	return nil
}

// each calls f with every interleaving of the table: the stale answer absent, whole or cut at each byte, the own
// answer whole or cut at each byte, with up to maxQuiet reads that find nothing before each arrival.
func each(f func(interleaving)) {
	for staleCut := -1; staleCut <= cutLimit; staleCut++ {
		for ownCut := 0; ownCut <= ownCutLimit; ownCut++ {
			for sw := range maxQuiet + 1 {
				for mk := range 3 {
					for kw := range maxQuiet + 1 {
						for w0 := range maxQuiet + 1 {
							for w1 := range maxQuiet + 1 {
								for lw := range 2 {
									f(interleaving{staleCut, ownCut, [2]int{0, sw}, mk, kw, [2]int{w0, w1}, lw})
								}
							}
						}
					}
				}
			}
		}
	}
}

// Whatever a terminal sends the settle, cut where it likes, with keys typed through it, and with the settle's own
// answer coming within the grace of the stale one, the settle reads every byte of every answer, and not a key typed
// after its own answer. Keys typed while it reads may be dropped.
//
// What it costs when this fails: a sign-in code with a terminal's answer in front of it, or a key the person typed
// after the question opened that is gone.
func TestEveryInterleavingOfTheAnswersEndsAtTheSettlesOwn(t *testing.T) {
	t.Parallel()
	failed, run := 0, 0
	each(func(i interleaving) {
		if i.staleCut >= 0 && i.quietAfterStale() > graceQuiet {
			return // the settle's own answer is later than the grace the terminal is given
		}
		run++
		if err := i.check(); err != nil {
			if failed++; failed <= 5 {
				t.Errorf("%+v: %v", i, err)
			}
		}
	})
	if failed > 5 {
		t.Errorf("and %d more of %d interleavings", failed-5, run)
	}
	if run < 1000 {
		t.Fatalf("ran %d interleavings, want the table's", run)
	}
}

// The edges the table does not reach: the settle's own answer in the last read of the grace is read, and in the one
// after it is not; with no stale answer it is read after the bound's reads but one; a terminal that answers in the
// other order, DA1 then the marked answer, has both read and dropped when the marked one comes within the grace.
//
// What it costs when this fails: a sign-in code with a terminal's answer in front of it, or a question held for the
// bound for a terminal that answered.
func TestTheEdgesOfTheGraceAndTheBound(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		as        []arrival
		wantGiven int
	}{
		{"own answer in the last read of the grace", []arrival{{0, staleAnswer, true}, {settleGraceTurns - 1, ownAnswer, true}}, 2},
		{"own answer after the grace is the known limit", []arrival{{0, staleAnswer, true}, {settleGraceTurns, ownAnswer, true}}, 1},
		{"no stale answer, own after all but one bound read", []arrival{{settleReads - 1, ownAnswer, true}}, 1},
		{"no stale answer, own after the bound", []arrival{{settleReads, ownAnswer, true}}, 0},
		{"marked answer after the DA1 answer, in the grace", []arrival{{0, "\x1b[?62;4c", true}, {1, "\x1b[?4242;0$y", true}}, 2},
		{"two keys behind a stale answer do not spend the grace", []arrival{{0, staleAnswer, true}, {0, "a", false}, {0, "b", false}, {1, ownAnswer, true}}, 4},
		{"marked answer then DA1 in two reads behind a key", []arrival{{0, staleAnswer, true}, {0, "a", false}, {0, "\x1b[?4242;0$y", true}, {0, "\x1b[?62;4c", true}}, 4},
		{"no key: the own answer in the third quiet read", []arrival{{0, staleAnswer, true}, {settleGraceTurns - 1, ownAnswer, true}}, 2},
	} {
		if given, rest, _ := replay(c.as); given != c.wantGiven || rest != "" {
			t.Errorf("%s: read %d arrivals with %q left, want %d", c.name, given, rest, c.wantGiven)
		}
	}
}

// FuzzSettleLoopInterleaving is the table's property over interleavings the table does not name.
func FuzzSettleLoopInterleaving(f *testing.F) {
	f.Add(uint8(0), uint8(0), uint8(0), uint8(0), uint8(0), uint8(0), uint8(0))
	f.Add(uint8(3), uint8(7), uint8(1), uint8(2), uint8(1), uint8(0), uint8(1))
	f.Add(uint8(9), uint8(20), uint8(2), uint8(1), uint8(0), uint8(2), uint8(0))
	f.Fuzz(func(t *testing.T, sc, oc, sw, mk, kw, w0, w1 uint8) {
		i := interleaving{
			staleCut:  int(sc)%(cutLimit+2) - 1,
			ownCut:    int(oc) % (ownCutLimit + 1),
			staleWait: [2]int{0, int(sw) % (maxQuiet + 1)},
			midKeys:   int(mk) % 3,
			keyWait:   int(kw) % (maxQuiet + 1),
			ownWait:   [2]int{int(w0) % (maxQuiet + 1), int(w1) % (maxQuiet + 1)},
		}
		if i.staleCut >= 0 && i.quietAfterStale() > graceQuiet {
			return // the settle's own answer is later than the grace the terminal is given: no property holds
		}
		if err := i.check(); err != nil {
			t.Errorf("%+v: %v", i, err)
		}
	})
}

// A key at every read never gives a read that finds nothing, and the settle still ends on time: with a DA1 answer first
// (a terminal that ignores the mode) at the grace, settleGraceTurns ticks from it, whatever is typed; with none, at
// settleBound from the query. The reads are given up at a thousand, so a loop with no deadline fails and does not hang.
//
// What it costs when this fails: a question held for as long as keys keep coming, which a loaded runner's typist, or a
// paste, makes of a terminal that ignores DECRQM: 3.4s for a grace of 300ms.
func TestAKeyAtEveryReadDoesNotHoldTheSettlePastItsDeadline(t *testing.T) {
	t.Parallel()
	const perTick = int(settleTick / arrivalCost)
	for _, c := range []struct {
		name  string
		first string
		most  int
	}{
		{"after a DA1 answer, the grace", staleAnswer, settleGraceTurns*perTick + 2},
		{"no DA1 answer, the bound", "k", settleReads*perTick + 2},
	} {
		reads := 0
		tickedLoop(func(b []byte) (int, error) {
			reads++
			if reads > 1000 {
				return -1, errors.New("never ended")
			}
			if reads == 1 {
				return copy(b, c.first), nil
			}
			return copy(b, "k"), nil
		}, settleDone)
		if reads > c.most {
			t.Errorf("%s: read %d times, want at most %d", c.name, reads, c.most)
		}
	}
}
