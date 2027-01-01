package ptytest_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-testkit"
)

// helperVar names what the test binary does when a test runs it as the program at a terminal.
const helperVar = "PTYTEST_HELPER"

// TestMain runs the binary as a test's program where helperVar asks, and the tests in an environment of their own
// where it does not.
func TestMain(m *testing.M) {
	if what := os.Getenv(helperVar); what != "" {
		os.Exit(helper(what))
	}
	code, err := testkit.Main(m, testkit.GoOffline())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}

// helper is the program a test runs, and gives its exit code. What only Unix has is in unixHelper.
func helper(what string) int {
	switch what {
	case "lines":
		w := bufio.NewWriter(os.Stdout)
		for i := range manyLines {
			fmt.Fprintf(w, "line %06d\n", i)
		}
		_ = w.Flush()
	case "ask":
		in := bufio.NewReader(os.Stdin)
		for _, q := range []string{"first?", "second?"} {
			fmt.Println(q)
			a, err := in.ReadString('\n')
			if err != nil {
				return 1
			}
			fmt.Printf("got [%s]\n", strings.TrimRight(a, "\r\n"))
		}
		return 7
	case "menu":
		fmt.Println("menu")
	case "sleep":
		fmt.Println("up")
		time.Sleep(time.Hour)
	case "flood":
		for {
			if _, err := fmt.Println(strings.Repeat("x", 100)); err != nil {
				return 1
			}
		}
	default:
		return unixHelper(what)
	}
	return 0
}

// program is the test binary as the program what.
func program(ctx context.Context, what string, env ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0]) //nolint:gosec // the test binary, started again
	// A race build sleeps a second at its exit unless told not to.
	cmd.Env = append([]string{helperVar + "=" + what, "GORACE=atexit_sleep_ms=0", "TERM=xterm-256color"}, env...)
	return cmd
}
