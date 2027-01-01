//go:build windows

package ptytest

import (
	"errors"
	"os"
	"syscall" //nolint:depguard // the test makes a pipe as the system does, to close its handle (arch.ports.24)
	"testing"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // the port under test holds one
)

// What it costs when this fails: a Read after Close reads at a handle number the system may have given to another.
func TestAReadAfterCloseUsesNoHandle(t *testing.T) {
	t.Parallel()
	var r, w syscall.Handle
	if err := syscall.CreatePipe(&r, &w, nil, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.CloseHandle(w) })
	p := &pipeEnd{h: r}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Read(make([]byte, 1)); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Read after Close gave %v, want os.ErrClosed", err)
	}
	if err := p.Close(); err != nil {
		t.Errorf("a second Close gave %v", err)
	}
}

// console is a pty whose close does what the test says, in the place of a ConPTY's.
type console struct {
	xpty.Pty
	close func()
}

func (c console) Close() error {
	c.close()
	return nil
}

// portAtPipes is a port over two pipes of the test's, with the ends the ConPTY would hold: input to read what is
// written at the port, and output to end what it reads.
func portAtPipes(t *testing.T) (p *winPort, input, output syscall.Handle) {
	t.Helper()
	var inR, inW, outR, outW syscall.Handle
	if err := syscall.CreatePipe(&inR, &inW, nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := syscall.CreatePipe(&outR, &outW, nil, 0); err != nil {
		t.Fatal(err)
	}
	return &winPort{in: &pipeEnd{h: inW}, out: &pipeEnd{h: outR}}, inR, outW
}

// blockedWrite writes more at p than the pipe holds, and comes back once the Write has started: one byte of it has
// been read, and the rest has no room.
func blockedWrite(t *testing.T, p *winPort, input syscall.Handle) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := p.Write(make([]byte, 1<<20))
		done <- err
	}()
	var read uint32
	if err := syscall.ReadFile(input, make([]byte, 1), &read, nil); err != nil {
		t.Fatal(err)
	}
	return done
}

// What it costs when this fails: bytes are typed into whatever has the handle's number by then.
func TestAWriteAfterCloseUsesNoHandle(t *testing.T) {
	t.Parallel()
	p, input, output := portAtPipes(t)
	p.pty = console{close: func() {
		_ = syscall.CloseHandle(input)
		_ = syscall.CloseHandle(output)
	}}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Write([]byte("x")); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Write after Close gave %v, want os.ErrClosed", err)
	}
}

// The console's close ends the Write, so the input's copy is given back after it and not before.
//
// What it costs when this fails: a Close with a Write that waits never closes the console.
func TestCloseEndsABlockedWriteWithTheConsole(t *testing.T) {
	t.Parallel()
	p, input, output := portAtPipes(t)
	p.pty = console{close: func() {
		_ = syscall.CloseHandle(input)
		_ = syscall.CloseHandle(output)
	}}
	done := blockedWrite(t, p, input)
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Error("the blocked Write gave no error")
		}
	case <-time.After(10 * time.Second):
		t.Error("the Write is still blocked after Close")
	}
}

// What it costs when this fails: a run hangs at Close.
func TestCloseComesBackWhileAWriteStaysBlocked(t *testing.T) {
	t.Parallel()
	p, input, output := portAtPipes(t)
	p.pty = console{close: func() { _ = syscall.CloseHandle(output) }} // and the input is left unread
	done := blockedWrite(t, p, input)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_ = p.Close()
	}()
	select {
	case <-closed:
	case <-time.After(closeWait + 10*time.Second):
		t.Error("Close has not come back")
	}
	_ = syscall.CloseHandle(input)
	<-done
}
