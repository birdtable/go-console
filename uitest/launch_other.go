//go:build !windows

package uitest

import (
	"context"
	"os/exec"

	"github.com/aymanbagabas/go-pty"
)

// launchAt starts cmd on the pty's slave by exec, not by go-pty's own command: that makes the pty the program's
// controlling terminal, and when the program exits the terminal hangs up and macOS drops the output not yet read.
func launchAt(p pty.Pty) launcher {
	return func(_ context.Context, cmd *exec.Cmd) (func() error, error) {
		s := p.(pty.UnixPty).Slave() //nolint:forcetypeassert // pty.New gives a UnixPty here
		cmd.Stdin, cmd.Stdout, cmd.Stderr = s, s, s
		return cmd.Wait, cmd.Start() //nolint:wrapcheck // exec's words say it
	}
}
