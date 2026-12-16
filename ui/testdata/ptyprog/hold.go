package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/term"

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
	case "readpw":
		// A password read from the console as a line, with no question and no settle: what a terminal's reply is
		// to a line read, which the test sends after "readpw-ready".
		_ = run.HoldTerminal(func() error {
			fmt.Println("readpw-ready")
			b, err := term.ReadPassword(os.Stdin.Fd())
			fmt.Printf("pw-len=%d err=%v\n", len(b), err)
			return nil
		})
	case "askpw", "askpw-late":
		_ = run.HoldTerminal(func() error {
			if os.Getenv("PTYPROG_RUN") == "askpw-late" {
				// "inflight" says the run is held and the question not yet open: the test writes a terminal's reply
				// now, and it is in the input when the question opens: once the test has made the gate file, which
				// it does after the reply is written, and not after a time, which a slow machine is later than.
				fmt.Println("inflight")
				gate := os.Getenv("PTYPROG_GATE")
				for end := time.Now().Add(60 * time.Second); gate != "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
					if _, err := os.Stat(gate); err == nil {
						break
					}
				}
			}
			var pw string
			f := huh.NewForm(huh.NewGroup(huh.NewInput().Title("Password?").EchoMode(huh.EchoModePassword).Value(&pw)))
			if e := run.Ask(f, "--password"); e != nil {
				fmt.Println("ask refused")
				return nil
			}
			fmt.Printf("pw-len=%d\n", len(pw))
			return nil
		})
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

// termReply is an answer the terminal gives to a query the menu made as it started (a mode report such
// as ESC [ ? 2026 ; 2 $ y). A slow machine delivers it after the hold began, ahead of what the test
// typed, and it is the terminal's, not the person's, so it is not counted.
var termReply = regexp.MustCompile(`^(\x1b\[\?[0-9;]*\$?[a-zA-Z])+`)

func readLine(says, count string) {
	fmt.Println(says)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Printf("%s:%d\n", count, len(termReply.ReplaceAllString(line, "")))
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
