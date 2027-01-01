//go:build windows

package ptytest

import (
	"errors"
	"os"
	"syscall" //nolint:depguard // the test makes a pipe as the system does, to close its handle (arch.ports.24)
	"testing"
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
