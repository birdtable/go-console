package ui

// The apply flow: a command marked Writes runs dry by default, its dry run ends on the line that applies it, and a
// program that marks nothing sees no change.
//
// What it costs when this fails: a program on go-console writes the flow again, or a flag, a line or an offer
// appears in a program that never asked for one.

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/go-console/shell"
)

func applyMessages() Messages {
	m := houseMessages()
	m.ApplyHelp, m.ApplyOffer, m.ApplyInWords = "apply it", "apply it now", "run it again with %s"
	return m
}

func withDialect(d shell.Dialect, err error) SessionOption {
	return func(s *Session) { s.dialect = func() (shell.Dialect, error) { return d, err } }
}

// applyRun runs a tree with fix (marked Writes) and show (not) on args, and returns what it drew, the session and
// the line fix saw as ApplyLine.
func applyRun(t *testing.T, flags Flags, msgs Messages, args ...string) (out string, run *Session, line string) {
	t.Helper()
	return applyRunOn(t, Terminal{Interactive: true}, flags, msgs, args...)
}

func applyRunOn(t *testing.T, term Terminal, flags Flags, msgs Messages, args ...string) (out string, run *Session, line string) {
	t.Helper()
	var buf bytes.Buffer
	run = New(houseEndings(), FlagNames(flags), WithMessages(msgs), withDialect(shell.POSIX, nil), On(term), Out(&buf), Err(&buf))
	root := &cobra.Command{Use: "prog", SilenceUsage: true, SilenceErrors: true}
	fix := Writes(&cobra.Command{Use: "fix [files]", Short: "fix things", RunE: func(*cobra.Command, []string) error {
		line = run.ApplyLine()
		run.Change("file x")
		return run.End(houseEnds().Done("fixed one thing"))
	}})
	fix.Flags().String("name", "", "a name")
	fix.Flags().Bool("loud", false, "loud")
	fix.Flags().StringSlice("tag", nil, "tags")
	fix.Flags().String("token", "", "a token")
	fix.Flags().String("from-env", os.Getenv("APPLY_TEST_FROM_ENV"), "read from the environment")
	fix.Flags().String("pass", "", "an optional-value secret")
	fix.Flags().Lookup("pass").NoOptDefVal = "ask"
	fix.Flags().StringSlice("key", nil, "secret keys")
	for _, name := range []string{"token", "pass", "key"} {
		if err := Secret(fix, name); err != nil {
			t.Fatal(err)
		}
	}
	show := &cobra.Command{Use: "show", Short: "show things", RunE: func(*cobra.Command, []string) error {
		return run.End(houseEnds().Done("showed"))
	}}
	root.AddCommand(fix, show)
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs(args)
	_ = Execute(context.Background(), root, run, Brand{Name: "prog"})
	return buf.String(), run, line
}

func applyFlags() Flags {
	f := houseFlags()
	f.Apply = "apply"
	return f
}

func TestADryRunOfACommandThatWritesEndsOnTheLineThatAppliesIt(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	out, run, line := applyRun(t, applyFlags(), applyMessages(), "fix", "--name", "a b", "--loud", "--tag", "x", "--tag", "y", "--", "one", "-two")
	_ = out
	want := `prog fix --loud --name 'a b' --tag x --tag y --apply -- one -two`
	if line != want {
		t.Fatalf("ApplyLine = %q, want %q", line, want)
	}
	if !run.DryRun() {
		t.Fatal("the run was not dry")
	}
	out, _, _ = applyRun(t, applyFlags(), applyMessages(), "fix", "--name", "a b")
	if !strings.Contains(out, "prog fix --name 'a b' --apply") {
		t.Fatalf("the closing line is not the apply line:\n%s", out)
	}
	if strings.Contains(out, "--json") {
		t.Fatalf("the line names --json:\n%s", out)
	}
}

func TestTheApplyFlagTurnsTheDryRunOff(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	out, run, _ := applyRun(t, applyFlags(), applyMessages(), "fix", "--apply")
	if run.DryRun() {
		t.Fatalf("--apply left the run dry:\n%s", out)
	}
	if strings.Contains(out, "--apply") {
		t.Fatalf("an applied run closes on an apply line:\n%s", out)
	}
}

func TestOnlyACommandThatWritesHasTheApplyFlag(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	out, _, _ := applyRun(t, applyFlags(), applyMessages(), "fix", "--help")
	if !strings.Contains(out, "--apply") || !strings.Contains(out, "Apply it") {
		t.Fatalf("fix has no apply flag in its help:\n%s", out)
	}
	out, _, _ = applyRun(t, applyFlags(), applyMessages(), "show", "--help")
	if strings.Contains(out, "apply") {
		t.Fatalf("show, which does not write, has an apply flag:\n%s", out)
	}
	out, run, _ := applyRun(t, applyFlags(), applyMessages(), "show", "--apply")
	if run.ExitCode() == 0 {
		t.Fatalf("show took --apply:\n%s", out)
	}
}

