//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package ui

import "time"

// settleRead is nothing: a system with no adapter reads nothing, and the question opens as it did.
func settleRead(uintptr, func(), func([]byte) settleVerdict, func() time.Time) bool { return true }
