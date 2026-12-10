package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"charm.land/huh/v2"

	"github.com/birdtable/go-console/ui"
)

// PTYPROG_RUN is what the command a menu picked does, for the tests of a held terminal. "read" says
// it is running and reads one line of its input, which the test types ahead of, and says how long it
// was. "ask" asks a question, with the answer to be typed, says how long that was, and then reads
// one line as "read" does, so a test can see that the hold is taken again after the question.
func runPicked(run *ui.Session) {
	switch os.Getenv("PTYPROG_RUN") {
	case "read":
		readLine("running", "read")
	case "ask":
		_ = run.HoldTerminal(func() error {
			var name string
			f := huh.NewForm(huh.NewGroup(huh.NewInput().Title("Name?").Value(&name)))
			if e := run.Ask(f, "--name"); e != nil {
				fmt.Println("ask refused")
				return nil
			}
			fmt.Printf("name-len=%d\n", len(name))
			readLine("asked", "after-len")
			return nil
		})
	}
}

func readLine(says, count string) {
	fmt.Println(says)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Printf("%s:%d\n", count, len(line))
}

// sttyState is the terminal's mode as stty writes it, "" where there is no stty to ask.
func sttyState() string {
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = os.Stdin
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
