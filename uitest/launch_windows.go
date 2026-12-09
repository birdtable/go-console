package uitest

import (
	"context"
	"os/exec"
	"sync"
	"syscall"

	"github.com/aymanbagabas/go-pty"
)

// conDev closes its ConPTY once: go-pty closes the pseudo console handle at each Close, and a handle closed twice is
// whatever else holds its number by then.
type conDev struct {
	pty.ConPty
	shut *shut
}

type shut struct {
	once sync.Once
	err  error
}

func wrap(p pty.Pty) (conDev, bool) { c, ok := p.(pty.ConPty); return conDev{c, new(shut)}, ok }

func (d conDev) Close() error {
	d.shut.once.Do(func() { d.shut.err = d.ConPty.Close() })
	return d.shut.err
}

// launch starts cmd at the ConPTY by go-pty's own command, without its context: go-pty's wait on a context writes a
// field its Wait reads with no lock, which -race reports. ctxWait ends the program when ctx does.
func (d conDev) launch(ctx context.Context, cmd *exec.Cmd) (waiter, error) {
	args := cmd.Args
	if len(args) > 0 {
		args = args[1:]
	}
	c := d.Command(cmd.Path, args...)
	c.Env, c.Dir, c.SysProcAttr = cmd.Env, cmd.Dir, cmd.SysProcAttr
	if err := c.Start(); err != nil {
		return nil, err //nolint:wrapcheck // go-pty's words say it
	}
	cmd.Process = c.Process
	return &ctxWait{c, ctx.Done(), ctx.Err}, nil
}

// ctxWait waits for a program, kills it when stop closes, and then gives err's error, as xpty did.
type ctxWait struct {
	c    *pty.Cmd
	stop <-chan struct{}
	err  func() error
}

func (w *ctxWait) Wait() error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-w.stop:
			w.kill()
		case <-done:
		}
	}()
	if err := w.c.Wait(); w.err() == nil {
		return err //nolint:wrapcheck // go-pty's words say it
	}
	return w.err()
}

// kill ends the program. go-pty's process is os.FindProcess's, whose handle has no right to terminate, so the
// program is opened for it.
func (w *ctxWait) kill() {
	h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, false, uint32(w.c.Process.Pid)) //nolint:gosec // a pid is a DWORD
	if err != nil {
		return // gone already, and the job ends the rest
	}
	_ = syscall.TerminateProcess(h, 1) //nolint:errcheck // a program that is gone cannot be ended
	_ = syscall.CloseHandle(h)         //nolint:errcheck // nothing is left to do with it
}
