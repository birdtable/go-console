//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package ui

import "context"

// waitReadable cannot wait for a line here: the read blocks, and is not ended.
func waitReadable(context.Context, uintptr) bool { return true }
