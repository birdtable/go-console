package ptytest

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // the one pseudoconsole library uitest stands on, and this code came from there
	"golang.org/x/sys/unix"           //nolint:depguard // a handle that takes a deadline is made where the system keeps it (arch.ports.24)
)

// maxSide is the most columns or rows the system's window size holds.
const maxSide = 1<<16 - 1

// linuxPort reads, writes and ends the output through handles of its own that do not block, so that a deadline or a
// Close ends a call that waits. The pty's own handles block: its start-up asks for their descriptors.
type linuxPort struct {
	pty     *xpty.UnixPty
	master  *os.File // a duplicate of the pty's master
	slave   *os.File // the slave opened anew, for the mark: its flags are not the program's
	closing sync.Once
}

// openPort opens the port of pty.
func openPort(p xpty.Pty) (port, error) { //nolint:iface // each system gives a port of its own
	u, ok := p.(*xpty.UnixPty)
	if !ok {
		return nil, fmt.Errorf("a terminal of type %T", p)
	}
	var fd int
	var dupErr error
	if err := u.Control(func(m uintptr) { fd, dupErr = unix.FcntlInt(m, unix.F_DUPFD_CLOEXEC, 3) }); err != nil {
		return nil, fmt.Errorf("reach the terminal: %w", err)
	}
	if dupErr != nil {
		return nil, fmt.Errorf("duplicate the terminal: %w", dupErr)
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("set the terminal not to block: %w", err)
	}
	master := os.NewFile(uintptr(fd), "ptmx")
	slave, err := os.OpenFile(u.SlaveName(), os.O_WRONLY|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		_ = master.Close()
		return nil, fmt.Errorf("open the terminal for the end mark: %w", err)
	}
	return &linuxPort{pty: u, master: master, slave: slave}, nil
}

func (p *linuxPort) Read(b []byte) (int, error) {
	return p.master.Read(b) //nolint:wrapcheck // the system's words say it
}

func (p *linuxPort) Write(b []byte) (int, error) {
	return p.master.Write(b) //nolint:wrapcheck // the system's words say it
}

func (p *linuxPort) finish(mark string) error {
	if err := p.slave.SetWriteDeadline(time.Now().Add(closeWait)); err != nil {
		return fmt.Errorf("bound the end mark: %w", err)
	}
	if _, err := p.slave.WriteString(mark); err != nil {
		return fmt.Errorf("write the end mark: %w", err)
	}
	return nil
}

func (p *linuxPort) hungUp(wait time.Duration) bool {
	_ = p.slave.Close()
	_ = p.pty.Slave().Close()
	if err := p.master.SetReadDeadline(time.Now().Add(wait)); err != nil {
		return false
	}
	buf := make([]byte, 4096)
	for {
		if _, err := p.master.Read(buf); err != nil { // EIO is how Linux says that nobody holds the terminal
			return !errors.Is(err, os.ErrDeadlineExceeded)
		}
	}
}

func (p *linuxPort) Close() error {
	var err error
	p.closing.Do(func() {
		_ = p.slave.Close()
		err = errors.Join(p.master.Close(), p.pty.Master().Close())
		_ = p.pty.Slave().Close()
	})
	return err
}
