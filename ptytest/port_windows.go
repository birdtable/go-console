package ptytest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall" //nolint:depguard // the console is a handle the system gives (arch.ports.24)
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // the one pseudoconsole library uitest stands on, and this code came from there
)

// maxSide is the most columns or rows a ConPTY's size holds.
const maxSide = 1<<15 - 1

// winPort writes at the ConPTY and reads its own copy of the output pipe's read end: the pty closes its end with
// itself and loses what is unread, and the copy reads on until the pipe ends, after the last frame.
type winPort struct {
	pty     xpty.Pty
	out     io.ReadCloser
	shut    sync.Once // the ConPTY is closed once, by finish or Close
	closing sync.Once
}

func (p *winPort) shutPty() { p.shut.Do(func() { _ = p.pty.Close() }) }

// openPort opens the port of pty.
func openPort(p xpty.Pty) (port, error) { //nolint:iface // each system gives a port of its own
	c, ok := p.(*xpty.ConPty)
	if !ok {
		return nil, fmt.Errorf("a terminal of type %T", p)
	}
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, err //nolint:wrapcheck // syscall's words say it
	}
	var dup syscall.Handle
	if err = syscall.DuplicateHandle(self, syscall.Handle(c.OutPipeReadFd()), self, &dup, 0, false, syscall.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, err //nolint:wrapcheck // syscall's words say it
	}
	return &winPort{pty: p, out: &pipeEnd{h: dup}}, nil
}

func (p *winPort) Read(b []byte) (int, error) {
	return p.out.Read(b) //nolint:wrapcheck // syscall's words say it
}

func (p *winPort) Write(b []byte) (int, error) {
	return p.pty.Write(b) //nolint:wrapcheck // xpty's words say it
}

// finish closes the ConPTY: it gives no end of output while it is open, and closing it flushes its last frame.
func (p *winPort) finish(string) error {
	p.shutPty()
	return nil
}

// hungUp has nothing to ask: the ConPTY is closed and its pipe has ended.
func (p *winPort) hungUp(time.Duration) bool { return true }

// Close reads and drops what nobody has read while the ConPTY closes: before Windows 11 24H2 its close waits for its
// output to be taken. It waits closeWait at most, and one that has not closed by then is left to close by itself.
func (p *winPort) Close() error {
	p.closing.Do(func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			var drain sync.WaitGroup
			drain.Go(func() { _, _ = io.Copy(io.Discard, p.out) }) // it ends with the pipe, which the ConPTY's close ends
			p.shutPty()
			drain.Wait()
			_ = p.out.Close()
		}()
		late := time.NewTimer(closeWait)
		defer late.Stop()
		select {
		case <-done:
		case <-late.C:
		}
	})
	return nil
}

// pipeEnd is the read end of a pipe. Once closed, its handle's number may be another's, so a Read then uses none.
type pipeEnd struct {
	h    syscall.Handle
	mu   sync.RWMutex // held by a Read over its call, so that Close gives the handle back only after it
	shut bool
}

func (p *pipeEnd) Read(b []byte) (n int, err error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.shut {
		return 0, os.ErrClosed
	}
	var read uint32
	if err = syscall.ReadFile(p.h, b, &read, nil); errors.Is(err, syscall.ERROR_BROKEN_PIPE) {
		err = io.EOF
	}
	return int(read), err
}

func (p *pipeEnd) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.shut {
		return nil
	}
	p.shut = true
	return syscall.CloseHandle(p.h) //nolint:wrapcheck // an io.Closer over a handle
}
