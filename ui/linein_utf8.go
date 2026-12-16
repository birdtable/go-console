//go:build linux || darwin

package ui

import "golang.org/x/sys/unix" //nolint:depguard // the terminal's own flags (arch.ports.24)

// iutf8 is the flag that has an erase key take a whole character off.
const iutf8 = unix.IUTF8
