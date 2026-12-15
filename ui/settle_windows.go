package ui

import (
	"encoding/binary"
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
)

// inputRecord is INPUT_RECORD: the event's type, two bytes of padding, and the event's 16 bytes.
type inputRecord struct {
	EventType uint16
	_         [2]byte
	Event     [16]byte
}

// readConsoleInput is kernel32's ReadConsoleInputW, which x/sys does not carry.
var readConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

// settleRead reads the console on h, and drops what it reads, until done says the last of it is the answer
// looked for or bound has gone. The console host writes a terminal's answer into the input as key records, a
// character each, so the characters of the key-down records are what is read; any other record is dropped. What
// was typed and not read is flushed.
func settleRead(h uintptr, bound time.Duration, done func([]byte) bool) {
	hd := windows.Handle(h)
	defer func() { _ = windows.FlushConsoleInputBuffer(hd) }() //nolint:errcheck // best effort, the question opens next
	var got []byte
	defer func() { clear(got) }()
	recs := make([]inputRecord, recordBatch)
	for end := time.Now().Add(bound); ; {
		left := time.Until(end)
		if left <= 0 {
			return
		}
		if ev, err := windows.WaitForSingleObject(hd, uint32(left/time.Millisecond)+1); err != nil || ev != windows.WAIT_OBJECT_0 {
			return
		}
		var n uint32
		if r, _, _ := readConsoleInput.Call(uintptr(hd), uintptr(unsafe.Pointer(&recs[0])), recordBatch, uintptr(unsafe.Pointer(&n))); r == 0 { //nolint:gosec // the call's own pointers, to a record array and a count
			return
		}
		for _, r := range recs[:n] {
			if r.EventType != keyEvent || binary.LittleEndian.Uint32(r.Event[keyDownAt:]) == 0 {
				continue
			}
			if c := binary.LittleEndian.Uint16(r.Event[keyCharAt:]); c != 0 && c < 0x80 {
				got = append(got, byte(c))
			}
		}
		if done(got) {
			return
		}
	}
}
