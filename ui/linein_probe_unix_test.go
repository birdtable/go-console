//go:build darwin || linux

package ui

import (
	"io"
	"runtime"
	"testing"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
	"golang.org/x/sys/unix"           //nolint:depguard // the test asks the system what the probe is (arch.ports.24)
)

// The write of no bytes that tells a gone terminal from a live one goes to a descriptor of its own, opened by name at the
// input's own terminal, for writing only and without waiting: never to the input itself, and never to /dev/tty.
//
// What it costs when this fails: a write that waits on a terminal whose output is stopped holds the end of the question
// with it, and a probe at another terminal tells the wrong one gone.
func TestTheProbeIsADescriptorOfItsOwnAtTheInputsTerminal(t *testing.T) {
	t.Parallel()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	in, err := unix.Open(pty.SlaveName(), unix.O_RDONLY|unix.O_NOCTTY, 0) // reading only, as </dev/pts/N gives
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(in) })
	probe, closeProbe := writeProbe(in)
	defer closeProbe()
	if probe == in {
		t.Fatal("the input is its own probe where its terminal can be opened by name")
	}
	var a, b unix.Stat_t
	if unix.Fstat(in, &a) != nil || unix.Fstat(probe, &b) != nil || a.Rdev != b.Rdev {
		t.Errorf("the probe is a descriptor of another device than the input's terminal")
	}
	if fl, err := unix.FcntlInt(uintptr(probe), unix.F_GETFL, 0); err != nil || fl&unix.O_NONBLOCK == 0 || fl&unix.O_ACCMODE != unix.O_WRONLY {
		t.Errorf("the probe's flags are %#x (%v), want write only and not waiting", fl, err)
	}
	if _, err := unix.Write(probe, nil); err != nil {
		t.Errorf("the write of no bytes to a terminal that is there failed: %v", err)
	}
}

// With the terminal's output stopped (^S) and another writer waiting in it, the write of no bytes does not wait: Linux
// takes the terminal's write lock for any write.
//
// What it costs when this fails: a password typed at a terminal whose output is stopped is not returned after Enter until
// the output runs again.
func TestTheProbeDoesNotWaitOnAStoppedTerminal(t *testing.T) {
	t.Parallel()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	in, err := unix.Open(pty.SlaveName(), unix.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(in) })
	probe, closeProbe := writeProbe(in)
	defer closeProbe()
	_, _ = pty.Write([]byte("\x13")) // ^S: the output is stopped
	time.Sleep(50 * time.Millisecond)
	other := make(chan struct{})
	go func() { // another writer, waiting in the terminal for the output to run
		defer close(other)
		_, _ = unix.Write(in, make([]byte, 1<<16))
	}()
	t.Cleanup(func() { // ^Q, and the output is read, so the waiting writer ends
		_, _ = pty.Write([]byte("\x11"))
		go func() { _, _ = io.Copy(io.Discard, pty) }()
		<-other
	})
	time.Sleep(100 * time.Millisecond)
	done := make(chan struct{})
	go func() { defer close(done); _, _ = unix.Write(probe, nil) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Errorf("the write of no bytes waited on a stopped terminal (%s)", runtime.GOOS)
	}
}
