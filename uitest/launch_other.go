//go:build !windows

package uitest

import (
	"context"
	"os/exec"

	"github.com/aymanbagabas/go-pty"
)

type unixDev struct{ pty.UnixPty }

func wrap(p pty.Pty) (unixDev, bool) { u, ok := p.(pty.UnixPty); return unixDev{u}, ok }

// launch starts cmd on the pty's slave by exec, not by go-pty's own command: that makes the pty the program's
// controlling terminal, and when the program exits the terminal hangs up and macOS drops the output not yet read.
func (d unixDev) launch(_ context.Context, cmd *exec.Cmd, _ func()) (waiter, error) {
	s := d.Slave()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s, s, s
	return cmd, cmd.Start() //nolint:wrapcheck // exec's words say it
}
