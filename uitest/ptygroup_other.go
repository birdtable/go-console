//go:build !windows

package uitest

import (
	"fmt"
	"os/exec"
	"syscall"
)

// group is the process group of a program at a pty: the program and what it starts, unless that leaves the group.
type group struct{ id int } // id is 0 where the pty has no group of its own to end

// prepare sets cmd to start as the leader of a group of its own. A command already set to lead a session leads its
// group too. One the caller set to join another group is left there, and Close ends the program alone.
func (g *group) prepare(cmd *exec.Cmd) {
	var attr syscall.SysProcAttr
	if cmd.SysProcAttr != nil {
		attr = *cmd.SysProcAttr
	}
	if !attr.Setsid {
		if attr.Setpgid && attr.Pgid != 0 {
			return
		}
		attr.Setpgid = true
	}
	cmd.SysProcAttr = &attr
}

// signalable says that id is one group's own. As a signal's target, the negative of 1 is every process of the user,
// 0 is the caller's own group, and an id below 0 turns into that of one process.
func signalable(id int) bool { return id > 1 }

// adopt takes the group of the program started with pid, where it leads one. A pid of 1 or below is refused.
func (g *group) adopt(cmd *exec.Cmd, pid int) error {
	if !signalable(pid) {
		return fmt.Errorf("uitest: a program's pid is above 1, not %d", pid)
	}
	if a := cmd.SysProcAttr; a != nil && (a.Setsid || a.Setpgid && a.Pgid == 0) {
		g.id = pid
	}
	return nil
}

// kill ends every process of the group.
func (g *group) kill() {
	if signalable(g.id) {
		_ = syscall.Kill(-g.id, syscall.SIGKILL)
	}
}

// gone says that no process is left in the group.
func (g *group) gone() bool { return !signalable(g.id) || syscall.Kill(-g.id, 0) != nil }

// release forgets the group: its number may be another's from now on.
func (g *group) release() { g.id = 0 }
