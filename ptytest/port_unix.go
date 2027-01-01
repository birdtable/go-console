//go:build !linux && !windows

package ptytest

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // the one pseudoconsole library uitest stands on, and this code came from there
)

// maxSide is the most columns or rows the system's window size holds.
const maxSide = 1<<16 - 1

// unixPort is the pty's own handles. They block, so a call that waits is left behind and not ended.
type unixPort struct {
	*xpty.UnixPty
	closing sync.Once
}

// openPort opens the port of pty.
func openPort(p xpty.Pty) (port, error) { //nolint:iface // each system gives a port of its own
	u, ok := p.(*xpty.UnixPty)
	if !ok {
		return nil, fmt.Errorf("a terminal of type %T", p)
	}
	return &unixPort{UnixPty: u}, nil
}

// finish writes the mark at the slave: the terminal keeps its output in order, and macOS drops what is unread when
// the last slave closes.
func (p *unixPort) finish(mark string) error {
	if _, err := p.Slave().WriteString(mark); err != nil {
		return fmt.Errorf("write the end mark: %w", err)
	}
	return nil
}

func (p *unixPort) hungUp(wait time.Duration) bool {
	_ = p.Slave().Close()
	var late atomic.Bool
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		buf := make([]byte, 4096)
		for !late.Load() {
			if _, err := p.Read(buf); err != nil {
				return
			}
		}
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-gone:
		return true
	case <-timer.C:
		late.Store(true)
		return false
	}
}

func (p *unixPort) Close() error {
	var err error
	p.closing.Do(func() { err = p.UnixPty.Close() })
	return err //nolint:wrapcheck // xpty's words say it
}
