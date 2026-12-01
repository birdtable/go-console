package ui

// The apply flow: a command that writes runs dry by default, ends its dry run on the line that applies it, and, at a
// terminal, offers to run that line.
//
// The line is the one place ui prints back what was typed, so it is narrow:
//   - it is built only for a program whose Flags name Apply, and only for a command marked Writes;
//   - it is written to a terminal only: never under --json, never to a stream that is not a terminal, and never kept in
//     the session's ending, so the run's result and record never hold it;
//   - the value of a flag marked Secret is a placeholder in it, and the offer runs from the arguments in memory;
//   - an argument cannot be marked secret: the arguments of a command that writes are always echoed, so a secret
//     belongs in a flag marked Secret.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/birdtable/go-console/shell"
)

const (
	annotationWrites = "ui.writes"
	annotationSecret = "ui.secret"
)

// Writes marks c, and every command below it, as one that writes: a program whose Flags name Apply gives each such
// command the apply flag, which turns the dry run off, and a dry run of it ends on the line that applies it
// (Session.ApplyLine). A command not marked, and a program whose Flags leave Apply empty, get no flag, no line and no
// offer. The line prints back the flags and arguments as they were typed, so a flag that holds a secret is marked with
// Secret, and an argument is never one. Experimental.
func Writes(c *cobra.Command) *cobra.Command {
	if c.Annotations == nil {
		c.Annotations = map[string]string{}
	}
	c.Annotations[annotationWrites] = "true"
	return c
}

// Secret marks the flag name of c as holding a secret: the apply line (Session.ApplyLine) writes a placeholder, the
// flag's name in angle brackets, in place of its value, and the offer to run the line still gives the command the
// value it was typed with. It answers an error for a flag c does not have, so define the flag first. Only a flag can
// be marked: the arguments of a command that writes are always echoed in the line. Experimental.
func Secret(c *cobra.Command, name string) error {
	for _, set := range []*pflag.FlagSet{c.Flags(), c.PersistentFlags()} {
		if set.Lookup(name) != nil {
			return set.SetAnnotation(name, annotationSecret, []string{"true"})
		}
	}
	return fmt.Errorf("ui: the command %q has no flag %q to mark secret", c.CommandPath(), name)
}

func secret(f *pflag.Flag) bool { return len(f.Annotations[annotationSecret]) > 0 }

func writes(c *cobra.Command) bool {
	for ; c != nil; c = c.Parent() {
		if c.Annotations[annotationWrites] == "true" {
			return true
		}
	}
	return false
}

// NoApplyOffer is the option that keeps a session from offering to run the apply line after a dry run. The closing
// line is still given. Experimental.
func NoApplyOffer() SessionOption { return func(s *Session) { s.noApplyOffer = true } }

// typedRun is the command the run reached and the arguments it was given after its flags were read.
type typedRun struct {
	cmd  *cobra.Command
	args []string
}

// addApply gives the topmost command of each marked subtree of root the apply flag, persistent so the commands below
// it read it too, bound to run. A tree that already carries it keeps it.
func addApply(root *cobra.Command, run *Session) {
	name := run.flags.Apply
	if name == "" {
		return
	}
	var walk func(c *cobra.Command, inside bool)
	walk = func(c *cobra.Command, inside bool) {
		marked := c.Annotations[annotationWrites] == "true"
		if marked && !inside {
			if pf := c.PersistentFlags(); pf.Lookup(name) == nil {
				pf.Var(boolValue{of: run, set: func(on bool) { run.SetDryRun(!on) }, get: func() bool { return !run.DryRun() }}, name, run.msgs.ApplyHelp)
				pf.Lookup(name).NoOptDefVal = "true"
			}
		}
		for _, sub := range c.Commands() {
			walk(sub, inside || marked)
		}
	}
	walk(root, false)
}

// refuseOwnApply refuses a tree in which a command that writes defines a flag of the apply flag's name itself.
func refuseOwnApply(c *cobra.Command, run *Session, inside bool) error {
	inside = inside || c.Annotations[annotationWrites] == "true"
	if inside {
		for _, set := range []*pflag.FlagSet{c.PersistentFlags(), c.Flags()} {
			if found := set.Lookup(run.flags.Apply); found != nil {
				if v, ok := found.Value.(boolValue); !ok || v.of != run {
					return refuseOwn(c.CommandPath(), run.flags.Apply)
				}
			}
		}
	}
	for _, sub := range c.Commands() {
		if err := refuseOwnApply(sub, run, inside); err != nil {
			return err
		}
	}
	return nil
}

// hasWrites is whether any command of c's tree is marked.
func hasWrites(c *cobra.Command) bool {
	return c.Annotations[annotationWrites] == "true" || slices.ContainsFunc(c.Commands(), hasWrites)
}

