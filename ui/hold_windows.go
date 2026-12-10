package ui

import "golang.org/x/sys/windows"

// holdState is the console input mode the console was found in.
type holdState struct {
	h     windows.Handle
	found uint32
}

// takeHold clears ENABLE_ECHO_INPUT in the mode of the console on h and drops its typed-ahead input.
func takeHold(h uintptr) (holdState, error) {
	s := holdState{h: windows.Handle(h)}
	if err := windows.GetConsoleMode(s.h, &s.found); err != nil {
		return s, err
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
		return err
	}
	return windows.SetConsoleMode(s.h, mode&^windows.ENABLE_ECHO_INPUT)
}

func (s holdState) restore() { _ = windows.SetConsoleMode(s.h, s.found) }

func (s holdState) flush() { _ = windows.FlushConsoleInputBuffer(s.h) }
