//go:build !windows

package uitest

import (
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

// adopt takes the group of the program started with pid, where it leads one.
func (g *group) adopt(cmd *exec.Cmd, pid int) error {
	if a := cmd.SysProcAttr; a != nil && (a.Setsid || a.Setpgid && a.Pgid == 0) {
		g.id = pid
	}
	return nil
}

// kill ends every process of the group.
func (g *group) kill() {
	if g.id > 0 {
		_ = syscall.Kill(-g.id, syscall.SIGKILL)
	}
}

// gone says that no process is left in the group.
func (g *group) gone() bool { return g.id == 0 || syscall.Kill(-g.id, 0) != nil }

// release forgets the group: its number may be another's from now on.
func (g *group) release() { g.id = 0 }
