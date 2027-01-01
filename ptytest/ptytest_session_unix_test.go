//go:build !windows

package ptytest_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall" //nolint:depguard // the test asks for a session with a controlling terminal (arch.ports.24)
	"testing"
	"time"

	"github.com/birdtable/go-console/ptytest"
	"golang.org/x/sys/unix" //nolint:depguard // the session's id, which no platform library linked here gives (arch.ports.24)
)

// answerVar names the file a helper writes its answer to, where its own output is not what the test reads.
const answerVar = "PTYTEST_ANSWER"

// ownSession is what a "session" helper says when it leads its session and can open no controlling terminal.
const ownSession = "leads its session: true, opens /dev/tty: false"

// session says whether the process leads its session and can open its controlling terminal.
func session() string {
	sid, err := unix.Getsid(0)
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("leads its session: %t, opens /dev/tty: %t", sid == os.Getpid(), opensTTY())
}

// opensTTY says whether the process can open its controlling terminal.
func opensTTY() bool {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// controlling asks for a session with the terminal as its controlling one.
func controlling() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true, Setctty: true} }

// What it costs when this fails: a program under test reaches the terminal of whoever runs the tests.
func TestTheProgramRunsInASessionOfItsOwn(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	res, err := ptytest.Run(ctx, program(ctx, "session"), options())
	if err != nil || strings.TrimSpace(string(res.Output)) != ownSession {
		t.Fatalf("Run gave %q and %v, want %q", res.Output, err, ownSession)
	}
}

// CI has no terminal, so the caller here is a helper that is given one: it calls Run, and what the program it ran
// says goes to a file.
//
// What it costs when this fails: as above, for a run from somebody's terminal.
func TestTheProgramOpensNoTerminalOfItsCallers(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	answer := filepath.Join(t.TempDir(), "answer")
	cmd := program(ctx, "caller", answerVar+"="+answer)
	cmd.SysProcAttr = controlling()
	res, err := ptytest.Run(ctx, cmd, options())
	got, rerr := os.ReadFile(answer) //nolint:gosec // a file in the test's own folder
	if rerr != nil || string(got) != ownSession {
		t.Fatalf("the program said %q (%v), want %q; its caller gave exit %d, %v and %q",
			got, rerr, ownSession, res.ExitCode, err, res.Output)
	}
}

// What it costs when this fails: a caller that asks for a controlling terminal, as the README offers, loses output.
func TestACommandMayTakeTheTerminalAsItsControllingOne(t *testing.T) {
	t.Parallel()
	ctx := within(t, time.Minute)
	cmd := program(ctx, "session")
	cmd.SysProcAttr = controlling()
	res, err := ptytest.Run(ctx, cmd, options())
	const want = "leads its session: true, opens /dev/tty: true"
	if err != nil || res.ExitCode != 0 || strings.TrimSpace(string(res.Output)) != want {
		t.Fatalf("Run gave exit %d, %v and %q, want %q", res.ExitCode, err, res.Output, want)
	}
}

// sessionHelper is the programs of this file.
func sessionHelper(what string) int {
	switch what {
	case "session":
		path := os.Getenv(answerVar)
		if path == "" {
			fmt.Println(session())
			return 0
		}
		if err := os.WriteFile(path, []byte(session()), 0o600); err != nil { //nolint:gosec // the test's own file
			return 1
		}
	case "caller":
		if !opensTTY() {
			fmt.Println("the caller has no terminal")
			return 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := program(ctx, "session", answerVar+"="+os.Getenv(answerVar))
		if _, err := ptytest.Run(ctx, cmd, ptytest.Options{Cols: 80, Rows: 24, MaxOutput: 1 << 16}); err != nil {
			fmt.Println(err)
			return 1
		}
	default:
		return 2
	}
	return 0
}
