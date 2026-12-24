package main

import "syscall"

// A person's shell starts a program with Ctrl+C on. A shell that runs its tests as a background job, as Git's bash
// does under job control, starts them with Ctrl+C ignored, which every process they start inherits: then Ctrl+C
// at the pseudoconsole raises no signal. This turns it on again and adds no listener.
func init() {
	_, _, _ = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler").Call(0, 0)
}
