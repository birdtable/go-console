//go:build !windows

package ptytest

import (
	"os/exec"
	"syscall" //nolint:depguard // the test reads the attributes a command starts with (arch.ports.24)
	"testing"
)

// It prepares commands and starts none.
//
// What it costs when this fails: a caller that asked for a group or a session of its own kind gets another, or its
// start fails.
func TestPrepareAddsASessionOnlyWhereNothingWasAskedFor(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ asked, want syscall.SysProcAttr }{
		"nothing":   {want: syscall.SysProcAttr{Setsid: true}},
		"a session": {syscall.SysProcAttr{Setsid: true, Setctty: true}, syscall.SysProcAttr{Setsid: true, Setctty: true}},
		"a group":   {syscall.SysProcAttr{Setpgid: true}, syscall.SysProcAttr{Setpgid: true}},
		// On Linux only a session's leader may take a controlling terminal.
		"a terminal alone": {syscall.SysProcAttr{Setctty: true}, syscall.SysProcAttr{Setsid: true, Setctty: true}},
		"another group":    {syscall.SysProcAttr{Setpgid: true, Pgid: 7}, syscall.SysProcAttr{Setpgid: true, Pgid: 7}},
		// Foreground makes a group, which fails in a session's leader.
		"the foreground": {syscall.SysProcAttr{Foreground: true}, syscall.SysProcAttr{Foreground: true, Setpgid: true}},
	} {
		asked := c.asked
		cmd := &exec.Cmd{SysProcAttr: &asked}
		new(group).prepare(cmd)
		got := *cmd.SysProcAttr
		if got.Setsid != c.want.Setsid || got.Setpgid != c.want.Setpgid || got.Setctty != c.want.Setctty ||
			got.Foreground != c.want.Foreground || got.Pgid != c.want.Pgid {
			t.Errorf("%s: prepare gave %+v, want %+v", name, got, c.want)
		}
	}
}
