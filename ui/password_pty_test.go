package ui

// A password asked as a plain line on a real terminal, on every system: the test binary ptyprog is run bare
// on a pty with PTYPROG=menu, and PTYPROG_RUN says what the picked command does. On Windows the pty is a
// ConPTY and the settle reads the console's input records.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func holdEnv(run string, more ...string) []string {
	return append([]string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=menu", "PTYPROG_RUN=" + run}, more...)
}

// A password asked as a plain line, through Session.Ask, is read with the echo off at a terminal, and the
// terminal's replies to the queries the menu sent before it, which arrive while the question opens, are not part
// of it: 7 typed is 7 read.
//
// What it costs when this fails: a form with a password Input, asked with --accessible, ends the usage
// refusal ("password asking needs a tty") where it used to read the password, or reads it with a reply
// to a terminal query in front of it.
func TestAPasswordAskedAsAPlainLineIsReadWithoutEcho(t *testing.T) {
	t.Parallel()
	got, _, code := menuAt(t, 100, holdEnv("askpw", "PTYPROG_ARGS=--accessible"),
		typed{send: "\r", shows: "Password?"}, typed{send: "hunter2\r", shows: "pw-len="})
	if code != 0 {
		t.Fatalf("code %d, screen %q", code, got)
	}
	if !strings.Contains(got, "pw-len=7") {
		t.Errorf("the password was not read:\n%s", got)
	}
	if strings.Contains(got, "hunter2") {
		t.Errorf("the password was echoed:\n%s", got)
	}
}

// A terminal's reply to a query, in the input when a password question opens, is not part of the password:
// the program says it is held and the question not yet open, the test writes the reply then, and the question
// opens a moment later with the reply in the input. 7 typed is 7 read, not the 18 of a reply before them.
//
// What it costs when this fails: a password with ESC [ ? 2027 ; 0 $ y in front of it, 18 bytes for 7 typed,
// at a ConPTY as on a pty.
func TestAReplyInTheInputWhenAPasswordOpensIsNotPartOfIt(t *testing.T) {
	t.Parallel()
	// The question opens when the test says the reply is written (the gate), not after a time: a slow runner is
	// later than any sleep. The terminal's own answers to the settle's query come after the reply on the same wire.
	gate := filepath.Join(t.TempDir(), "gate")
	open := func() {
		if err := os.WriteFile(gate, nil, 0o600); err != nil {
			t.Error(err)
		}
	}
	got, _, code := menuAt(t, 100, holdEnv("askpw-late", "PTYPROG_ARGS=--accessible", "PTYPROG_GATE="+gate),
		typed{send: "\r", shows: "inflight"}, typed{send: "\x1b[?2027;0$y", shows: "Password?", after: open}, typed{send: "hunter2\r", shows: "pw-len="})
	if code != 0 {
		t.Fatalf("code %d, screen %q", code, got)
	}
	if !strings.Contains(got, "pw-len=7") {
		t.Errorf("the password read holds more than the 7 typed:\n%s", got)
	}
}
