package uitest

import (
	"context"
	"os/exec"

	"github.com/aymanbagabas/go-pty"
)

// launchAt starts cmd at the ConPTY by go-pty's own command, which takes cmd's path, arguments, environment,
// directory and process attributes, and ends the program when ctx does.
func launchAt(p pty.Pty) launcher {
	return func(ctx context.Context, cmd *exec.Cmd) (func() error, error) {
		args := cmd.Args
		if len(args) > 0 {
			args = args[1:]
		}
		c := p.CommandContext(ctx, cmd.Path, args...)
		c.Env, c.Dir, c.SysProcAttr = cmd.Env, cmd.Dir, cmd.SysProcAttr
		if err := c.Start(); err != nil {
			return nil, err //nolint:wrapcheck // go-pty's words say it
		}
		cmd.Process = c.Process
		return c.Wait, nil
	}
}
