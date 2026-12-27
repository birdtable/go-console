package pty_test

import (
	"errors"
	"testing"

	"github.com/birdtable/go-console/pty"
)

// What it costs when this fails: a Windows program takes a nil file for a pty.
func TestOpenOnWindowsSaysUnsupported(t *testing.T) {
	t.Parallel()
	master, slave, err := pty.Open()
	if master != nil || slave != nil || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Open = %v, %v, %v; want no file and errors.ErrUnsupported", master, slave, err)
	}
}
