//go:build !linux && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !windows

package uitest

import "errors"

// awaitExit cannot watch for an exit here without reaping the process.
func awaitExit(int) error { return errors.ErrUnsupported }
