package uitest

import "github.com/spf13/cobra"

// CommandT is the part of *testing.T that EveryCommand uses.
type CommandT interface {
	Helper()
	Errorf(format string, args ...any)
	Logf(format string, args ...any)
}

// CommandOption configures EveryCommand.
type CommandOption func(exempt map[string]string)

// Exempt lets the command named name pass EveryCommand without --json. name is the command's path, the root's own name
// first ("tool config show"). reason says why, and go test -v prints it; an empty reason exempts nothing.
func Exempt(name, reason string) CommandOption {
	return func(exempt map[string]string) { exempt[name] = reason }
}

// EveryCommand checks nothing yet: its tests are seen red first.
func EveryCommand(CommandT, *cobra.Command, ...CommandOption) {}
