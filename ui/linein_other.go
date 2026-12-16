//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package ui

import (
	"io"
	"time"
)

// guardGone is nothing where there is no pty layer to read a hang-up from.
func guardGone(int) func() error { return func() error { return nil } }

// filterTTY is nothing: where a late answer cannot be told from a key, the input is as it was.
func filterTTY(in io.Reader, _ io.Writer, _ func() time.Time) (io.Reader, func() error) {
	return in, func() error { return nil }
}
