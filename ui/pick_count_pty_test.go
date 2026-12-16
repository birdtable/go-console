package ui

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

// moreBelow and moreAbove are the count line ending a row, as the screen has it (Screen trims each row), so a row
// cut mid-draw ("12 mo") is not one.
var (
	moreBelow = regexp.MustCompile(`(?m)\d+ more below$`)
	moreAbove = regexp.MustCompile(`(?m)\d+ more above$`)
)

// A Pick of 28 choices, each a label and a blurb, on a real pty says how many choices are out of view: "N more
// below" before a key, and "N more above" once it is scrolled down, whatever the height of the terminal. The
// other tests of the count run under uitest.Run, which is not a terminal.
//
// What it costs when this fails: a program with 28 choices scrolls in a terminal and nobody is told that
// there are more to reach.
func TestACutPickCountsTheChoicesOutOfViewAtATerminal(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a long note about it ", 4)
	for _, ascii := range []bool{false, true} {
		for _, c := range []struct {
			rows  int
			blurb string
			gap   bool
			twice bool
		}{{40, "a note", false, false}, {70, "a note", false, false}, {40, long, false, false}, {70, long, false, false},
			{40, "a note", true, false}, {70, "a note", true, false}, {40, long, true, false}, {70, long, true, false},
			{40, "a note", false, true}, {70, "a note", true, true}} {
			rows := c.rows
			if ascii && (c.gap || c.twice || c.blurb == long) { // the border is what the no-locale run tests, so two cases of it do
				continue
			}
			name := strconv.Itoa(rows) + "-" + strconv.Itoa(len(c.blurb))
			if ascii {
				name += "-ascii"
			}
			if c.gap {
				name += "-gaps"
			}
			if c.twice {
				name += "-twice"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				exe, err := ptyProgram()
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.CommandContext(t.Context(), exe)
				cmd.Env = []string{"TERM=xterm-256color", "PTYPROG=longmenu", "PTYPROG_BLURB=" + c.blurb}
				if !ascii { // no locale at all is a terminal that does not draw UTF-8: the border is a "|"
					cmd.Env = append(cmd.Env, "LANG=C.UTF-8")
				}
				if c.twice {
					cmd.Env = append(cmd.Env, "PTYPROG_TWICE=1")
				}
				if c.gap {
					cmd.Env = append(cmd.Env, "PTYPROG_GAP=1", "PTYPROG_THEME=contrast")
				}
				p, err := uitest.StartPty(t.Context(), cmd, 80, rows, false)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(p.Close)
				// quiet is a screen at rest that holds its count line whole: 200 ms with no output, and "N more below"
				// (or above) ending a row. A frame read mid-draw has a row cut ("12 mo"), and no idle time makes it a
				// frame: the wait is on what the screen shows, so a slow runner only makes it longer.
				quiet := func(count *regexp.Regexp) func(string, time.Duration) bool {
					return func(s string, idle time.Duration) bool {
						return strings.Contains(s, "Which?") && idle >= 200*time.Millisecond && count.MatchString(s)
					}
				}
				if c.twice {
					if _, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
						return strings.Contains(s, "First?") && idle >= 200*time.Millisecond
					}); !ok {
						t.Fatalf("the first menu was not drawn, and quiet, in 20 s:\n%s", p.Screen())
					}
					_ = p.Send("\r")
				}
				first, ok := p.WaitFor(20*time.Second, quiet(moreBelow))
				if !ok {
					t.Fatalf("the menu was not drawn whole, with its count of choices below, and quiet, in 20 s:\n%s", p.Screen())
				}
				shown := strings.Count(first, "name")
				if shown == 0 || shown >= 28 {
					t.Fatalf("%d of 28 choices are in view, so the list is not cut:\n%s", shown, first)
				}
				if want := fmt.Sprintf("%d more below", 28-shown); !strings.Contains(first, want) {
					t.Errorf("%d of 28 choices are in view at %d rows and the screen lacks %q:\n%s", shown, rows, want, first)
				}
				// One press at a time, each waited for on the screen: the cursor is on the next choice. 27 presses sent at
				// once and waited for in 20 s raced the runner's speed, and a slow one (race, windows, 16 ptys at once)
				// ran out of it with the screen already at the last choice.
				for i := 1; i < 28; i++ {
					_ = p.Send("\x1b[B")
					at := fmt.Sprintf("> name%02d", i)
					if s, ok := p.WaitFor(20*time.Second, func(s string, _ time.Duration) bool { return strings.Contains(s, at) }); !ok {
						t.Fatalf("press %d of down did not move the cursor to %q in 20 s:\n%s", i, at, s)
					}
				}
				last, ok := p.WaitFor(20*time.Second, quiet(moreAbove))
				if !ok {
					t.Fatalf("at the last choice the menu was not drawn whole, with its count of choices above, and quiet, in 20 s:\n%s", p.Screen())
				}
				if !strings.Contains(last, "> name27") || strings.Contains(last, "more below") {
					t.Errorf("at the last choice the screen should count those above, and none below:\n%s", last)
				}
				_ = p.Send("\x03")
				waitPty(t, p, cmd)
			})
		}
	}
}
