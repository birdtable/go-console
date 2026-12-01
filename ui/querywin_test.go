package ui

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// On Windows outside Windows Terminal bubbletea writes no startup query, so the console host puts no answer in
// the input; elsewhere it asks. Either way the program is told the environment it was given. A real program writes
// to a buffer, so what is held is bubbletea's own rule. envProbe quits when it has its environment.
//
// What it costs when this fails: on Windows the answer and the first keys typed can overwrite each other, and a
// menu's filter holds noise26;0$ynoise, matches nothing, and Enter picks nothing.
func TestTheStartupQueryIsNotSentOnTheWindowsConsole(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		goos string
		env  []string
		asks bool
	}{
		"windows console":                    {"windows", []string{"TERM=xterm-256color"}, false},
		"windows with TERM_PROGRAM":          {"windows", []string{"TERM=xterm-256color", "TERM_PROGRAM=vscode"}, false},
		"windows terminal":                   {"windows", []string{"TERM=xterm-256color", "WT_SESSION=1"}, true},
		"linux":                              {"linux", []string{"TERM=xterm-256color"}, true},
		"windows console, empty environment": {"windows", nil, false},
	} {
		var out bytes.Buffer
		var told []string
		p := tea.NewProgram(envProbe{got: &told}, tea.WithContext(t.Context()), programBase(c.goos, c.env, time.Now),
			tea.WithInput(strings.NewReader("")), tea.WithOutput(&out), tea.WithoutSignals())
		if _, err := p.Run(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if asked := strings.Contains(out.String(), ansi.RequestModeSynchronizedOutput); asked != c.asks {
			t.Errorf("%s: asked for synchronised output = %v, want %v; wrote %q", name, asked, c.asks, out.String())
		}
		if !slices.Equal(told, c.env) {
			t.Errorf("%s: the program was told %q, want %q", name, told, c.env)
		}
	}
}
