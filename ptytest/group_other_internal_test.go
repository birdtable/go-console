//go:build !windows

package ptytest

import (
	"os/exec"
	"testing"
)

// It calls adopt alone, which sends no signal: were the guard broken, a call of kill or gone on such an id would
// signal every process of the user.
func TestAdoptRefusesAPidOfOneOrBelow(t *testing.T) {
	t.Parallel()
	cmd := &exec.Cmd{}      // never started
	new(group).prepare(cmd) // it leads a group, so a pid that got through would be taken as the group's id
	for _, pid := range []int{1, 0, -1} {
		var g group
		if err := g.adopt(cmd, pid); err == nil {
			t.Errorf("adopt(%d) = nil, want an error", pid)
		}
		if g.id != 0 {
			t.Errorf("adopt(%d) left the group %d, want none", pid, g.id)
		}
	}
}