// applyArgv is the words that run the command again applied: the command's path, the flags that were given, in the
// order of their names, the apply flag, then the arguments, as typed, after a `--` when one starts with a dash. A flag the run did not set (a default, or a value
// the program read from the environment or a file) is not in it. The shared JSON flag and the apply flag itself are
// left out of the flags. With redact, the value of a flag marked Secret is a placeholder. It is nil when the run is
// not of a command that writes under a session that names the apply flag.
func (s *Session) applyArgv(redact bool) []string {
	t := s.typed.Load()
	if s.flags.Apply == "" || t == nil || !writes(t.cmd) {
		return nil
	}
	argv := strings.Fields(t.cmd.CommandPath())
	t.cmd.Flags().Visit(func(f *pflag.Flag) {
		if v, ok := f.Value.(boolValue); ok && v.of == s && (f.Name == s.flags.JSON || f.Name == s.flags.Apply) {
			return
		}
		argv = append(argv, flagWords(f, redact && secret(f))...)
	})
	argv = append(argv, dashed(s.flags.Apply))
	if slices.ContainsFunc(t.args, func(a string) bool { return strings.HasPrefix(a, "-") }) {
		argv = append(argv, "--")
	}
	return append(argv, t.args...)
}

// flagWords is f as typed: its name alone for a flag given with no value, its name and value, once for each of a
// repeated flag's values. With hide, every value is the flag's placeholder, in the form it was typed in.
func flagWords(f *pflag.Flag, hide bool) []string {
	name := "--" + f.Name
	holder := "<" + f.Name + ">"
	if sv, ok := f.Value.(pflag.SliceValue); ok {
		var words []string
		for _, v := range sv.GetSlice() {
			if hide {
				v = holder
			}
			words = append(words, name, v)
		}
		return words
	}
	v := f.Value.String()
	switch {
	case f.NoOptDefVal != "" && v == f.NoOptDefVal:
		return []string{name}
	case hide && f.NoOptDefVal != "":
		return []string{name + "=" + holder}
	case hide:
		return []string{name, holder}
	case f.NoOptDefVal != "":
		return []string{name + "=" + v}
	}
	return []string{name, v}
}

// lineShown is whether the apply line may be written now: to a terminal, and not in a --json run.
func (s *Session) lineShown() bool { return s.outStream().interactive && !s.json.Load() }

// ApplyLine is the line that runs this command again applied: the command's path, the flags given (in the order of
// their names) and the arguments as they were typed, and the apply flag, with `--` before an argument that starts with
// a dash, quoted by shell.Quote in the dialect of the shell the program was started from (HereDialect). The shared
// JSON flag is not in it, and the value of a flag marked Secret is a placeholder. It is empty when the session names no
// apply flag, when the command reached does not write (Writes), when the output is not a terminal or the run is
// --json, when the shell cannot be named, and when a word cannot be quoted for it: the closing line then says the step
// in words. It is meant to be shown to the person at the terminal and nowhere else. Experimental.
func (s *Session) ApplyLine() string {
	if s == nil || !s.lineShown() {
		return ""
	}
	argv := s.applyArgv(true)
	if argv == nil {
		return ""
	}
	dialect := HereDialect
	if s.dialect != nil {
		dialect = s.dialect
	}
	d, err := dialect()
	if err != nil {
		return ""
	}
	line, err := shell.Quote(d, argv)
	if err != nil {
		return ""
	}
	return line
}

// withApplyLine is e, or, for a dry run's ending of code 0 that gives no line to type, at a terminal, e with the line
// that applies the run, or the step in words when the line cannot be written.
func (s *Session) withApplyLine(e Ending) Ending {
	if e.Next() != "" || e.Code() != 0 || !s.DryRun() || !s.lineShown() || s.applyArgv(true) == nil {
		return e
	}
	if line := s.ApplyLine(); line != "" {
		return nextGiven{e, line}
	}
	return nextGiven{e, fmt.Sprintf(s.messages().ApplyInWords, dashed(s.flags.Apply))}
}

// offerApply is Main's offer, after a dry run that ended done at a terminal: to run the line applied. It answers the
// words that run the command again, with the values as they were typed, or nil when there is no offer or it was
// refused. --yes answers no question here: a dry run is never applied by a flag that was typed for another change.
func (s *Session) offerApply() []string {
	argv := s.applyArgv(false)
	e := s.Ended()
	if argv == nil || e == nil || e.Code() != 0 || !s.DryRun() || s.noApplyOffer || s.yes.Load() || !s.CanAsk() {
		return nil
	}
	if yes, _ := s.Confirm(s.messages().ApplyOffer, "", dashed(s.flags.Apply)); !yes {
		return nil
	}
	return argv[1:]
}

// applyAgain runs argv on a fresh session and a fresh tree, as the menu runs the line it picked.
func applyAgain(ctx context.Context, argv []string, newRoot func(*Session) *cobra.Command, b Brand, s settings, opts []Option) int {
	run := New(append([]SessionOption{On(processTerminal())}, s.session...)...)
	root := newRoot(run)
	root.SetArgs(argv)
	return codeOf(run, Execute(ctx, root, run, b, opts...))
}