func TestAProgramThatNamesNoApplyFlagSeesNoChange(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	out, run, line := applyRun(t, houseFlags(), houseMessages(), "fix")
	if line != "" || strings.Contains(out, "--apply") || run.ExitCode() != 0 {
		t.Fatalf("a program with no apply flag got a line %q or a word of it (code %d):\n%s", line, run.ExitCode(), out)
	}
	out, _, _ = applyRun(t, houseFlags(), houseMessages(), "fix", "--help")
	if strings.Contains(out, "apply") {
		t.Fatalf("the help names apply:\n%s", out)
	}
}

func TestTheApplyWordsAreAskedOnlyOfAProgramThatNamesTheFlag(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	if err := New(houseEndings(), FlagNames(houseFlags()), WithMessages(houseMessages())).checkMessages(); err != nil {
		t.Fatalf("a Messages with no apply words was refused with no apply flag: %v", err)
	}
	err := New(houseEndings(), FlagNames(applyFlags()), WithMessages(houseMessages())).checkMessages()
	if err == nil || !strings.Contains(err.Error(), "ApplyHelp") {
		t.Fatalf("a Messages with no apply words and an apply flag gave %v, want a refusal naming ApplyHelp", err)
	}
}

func TestAnArgumentTheShellCannotQuoteGivesTheStepInWords(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	out, _, line := applyRun(t, applyFlags(), applyMessages(), "fix", "a\nb")
	if line != "" {
		t.Fatalf("ApplyLine = %q for an argument holding a newline, want empty", line)
	}
	if !strings.Contains(out, "run it again with --apply") {
		t.Fatalf("the closing line does not say the step in words:\n%s", out)
	}
}

func TestNoShellGivesTheStepInWords(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	var buf bytes.Buffer
	run := New(houseEndings(), FlagNames(applyFlags()), WithMessages(applyMessages()), withDialect(0, ErrNoDialect), On(Terminal{Interactive: true}), Out(&buf), Err(&buf))
	root := Writes(&cobra.Command{Use: "prog", SilenceUsage: true, SilenceErrors: true, RunE: func(*cobra.Command, []string) error {
		return run.End(houseEnds().Done("done"))
	}})
	root.SetArgs(nil)
	_ = Execute(context.Background(), root, run, Brand{Name: "prog"})
	if run.ApplyLine() != "" || !strings.Contains(buf.String(), "run it again with --apply") {
		t.Fatalf("with no shell named: line %q, output:\n%s", run.ApplyLine(), buf.String())
	}
}

func TestACommandThatDefinesTheApplyNameItselfIsRefused(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	run := New(houseEndings(), FlagNames(applyFlags()), WithMessages(applyMessages()), On(Terminal{}))
	root := &cobra.Command{Use: "prog"}
	fix := Writes(&cobra.Command{Use: "fix", Run: func(*cobra.Command, []string) {}})
	fix.Flags().Bool("apply", false, "mine")
	root.AddCommand(fix)
	root.SetArgs([]string{"fix"})
	if err := Execute(context.Background(), root, run, Brand{Name: "prog"}); err == nil {
		t.Fatal("a command that writes and defines --apply was not refused")
	}
	// A command that does not write keeps its own flag of that name.
	run = New(houseEndings(), FlagNames(applyFlags()), WithMessages(applyMessages()), On(Terminal{}))
	root = &cobra.Command{Use: "prog"}
	other := &cobra.Command{Use: "other", Run: func(*cobra.Command, []string) {}}
	other.Flags().Bool("apply", false, "mine")
	root.AddCommand(other, Writes(&cobra.Command{Use: "fix", Run: func(*cobra.Command, []string) {}}))
	root.SetArgs([]string{"other"})
	if err := Execute(context.Background(), root, run, Brand{Name: "prog"}); err != nil {
		t.Fatalf("a command that does not write lost its own --apply: %v", err)
	}
}

func TestTheOfferIsMadeOnlyWhereItCanBeAnswered(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	// No terminal: no offer, and Confirm is never reached.
	_, run, _ := applyRunOn(t, Terminal{}, applyFlags(), applyMessages(), "fix")
	if argv := run.offerApply(); argv != nil {
		t.Fatalf("an offer off a terminal: %v", argv)
	}
}

func TestTheApplyLineIsNeverBuiltForACommandThatDoesNotWrite(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	out, run, _ := applyRun(t, applyFlags(), applyMessages(), "show")
	if got := run.ApplyLine(); got != "" || strings.Contains(out, "--apply") {
		t.Fatalf("show, which does not write, has the apply line %q:\n%s", got, out)
	}
	if run.applyArgv(false) != nil || run.applyArgv(true) != nil {
		t.Fatal("the words of an apply line were built for a command that does not write")
	}
	// Nor for a command that writes, in a program that names no apply flag.
	_, run, _ = applyRun(t, houseFlags(), houseMessages(), "fix")
	if run.applyArgv(true) != nil {
		t.Fatal("the words of an apply line were built in a program that names no apply flag")
	}
}

