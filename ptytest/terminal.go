package ptytest

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // the one pseudoconsole library uitest stands on, and this code came from there
)

// closeWait is the most an end waits: for the program and its group to be gone once they are ended, for the
// terminal to take the end mark, and for those who hold the terminal to let go of it.
const closeWait = 5 * time.Second

// A port is the caller's side of a terminal.
type port interface {
	io.ReadWriteCloser
	// finish makes the output come to its end, once the program has exited: at mark, or at the end of the stream.
	finish(mark string) error
	// hungUp lets go of the program's side and says that nobody else holds it, waiting wait for that at most. It is
	// called once the output has been read to its end, and reads and drops what others still write.
	hungUp(wait time.Duration) bool
}

// A Terminal is a program running at a terminal.
type Terminal struct {
	ctx  context.Context
	cmd  *exec.Cmd
	port port
	stop func() bool // takes back the ending of the program at the end of ctx

	reading sync.Mutex // one Read at a time
	mark    string     // ends the output, and is random, so that no program can print it
	buf     []byte
	ready   []byte // read and not yet given
	held    []byte // the end of what was read, which may be the start of the mark
	readErr error  // given once ready is empty

	ending    sync.Mutex    // held over the group's kill and its release, which the end of ctx may cross
	group     group         // the program and what it starts, which Close ends together
	reaping   sync.Once     // the program is waited for once, by Wait or Close, whichever comes first
	exited    chan struct{} // closed when that wait is over
	exitErr   error         // what it gave, read after exited is closed
	finishing sync.Once
	closing   sync.Once
	closeErr  error
}

// newMark is a fresh end mark: an OSC sequence no terminal knows, with 16 random bytes.
func newMark() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // it never fails
	return fmt.Sprintf("\x1b]9999;ptytest-%x\a", b)
}

// Start starts cmd at a terminal cols wide and rows high. On Unix the program starts in a session of its own, and on
// Windows in a job object, so what it starts ends with it, and the end of ctx ends it. The caller reads the output
// with Read while the program runs, and ends with Close. Start changes cmd: its SysProcAttr, its nil streams, and a
// zero WaitDelay.
//
// On Unix the session has no controlling terminal: /dev/tty doesn't open, and a typed Ctrl-C signals nobody. A cmd
// whose SysProcAttr asks for Setsid and Setctty takes the terminal as its controlling one. One that asks for Setpgid
// stays in the caller's session, in a group of its own. On Windows the program's console is the terminal.
//
// An error is ErrStart, and then nothing is left running.
func Start(ctx context.Context, cmd *exec.Cmd, cols, rows int) (*Terminal, error) {
	if cols < 1 || cols > maxSide || rows < 1 || rows > maxSide {
		return nil, fmt.Errorf("%w: a terminal's columns and rows are from 1 to %d, not %d and %d", ErrStart, maxSide, cols, rows)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStart, err)
	}
	pty, err := xpty.NewPty(cols, rows)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStart, err)
	}
	p, err := openPort(pty)
	if err != nil {
		_ = pty.Close()
		return nil, fmt.Errorf("%w: %w", ErrStart, err)
	}
	t := &Terminal{ctx: ctx, cmd: cmd, port: p, mark: newMark(), buf: make([]byte, 4096), exited: make(chan struct{})}
	if cmd.WaitDelay == 0 { // a stream of cmd that is no file is copied, and a process that holds it would hold Wait
		cmd.WaitDelay = closeWait
	}
	t.group.prepare(cmd)
	if err = pty.Start(cmd); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("%w: %w", ErrStart, err)
	}
	if cmd.Process != nil {
		if err = t.group.adopt(cmd, cmd.Process.Pid); err != nil {
			t.end()
			_ = p.Close()
			return nil, fmt.Errorf("%w: %w", ErrStart, err)
		}
	}
	t.stop = context.AfterFunc(ctx, t.kill)
	return t, nil
}

// Read gives what the program and what it starts write at the terminal. It ends with io.EOF once Wait has seen the
// program's exit and all that was written before it has been read.
func (t *Terminal) Read(b []byte) (int, error) {
	t.reading.Lock()
	defer t.reading.Unlock()
	for len(t.ready) == 0 {
		if t.readErr != nil {
			return 0, t.readErr
		}
		t.fill()
	}
	n := copy(b, t.ready)
	t.ready = t.ready[n:]
	return n, nil
}

