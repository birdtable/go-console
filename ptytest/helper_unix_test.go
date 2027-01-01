//go:build !windows

package ptytest_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall" //nolint:depguard // the helper leaves a process in a session of its own (arch.ports.24)
	"time"
)

// releaseVar names the file whose coming ends a helper that "waits".
const releaseVar = "PTYTEST_RELEASE"

// oldMark is the fixed text that ended the output of the driver this package comes from.
const oldMark = "\x1b]9999;go-console-end\a"

// unixHelper is the part of helper that only Unix has.
func unixHelper(what string) int {
	switch what {
	case "size":
		cmd := exec.Command("stty", "size")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return 1
		}
	case "mark":
		fmt.Print("before" + oldMark + "after")
	case "child", "outsider":
		// "child" leaves a process in its group, and "outsider" one in a session of its own; each holds the terminal.
		cmd := exec.Command(os.Args[0])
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
		fmt.Println("ready")
		if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
			return 1
		}
	default:
		return 2
	}
	return 0
}
