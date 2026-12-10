package ui

import (
	"fmt"

	"golang.org/x/sys/windows" //nolint:depguard // the console mode is read and set where the system keeps it; no platform library holds a tty hold (arch.ports.24)
)

// holdState is the console input mode the console was found in.
type holdState struct {
	h     windows.Handle
	found uint32
}

// takeHold clears ENABLE_ECHO_INPUT in the mode of the console on h and drops its typed-ahead input.
func takeHold(h uintptr) (holdState, error) {
	s := holdState{h: windows.Handle(h)}
	if err := windows.GetConsoleMode(s.h, &s.found); err != nil {
		return s, fmt.Errorf("ui: read the console mode: %w", err)
	}
	if err := s.mute(); err != nil {
		return s, err
	}
	s.flush()
	return s, nil
}

func (s holdState) mute() error {
	var mode uint32
	if err := windows.GetConsoleMode(s.h, &mode); err != nil {
		return fmt.Errorf("ui: read the console mode: %w", err)
	}
	if err := windows.SetConsoleMode(s.h, mode&^windows.ENABLE_ECHO_INPUT); err != nil {
		return fmt.Errorf("ui: turn the console's echo off: %w", err)
	}
	return nil
}

// restore and flush are best effort: they run as a run ends, where there is nobody to tell.
func (s holdState) restore() {
	_ = windows.SetConsoleMode(s.h, s.found) //nolint:errcheck // best effort, as the run ends
}

func (s holdState) flush() {
	_ = windows.FlushConsoleInputBuffer(s.h) //nolint:errcheck // best effort
}
