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

// EveryCommand fails t once for each runnable command of the tree under root, root included, that has no --json flag
// of its own or inherited, and names it by its path. A command with no Run and no RunE is passed over, and the commands
// below it are still read. A flag a ui.Session gives is on the tree only after Session.AddFlags, so call that first.
// Hand it a tree that has not run: cobra adds its own help and completion commands at Execute, and they would be named.
func EveryCommand(t CommandT, root *cobra.Command, opts ...CommandOption) {
	t.Helper()
	exempt := map[string]string{}
	for _, opt := range opts {
		opt(exempt)
	}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		t.Helper()
		if c.Runnable() && c.Flag("json") == nil {
			if reason := exempt[c.CommandPath()]; reason != "" {
				t.Logf("%s: exempt from --json: %s", c.CommandPath(), reason)
			} else {
				t.Errorf("%s: a runnable command with no --json flag", c.CommandPath())
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}
