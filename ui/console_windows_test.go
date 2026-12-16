//go:build windows

package ui

import (
	"strings"
	"testing"
)

// A terminal's reply written at a console while a line is read from it is not text: the console host takes it
// for what it is. The line is read with the console's own line read, with no question and no settle, the reply
// is sent after the program says it is reading, and 7 are typed behind it. On a unix pty the reply is text, and
// linein_unix.go is what drops it there; this test is whether Windows needs a layer of its own.
//
// What it costs when this fails: a password read at a Windows console with a reply in front of it, 18 bytes read
// for 7 typed.
func TestAReplyWrittenAtAConsoleDuringALineReadIsNotText(t *testing.T) {
	t.Parallel()
	got, _, code := menuAt(t, 100, holdEnv("readpw"),
		typed{send: "\r", shows: "readpw-ready"}, typed{send: "\x1b[?2027;0$y"}, typed{send: "hunter2\r", shows: "pw-len="})
	if code != 0 {
		t.Fatalf("code %d, screen %q", code, got)
	}
	if !strings.Contains(got, "pw-len=7") {
		t.Errorf("the line read holds the reply as text:\n%s", got)
	}
}
