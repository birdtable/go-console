package uitest_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/go-console/uitest"
)

// said records what EveryCommand told its test.
type said struct{ errors, logs []string }

func (s *said) Helper() {}

func (s *said) Errorf(format string, args ...any) {
	s.errors = append(s.errors, fmt.Sprintf(format, args...))
}

func (s *said) Logf(format string, args ...any) {
	s.logs = append(s.logs, fmt.Sprintf(format, args...))
}

func runnable(use string) *cobra.Command {
	return &cobra.Command{Use: use, Run: func(*cobra.Command, []string) {}}
}

// A runnable command with no --json, its own or inherited, is one failure that names it by its path.
//
// What it costs when this fails: a command ships with no output a script can read, and the program's test is green.
func TestEveryCommandNamesARunnableCommandWithoutJSON(t *testing.T) {
	t.Parallel()
	root := &cobra.Command{Use: "tool"}
	own := runnable("own")
	own.Flags().Bool("json", false, "")
	group := &cobra.Command{Use: "group"}
	group.PersistentFlags().Bool("json", false, "")
	group.AddCommand(runnable("inherits"))
	root.AddCommand(own, group, runnable("lacks"))
	got := &said{}
	uitest.EveryCommand(got, root)
	if want := []string{"tool lacks: a runnable command with no --json flag"}; !slices.Equal(got.errors, want) {
		t.Errorf("failures = %q, want %q", got.errors, want)
	}
}

// An exempted command passes and its reason is logged, which go test -v prints. An exemption with no reason exempts
// nothing.
//
// What it costs when this fails: a command is let off with nobody able to read why.
func TestEveryCommandPassesAnExemptedCommandAndLogsItsReason(t *testing.T) {
	t.Parallel()
	root := &cobra.Command{Use: "tool"}
	root.AddCommand(runnable("shell"), runnable("bare"))
	got := &said{}
	uitest.EveryCommand(got, root, uitest.Exempt("tool shell", "it hands the terminal over"), uitest.Exempt("tool bare", ""))
	if want := []string{"tool bare: a runnable command with no --json flag"}; !slices.Equal(got.errors, want) {
		t.Errorf("failures = %q, want %q", got.errors, want)
	}
	if want := []string{"tool shell: exempt from --json: it hands the terminal over"}; !slices.Equal(got.logs, want) {
		t.Errorf("logs = %q, want %q", got.logs, want)
	}
}

// A command with no Run or RunE is passed over, and the commands below it are still read.
//
// What it costs when this fails: every group needs a flag it never reads, or what is under a group is never checked.
func TestEveryCommandSkipsAGroupWithNoRun(t *testing.T) {
	t.Parallel()
	root := &cobra.Command{Use: "tool"}
	group := &cobra.Command{Use: "group"}
	group.AddCommand(&cobra.Command{Use: "leaf", RunE: func(*cobra.Command, []string) error { return nil }})
	root.AddCommand(group)
	got := &said{}
	uitest.EveryCommand(got, root)
	if want := []string{"tool group leaf: a runnable command with no --json flag"}; !slices.Equal(got.errors, want) {
		t.Errorf("failures = %q, want %q", got.errors, want)
	}
}
