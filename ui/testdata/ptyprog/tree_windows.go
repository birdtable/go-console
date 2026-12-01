package main

import (
	"os/exec"
	"syscall"
)

// apart starts the child with no console (DETACHED_PROCESS), so the close of the pseudo console does not reach it and
// only an end of this program's job does.
func apart(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008} }