func TestTheApplyLineIsWrittenToATerminalOnly(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	// Not a terminal: no line, no words, and the ending is as a program with no apply flag draws it.
	out, run, line := applyRunOn(t, Terminal{}, applyFlags(), applyMessages(), "fix", "--name", "x")
	if line != "" || strings.Contains(out, "--apply") || strings.Contains(out, "again with") {
		t.Fatalf("an apply line off a terminal: %q\n%s", line, out)
	}
	if run.ApplyLine() != "" {
		t.Fatal("ApplyLine answered off a terminal")
	}
	// --json: no line in the document, the output or the ending the run keeps.
	out, run, line = applyRun(t, applyFlags(), applyMessages(), "fix", "--name", "x", "--json")
	if line != "" || strings.Contains(out, "--apply") || strings.Contains(out, "again with") {
		t.Fatalf("an apply line under --json: %q\n%s", line, out)
	}
	if next := run.Ended().Next(); next != "" {
		t.Fatalf("the ending of a --json dry run has the next line %q", next)
	}
	// At a terminal the line is shown, and the ending the run keeps (its result, its record) never holds it.
	out, run, _ = applyRun(t, applyFlags(), applyMessages(), "fix", "--name", "x")
	if !strings.Contains(out, "prog fix --name x --apply") {
		t.Fatalf("no apply line at a terminal:\n%s", out)
	}
	if next := run.Ended().Next(); next != "" {
		t.Fatalf("the ending the run keeps holds the apply line %q", next)
	}
	var doc bytes.Buffer
	if err := run.Result(nil).Write(&doc); err != nil || strings.Contains(doc.String(), "--apply") {
		t.Fatalf("the run's result holds the apply line (%v):\n%s", err, doc.String())
	}
}

func TestAFlagMarkedSecretIsNeverInTheLineAndTheOfferKeepsItsValue(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	const planted = "s3cr3t-value-0042"
	out, run, line := applyRun(t, applyFlags(), applyMessages(), "fix", "--token", planted, "--name", "n")
	if strings.Contains(out, planted) || strings.Contains(line, planted) {
		t.Fatalf("the secret is on a stream:\n%s", out)
	}
	if want := `prog fix --name n --token '<token>' --apply`; line != want {
		t.Fatalf("ApplyLine = %q, want %q", line, want)
	}
	if got := strings.Join(run.applyArgv(false), " "); !strings.Contains(got, "--token "+planted) {
		t.Fatalf("the words the offer runs lost the typed value: %q", got)
	}
	if got := strings.Join(run.applyArgv(true), " "); strings.Contains(got, planted) {
		t.Fatalf("the redacted words hold the secret: %q", got)
	}
	var doc bytes.Buffer
	_ = run.Result(nil).Write(&doc)
	if strings.Contains(doc.String(), planted) {
		t.Fatalf("the result holds the secret:\n%s", doc.String())
	}
	if err := Secret(&cobra.Command{Use: "x"}, "nope"); err == nil {
		t.Fatal("Secret accepted a flag the command does not have")
	}
}

// A secret flag that takes its value in the same word (--pass=value), and one given more than once, are placeholders too.
func TestASecretFlagTypedWithItsValueInTheSameWordOrRepeatedIsNeverInTheLine(t *testing.T) { //nolint:paralleltest // serial: Execute sets the process's streams.
	const planted = "s3cr3t-value-0042"
	out, run, line := applyRun(t, applyFlags(), applyMessages(), "fix", "--pass="+planted, "--key", planted+"a", "--key", planted+"b")
	if strings.Contains(out, planted) || strings.Contains(line, planted) {
		t.Fatalf("the secret is on a stream (line %q):\n%s", line, out)
	}
	if want := `prog fix --key '<key>' --key '<key>' '--pass=<pass>' --apply`; line != want {
		t.Fatalf("ApplyLine = %q, want %q", line, want)
	}
	if got := strings.Join(run.applyArgv(false), " "); !strings.Contains(got, "--pass="+planted) || !strings.Contains(got, "--key "+planted+"b") {
		t.Fatalf("the words the offer runs lost a typed value: %q", got)
	}
}

func TestOnlyAFlagTheRunSetIsInTheLine(t *testing.T) {
	t.Setenv("APPLY_TEST_FROM_ENV", "from-the-environment")
	out, _, line := applyRun(t, applyFlags(), applyMessages(), "fix")
	if strings.Contains(line, "from-the-environment") || strings.Contains(out, "from-the-environment") {
		t.Fatalf("a value read from the environment is in the line %q:\n%s", line, out)
	}
	if line != "prog fix --apply" {
		t.Fatalf("ApplyLine = %q, want the command and the apply flag", line)
	}
}
