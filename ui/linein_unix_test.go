//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/charmbracelet/x/xpty" //nolint:depguard // the test is the terminal, a pty as uitest holds one (arch.ports.24)
)

// lateRead asks a Secret at a terminal that never answers the settle's query, and writes writes (a pause between
// each) once the question is open, which is after the settle ended at its bound: what a terminal that answers late,
// or a person, sends then. It is what the question read.
func lateRead(t *testing.T, writes ...string) string {
	t.Helper()
	pty, err := xpty.NewUnixPty(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pty.Close() })
	slave := pty.Slave()
	s := New(Out(slave), Err(slave))
	s.in = slave
	go func() {
		var seen []byte
		buf := make([]byte, 64)
		for !bytes.Contains(seen, []byte("code: ")) { // the prompt is written when the question is open
			n, err := pty.Read(buf)
			if err != nil {
				return
			}
			seen = append(seen, buf[:n]...)
		}
		for _, w := range writes {
			_, _ = pty.Write([]byte(w))
			time.Sleep(50 * time.Millisecond)
		}
	}()
	got, err := s.Secret("code: ", 64)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A terminal's reply that comes after the settle ended with no answer, however it sits among what was typed and
// however the reads split it, is not part of the line, and every other byte of it is kept, a lone ESC too.
//
// What it costs when this fails: a password or a code read with a reply to a terminal query in it, 18 or 31 bytes
// for 7 typed, on a runner or a link that is slow to answer.
func TestAReplyAfterTheSettleEndedIsNotPartOfTheLine(t *testing.T) {
	t.Parallel()
	const don, da1 = "\x1b[?4242;0$y", "\x1b[?62;1;6;22c"
	for name, c := range map[string]struct {
		writes []string
		want   string
	}{
		"before the typed bytes":  {[]string{don + da1, "hunter2\n"}, "hunter2"},
		"between the typed bytes": {[]string{"hun", don, "ter", da1, "2\n"}, "hunter2"},
		"after the typed bytes":   {[]string{"hunter2", don + da1, "\n"}, "hunter2"},
		"split across reads":      {[]string{"hunter2" + don[:5], don[5:] + da1[:4], da1[4:] + "\n"}, "hunter2"},
		"a lone ESC and a CSI":    {[]string{"a\x1bb\x1b[1;2Hc\n"}, "a\x1bb\x1b[1;2Hc"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := lateRead(t, c.writes...); got != c.want {
				t.Errorf("the line read is %q, want %q", got, c.want)
			}
		})
	}
}
