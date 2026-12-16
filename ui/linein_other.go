//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package ui

import (
	"io"
	"time"
)

// filterTTY is nothing: where a late answer cannot be told from a key, the input is as it was.
func filterTTY(in io.Reader, _ io.Writer, _ func() time.Time) (io.Reader, func() error) {
	return in, func() error { return nil }
}
