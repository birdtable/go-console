//go:build !windows

package ui

// A menu's pick, run on a real terminal: its title is on the screen once, and what is typed while the
// picked command runs is not written into its output. The test binary ptyprog is run bare on a pty with
// PTYPROG=menu, and PTYPROG_RUN says what the picked command does.

import (
	"strings"
	"testing"
)

func holdEnv(run string, more ...string) []string {
	return append([]string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=menu", "PTYPROG_RUN=" + run}, more...)
}

// An answered pick leaves its question on the screen once. The field's title is drawn where the filter
// prompt was while it is focused, and again when it blurs, above the same question in the description.
//
// What it costs when this fails: every menu a program shows leaves its title twice on the screen, and
// three picks in a row leave three.
func TestAnAnsweredPickShowsItsTitleOnce(t *testing.T) {
	t.Parallel()
	got, _, code := menuAt(t, 100, []string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=menu"}, typed{send: "\r"})
	if code != 0 {
		t.Fatalf("code %d, screen %q", code, got)
	}
	if n := strings.Count(got, "What now?"); n != 1 {
		t.Errorf("the title is on the screen %d times, want 1:\n%s", n, got)
	}
}

// Keys typed while the picked command runs, arrows after a menu among them, are not echoed into its
// output, and the terminal's mode when Main returns is the one it had before.
//
// What it costs when this fails: a person who keeps pressing the arrow keys after the menu closes reads
// ^[[A^[[B in the middle of the command's output.
func TestKeysTypedAfterThePickAreNotEchoed(t *testing.T) {
	t.Parallel()
	got, _, code := menuAt(t, 100, holdEnv("read"),
		typed{"\r", "running"}, typed{"\x1b[A\x1b[B\n", "mode-same:"})
	if code != 0 {
		t.Fatalf("code %d, screen %q", code, got)
	}
	if strings.Contains(got, "^[") {
		t.Errorf("the arrows were echoed into the run's output:\n%s", got)
	}
	if !strings.Contains(got, "read:7") {
		t.Errorf("the run did not read the 7 bytes that were typed:\n%s", got)
	}
	if !strings.Contains(got, "mode-same:true") {
		t.Errorf("the terminal's mode after Main is not the one before it:\n%s", got)
	}
}

// A question asked inside a held run shows what is typed to answer it, and the hold is taken again
// after it: what is typed next is not shown.
//
// What it costs when this fails: a form that asks inside a held run is answered blind, or the run
// that follows it echoes the keys of the person at the screen.
func TestAQuestionInAHeldRunEchoesItsAnswer(t *testing.T) {
	t.Parallel()
	got, _, code := menuAt(t, 100, holdEnv("ask", "PTYPROG_ARGS=--accessible"),
		typed{"\r", "Name?"}, typed{"abc\n", "asked"}, typed{"zzz\n", "mode-same:"})
	if code != 0 {
		t.Fatalf("code %d, screen %q", code, got)
	}
	if !strings.Contains(got, "abc") || !strings.Contains(got, "name-len=3") {
		t.Errorf("the answer to the question was not shown as it was typed:\n%s", got)
	}
	if strings.Contains(got, "zzz") || !strings.Contains(got, "after-len:4") {
		t.Errorf("what was typed after the question was shown, or not read:\n%s", got)
	}
	if !strings.Contains(got, "mode-same:true") {
		t.Errorf("the terminal's mode after Main is not the one before it:\n%s", got)
	}
}

// The terminal's answer to a query the menu sent, delivered after a question opened inside a held run, is
// not part of the answer typed to it: the answer is what was typed, and nothing the terminal said.
//
// What it costs when this fails: a form asked while a command runs takes ESC [ ? 2027 ; 0 $ y into its
// answer, a name that is 14 bytes long when three were typed.
func TestAReplyToAQueryAfterAQuestionOpensIsNotTyped(t *testing.T) {
	t.Parallel()
	got, _, code := menuAt(t, 100, holdEnv("ask", "PTYPROG_ARGS=--accessible"),
		typed{"\r", "Name?"}, typed{send: "\x1b[?2027;0$y"}, typed{"abc\n", "asked"}, typed{"\n", "mode-same:"})
	if code != 0 {
		t.Fatalf("code %d, screen %q", code, got)
	}
	if !strings.Contains(got, "name-len=3") {
		t.Errorf("the answer holds more than the 3 bytes typed:\n%s", got)
	}
}

// A password asked as a plain line, through Session.Ask, is read with the echo off at a terminal.
//
// What it costs when this fails: a form with a password Input, asked with --accessible, ends the usage
// refusal ("password asking needs a tty") where it used to read the password.
func TestAPasswordAskedAsAPlainLineIsReadWithoutEcho(t *testing.T) {
	t.Parallel()
	got, _, code := menuAt(t, 100, holdEnv("askpw", "PTYPROG_ARGS=--accessible"),
		typed{"\r", "Password?"}, typed{"hunter2\n", "pw-len="})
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
