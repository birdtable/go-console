package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// ultraviolet's Windows console reader hands each batch of input on as a slice of a buffer it then reuses, so a
// batch not yet copied is overwritten by the next (https://github.com/charmbracelet/ultraviolet/issues/241, its
// fix https://github.com/charmbracelet/ultraviolet/pull/242). The console host's answer to bubbletea's startup
// query is such a batch, and the first keys typed are the next: "noise" over the first five bytes of
// ESC[?2026;0$y gave a menu's filter noise26;0$ynoise, with no escape left to know the answer by. So the query
// is not sent there. This goes when an ultraviolet release that carries the fix is pinned.

// queryEnv is the environment bubbletea is given on the system goos: env, and on Windows outside Windows
// Terminal an SSH_TTY, under which bubbletea does not ask for synchronised output. Nothing else of bubbletea's
// or of what it calls reads it. The console host answers that it has none, so nothing is lost. Windows Terminal
// (WT_SESSION) is still asked, and so is a TERM that contains ghostty, wezterm, alacritty, kitty or rio, which
// bubbletea asks whatever SSH_TTY says.
func queryEnv(goos string, env []string) []string {
	out := append([]string{}, env...)
	if goos != "windows" || slices.ContainsFunc(out, func(e string) bool { return strings.HasPrefix(e, "WT_SESSION=") }) {
		return out
	}
	return append(out, "SSH_TTY=")
}

// programBase runs a program on goos under queryEnv, with startupAnswers as its filter, which also gives the
// program's EnvMsg env as it is here, without what queryEnv added. A caller's own environment passes as it is.
func programBase(goos string, env []string, now func() time.Time) tea.ProgramOption {
	added := queryEnv(goos, env)
	asks := tea.WithEnvironment(added)
	answers := withStartupAnswers(now, added, append([]string{}, env...))
	return func(p *tea.Program) {
		asks(p)
		answers(p)
	}
}
