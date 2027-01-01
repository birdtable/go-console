//go:build !windows

package ptytest

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall" //nolint:depguard // a process group is ended by its id, which no platform library linked here does (arch.ports.24)
	"time"
)

// group is the process group of a program at a terminal: the program and what it starts, unless that leaves the group.
type group struct {
	mu sync.Mutex // held over the kill, the reap and the forgetting of id
	id int        // 0 where the terminal has no group of its own to end, and once the program may have been reaped
}

// prepare sets cmd to start as the leader of a session of its own, and so of a group, with no controlling terminal.
// A command the caller set to lead a session or a group keeps that: Foreground counts as a group, which Go makes for
// it, and that fails in a session's leader. One set to join another group is left there, and Close ends the program
// alone.
func (g *group) prepare(cmd *exec.Cmd) {
	var attr syscall.SysProcAttr
	if cmd.SysProcAttr != nil {
		attr = *cmd.SysProcAttr
	}
	switch {
	case attr.Setsid:
	case attr.Setpgid && attr.Pgid != 0:
		return
	case attr.Setpgid || attr.Foreground:
		attr.Setpgid = true
	default:
		attr.Setsid = true
	}
	cmd.SysProcAttr = &attr
}

// signalable says that id is one group's own. As a signal's target, the negative of 1 is every process of the user,
// 0 is the caller's own group, and an id below 0 turns into that of one process.
func signalable(id int) bool { return id > 1 }

// adopt takes the group of the program started with pid, where it leads one. A pid of 1 or below is refused.
func (g *group) adopt(cmd *exec.Cmd, pid int) error {
	if !signalable(pid) {
		return fmt.Errorf("ptytest: a program's pid is above 1, not %d", pid)
	}
	if a := cmd.SysProcAttr; a != nil && (a.Setsid || a.Setpgid && a.Pgid == 0) {
		g.id = pid
	}
	return nil
}

// reap runs wait, which reaps the program. Once the program's pid is free the group's id may be another's, so the
// group is ended when the exit is seen and before the reap, and its id is forgotten. Where the exit cannot be
// watched, the id is forgotten first and what the program left in the group is left running.
func (g *group) reap(wait func() error) error {
	g.mu.Lock()
	id := g.id
	g.mu.Unlock()
	if !signalable(id) {
		return wait()
	}
	if err := awaitExit(id); err != nil {
		g.mu.Lock()
		g.id = 0
		g.mu.Unlock()
		return wait()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.signal()
	defer func() { g.id = 0 }()
	return wait()
}

// kill ends every process of the group, and skips where reap holds the lock. reap holds it while it ends the group
// itself, and for a moment to read the id or to forget it; a kill skipped on the read leaves the group to reap, which
// sees the exit once end has killed the program. TryLock, so that Close keeps its time limit while wait runs.
func (g *group) kill() {
	if g.mu.TryLock() {
		defer g.mu.Unlock()
		g.signal()
	}
}

// signal sends SIGKILL to the group. The caller holds mu.
func (g *group) signal() {
	if signalable(g.id) {
		_ = syscall.Kill(-g.id, syscall.SIGKILL)
	}
}

// settle does not wait for the group to empty: that would ask by its id after the reap.
func (g *group) settle(<-chan time.Time) {}

// release has nothing to close: reap forgets the id.
func (g *group) release() {}
