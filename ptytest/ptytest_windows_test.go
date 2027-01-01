package ptytest_test

import (
	"io"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/birdtable/go-console/ptytest"
	"golang.org/x/sys/windows" //nolint:depguard // the test holds the child by a handle, to see it end (arch.ports.24)
)

// The child has no console, so closing the terminal does not end it: the job does. It ends by itself after a minute,
// should nothing else end it.
//
// What it costs when this fails: what a program started outlives the run.
func TestAChildInTheJobIsEndedByClose(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	term, err := ptytest.Start(ctx, program(ctx, "parent"), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	// The program starts its child only once it has read a line, by when it is in its job.
	if _, err := term.Write([]byte("\r")); err != nil {
		t.Fatal(err)
	}
	said := regexp.MustCompile(`child (\d+) started`)
	var out []byte
	buf := make([]byte, 4096)
	for !said.Match(out) {
		n, err := term.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			t.Fatalf("no child's pid: %v in %q", err, out)
		}
	}
	pid, err := strconv.ParseUint(string(said.FindSubmatch(out)[1]), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatalf("open the child %d: %v", pid, err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	if state, err := windows.WaitForSingleObject(h, 0); state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatalf("the child %d is not running before Close: %d, %v", pid, state, err)
	}
	if err := term.Close(); err != nil {
		t.Fatal(err)
	}
	if state, err := windows.WaitForSingleObject(h, 10_000); state != windows.WAIT_OBJECT_0 {
		t.Errorf("the child %d is still running after Close: %d, %v", pid, state, err)
	}
}

// The console is closed after Wait, and the program's output has ended with it: nothing takes what is typed then.
//
// What it costs when this fails: bytes are typed into whatever has the handle's number by then.
func TestAWriteAfterWaitGivesAnError(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	term, err := ptytest.Start(ctx, program(ctx, "menu"), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	read := make(chan struct{})
	go func() {
		defer close(read)
		_, _ = io.Copy(io.Discard, term)
	}()
	if _, err := term.Wait(); err != nil {
		t.Fatal(err)
	}
	<-read
	// The console's host may go a moment after its output has ended.
	for {
		if _, err := term.Write([]byte("x")); err != nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("a Write after Wait still gives no error")
		case <-time.After(10 * time.Millisecond):
		}
	}
}
