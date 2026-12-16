package ui

// A password asked as a plain line on a real terminal, on every system: the test binary ptyprog is run bare
// on a pty with PTYPROG=menu, and PTYPROG_RUN says what the picked command does. On Windows the pty is a
// ConPTY and the settle reads the console's input records.

import (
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
		typed{"\r", "Password?"}, typed{"hunter2\r", "pw-len="})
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
