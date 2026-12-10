package ui

// A run the program does itself, with the terminal held: echo off and typed-ahead input dropped,
// so keys pressed while it runs, an arrow after a menu closed among them, are not written into
// its output, and the mode the terminal was found in is back when it ends.

import "sync"

// termHold is the terminal taken by HoldTerminal: the mode it was found in, kept by the system's
// adapter (hold_unix.go, hold_windows.go).
type termHold struct {
	mu    sync.Mutex
	state holdState
	taken bool // echo is off now; false while a question has the terminal
}

// HoldTerminal calls run with the terminal held. At a terminal on the session's input it turns
// input echo off and drops what was typed ahead; when run returns, a panic in it included, it drops
// what was typed ahead again and gives back the mode it found. It returns run's error unchanged.
// Off a terminal, where CanAsk is false, and on a system with no adapter, it only calls run, and
// so does a call made inside another.
//
// A question the session asks while held, Pick, Ask, Confirm and the form methods, takes the
// terminal as it does without a hold: the mode that was found is back for the question, so what is
// typed is echoed, and the hold is taken again after it. Secret is the one ask that keeps the hold:
// its input is never echoed, so it reads the held mode and puts it back. Main holds the terminal this way around the
// run of the command a menu picked, so a program that picks with Session.Pick and runs the pick
// itself calls it around that run.
func (s *Session) HoldTerminal(run func() error) error {
	if s != nil {
		return run()
	}
	in := s.inR()
	f, ok := in.(fder)
	if !s.CanAsk() || !ok || !isTerminal(in) {
		return run()
	}
	s.holdMu.Lock()
	if s.grip != nil {
		s.holdMu.Unlock()
		return run()
	}
	st, err := takeHold(f.Fd())
	if err != nil {
		s.holdMu.Unlock()
		return run()
	}
	h := &termHold{state: st, taken: true}
	s.grip = h
	s.holdMu.Unlock()
	defer func() {
		s.holdMu.Lock()
		s.grip = nil
		s.holdMu.Unlock()
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.taken {
			h.state.flush()
		}
		h.state.restore()
	}()
	return run()
}

// lendTerminal gives the terminal back for a question: the found mode is restored for as long as it
// is asked, and the returned func takes the hold again. With no hold, it does nothing.
func (s *Session) lendTerminal() (takeBack func()) {
	s.holdMu.Lock()
	h := s.grip
	s.holdMu.Unlock()
	if h == nil {
		return func() {}
	}
	h.mu.Lock()
	if h.taken {
		h.state.restore()
		h.taken = false
	}
	h.mu.Unlock()
	return func() {
		s.holdMu.Lock()
		defer s.holdMu.Unlock()
		h.mu.Lock()
		defer h.mu.Unlock()
		if s.grip == h && !h.taken { // a question that outlives the hold leaves the mode as restore put it
			h.state.flush()
			h.taken = h.state.mute() == nil // a hold that cannot be retaken leaves the terminal as found
		}
	}
}
