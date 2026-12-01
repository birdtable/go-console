package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
)

// tree starts the program again to stay beside this one, says its pid, and waits for the input to end.
func tree() {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	child := exec.Command(exe)
	child.Env = append(os.Environ(), "PTYPROG=hold")
	apart(child)
	if err := child.Start(); err != nil {
		panic(err)
	}
	fmt.Printf("child %d started\n", child.Process.Pid)
	_, _ = io.Copy(io.Discard, os.Stdin)
}
