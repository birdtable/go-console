package ptytest_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"syscall" //nolint:depguard // a child with no console is asked for by a flag of the system's (arch.ports.24)
	"time"

	"golang.org/x/sys/windows" //nolint:depguard // the flag's name (arch.ports.24)
)

// unixHelper has, on Windows, the programs only Windows has.
func unixHelper(what string) int {
	switch what {
	case "parent":
		in := bufio.NewReader(os.Stdin)
		if _, err := in.ReadString('\r'); err != nil {
			return 1
		}
		child := program(context.Background(), "linger")
		child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		if err := child.Start(); err != nil {
			fmt.Println(err)
			return 1
		}
		fmt.Printf("child %d started\n", child.Process.Pid)
		time.Sleep(time.Minute)
	case "linger":
		time.Sleep(time.Minute)
	default:
		return 2
	}
	return 0
}
