//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package pty_test

import (
	"testing"

	"github.com/charmbracelet/x/term"

	"github.com/birdtable/go-console/pty"
)

// What it costs when this fails: no program on these systems can ask a password.
func TestOpenGivesTheTwoEndsOfAPty(t *testing.T) {
	t.Parallel()
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		_ = slave.Close()
		_ = master.Close()
	})
	if !term.IsTerminal(slave.Fd()) {
		t.Errorf("the slave %s is no terminal", slave.Name())
	}
	if w, h, err := term.GetSize(slave.Fd()); err != nil || w != 80 || h != 24 {
		t.Errorf("the pty is %d by %d (%v), want 80 by 24", w, h, err)
	}
}
