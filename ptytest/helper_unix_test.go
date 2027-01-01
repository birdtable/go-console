//go:build !windows

package ptytest_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall" //nolint:depguard // the helper leaves a process in a session of its own (arch.ports.24)
	"time"

	"github.com/birdtable/go-console/ptytest"
)

// releaseVar names the file whose coming ends a helper that "waits".
const releaseVar = "PTYTEST_RELEASE"

// oldMark is the fixed text that ended the output of the driver this package comes from.
const oldMark = "\x1b]9999;go-console-end\a"

// unixHelper is the part of helper that only Unix has.
func unixHelper(what string) int {
	switch what {
	case "size":
		cmd := exec.CommandContext(context.Background(), "stty", "size")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return 1
		}
	case "mark":
		fmt.Print("before" + oldMark + "after")
	case "child", "outsider":
		// "child" leaves a process in its group, and "outsider" one in a session of its own; each holds the terminal.
		cmd := exec.CommandContext(context.Background(), os.Args[0]) //nolint:gosec // the test binary, started again
		cmd.Env = append(os.Environ(), helperVar+"=waits")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if what == "outsider" {
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		}
		if err := cmd.Start(); err != nil {
			return 1
		}
		fmt.Printf("child %d started\n", cmd.Process.Pid)
		return 3
	case "waits":
		// It ends when the test says so, by the file or by removing its folder, or after a minute where no test does.
		for range 6000 {
			release := os.Getenv(releaseVar)
			_, there := os.Stat(release)
			_, folder := os.Stat(filepath.Dir(release))
			if there == nil || folder != nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	case "stopped":
		// macOS lets any key start stopped output again, unless told not to.
		ixany := exec.CommandContext(context.Background(), "stty", "-ixany")
		ixany.Stdin = os.Stdin
		if err := ixany.Run(); err != nil {
			return 1
		}
		fmt.Println("ready")
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
			return 1
		}
	default:
		return sessionHelper(what)
	}
	return 0
}

// sessionHelper is the programs of ptytest_session_unix_test.go.
func sessionHelper(what string) int {
	switch what {
	case "session":
		path := os.Getenv(answerVar)
		if path == "" {
			fmt.Println(session())
			return 0
		}
		if err := os.WriteFile(path, []byte(session()), 0o600); err != nil {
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
