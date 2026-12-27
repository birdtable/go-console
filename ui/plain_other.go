//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package ui

import (
	"context"
	"io"
	"os"
	"sync/atomic"
)

// waitReadable cannot wait for a line here: the read blocks, and cannot be ended.
func waitReadable(context.Context, uintptr) (ready, endable bool) { return true, false }

// leavesPasswordRead is false: on Windows a password read that is left behind holds the console, and the terminal's
// mode cannot be put back meanwhile. It is waited for, and a line typed after the context has ended is dropped.
const leavesPasswordRead = false

// passwordPty has no pty here and needs none: it gives no stop, and no error.
func passwordPty(io.Reader, io.Writer, func() (*os.File, *os.File, error), *atomic.Bool) (fd uintptr, stop func(), end func() error, _ error) {
	return 0, nil, nil, nil
}
