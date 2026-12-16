//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package ui

import "io"

// guardGone is nothing where there is no pty layer to read a hang-up from.
func guardGone(int) func() error { return func() error { return nil } }

// terminalGone is false: nothing here tells a terminal that hung up from one that is not.
func terminalGone(any) bool { return false }

// filterTTY is nothing: where a late answer cannot be told from a key, the input is as it was.
func filterTTY(in io.Reader, _ io.Writer) (io.Reader, func() error) {
	return in, func() error { return nil }
}
