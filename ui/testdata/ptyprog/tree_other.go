//go:build !windows

package main

import "os/exec"

// apart changes nothing: the child stays in this program's process group and holds none of its pty, so only an end
// of the group reaches it.
func apart(*exec.Cmd) {}
