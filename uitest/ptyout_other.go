//go:build !windows

package uitest

import (
	"io"

	"github.com/aymanbagabas/go-pty"
)

// ptyOutput is the pty itself: its output ends at the mark Wait writes at the slave.
func ptyOutput(p pty.Pty) (io.ReadCloser, error) { return io.NopCloser(p), nil }
