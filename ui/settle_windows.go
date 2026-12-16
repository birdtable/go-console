package ui

import (
	"encoding/binary"
	"errors"
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows" //nolint:depguard // the console is read where the system keeps it; no platform library holds a console read with a bound (arch.ports.24)
)

// keyEvent and the record's layout: EventType, two bytes of padding, then the 16 bytes of the event, which for
// a key is KeyDown (4 bytes), RepeatCount, VirtualKeyCode, VirtualScanCode (2 each) and the character (2).
const (
	keyEvent    = 0x0001
	keyDownAt   = 0
	keyCharAt   = 10
	recordBatch = 64
	settleWait  = uint32(settleBound / time.Millisecond)
	tickWait    = uint32(settleTick / time.Millisecond)
)

// inputRecord is INPUT_RECORD: the event's type, two bytes of padding, and the event's 16 bytes.
type inputRecord struct {
	EventType uint16
	_         [2]byte
	Event     [16]byte
}

// settleRead reads the console on h, and drops what it reads, until done says the last of it is the answer
// looked for or settleBound has gone with nothing to read. The console host writes a terminal's answer into the
// input as key records, a character each, so the characters of the key-down records are what is read; any other
// record is dropped. What was typed and not read is flushed. After a DA1 answer that may be someone else's the
// wait is a tick, and the settle ends settleGraceTurns ticks after it, keys or not.
func settleRead(h uintptr, ask func(), done func([]byte) settleVerdict, now func() time.Time) bool {
	hd := windows.Handle(h)
	defer func() { _ = windows.FlushConsoleInputBuffer(hd) }() //nolint:errcheck // best effort, the question opens next
	var got []byte
	defer func() { clear(got) }()
	read := windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW") // x/sys does not carry it
	recs := make([]inputRecord, recordBatch)
	_ = windows.FlushConsoleInputBuffer(hd) //nolint:errcheck // best effort: what is in the input before the query is written cannot be its answer
	ask()
	var g settleGrace
	wait := settleWait
	end := now().Add(settleBound)
	for {
		left := end.Sub(now()).Milliseconds()
		if left <= 0 || left > math.MaxUint32 {
			return false // settleBound has gone from the query, keys coming or not (or the clock went back by more than a wait can hold)
		}
		ev, err := windows.WaitForSingleObject(hd, min(wait, uint32(left)))
		if err != nil || (ev != windows.WAIT_OBJECT_0 && ev != uint32(windows.WAIT_TIMEOUT)) {
			return false
		}
		quiet := ev != windows.WAIT_OBJECT_0
		if !quiet {
			var ok bool
			if got, ok = readKeys(read, hd, recs, got); !ok {
				return false
			}
		} else if !g.soon {
			return false // nothing came in settleBound
		}
		if g.turn(done(got), got, now()) {
			return true
		}
		if g.soon {
			wait = tickWait
		}
	}
}

// readKeys appends the characters of the key-down records in the console's input to got. It is false when the read fails.
func readKeys(read *windows.LazyProc, hd windows.Handle, recs []inputRecord, got []byte) ([]byte, bool) {
	var n uint32
	r, _, callErr := read.Call(uintptr(hd), uintptr(unsafe.Pointer(&recs[0])), recordBatch, uintptr(unsafe.Pointer(&n))) //nolint:gosec // the call's own pointers, to a record array and a count
	if r == 0 || (callErr != nil && !errors.Is(callErr, windows.ERROR_SUCCESS)) {
		return got, false
	}
	for _, rec := range recs[:n] {
		if rec.EventType != keyEvent || binary.LittleEndian.Uint32(rec.Event[keyDownAt:]) == 0 {
			continue
		}
		if c := binary.LittleEndian.Uint16(rec.Event[keyCharAt:]); c != 0 && c < 0x80 {
			got = append(got, byte(c))
		}
	}
	return got, true
}
