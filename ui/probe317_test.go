package ui

// A probe, never merged: the menu at a pty, its byte log printed whole, to see who answers the startup
// mode queries on a ConPTY and how the answer reaches the program.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-console/uitest"
)

func TestProbe317(t *testing.T) {
	t.Parallel()
	exe, err := ptyProgram()
	if err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(t.TempDir(), "bytes.log")
	cmd := exec.CommandContext(t.Context(), exe)
	cmd.Env = []string{"TERM=xterm-256color", "LANG=C.UTF-8", "PTYPROG=menu"}
	p, err := uitest.StartPty(t.Context(), cmd, 80, 50, false, uitest.PtyLog(logFile))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	s, ok := p.WaitFor(20*time.Second, func(s string, _ time.Duration) bool { return menuUp(s) })
	t.Logf("menu up %v:\n%s", ok, s)
	_ = p.Send("noise")
	s, ok = p.WaitFor(20*time.Second, func(s string, _ time.Duration) bool { return strings.Contains(s, "/noise") })
	t.Logf("noise shown %v:\n%s", ok, s)
	_ = p.Send("\r")
	code, werr := waitWithin(p, cmd, 20*time.Second)
	t.Logf("code %d err %v; screen:\n%s", code, werr, p.Screen())
	b, _ := os.ReadFile(logFile)
	t.Logf("log:\n%s", b)
}
