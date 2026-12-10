package ui

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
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
				// quiet is a screen at rest: 200 ms with no output when it holds the count line, and a full second when
				// it does not, so a slow runner stalled between two writes of a frame is not read as a frame without it.
				quiet := func(count string) func(string, time.Duration) bool {
					return func(s string, idle time.Duration) bool {
						return strings.Contains(s, "Which?") && (idle >= 200*time.Millisecond && strings.Contains(s, count) || idle >= time.Second)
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
				first, ok := p.WaitFor(20*time.Second, quiet("more below"))
				if !ok {
					t.Fatalf("the menu was not drawn, and quiet, in 20 s:\n%s", p.Screen())
				}
				shown := strings.Count(first, "name")
				if shown == 0 || shown >= 28 {
					t.Fatalf("%d of 28 choices are in view, so the list is not cut:\n%s", shown, first)
				}
				if want := fmt.Sprintf("%d more below", 28-shown); !strings.Contains(first, want) {
					t.Errorf("%d of 28 choices are in view at %d rows and the screen lacks %q:\n%s", shown, rows, want, first)
				}
				_ = p.Send(strings.Repeat("\x1b[B", 27))
				last, ok := p.WaitFor(20*time.Second, func(s string, idle time.Duration) bool {
					return quiet("more above")(s, idle) && strings.Contains(s, "> name27")
				})
				if !ok {
					t.Fatalf("27 presses of down did not reach the last choice:\n%s", p.Screen())
				}
				if !strings.Contains(last, "more above") || strings.Contains(last, "more below") {
					t.Errorf("at the last choice the screen should count those above, and none below:\n%s", last)
				}
				_ = p.Send("\x03")
				waitPty(t, p, cmd)
			})
		}
	}
}
