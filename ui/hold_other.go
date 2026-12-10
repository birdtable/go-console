//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly || windows)

package ui

import "errors"

// holdState is nothing: a system with no adapter runs the held call and holds nothing.
type holdState struct{}

func takeHold(uintptr) (holdState, error) {
	return holdState{}, errors.New("ui: no terminal hold on this system")
}

func (holdState) mute() error { return nil }
func (holdState) restore()    {}
func (holdState) flush()      {}
