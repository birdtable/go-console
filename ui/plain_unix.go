//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix" //nolint:depguard // the terminal is read where the system keeps it, as in linein_unix.go (arch.ports.24)
)

// waitReadable waits until a read of fd will not block, and is false when ctx ended first. Where select cannot
// hold a descriptor, or there is none for the wake, it does not wait, and the read is not ended.
func waitReadable(ctx context.Context, fd uintptr) bool {
	r, w, err := os.Pipe()
	if err != nil {
		return true
	}
	defer func() { _, _ = r.Close(), w.Close() }() //nolint:errcheck // nothing to do about a failed close
	in, wake := int(fd), int(r.Fd())              
	if in >= unix.FD_SETSIZE || wake >= unix.FD_SETSIZE {
		return true
	}
	unhook := context.AfterFunc(ctx, func() { _, _ = w.Write([]byte{0}) }) //nolint:errcheck // a closed pipe: the wait is over
	defer unhook()
	for {
		var set unix.FdSet
		set.Set(in)
		set.Set(wake)
		_, err := unix.Select(max(in, wake)+1, &set, nil, nil, nil)
		if !errors.Is(err, unix.EINTR) {
			return err != nil || !set.IsSet(wake)
		}
	}
}
