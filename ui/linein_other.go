//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package ui

import "io"

// filterTTY is nothing: where a late answer cannot be told from a key, the input is as it was.
func filterTTY(in io.Reader, _ io.Writer) (io.Reader, func()) { return in, func() {} }
