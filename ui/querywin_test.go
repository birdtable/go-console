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
// to a buffer, so what is held is bubbletea's own rule. envProbe quits when it has its environment. An
// environment a caller gives with its own tea.WithEnvironment is asked and told as the caller gave it.
//
// What it costs when this fails: on Windows the answer and the first keys typed can overwrite each other, and a
// menu's filter holds noise26;0$ynoise, matches nothing, and Enter picks nothing.
func TestTheStartupQueryIsNotSentOnTheWindowsConsole(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		goos string
		env  []string
		own  []string // the caller's own tea.WithEnvironment, none when nil
		asks bool
	}{
		"windows console, a caller's own environment": {"windows", []string{"TERM=xterm-256color"}, []string{"TERM=xterm-256color", "UI_OWN=1"}, true},
		"windows console":                    {"windows", []string{"TERM=xterm-256color"}, nil, false},
		"windows with TERM_PROGRAM":          {"windows", []string{"TERM=xterm-256color", "TERM_PROGRAM=vscode"}, nil, false},
		"windows terminal":                   {"windows", []string{"TERM=xterm-256color", "WT_SESSION=1"}, nil, true},
		"linux":                              {"linux", []string{"TERM=xterm-256color"}, nil, true},
		"windows console, empty environment": {"windows", nil, nil, false},
	} {
		var out bytes.Buffer
		var told []string
		opts := []tea.ProgramOption{tea.WithContext(t.Context()), programBase(c.goos, c.env, time.Now),
			tea.WithInput(strings.NewReader("")), tea.WithOutput(&out), tea.WithoutSignals()}
		want := c.env
		if c.own != nil {
			opts, want = append(opts, tea.WithEnvironment(c.own)), c.own
		}
		p := tea.NewProgram(envProbe{got: &told}, opts...)
		if _, err := p.Run(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if asked := strings.Contains(out.String(), ansi.RequestModeSynchronizedOutput); asked != c.asks {
			t.Errorf("%s: asked for synchronised output = %v, want %v; wrote %q", name, asked, c.asks, out.String())
		}
		if !slices.Equal(told, want) {
			t.Errorf("%s: the program was told %q, want %q", name, told, want)
		}
	}
}