// fill reads once, and moves what cannot be part of the mark into ready. The caller holds reading.
func (t *Terminal) fill() {
	n, err := t.port.Read(t.buf)
	all := append(t.held, t.buf[:n]...)
	if at := bytes.Index(all, []byte(t.mark)); at >= 0 {
		t.ready, t.held, t.readErr = all[:at], nil, io.EOF
		return
	}
	keep := 0
	if err == nil {
		for keep = min(len(all), len(t.mark)-1); keep > 0 && string(all[len(all)-keep:]) != t.mark[:keep]; {
			keep--
		}
	}
	t.ready, t.held = all[:len(all)-keep], bytes.Clone(all[len(all)-keep:])
	t.readErr = err
}

// Write types b at the program. It waits while the terminal takes no more.
func (t *Terminal) Write(b []byte) (int, error) {
	return t.port.Write(b) //nolint:wrapcheck // the system's words say it
}

// Wait waits for the program to exit and gives its exit code, or -1 where its context or a signal ended it. On a
// system but Windows it first ends what the program left in its process group, and then reaps the program; where the
// system gives no way to see the exit first, that is left running. Read comes to its end after it.
//
// An exit code other than 0 is no error.
func (t *Terminal) Wait() (int, error) {
	<-t.reap()
	t.finish()
	return t.exit()
}

// exit is the exit code, read after exited is closed.
func (t *Terminal) exit() (int, error) {
	if ee, ok := errors.AsType[*exec.ExitError](t.exitErr); ok {
		return ee.ExitCode(), nil
	}
	if t.exitErr != nil {
		return -1, fmt.Errorf("wait for the program: %w", t.exitErr)
	}
	return 0, nil
}

// finish makes the output come to its end, on its first call. It does not wait: a full or stopped terminal takes the
// mark late or never, and then the port is closed, which ends a Read with an error.
func (t *Terminal) finish() {
	t.finishing.Do(func() {
		go func() {
			if err := t.port.finish(t.mark); err != nil {
				_ = t.port.Close()
			}
		}()
	})
}

// reap starts the one wait for the program's exit, on its first call, and returns a channel closed when it is over.
func (t *Terminal) reap() <-chan struct{} {
	t.reaping.Do(func() {
		go func() {
			t.exitErr = t.group.reap(func() error { return xpty.WaitProcess(t.ctx, t.cmd) })
			close(t.exited)
		}()
	})
	return t.exited
}

// kill ends every process of the group, and the program where it has none.
func (t *Terminal) kill() {
	if t.cmd.Process == nil {
		return
	}
	t.ending.Lock()
	defer t.ending.Unlock()
	t.group.kill()
	_ = t.cmd.Process.Kill() // one already waited for is left alone
}

// end kills the program and every process of its group, and waits for them to be gone, for closeWait at most. It says
// whether the program was reaped.
func (t *Terminal) end() bool {
	if t.cmd.Process == nil {
		return true
	}
	defer func() {
		t.ending.Lock()
		defer t.ending.Unlock()
		t.group.release()
	}()
	t.kill()
	late := time.NewTimer(closeWait)
	defer late.Stop()
	select {
	case <-t.reap():
	case <-late.C:
		return false
	}
	t.group.settle(late.C)
	return true
}

// Close ends the program and every process of its group, if any is still running, waits for the program to be gone,
// for 5 s at most, and closes the terminal. On Windows it waits for the group too, and for the console to close, for
// 5 s more at most. A second call does nothing and gives what the first gave. On a system but Windows, the group is
// signalled only before the program is reaped, so after Wait there is nothing left to signal, and a process the
// program started in a session or a group of its own is not of its group and is left running.
func (t *Terminal) Close() error {
	t.closing.Do(func() {
		if t.stop != nil {
			t.stop()
		}
		if !t.end() {
			t.closeErr = fmt.Errorf("ptytest: the program did not end within %v of its kill", closeWait)
		}
		_ = t.port.Close()
	})
	return t.closeErr
}
